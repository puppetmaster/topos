package editor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
)

func TestCloneName(t *testing.T) {
	for in, want := range map[string]string{
		"moi/bouilland-donnees": "bouilland", "moi/topos": "topos", "https://codeberg.org/moi/t-donnees.git": "t",
		"git@github.com:moi/biblio.git": "biblio", "moi/-donnees": "-donnees", "": "topo",
	} {
		if got := CloneName(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}

// Copie d'un dépôt local (sans compte : accès de git) : un topo est copié et gardé, un
// dépôt qui n'est pas un topo est retiré, un dossier non vide est refusé.
func TestClone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")} // aucun compte
	repo := func(files map[string]string) string {
		t.Helper()
		src := t.TempDir()
		for n, b := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(src, n)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, n), []byte(b), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=x", "-c", "user.email=x@x", "commit", "-q", "-m", "v"}} {
			if out, err := exec.Command("git", append([]string{"-C", src}, c...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		return src
	}
	ctx := context.Background()
	lib := repo(map[string]string{"library.yaml": "name: B\n", "sites/a/site.yaml": "name: A\n"})
	dest := filepath.Join(t.TempDir(), "copie")
	dir, err := Clone(ctx, CloneOptions{Repo: lib, Dest: dest, Store: store})
	if err != nil || dir != dest {
		t.Fatalf("copie : %q %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "sites", "a", "site.yaml")); err != nil {
		t.Error(err)
	}
	if out, _ := exec.Command("git", "-C", dest, "config", "--get", "remote.origin.url").Output(); strings.TrimSpace(string(out)) != lib {
		t.Errorf("origin : %q", out)
	}
	// dossier non vide : refusé, rien n'est touché
	if _, err := Clone(ctx, CloneOptions{Repo: lib, Dest: dest, Store: store}); err == nil || !strings.Contains(err.Error(), "pas vide") {
		t.Errorf("dossier non vide : %v", err)
	}
	// pas un topo : retiré
	other := filepath.Join(t.TempDir(), "autre")
	if _, err := Clone(ctx, CloneOptions{Repo: repo(map[string]string{"README.md": "x\n"}), Dest: other, Store: store}); err == nil || !strings.Contains(err.Error(), "pas un dépôt de données de croquis") {
		t.Errorf("pas un topo : %v", err)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("copie d'un dépôt qui n'est pas un topo gardée : %v", err)
	}
	// « compte/dépôt » sans compte
	if _, err := Clone(ctx, CloneOptions{Repo: "moi/t", Dest: filepath.Join(t.TempDir(), "x"), Store: store}); err == nil || !strings.Contains(err.Error(), "aucun compte") {
		t.Errorf("sans compte : %v", err)
	}
}

// Avec un compte : « compte/dépôt » et une adresse de son hébergeur passent par le compte ;
// une adresse d'ailleurs, par git sur la machine ; une option déguisée est refusée.
func TestCloneSource(t *testing.T) {
	a := &github.Account{Login: "moi", Token: "jeton"}
	f := forge.NewGitHub(nil)
	if r, env, err := cloneSource("moi/topo", a, f); err != nil || r != "https://github.com/moi/topo.git" || len(env) == 0 {
		t.Errorf("compte/dépôt : %q %v %v", r, env, err)
	}
	if _, env, err := cloneSource("https://github.com/moi/topo.git", a, f); err != nil || len(env) == 0 {
		t.Errorf("adresse de l'hébergeur : %v %v", env, err)
	}
	if _, env, err := cloneSource("https://codeberg.org/moi/topo.git", a, f); err != nil || env != nil {
		t.Errorf("autre hébergeur : %v %v", env, err)
	}
	for _, bad := range []string{"--upload-pack=x", "moi/a b", ""} {
		if _, _, err := cloneSource(bad, a, f); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}
