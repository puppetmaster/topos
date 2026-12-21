package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Conflit : listé avec les deux versions ; une résolution incomplète ne change rien ; garder
// la version du dépôt pour un fichier et la sienne pour l'autre fusionne et envoie.
func TestResolve(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "d.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	write := func(dir, n, b string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(r *Repo, m string) {
		t.Helper()
		if _, err := r.Commit(m, Author{Name: "T"}); err != nil {
			t.Fatal(err)
		}
	}
	a := t.TempDir()
	ra, _ := Init(a)
	_ = ra.SetRemote(bare)
	write(a, "x.yaml", "x\n")
	write(a, "y.yaml", "y\n")
	commit(ra, "v1")
	if _, err := ra.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	b := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", bare, b).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rb, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	write(b, "x.yaml", "x par b\n")
	write(b, "y.yaml", "y par b\n")
	commit(rb, "b")
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	write(a, "x.yaml", "x par a\n")
	write(a, "y.yaml", "y par a\n")
	commit(ra, "a")
	if _, err := ra.Sync(ctx, SyncOptions{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflit attendu : %v", err)
	}
	cs, err := ra.Conflicts(ctx, SyncOptions{})
	if err != nil || len(cs) != 2 || cs[0].Path != "x.yaml" || cs[0].Mine != "x par a\n" || cs[0].Theirs != "x par b\n" {
		t.Fatalf("conflits : %+v %v", cs, err)
	}
	// choix incomplet : rien ne change
	if _, err := ra.Resolve(ctx, SyncOptions{}, map[string]string{"x.yaml": KeepTheirs}); err == nil {
		t.Fatal("résolution incomplète acceptée")
	}
	if got, _ := os.ReadFile(filepath.Join(a, "x.yaml")); string(got) != "x par a\n" {
		t.Errorf("x.yaml touché : %q", got)
	}
	if ch, _ := ra.Changes(); len(ch) != 0 {
		t.Errorf("fusion non annulée : %v", ch)
	}
	res, err := ra.Resolve(ctx, SyncOptions{}, map[string]string{"x.yaml": KeepTheirs, "y.yaml": KeepMine})
	if err != nil || res.Pushed == 0 {
		t.Fatalf("résolution : %+v %v", res, err)
	}
	for n, want := range map[string]string{"x.yaml": "x par b\n", "y.yaml": "y par a\n"} {
		if got, _ := os.ReadFile(filepath.Join(a, n)); string(got) != want {
			t.Errorf("%s = %q, attendu %q", n, got, want)
		}
	}
	if cs, err := ra.Conflicts(ctx, SyncOptions{}); err != nil || len(cs) != 0 {
		t.Errorf("conflits restants : %+v %v", cs, err)
	}
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Errorf("l'autre copie récupère la résolution : %v", err)
	}
}

// Nom de fichier que git cite sans -z (guillemet, tabulation) : listé tel quel, avec ses
// deux versions, et résolu par ce nom.
func TestConflictsOddName(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	ctx := context.Background()
	const name = "secteur \"nord\"\t1.yaml"
	bare := filepath.Join(t.TempDir(), "d.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	put := func(dir, b string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := t.TempDir()
	ra, _ := Init(a)
	_ = ra.SetRemote(bare)
	put(a, "v1\n")
	if _, err := ra.Commit("v1", Author{Name: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ra.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	b := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", bare, b).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rb, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	put(b, "par b\n")
	if _, err := rb.Commit("b", Author{Name: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	put(a, "par a\n")
	if _, err := ra.Commit("a", Author{Name: "T"}); err != nil {
		t.Fatal(err)
	}
	cs, err := ra.Conflicts(ctx, SyncOptions{})
	if err != nil || len(cs) != 1 || cs[0].Path != name || cs[0].Mine != "par a\n" || cs[0].Theirs != "par b\n" {
		t.Fatalf("conflits : %+v %v", cs, err)
	}
	if _, err := ra.Resolve(ctx, SyncOptions{}, map[string]string{name: KeepTheirs}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(a, name)); string(got) != "par b\n" {
		t.Errorf("contenu : %q", got)
	}
}
