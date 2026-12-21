package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// capture renvoie ce que f écrit sur la sortie standard.
func capture(t *testing.T, f func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	ferr := f()
	_ = w.Close()
	os.Stdout = old
	return <-done, ferr
}

func TestInitCreatesSiteFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ma-falaise")
	if err := cmdInit([]string{dir}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"topo.yaml", "intro.md", "sites/ma-falaise/site.yaml", "sites/ma-falaise/sectors/01-premier-secteur.yaml", "sites/ma-falaise/images/.gitkeep"} {
		mustExist(t, filepath.Join(dir, f))
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors")); err == nil {
		t.Error("le format à sites n'a pas de sectors/ à la racine")
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.Sites[0].Implicit || topo.Sites[0].Slug != "ma-falaise" || topo.Sites[0].Name != "Ma Falaise" || topo.NumSectors() != 1 {
		t.Errorf("site : %+v", topo.Sites[0])
	}
	if err := cmdInit([]string{dir}); err == nil {
		t.Error("init ne doit pas écraser un topo")
	}
}

// « croquis init . » : le titre vient du nom du dossier courant, pas de « . ».
func TestInitDotTakesDirName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "roc-blanc")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if _, err := capture(t, func() error { return cmdInit([]string{"."}) }); err != nil {
		t.Fatal(err)
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.Title != "Roc Blanc" || topo.Sites[0].Slug != "roc-blanc" {
		t.Errorf("titre %q, site %q ; attendu « Roc Blanc », roc-blanc", topo.Title, topo.Sites[0].Slug)
	}
	lib := filepath.Join(t.TempDir(), "mes-topos")
	if err := os.Mkdir(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(lib)
	if _, err := capture(t, func() error { return cmdInit([]string{"--library", "./"}) }); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(lib, model.LibraryFile))
	if err != nil || !strings.Contains(string(b), "Mes Topos") {
		t.Errorf("library.yaml : %q %v ; attendu le nom « Mes Topos »", b, err)
	}
}

func TestCheckCountsSites(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"hérité": {map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"}, `ok : "T", 1 site(s), 1 secteur(s), 1 voie(s)`},
		"2 sites": {map[string]string{"topo.yaml": "title: T\n",
			"sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
			"sites/b/site.yaml": "name: B\n", "sites/b/sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n  - { num: \"2\", name: W, grade: 6b }\n"},
			`ok : "T", 2 site(s), 2 secteur(s), 3 voie(s)`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for n, content := range c.files {
				writeFile(t, filepath.Join(dir, n), content)
			}
			out, err := capture(t, func() error { return cmdCheck([]string{dir}) })
			if err != nil || !strings.Contains(out, c.want) {
				t.Errorf("check : %v\n%s", err, out)
			}
		})
	}
}

func TestMigrateCommand(t *testing.T) {
	dir := miniTopo(t)
	out, err := capture(t, func() error { return cmdMigrate([]string{"--dry-run", dir}) })
	if err != nil || !strings.Contains(out, "sectors/01-a.yaml → sites/t/sectors/01-a.yaml") || !strings.Contains(out, "rien n'a été modifié") {
		t.Fatalf("dry-run : %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites")); err == nil {
		t.Fatal("dry-run : sites/ créé")
	}
	if _, err := capture(t, func() error { return cmdMigrate([]string{dir}) }); err != nil {
		t.Fatal(err)
	}
	mustExist(t, filepath.Join(dir, "sites/t/sectors/01-a.yaml"))
	if _, err := capture(t, func() error { return cmdMigrate([]string{dir}) }); err == nil {
		t.Error("seconde migration refusée")
	}
	if err := cmdMigrate(nil); err == nil {
		t.Error("usage")
	}
	// le site se construit
	if err := cmdBuild([]string{dir, "--site"}); err != nil {
		t.Fatal(err)
	}
	mustExist(t, filepath.Join(dir, "build/site/secteurs/a.html"))
}

func TestNewSectorChoosesSite(t *testing.T) {
	// topo hérité
	dir := miniTopo(t)
	if _, err := capture(t, func() error { return cmdNewSector([]string{dir, "Deux"}) }); err != nil {
		t.Fatal(err)
	}
	mustExist(t, filepath.Join(dir, "sectors/02-deux.yaml"))
	// deux sites : --site obligatoire
	multi := t.TempDir()
	for n, c := range map[string]string{"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": "name: X\nroutes: []\n",
		"sites/b/site.yaml": "name: B\n", "sites/b/sectors/01-x.yaml": "name: X\nroutes: []\n"} {
		writeFile(t, filepath.Join(multi, n), c)
	}
	if err := cmdNewSector([]string{multi, "Nouveau"}); err == nil || !strings.Contains(err.Error(), "--site") {
		t.Errorf("sans --site : %v", err)
	}
	if err := cmdNewSector([]string{multi, "--site", "zz", "Nouveau"}); err == nil {
		t.Error("site inconnu")
	}
	if _, err := capture(t, func() error { return cmdNewSector([]string{multi, "--site", "b", "Nouveau"}) }); err != nil {
		t.Fatal(err)
	}
	mustExist(t, filepath.Join(multi, "sites/b/sectors/02-nouveau.yaml"))
}
