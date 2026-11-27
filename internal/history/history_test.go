package history

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newRepo(t *testing.T) (*Repo, string) {
	t.Helper()
	if _, err := gitPath(); err != nil {
		t.Skip("git absent")
	}
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func write(t *testing.T, dir, name, s string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenOutsideRepo(t *testing.T) {
	if _, err := gitPath(); err != nil {
		t.Skip("git absent")
	}
	if _, err := Open(t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Errorf("hors dépôt : %v", err)
	}
}

func TestInitIgnoreAndChanges(t *testing.T) {
	r, dir := newRepo(t)
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || !strings.Contains(string(b), "build/") || !strings.Contains(string(b), ".corbeille/") {
		t.Fatalf(".gitignore : %q %v", b, err)
	}
	write(t, dir, "topo.yaml", "title: T\n")
	write(t, dir, "sites/a/site.yaml", "name: A\n")
	write(t, dir, "build/site/index.html", "x")
	write(t, dir, "topo.yaml.bak", "x")
	ch, err := r.Changes()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range ch {
		got = append(got, c.State+" "+c.Path)
	}
	if strings.Join(got, "|") != "? .gitignore|? sites/a/site.yaml|? topo.yaml" {
		t.Errorf("changements : %v", got)
	}
	if ch, _ := r.Changes("sites"); len(ch) != 1 || ch[0].Path != "sites/a/site.yaml" {
		t.Errorf("limités à sites : %+v", ch)
	}
}

func TestCommitLogShowRestore(t *testing.T) {
	r, dir := newRepo(t)
	write(t, dir, "topo.yaml", "title: T\n")
	write(t, dir, "sites/a/sectors/s.yaml", "name: S\nroutes: []\n")
	h1, err := r.Commit("Première version", Author{Name: "Alice", Email: "alice@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit("rien", Author{}); !errors.Is(err, ErrNothing) {
		t.Errorf("version vide : %v", err)
	}
	write(t, dir, "sites/a/sectors/s.yaml", "name: S2\nroutes: []\n")
	write(t, dir, "topo.yaml", "title: T2\n")
	// seule la modification du secteur entre dans la version
	h2, err := r.Commit("Secteur renommé", Author{Name: "Bob"}, filepath.Join(dir, "sites/a/sectors/s.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if ch, _ := r.Changes(); len(ch) != 1 || ch[0].Path != "topo.yaml" || ch[0].State != "M" {
		t.Errorf("topo.yaml devrait rester modifié : %+v", ch)
	}
	log, err := r.Log("sites/a/sectors/s.yaml", 0)
	if err != nil || len(log) != 2 || log[0].Hash != h2 || log[1].Hash != h1 || log[0].Author != "Bob" || log[1].Email != "alice@example.org" || log[0].Subject != "Secteur renommé" {
		t.Fatalf("journal : %+v %v", log, err)
	}
	if all, _ := r.Log("", 0); len(all) != 2 {
		t.Errorf("journal complet : %d", len(all))
	}
	old, err := r.Show(h1, "sites/a/sectors/s.yaml")
	if err != nil || string(old) != "name: S\nroutes: []\n" {
		t.Errorf("contenu ancien : %q %v", old, err)
	}
	if _, err := r.Show(h1, "absent.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("fichier absent : %v", err)
	}
	if fs, _ := r.Files(h2); len(fs) != 1 || fs[0] != "sites/a/sectors/s.yaml" {
		t.Errorf("fichiers de la version : %v", fs)
	}
	if err := r.Restore(h1, "sites/a/sectors/s.yaml"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/a/sectors/s.yaml")); string(b) != "name: S\nroutes: []\n" {
		t.Errorf("retour : %q", b)
	}
}

func TestGuards(t *testing.T) {
	r, dir := newRepo(t)
	if _, err := r.Changes(filepath.Join(dir, "..", "ailleurs")); !errors.Is(err, ErrOutside) {
		t.Errorf("chemin hors dépôt : %v", err)
	}
	if _, err := r.Show("HEAD; rm -rf /", "x"); err == nil {
		t.Error("version invalide acceptée")
	}
	if err := r.Restore("--force", "x"); err == nil {
		t.Error("option passée pour une version")
	}
	if _, err := r.Commit("  ", Author{}); err == nil {
		t.Error("message vide accepté")
	}
}
