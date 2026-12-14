package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Envoi et récupération entre deux copies d'un même dépôt (dépôt nu local à la place de
// GitHub) : premier envoi, récupération en avance rapide, fusion de modifications
// indépendantes, conflit annulé sans rien toucher.
func TestSync(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "data.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(r *Repo, msg string) {
		t.Helper()
		if _, err := r.Commit(msg, Author{Name: "Test"}); err != nil {
			t.Fatal(err)
		}
	}
	a := t.TempDir()
	ra, err := Init(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ra.Sync(ctx, SyncOptions{}); err == nil {
		t.Fatal("envoi sans dépôt distant accepté")
	}
	if err := ra.SetRemote(bare); err != nil || ra.Remote() != bare {
		t.Fatalf("SetRemote : %v %q", err, ra.Remote())
	}
	write(a, "x.yaml", "un\n")
	write(a, "y.yaml", "deux\n")
	commit(ra, "v1")
	if n := ra.Ahead(); n != -1 {
		t.Errorf("Ahead avant envoi = %d", n)
	}
	res, err := ra.Sync(ctx, SyncOptions{})
	if err != nil || res.Pushed != 1 || res.Branch != "main" {
		t.Fatalf("premier envoi : %+v %v", res, err)
	}
	if n := ra.Ahead(); n != 0 {
		t.Errorf("Ahead après envoi = %d", n)
	}

	b := filepath.Join(t.TempDir(), "b")
	if out, err := exec.Command("git", "clone", "-q", bare, b).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rb, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	write(b, "x.yaml", "un modifié\n")
	commit(rb, "b1")
	if res, err := rb.Sync(ctx, SyncOptions{}); err != nil || res.Pushed != 1 {
		t.Fatalf("envoi de b : %+v %v", res, err)
	}
	// a récupère en avance rapide
	if res, err := ra.Sync(ctx, SyncOptions{}); err != nil || res.Pulled != 1 || res.Pushed != 0 {
		t.Fatalf("récupération : %+v %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(a, "x.yaml")); string(got) != "un modifié\n" {
		t.Errorf("x.yaml = %q", got)
	}
	// modifications indépendantes : fusion
	write(b, "x.yaml", "un encore\n")
	commit(rb, "b2")
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	write(a, "y.yaml", "deux modifié\n")
	commit(ra, "a2")
	locked := false
	res, err = ra.Sync(ctx, SyncOptions{Author: Author{Name: "A"}, Lock: func() func() { locked = true; return func() {} }})
	if err != nil || res.Pulled != 1 || res.Pushed != 1 || !locked {
		t.Fatalf("fusion : %+v %v (verrou %v)", res, err, locked)
	}
	if got, _ := os.ReadFile(filepath.Join(a, "x.yaml")); string(got) != "un encore\n" {
		t.Errorf("x.yaml après fusion = %q", got)
	}
	// conflit : annulé, fichiers intacts
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	write(b, "y.yaml", "deux par b\n")
	commit(rb, "b3")
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	write(a, "y.yaml", "deux par a\n")
	commit(ra, "a3")
	if _, err := ra.Sync(ctx, SyncOptions{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflit : %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(a, "y.yaml")); string(got) != "deux par a\n" {
		t.Errorf("y.yaml après conflit = %q", got)
	}
	if ch, _ := ra.Changes(); len(ch) != 0 {
		t.Errorf("fusion non annulée : %v", ch)
	}
}
