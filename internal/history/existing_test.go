package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Dépôt existant choisi pour un dossier qui a déjà ses versions : historiques sans lien
// fusionnés s'ils ne se contredisent pas, sinon rien ne change (ErrUnrelated) ; un dépôt
// rempli sur une autre branche est refusé (NoBranchError) au lieu d'y ajouter « main ».
func TestSyncExisting(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	ctx := context.Background()
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// dépôt distant rempli depuis une autre copie, sur la branche br
	remote := func(br string, files map[string]string) string {
		t.Helper()
		bare := filepath.Join(t.TempDir(), "d.git")
		src := t.TempDir()
		for _, c := range [][]string{{"init", "-q", "--bare", "-b", br, bare}, {"-C", src, "init", "-q", "-b", br}} {
			if out, err := exec.Command("git", c...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		for n, b := range files {
			write(src, n, b)
		}
		for _, c := range [][]string{{"add", "-A"}, {"-c", "user.name=x", "-c", "user.email=x@x", "commit", "-q", "-m", "ailleurs"}, {"push", "-q", bare, br}} {
			if out, err := exec.Command("git", append([]string{"-C", src}, c...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		return bare
	}
	local := func(files map[string]string, rem string) *Repo {
		t.Helper()
		d := t.TempDir()
		r, err := Init(d)
		if err != nil {
			t.Fatal(err)
		}
		for n, b := range files {
			write(d, n, b)
		}
		if _, err := r.Commit("ici", Author{Name: "Test"}); err != nil {
			t.Fatal(err)
		}
		if err := r.SetRemote(rem); err != nil {
			t.Fatal(err)
		}
		return r
	}

	// fichiers différents : réunis, puis envoyés
	r := local(map[string]string{"a.yaml": "a\n"}, remote("main", map[string]string{"b.yaml": "b\n"}))
	res, err := r.Sync(ctx, SyncOptions{})
	if err != nil || res.Pulled != 1 || res.Pushed < 1 {
		t.Fatalf("historiques sans lien compatibles : %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(r.Root, "b.yaml")); err != nil {
		t.Errorf("fichier du dépôt non récupéré : %v", err)
	}

	// même fichier, contenus différents : rien ne change
	r = local(map[string]string{"topo.yaml": "title: Ici\n"}, remote("main", map[string]string{"topo.yaml": "title: Ailleurs\n"}))
	if _, err := r.Sync(ctx, SyncOptions{}); !errors.Is(err, ErrUnrelated) {
		t.Fatalf("historiques contradictoires : %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(r.Root, "topo.yaml")); string(got) != "title: Ici\n" {
		t.Errorf("topo.yaml modifié : %q", got)
	}
	if ch, _ := r.Changes(); len(ch) != 0 {
		t.Errorf("fusion non annulée : %v", ch)
	}

	// dépôt rempli sur une autre branche
	r = local(map[string]string{"a.yaml": "a\n"}, remote("master", map[string]string{"README.md": "x\n"}))
	var nb *NoBranchError
	if _, err := r.Sync(ctx, SyncOptions{}); !errors.As(err, &nb) || nb.Branch != "main" || len(nb.Branches) != 1 || nb.Branches[0] != "master" {
		t.Fatalf("autre branche : %v", err)
	}
	if len(nb.Related) != 0 || !strings.Contains(nb.Error(), "choisissez un dépôt vide") {
		t.Errorf("autre branche, données sans lien : %+v %v", nb, nb)
	}

	// même topo, dossier sur une autre branche (copie d'essai) : le message ne dit pas de
	// changer de dépôt
	rem := remote("main", map[string]string{"topo.yaml": "title: T\n"})
	d := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", rem, d).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", d, "switch", "-q", "-c", "essai").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r, err = Open(d)
	if err != nil {
		t.Fatal(err)
	}
	write(d, "a.yaml", "a\n")
	if _, err := r.Commit("ici", Author{Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Sync(ctx, SyncOptions{}); !errors.As(err, &nb) || nb.Branch != "essai" || len(nb.Related) != 1 || nb.Related[0] != "main" {
		t.Fatalf("même topo, autre branche : %v", err)
	}
	if m := nb.Error(); strings.Contains(m, "choisissez un dépôt vide") || !strings.Contains(m, "git switch main") {
		t.Errorf("message : %s", m)
	}
}
