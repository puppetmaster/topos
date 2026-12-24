package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/model"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func cliSectorYAML(name, route string) string {
	return "name: " + name + "\nroutes:\n  - { num: \"1\", name: " + route + ", grade: 6a }\n"
}

// cliLib : une bibliothèque de deux sites et de deux topos, créée par les commandes.
func cliLib(t *testing.T) string {
	t.Helper()
	lib := filepath.Join(t.TempDir(), "biblio")
	if err := cmdInit([]string{"--library", lib, "--name", "Ma biblio"}); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, lib, map[string]string{
		"sites/a/site.yaml":         "name: Site A\n",
		"sites/a/sectors/01-x.yaml": cliSectorYAML("X", "Voie A"),
		"sites/b/site.yaml":         "name: Site B\n",
		"sites/b/sectors/01-y.yaml": cliSectorYAML("Y", "Voie B"),
		"topos/seul/topo.yaml":      "title: Seul\nsites: [a]\n",
		"topos/les-deux/topo.yaml":  "title: Les deux\nsites: [b, a]\n",
	})
	return lib
}

func TestInitLibraryAndNewCommands(t *testing.T) {
	lib := filepath.Join(t.TempDir(), "ma-biblio")
	if _, err := capture(t, func() error { return cmdInit([]string{"--library", lib}) }); err != nil {
		t.Fatal(err)
	}
	l, err := model.OpenLibrary(lib)
	if err != nil || l.Name != "Ma Biblio" {
		t.Fatalf("OpenLibrary = %+v, %v", l, err)
	}
	if err := cmdInit([]string{"--library", lib}); err == nil || !strings.Contains(err.Error(), "contient déjà") {
		t.Errorf("init --library sur une bibliothèque : %v", err)
	}
	if err := cmdInit([]string{lib}); err == nil || !strings.Contains(err.Error(), "bibliothèque") {
		t.Errorf("init (topo) dans une bibliothèque : %v", err)
	}
	if err := cmdInit([]string{"--name", "X", filepath.Join(t.TempDir(), "z")}); err == nil {
		t.Error("--name sans --library accepté")
	}
	// new-topo sans site : message qui dit quoi faire
	if err := cmdNewTopo([]string{lib, "Premier"}); err == nil || !strings.Contains(err.Error(), "new-site") {
		t.Errorf("new-topo sans site : %v", err)
	}
	if err := cmdNewSite([]string{lib, "Falaise", "Nord"}); err != nil {
		t.Fatal(err)
	}
	// un seul site : --sites facultatif
	if err := cmdNewTopo([]string{lib, "Premier", "topo"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdNewSite([]string{lib, "Deuxième falaise"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdNewTopo([]string{lib, "Autre"}); err == nil || !strings.Contains(err.Error(), "--sites") {
		t.Errorf("new-topo avec 2 sites : %v", err)
	}
	if err := cmdNewTopo([]string{lib, "Autre", "--sites", "falaise-nord,deuxieme-falaise"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdNewTopo([]string{lib, "Encore", "--sites", "inconnu"}); err == nil || !strings.Contains(err.Error(), "site inconnu") {
		t.Errorf("site inconnu : %v", err)
	}
	// new-sector : --site obligatoire avec plusieurs sites, une bibliothèque ou un de ses topos
	if err := cmdNewSector([]string{lib, "Petit mur"}); err == nil || !strings.Contains(err.Error(), "--site") {
		t.Errorf("new-sector sans --site : %v", err)
	}
	if err := cmdNewSector([]string{lib, "--site", "falaise-nord", "Petit mur"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdNewSector([]string{filepath.Join(lib, "topos", "autre"), "--site", "deuxieme-falaise", "Grand mur"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdNewSector([]string{lib, "--site", "zz", "Mur"}); err == nil {
		t.Error("site inconnu accepté")
	}
	for _, f := range []string{"sites/falaise-nord/sectors/02-petit-mur.yaml", "sites/deuxieme-falaise/sectors/02-grand-mur.yaml"} {
		mustExist(t, filepath.Join(lib, f))
	}
	if err := cmdNewSector([]string{filepath.Join(lib, "sites", "falaise-nord"), "Mur"}); err == nil || !strings.Contains(err.Error(), "site de la bibliothèque") {
		t.Errorf("new-sector sur un site : %v", err)
	}
	// le secteur d'exemple (comme pour un topo autonome) arrive avec sa photo d'attente : check passe tel quel
	mustExist(t, filepath.Join(lib, "sites/falaise-nord/images/photo.jpg"))
	out, err := capture(t, func() error { return cmdCheck([]string{lib}) })
	if err != nil || strings.Contains(out, "image introuvable") {
		t.Errorf("check = %q, %v", out, err)
	}
}

func TestCheckLibraryAndWrongDirs(t *testing.T) {
	lib := cliLib(t)
	out, err := capture(t, func() error { return cmdCheck([]string{lib}) })
	if err != nil || !strings.Contains(out, `ok : bibliothèque "Ma biblio", 2 topo(s), 2 site(s), 2 voie(s)`) {
		t.Fatalf("check = %q, %v", out, err)
	}
	// un topo de la bibliothèque : vérifié seul
	out, err = capture(t, func() error { return cmdCheck([]string{filepath.Join(lib, "topos", "les-deux")}) })
	if err != nil || !strings.Contains(out, `ok : "Les deux", 2 site(s), 2 secteur(s), 2 voie(s)`) {
		t.Errorf("check topo = %q, %v", out, err)
	}
	// un site seul : message qui dit quoi donner
	for _, cmd := range []func([]string) error{cmdCheck, func(a []string) error { return cmdBuild(append(a, "--site")) }} {
		if err := cmd([]string{filepath.Join(lib, "sites", "a")}); err == nil || !strings.Contains(err.Error(), "site de la bibliothèque") {
			t.Errorf("dossier de site : %v", err)
		}
	}
	// un site cassé, un topo cassé, un site inconnu : erreurs, code non nul
	writeFiles(t, lib, map[string]string{
		"topos/inconnu/topo.yaml": "title: Inconnu\nsites: [zz]\n",
		"sites/c/site.yaml":       "name: C\nbidon: 1\n",
	})
	out, err = capture(t, func() error { return cmdCheck([]string{lib}) })
	if err == nil || !strings.Contains(out, `site inconnu "zz"`) || !strings.Contains(out, "sites/c") {
		t.Errorf("check = %q, %v", out, err)
	}
	// le dossier d'une bibliothèque donné à `build` d'un topo seul / `check` d'un dossier quelconque
	if err := cmdCheck([]string{t.TempDir()}); err == nil {
		t.Error("dossier vide accepté")
	}
}

func TestCheckLibraryUnusedIsInformation(t *testing.T) {
	lib := cliLib(t)
	writeFiles(t, lib, map[string]string{"sites/c/site.yaml": "name: C\n", "sites/c/sectors/01-z.yaml": cliSectorYAML("Z", "Voie C")})
	out, err := capture(t, func() error { return cmdCheck([]string{lib}) })
	if err != nil || !strings.Contains(out, "information: sites/c: site utilisé par aucun topo") || strings.Contains(out, "avertissement: sites/c") {
		t.Errorf("check = %q, %v", out, err)
	}
}

func TestBuildLibrary(t *testing.T) {
	lib := cliLib(t)
	if _, err := capture(t, func() error { return cmdBuild([]string{lib, "--site"}) }); err != nil {
		t.Fatal(err)
	}
	for _, topo := range []string{"seul", "les-deux"} {
		idx := filepath.Join(lib, "topos", topo, "build", "site", "index.html")
		b, err := os.ReadFile(idx)
		if err != nil {
			t.Fatal(err)
		}
		_ = b
	}
	if !strings.Contains(readAll(t, filepath.Join(lib, "topos", "seul", "build", "site")), "Voie A") {
		t.Error("le topo « seul » n'a pas sa voie")
	}
	if strings.Contains(readAll(t, filepath.Join(lib, "topos", "seul", "build", "site")), "Voie B") {
		t.Error("le topo « seul » contient un site qu'il n'a pas choisi")
	}
	if !strings.Contains(readAll(t, filepath.Join(lib, "topos", "les-deux", "build", "site")), "Voie B") {
		t.Error("le topo « les-deux » doit contenir le site b")
	}
	if exists(filepath.Join(lib, "build")) {
		t.Error("rien ne doit être écrit à la racine de la bibliothèque")
	}
	// --topo : un seul ; -o : <dossier>/<topo>
	out := filepath.Join(t.TempDir(), "sortie")
	if _, err := capture(t, func() error { return cmdBuild([]string{lib, "--site", "--topo", "les-deux", "-o", out}) }); err != nil {
		t.Fatal(err)
	}
	mustExist(t, filepath.Join(out, "les-deux", "site", "index.html"))
	if exists(filepath.Join(out, "seul")) {
		t.Error("--topo a généré un autre topo")
	}
	if err := cmdBuild([]string{lib, "--site", "--topo", "zz"}); err == nil || !strings.Contains(err.Error(), "inconnu") {
		t.Errorf("--topo inconnu : %v", err)
	}
	// un topo de la bibliothèque seul : son build/ ; --topo exige une bibliothèque
	if _, err := capture(t, func() error { return cmdBuild([]string{filepath.Join(lib, "topos", "seul"), "--site"}) }); err != nil {
		t.Fatal(err)
	}
	if err := cmdBuild([]string{filepath.Join(lib, "topos", "seul"), "--site", "--topo", "x"}); err == nil || !strings.Contains(err.Error(), "--topo") {
		t.Errorf("--topo sur un topo : %v", err)
	}
	// bibliothèque vide
	empty := filepath.Join(t.TempDir(), "vide")
	if err := cmdInit([]string{"--library", empty}); err != nil {
		t.Fatal(err)
	}
	if err := cmdBuild([]string{empty, "--site"}); err == nil || !strings.Contains(err.Error(), "aucun topo") {
		t.Errorf("bibliothèque vide : %v", err)
	}
}

// Un topo invalide empêche de générer QUOI QUE CE SOIT (rien n'est à moitié construit).
func TestBuildLibraryChecksFirst(t *testing.T) {
	lib := cliLib(t)
	writeFiles(t, lib, map[string]string{"topos/zz-casse/topo.yaml": "title: Casse\nsites: [inconnu]\n"})
	err := cmdBuild([]string{lib, "--site"})
	if err == nil || !strings.Contains(err.Error(), "rien n'a été généré") || !strings.Contains(err.Error(), "zz-casse") {
		t.Fatalf("cmdBuild = %v", err)
	}
	for _, topo := range []string{"seul", "les-deux"} {
		if exists(filepath.Join(lib, "topos", topo, "build")) {
			t.Errorf("topo %s construit malgré l'erreur d'un autre", topo)
		}
	}
	// la cotation illisible dans le système d'UN topo bloque ce topo et le nomme
	lib2 := cliLib(t)
	writeFiles(t, lib2, map[string]string{"topos/seul/topo.yaml": "title: Seul\ngrading: yds\nsites: [a]\n"})
	err = cmdBuild([]string{lib2, "--site"})
	if err == nil || !strings.Contains(err.Error(), `du topo "seul"`) {
		t.Errorf("cmdBuild = %v", err)
	}
}

// `croquis serve` ouvre une bibliothèque, et l'adresse affichée mène au topo ou au site donné.
func TestServeEditPath(t *testing.T) {
	lib := cliLib(t)
	for dir, want := range map[string]string{
		lib:                                 "/edit",
		filepath.Join(lib, "topos", "seul"): "/edit/topo/seul",
		filepath.Join(lib, "sites", "a"):    "/edit/site/a",
	} {
		if got := editor.EditPath(dir); got != want {
			t.Errorf("EditPath(%s) = %q ; attendu %q", dir, got, want)
		}
		if _, err := editor.New(editor.Options{Dir: dir}); err != nil {
			t.Errorf("editor.New(%s) : %v", dir, err)
		}
	}
}

func TestMigrateLibraryCLI(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	writeFiles(t, src, map[string]string{
		"alpha/topo.yaml":                  "title: Alpha\nsites: [s1, s2]\n",
		"alpha/sites/s1/site.yaml":         "name: Un\n",
		"alpha/sites/s1/sectors/01-a.yaml": cliSectorYAML("A", "Voie 1"),
		"alpha/sites/s2/site.yaml":         "name: Deux\n",
		"alpha/sites/s2/sectors/01-b.yaml": cliSectorYAML("B", "Voie 2"),
		"beta/topo.yaml":                   "title: Beta\n",
		"beta/sites/s1/site.yaml":          "name: Autre un\n",
		"beta/sites/s1/sectors/01-c.yaml":  cliSectorYAML("C", "Voie 3"),
	})
	alpha, beta := filepath.Join(src, "alpha"), filepath.Join(src, "beta")
	lib := filepath.Join(t.TempDir(), "lib")
	out, err := capture(t, func() error { return cmdMigrate([]string{"--library", lib, "--dry-run", alpha}) })
	if err != nil || !strings.Contains(out, "--dry-run") || exists(lib) {
		t.Fatalf("dry-run = %q, %v (cible créée : %v)", out, err, exists(lib))
	}
	// conflit entre sources : refus, rien n'est créé
	if err := cmdMigrate([]string{"--library", lib, alpha, beta}); err == nil || !strings.Contains(err.Error(), "--rename-site") || exists(lib) {
		t.Fatalf("conflit : %v (cible créée : %v)", err, exists(lib))
	}
	if _, err := capture(t, func() error {
		return cmdMigrate([]string{"--library", lib, "--rename-site", "beta/s1=s1-beta", "--name", "Biblio", alpha, beta})
	}); err != nil {
		t.Fatal(err)
	}
	out, err = capture(t, func() error { return cmdCheck([]string{lib}) })
	if err != nil || !strings.Contains(out, `ok : bibliothèque "Biblio", 2 topo(s), 3 site(s), 3 voie(s)`) {
		t.Errorf("check = %q, %v", out, err)
	}
	if exists(filepath.Join(alpha, "build")) || exists(filepath.Join(alpha, model.SitesDir, "s1", "site.yaml.bak")) {
		t.Error("source modifiée")
	}
	// options mal placées, usage
	if err := cmdMigrate([]string{"--rename-site", "a=b", alpha}); err == nil {
		t.Error("--rename-site sans --library accepté")
	}
	if err := cmdMigrate([]string{"--library", lib}); err == nil {
		t.Error("aucune source acceptée")
	}
	if err := cmdMigrate([]string{"--library", lib, "--rename-site", "pasdegal", alpha}); err == nil {
		t.Error("« a=b » mal formé accepté")
	}
}

// Le topo converti rend un site identique à celui du topo autonome d'origine.
func TestConvertedSiteIdentical(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	writeFiles(t, src, map[string]string{
		"alpha/topo.yaml":                  "title: Alpha\nsites: [s1, s2]\nintro: intro.md\n",
		"alpha/intro.md":                   "Bienvenue\n",
		"alpha/sites/s1/site.yaml":         "name: Un\ndescription: Premier site\n",
		"alpha/sites/s1/sectors/01-a.yaml": cliSectorYAML("A", "Voie 1"),
		"alpha/sites/s2/site.yaml":         "name: Deux\n",
		"alpha/sites/s2/sectors/01-b.yaml": cliSectorYAML("B", "Voie 2"),
		"mono/topo.yaml":                   "title: Mono\n",
		"mono/sectors/01-a.yaml":           cliSectorYAML("A", "Voie 1"),
	})
	for _, name := range []string{"alpha", "mono"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(src, name)
			ref := filepath.Join(t.TempDir(), "ref")
			if _, err := capture(t, func() error { return cmdBuild([]string{dir, "--site", "-o", ref}) }); err != nil {
				t.Fatal(err)
			}
			lib := filepath.Join(t.TempDir(), "lib")
			if _, err := capture(t, func() error { return cmdMigrate([]string{"--library", lib, dir}) }); err != nil {
				t.Fatal(err)
			}
			got := filepath.Join(t.TempDir(), "got")
			slug := map[string]string{"alpha": "alpha", "mono": "mono"}[name]
			if _, err := capture(t, func() error { return cmdBuild([]string{filepath.Join(lib, "topos", slug), "--site", "-o", got}) }); err != nil {
				t.Fatal(err)
			}
			sameTree(t, filepath.Join(ref, "site"), filepath.Join(got, "site"))
		})
	}
}

// Un site partagé corrigé une fois apparaît dans tous les topos qui l'utilisent.
func TestSharedSiteCorrectionVisibleInAllTopos(t *testing.T) {
	lib := cliLib(t)
	build := func() {
		t.Helper()
		if _, err := capture(t, func() error { return cmdBuild([]string{lib, "--site"}) }); err != nil {
			t.Fatal(err)
		}
	}
	build()
	for _, topo := range []string{"seul", "les-deux"} {
		if !strings.Contains(readAll(t, filepath.Join(lib, "topos", topo, "build", "site")), "Voie A") {
			t.Fatalf("topo %s sans Voie A", topo)
		}
	}
	writeFiles(t, lib, map[string]string{"sites/a/sectors/01-x.yaml": cliSectorYAML("X", "Voie corrigée")})
	build()
	for _, topo := range []string{"seul", "les-deux"} {
		site := readAll(t, filepath.Join(lib, "topos", topo, "build", "site"))
		if !strings.Contains(site, "Voie corrigée") || strings.Contains(site, "Voie A") {
			t.Errorf("topo %s : correction absente ou ancienne voie encore là", topo)
		}
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// readAll concatène tous les fichiers HTML d'un dossier.
func readAll(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		c, err := os.ReadFile(p)
		b.Write(c)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// sameTree vérifie que deux dossiers ont les mêmes fichiers, aux mêmes octets.
func sameTree(t *testing.T, a, b string) {
	t.Helper()
	list := func(root string) map[string][]byte {
		m := map[string][]byte{}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			c, err := os.ReadFile(p)
			m[rel] = c
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	ma, mb := list(a), list(b)
	if len(ma) == 0 {
		t.Fatalf("%s est vide", a)
	}
	for k, v := range ma {
		w, ok := mb[k]
		switch {
		case !ok:
			t.Errorf("%s manque dans la copie", k)
		case !bytes.Equal(v, w):
			t.Errorf("%s diffère", k)
		}
	}
	for k := range mb {
		if _, ok := ma[k]; !ok {
			t.Errorf("%s en trop dans la copie", k)
		}
	}
}
