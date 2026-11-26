package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func miniTopo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, c := range map[string]string{
		"topo.yaml":         "title: T\n",
		"sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// F06 : build/ est un lien symbolique livré dans le topo : rien n'est supprimé ni écrit dans sa cible.
func TestBuildRefusesSymlinkedBuildDir(t *testing.T) {
	dir := miniTopo(t)
	victim := t.TempDir()
	for _, d := range []string{"site", "pdf/img"} {
		if err := os.MkdirAll(filepath.Join(victim, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(victim, d, "précieux.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(victim, filepath.Join(dir, "build")); err != nil {
		t.Fatal(err)
	}
	err := cmdBuild([]string{dir, "--site"})
	if err == nil || !strings.Contains(err.Error(), "lien symbolique") {
		t.Fatalf("cmdBuild = %v ; attendu un refus (lien symbolique)", err)
	}
	for _, d := range []string{"site", "pdf/img"} {
		if _, err := os.Stat(filepath.Join(victim, d, "précieux.txt")); err != nil {
			t.Errorf("%s supprimé dans la cible du lien : %v", d, err)
		}
	}
	if _, err := os.Stat(filepath.Join(victim, ".cache")); err == nil {
		t.Error("cache écrit dans la cible du lien")
	}
}

// -o pointant vers un lien est refusé aussi ; un sous-dossier (build/site) en lien également.
func TestBuildRefusesSymlinkedOutputs(t *testing.T) {
	dir := miniTopo(t)
	victim := t.TempDir()
	link := filepath.Join(t.TempDir(), "out")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := cmdBuild([]string{dir, "--site", "-o", link}); err == nil {
		t.Error("-o en lien symbolique accepté")
	}
	if err := os.MkdirAll(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, "build", "site")); err != nil {
		t.Fatal(err)
	}
	if err := cmdBuild([]string{dir, "--site"}); err == nil {
		t.Error("build/site en lien symbolique accepté")
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("la cible a reçu des fichiers : %v", entries)
	}
}

func TestBuildSiteWorks(t *testing.T) {
	dir := miniTopo(t)
	if err := cmdBuild([]string{dir, "--site"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "site", "index.html")); err != nil {
		t.Error(err)
	}
}

// F03 : un thème hors du topo est refusé sans --allow-external-theme.
func TestBuildExternalTheme(t *testing.T) {
	dir := miniTopo(t)
	ext := t.TempDir()
	if err := os.WriteFile(filepath.Join(ext, "theme.yaml"), []byte("name: e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\ntheme: "+ext+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdBuild([]string{dir, "--site"}); err == nil || !strings.Contains(err.Error(), "allow-external-theme") {
		t.Fatalf("thème externe : %v", err)
	}
	if err := cmdBuild([]string{dir, "--site", "--allow-external-theme"}); err != nil {
		t.Fatalf("avec l'option : %v", err)
	}
}

func writeFile(t *testing.T, p, c string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustExist(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("fichier de l'utilisateur supprimé : %v", err)
	}
}

// N01 : -o vers un dossier qui contient déjà pdf/ ou site/ (fichiers de l'utilisateur) :
// la génération est refusée (deux fois de suite) et rien n'est supprimé.
func TestBuildOutputKeepsForeignFiles(t *testing.T) {
	dir := miniTopo(t)
	out := t.TempDir()
	writeFile(t, filepath.Join(out, "pdf", "thesis.pdf"), "thèse")
	writeFile(t, filepath.Join(out, "site", "other.html"), "autre")
	writeFile(t, filepath.Join(out, "notes.txt"), "notes")
	for _, args := range [][]string{{"--pdf"}, {"--site"}, {"--pdf", "--site"}, {"--site"}} {
		err := cmdBuild(append([]string{dir, "-o", out}, args...))
		if err == nil || !strings.Contains(err.Error(), "topo ne supprime que ce qu'il a créé") {
			t.Fatalf("build %v : %v ; attendu un refus clair", args, err)
		}
		mustExist(t, filepath.Join(out, "pdf", "thesis.pdf"))
		mustExist(t, filepath.Join(out, "site", "other.html"))
		mustExist(t, filepath.Join(out, "notes.txt"))
	}
}

// N01 : -o vers un dossier existant sans site/ ni pdf/ : les fichiers de premier niveau
// survivent à deux générations consécutives, site/ est recréé proprement.
func TestBuildOutputKeepsTopLevelFiles(t *testing.T) {
	dir := miniTopo(t)
	out := t.TempDir()
	writeFile(t, filepath.Join(out, "notes.txt"), "notes")
	writeFile(t, filepath.Join(out, "autre", "x.txt"), "x")
	for i := range 2 {
		if err := cmdBuild([]string{dir, "-o", out, "--site"}); err != nil {
			t.Fatalf("build %d : %v", i, err)
		}
		mustExist(t, filepath.Join(out, "notes.txt"))
		mustExist(t, filepath.Join(out, "autre", "x.txt"))
		mustExist(t, filepath.Join(out, "site", "index.html"))
		mustExist(t, filepath.Join(out, ".site.topo-output")) // marqueur voisin : rien de caché dans site/
		if _, err := os.Stat(filepath.Join(out, "site", ".topo-output")); err == nil {
			t.Error("site/ ne doit contenir aucun marqueur (dotfile publié)")
		}
	}
	// un fichier posé dans site/ par topo-géré est recréé (nettoyé) à la génération suivante
	writeFile(t, filepath.Join(out, "site", "stale.html"), "périmé")
	if err := cmdBuild([]string{dir, "-o", out, "--site"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "site", "stale.html")); err == nil {
		t.Error("site/ n'a pas été recréé")
	}
}

// N01 : le dossier par défaut <topo>/build se reconstruit proprement, y compris
// quand site/ vient d'une version antérieure (sans marqueur).
func TestBuildDefaultDirRebuilds(t *testing.T) {
	dir := miniTopo(t)
	writeFile(t, filepath.Join(dir, "build", "site", "ancien.html"), "ancien")
	for i := range 2 {
		if err := cmdBuild([]string{dir, "--site"}); err != nil {
			t.Fatalf("build %d : %v", i, err)
		}
		mustExist(t, filepath.Join(dir, "build", "site", "index.html"))
		if _, err := os.Stat(filepath.Join(dir, "build", "site", "ancien.html")); err == nil {
			t.Error("ancien fichier conservé")
		}
	}
}
