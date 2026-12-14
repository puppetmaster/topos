package model

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const libSector = `name: %s
photos:
  - id: p
    file: ../images/p.jpg
routes:
  - { num: "1", name: V, grade: 6a, line: { photo: p, points: [[0.1, 0.9], [0.2, 0.1]] } }
`

// libFiles : une bibliothèque de deux sites (a, b) et de deux topos (t1 : a ; t2 : b puis a).
func libFiles() map[string]string {
	return map[string]string{
		"library.yaml":              "name: Biblio\n",
		"sites/a/site.yaml":         "name: Site A\n",
		"sites/a/sectors/01-x.yaml": fmt.Sprintf(libSector, "X"),
		"sites/a/images/p.jpg":      "",
		"sites/b/site.yaml":         "name: Site B\n",
		"sites/b/sectors/01-y.yaml": fmt.Sprintf(libSector, "Y"),
		"sites/b/images/p.jpg":      "",
		"topos/t1/topo.yaml":        "title: T1\n# un commentaire\nsites: [a]\ncover: images/cover.jpg\n",
		"topos/t1/images/cover.jpg": "",
		"topos/t2/topo.yaml":        "title: T2\ncover: images/cover.jpg\nsites: [b, a]\n",
		"topos/t2/images/cover.jpg": "",
		"sites/.gitkeep":            "",
		"topos/.gitkeep":            "",
	}
}

// libTree crée une bibliothèque (mod modifie les fichiers avant l'écriture ; une
// valeur « -> cible » crée un lien symbolique) et renvoie sa racine.
func libTree(t *testing.T, mod func(map[string]string)) string {
	t.Helper()
	files := libFiles()
	if mod != nil {
		mod(files)
	}
	links := map[string]string{}
	for n, c := range files {
		if tgt, ok := strings.CutPrefix(c, "-> "); ok {
			links[n] = tgt
			delete(files, n)
		}
		if c == "<supprimé>" {
			delete(files, n)
		}
	}
	dir := tree(t, files)
	for n, tgt := range links {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(tgt, p); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func errCount(is []Issue) (errs, warns, infos int) {
	for _, i := range is {
		switch {
		case i.Info:
			infos++
		case i.Warning:
			warns++
		default:
			errs++
		}
	}
	return
}

func issueText(is []Issue) string {
	var s []string
	for _, i := range is {
		s = append(s, i.String())
	}
	return strings.Join(s, "\n")
}

func TestLoadLibraryTopo(t *testing.T) {
	cases := []struct {
		name    string
		mod     func(map[string]string)
		topo    string
		wantErr string
		sites   []string
		slug    string
	}{
		{"un site", nil, "t1", "", []string{"a"}, "t1"},
		{"deux sites, ordre de topo.yaml", nil, "t2", "", []string{"b", "a"}, "t2"},
		{"sites obligatoire", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\n" }, "t1", "« sites: » est obligatoire", nil, ""},
		{"sites vide", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\nsites: []\n" }, "t1", "« sites: » est obligatoire", nil, ""},
		{"site inconnu", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\nsites: [a, zz]\n" }, "t1", `site inconnu "zz"`, nil, ""},
		{"doublon", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\nsites: [a, a]\n" }, "t1", `"a" en double`, nil, ""},
		{"slug invalide", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\nsites: [../a]\n" }, "t1", "n'est pas un identifiant de site", nil, ""},
		{"sites/ dans le topo", func(f map[string]string) { f["topos/t1/sites/a/site.yaml"] = "name: A\n" }, "t1", "pas de dossier sites/", nil, ""},
		{"sectors/ dans le topo", func(f map[string]string) { f["topos/t1/sectors/01-a.yaml"] = fmt.Sprintf(libSector, "A") }, "t1", "pas de secteurs à lui", nil, ""},
		{"location dans le topo", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a]\nlocation: {lat: 1, lon: 2}\n"
		}, "t1", "appartient à un site", nil, ""},
		{"dossier de topo invalide", func(f map[string]string) {
			f["topos/Mon Topo/topo.yaml"] = "title: M\nsites: [a]\n"
		}, "Mon Topo", "invalide", nil, ""},
		{"site sans site.yaml", func(f map[string]string) { f["sites/a/site.yaml"] = "<supprimé>" }, "t1", `site inconnu "a"`, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := libTree(t, c.mod)
			topo, err := Load(filepath.Join(dir, "topos", c.topo))
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("Load = %v ; attendu une erreur contenant %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, st := range topo.Sites {
				got = append(got, st.Slug)
				if st.Implicit || st.Root != st.Dir {
					t.Errorf("site %s : Implicit=%v Root=%s Dir=%s ; la racine d'un site de bibliothèque est son dossier", st.Slug, st.Implicit, st.Root, st.Dir)
				}
			}
			if strings.Join(got, ",") != strings.Join(c.sites, ",") || topo.Slug != c.slug || !topo.InLibrary() {
				t.Errorf("sites %v slug %q (bibliothèque %v) ; attendu %v %q", got, topo.Slug, topo.InLibrary(), c.sites, c.slug)
			}
			if is := topo.Check(); func() bool { e, _, _ := errCount(is); return e > 0 }() {
				t.Errorf("Check : %s", issueText(is))
			}
		})
	}
}

// Un topo autonome n'est pas touché par la bibliothèque : lu comme avant.
func TestLoadStandaloneUnchanged(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: Solo\n", "sectors/01-a.yaml": sec("A")})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.InLibrary() || topo.Slug != "solo" || !topo.Sites[0].Implicit || topo.Sites[0].Root != dir {
		t.Errorf("topo autonome : %+v", topo)
	}
}

func TestClassifyAndWrongDir(t *testing.T) {
	dir := libTree(t, func(f map[string]string) {
		f["amb/library.yaml"] = "name: X\n"
		f["amb/topo.yaml"] = "title: X\n"
		f["solo/topo.yaml"] = "title: S\n"
		f["solo/sectors/01-a.yaml"] = sec("A")
		f["vide/.keep"] = ""
	})
	cases := []struct {
		rel     string
		kind    DirKind
		wantErr string
		hint    string
	}{
		{".", KindLibrary, "", "est une bibliothèque"},
		{"topos/t1", KindLibraryTopo, "", ""},
		{"sites/a", KindLibrarySite, "", "est un site de la bibliothèque"},
		{"solo", KindStandalone, "", ""},
		{"vide", KindUnknown, "", ""},
		{"amb", KindUnknown, "à la fois", "à la fois"},
	}
	for _, c := range cases {
		t.Run(c.rel, func(t *testing.T) {
			p := filepath.Join(dir, c.rel)
			kind, _, err := Classify(p)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("Classify = %v", err)
				}
			} else if err != nil || kind != c.kind {
				t.Fatalf("Classify = %v, %v ; attendu %v", kind, err, c.kind)
			}
			if h := WrongDirHint(p); !strings.Contains(h, c.hint) {
				t.Errorf("WrongDirHint = %q ; attendu %q", h, c.hint)
			}
		})
	}
	// Load d'une racine de bibliothèque ou d'un site : message qui dit quoi donner
	for rel, want := range map[string]string{".": "est une bibliothèque", "sites/a": "est un site de la bibliothèque"} {
		if _, err := Load(filepath.Join(dir, rel)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load(%s) = %v ; attendu %q", rel, err, want)
		}
	}
}

func TestOpenLibrary(t *testing.T) {
	dir := libTree(t, func(f map[string]string) {
		f["topos/casse/topo.yaml"] = "title: [pas une chaîne\n"
		f["topos/vide/readme.txt"] = "pas un topo"
		f["sites/c/site.yaml"] = "name: C\nbidon: 1\n"
		f["topos/t3/topo.yaml"] = "title: T3\nsites: [a, c]\n"
	})
	l, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Biblio" {
		t.Errorf("nom %q", l.Name)
	}
	var topos []string
	for _, ts := range l.Topos {
		topos = append(topos, fmt.Sprintf("%s:%v", ts.Slug, ts.Err != nil))
	}
	if got := strings.Join(topos, " "); got != "casse:true t1:false t2:false t3:true vide:true" {
		t.Errorf("topos = %s", got)
	}
	var sites []string
	for _, s := range l.Sites {
		sites = append(sites, fmt.Sprintf("%s:%v:%v", s.Slug, s.Err != nil, s.UsedBy))
	}
	if got := strings.Join(sites, " "); got != "a:false:[t1 t2 t3] b:false:[t2] c:true:[t3]" {
		t.Errorf("sites = %s", got)
	}
	if ts := l.Topo("t2"); ts.Topo == nil || ts.Title != "T2" || ts.Routes != 2 || ts.Sectors != 2 || fmt.Sprint(ts.SiteSlugs) != "[b a]" {
		t.Errorf("t2 = %+v", ts)
	}
	if got := l.UsedBy("c"); fmt.Sprint(got) != "[t3]" {
		t.Errorf("UsedBy(c) = %v", got)
	}
	// un topo cassé n'empêche ni l'ouverture, ni la lecture des autres
	if _, err := l.LoadTopo("t1"); err != nil {
		t.Error(err)
	}
	if _, err := l.LoadTopo("nope"); err == nil {
		t.Error("topo inconnu accepté")
	}
	is := l.Check()
	text := issueText(is)
	for _, want := range []string{"topos/casse", "topos/vide", "topos/t3", "sites/c"} {
		if !strings.Contains(text, want) {
			t.Errorf("Check ne cite pas %s :\n%s", want, text)
		}
	}
	if errs, _, _ := errCount(is); errs < 4 {
		t.Errorf("%d erreur(s) :\n%s", errs, text)
	}
}

func TestOpenLibraryErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(map[string]string)
		want string
	}{
		{"nom absent", func(f map[string]string) { f["library.yaml"] = "{}\n" }, "name est obligatoire"},
		{"clé inconnue", func(f map[string]string) { f["library.yaml"] = "name: X\nzz: 1\n" }, "library.yaml"},
		{"library.yaml absent", func(f map[string]string) { f["library.yaml"] = "<supprimé>" }, "n'est pas une bibliothèque"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := libTree(t, c.mod)
			if _, err := OpenLibrary(dir); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("OpenLibrary = %v ; attendu %q", err, c.want)
			}
		})
	}
}

func TestLibraryCheck(t *testing.T) {
	cases := []struct {
		name               string
		mod                func(map[string]string)
		errs, warns, infos int
		contains           []string
		absent             []string
	}{
		{"bibliothèque saine", nil, 0, 0, 0, nil, nil},
		{"site inutilisé : information", func(f map[string]string) {
			f["topos/t2/topo.yaml"] = "title: T2\nsites: [a]\ncover: images/cover.jpg\n"
		}, 0, 0, 1, []string{"information: sites/b: site utilisé par aucun topo"}, []string{"avertissement"}},
		{"topo sans site", func(f map[string]string) { f["topos/t1/topo.yaml"] = "title: T1\ncover: images/cover.jpg\n" }, 1, 0, 0,
			[]string{"topos/t1/topo.yaml: topo sans site"}, nil},
		{"site inconnu", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a, zz]\ncover: images/cover.jpg\n"
		}, 1, 0, 0,
			[]string{`site inconnu "zz"`}, nil},
		{"doublon", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a, a]\ncover: images/cover.jpg\n"
		}, 1, 0, 0,
			[]string{`site "a" en double`}, nil},
		{"image manquante d'un site partagé : une seule fois", func(f map[string]string) {
			f["sites/a/images/p.jpg"] = "<supprimé>"
		}, 1, 0, 0, []string{"sites/a/01-x.yaml"}, []string{"topos/t1: a/01", "topos/t2: a/01"}},
		{"cotation illisible dans le système d'un topo", func(f map[string]string) {
			f["topos/t3/topo.yaml"] = "title: T3\ngrading: yds\nsites: [a]\ncover: images/cover.jpg\n"
			f["topos/t3/images/cover.jpg"] = ""
		}, 1, 0, 0, []string{`du topo "t3"`, "yds"}, []string{`du topo "t1"`, `du topo "t2"`}},
		{"topo sans couverture : couverture générée, aucun avertissement", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a]\n"
		}, 0, 0, 0, nil, []string{"pas de cover"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, err := OpenLibrary(libTree(t, c.mod))
			if err != nil {
				t.Fatal(err)
			}
			is := l.Check()
			e, w, i := errCount(is)
			text := issueText(is)
			if e != c.errs || w != c.warns || i != c.infos {
				t.Errorf("erreurs/avertissements/informations = %d/%d/%d ; attendu %d/%d/%d :\n%s", e, w, i, c.errs, c.warns, c.infos, text)
			}
			for _, s := range c.contains {
				if !strings.Contains(text, s) {
					t.Errorf("manque %q :\n%s", s, text)
				}
			}
			for _, s := range c.absent {
				if strings.Contains(text, s) {
					t.Errorf("ne doit pas contenir %q :\n%s", s, text)
				}
			}
		})
	}
}

// Confinement : un site ne lit que son propre dossier, un topo que le sien.
func TestLibraryConfinement(t *testing.T) {
	secWith := func(file string) string {
		return strings.Replace(fmt.Sprintf(libSector, "X"), "../images/p.jpg", file, 1)
	}
	cases := []struct {
		name string
		mod  func(map[string]string)
		want string
	}{
		{"site A lit le site B", func(f map[string]string) { f["sites/a/sectors/01-x.yaml"] = secWith("../../b/images/p.jpg") }, "sort du dossier du site"},
		{"site lit un topo", func(f map[string]string) {
			f["sites/a/sectors/01-x.yaml"] = secWith("../../../topos/t1/images/cover.jpg")
		}, "sort du dossier du site"},
		{"site lit la racine de la bibliothèque", func(f map[string]string) {
			f["sites/a/sectors/01-x.yaml"] = secWith("../../../library.yaml")
		}, "sort du dossier du site"},
		{"chemin absolu", func(f map[string]string) { f["sites/a/sectors/01-x.yaml"] = secWith("/etc/passwd") }, "sort du dossier du site"},
		{"lien vers un autre site", func(f map[string]string) {
			f["sites/a/images/lien.jpg"] = "-> ../../b/images/p.jpg"
			f["sites/a/sectors/01-x.yaml"] = secWith("../images/lien.jpg")
		}, "sort du dossier du site"},
		{"panorama de site vers un autre site", func(f map[string]string) {
			f["sites/a/site.yaml"] = "name: A\npanorama: { image: ../b/images/p.jpg }\n"
		}, "panorama.image"},
		{"photo de référence vers un autre site", func(f map[string]string) {
			f["sites/a/sectors/01-x.yaml"] = strings.Replace(fmt.Sprintf(libSector, "X"), "    file: ../images/p.jpg\n",
				"    file: ../images/p.jpg\n    references:\n      - file: ../../b/images/p.jpg\n", 1)
		}, "sort du dossier du site"},
		{"liste de secteurs vers un autre site", func(f map[string]string) {
			f["sites/a/site.yaml"] = "name: A\nsectors: [../../b/sectors/01-y.yaml]\n"
		}, "sort du dossier du site"},
		{"couverture de topo vers un site", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a]\ncover: ../../sites/a/images/p.jpg\n"
		}, "sort du dossier du topo"},
		{"introduction de topo vers un site", func(f map[string]string) {
			f["topos/t1/topo.yaml"] = "title: T1\nsites: [a]\nintro: ../../sites/a/site.yaml\n"
		}, "sort du dossier du topo"},
		{"couverture de topo : lien symbolique vers un site", func(f map[string]string) {
			f["topos/t1/images/cover.jpg"] = "-> ../../../sites/a/images/p.jpg"
		}, "sort du dossier du topo"},
		{"dossier de site en lien symbolique", func(f map[string]string) {
			f["sites/a"] = "<supprimé>"
			f["sites/a/site.yaml"] = "<supprimé>"
			f["sites/a/sectors/01-x.yaml"] = "<supprimé>"
			f["sites/a/images/p.jpg"] = "<supprimé>"
			f["sites/a"] = "-> b"
		}, "lien symbolique"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := libTree(t, c.mod)
			_, err := Load(filepath.Join(dir, "topos", "t1"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Load = %v ; attendu une erreur contenant %q", err, c.want)
			}
		})
	}
	t.Run("site rattaché sans lien : photo propre acceptée", func(t *testing.T) {
		dir := libTree(t, nil)
		if _, err := Load(filepath.Join(dir, "topos", "t1")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestWorkspaceViews(t *testing.T) {
	t.Run("bibliothèque", func(t *testing.T) {
		w, err := OpenWorkspace(libTree(t, nil))
		if err != nil {
			t.Fatal(err)
		}
		if w.Standalone || w.Library.Virtual || len(w.Library.Topos) != 2 || len(w.Library.Sites) != 2 {
			t.Errorf("espace : %+v", w)
		}
	})
	t.Run("topo autonome = bibliothèque d'un topo", func(t *testing.T) {
		dir := tree(t, map[string]string{"topo.yaml": "title: Solo\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": sec("X"),
			"sites/b/site.yaml": "name: B\n", "sites/b/sectors/01-y.yaml": sec("Y")})
		w, err := OpenWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		l := w.Library
		if !w.Standalone || !l.Virtual || len(l.Topos) != 1 || l.Topos[0].Slug != "solo" || len(l.Sites) != 2 || l.Topos[0].Topo == nil {
			t.Fatalf("espace : %+v", w)
		}
		if fmt.Sprint(l.Topos[0].SiteSlugs) != "[a b]" || fmt.Sprint(l.Sites[0].UsedBy) != "[solo]" || l.Sites[1].Routes != 1 {
			t.Errorf("sites : %+v %+v", l.Topos[0].SiteSlugs, l.Sites[0])
		}
		if e, _, _ := errCount(w.Check()); e != 0 {
			t.Errorf("Check : %s", issueText(w.Check()))
		}
		// opérations de bibliothèque : refusées
		if _, err := w.CreateTopo("Autre", []string{"a"}); !errors.Is(err, ErrStandalone) {
			t.Errorf("CreateTopo = %v", err)
		}
		if _, err := w.DeleteTopo("solo"); !errors.Is(err, ErrStandalone) {
			t.Errorf("DeleteTopo = %v", err)
		}
		if _, err := w.DuplicateTopo("solo", "Autre"); !errors.Is(err, ErrStandalone) {
			t.Errorf("DuplicateTopo = %v", err)
		}
		// réordonner les sites : permis ; en changer le nombre : non
		if _, err := w.SetTopoSites("solo", []string{"b", "a"}, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := w.SetTopoSites("solo", []string{"a"}, 0); err == nil {
			t.Error("retrait d'un site d'un topo autonome accepté")
		}
		w2, err := w.Reload()
		if err != nil || fmt.Sprint(w2.Library.Topos[0].SiteSlugs) != "[b a]" {
			t.Fatalf("après réordonnancement : %v %v", err, w2)
		}
		// renommer un site et le topo : même code
		if _, err := w2.RenameSite("a", "Site Alpha", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := w2.RenameTopo("solo", "Solo 2", 0); err != nil {
			t.Fatal(err)
		}
		w3, _ := w2.Reload()
		if w3.Library.Site("a").Name != "Site Alpha" || w3.Library.Topos[0].Title != "Solo 2" {
			t.Errorf("après renommages : %+v", w3.Library.Topos[0])
		}
		// supprimer un site d'un topo autonome : règles actuelles (corbeille du topo)
		if tr, err := w3.DeleteSite("b"); err != nil || !strings.HasPrefix(tr, ".corbeille/") {
			t.Errorf("DeleteSite = %q, %v", tr, err)
		}
	})
	t.Run("topo hérité", func(t *testing.T) {
		dir := tree(t, map[string]string{"topo.yaml": "title: Vieux\n", "sectors/01-a.yaml": sec("A")})
		w, err := OpenWorkspace(dir)
		if err != nil || !w.Standalone || !w.Library.Sites[0].Site.Implicit {
			t.Fatalf("%v %+v", err, w)
		}
		if _, err := w.RenameSite("vieux", "X", 0); err == nil {
			t.Error("renommage d'un site implicite accepté")
		}
	})
	t.Run("mauvais dossiers", func(t *testing.T) {
		dir := libTree(t, nil)
		for _, rel := range []string{"topos/t1", "sites/a"} {
			if _, err := OpenWorkspace(filepath.Join(dir, rel)); err == nil || !strings.Contains(err.Error(), "ouvrez la bibliothèque") {
				t.Errorf("OpenWorkspace(%s) = %v", rel, err)
			}
		}
		if _, err := OpenWorkspace(t.TempDir()); err == nil {
			t.Error("dossier vide accepté")
		}
	})
}

// ---------------------------------------------------------------------------
// Écritures
// ---------------------------------------------------------------------------

func mustLib(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestCreateLibrary(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "neuve")
	if err := CreateLibrary(dir, "  Ma biblio  "); err != nil {
		t.Fatal(err)
	}
	l := mustLib(t, dir)
	if l.Name != "Ma biblio" || len(l.Topos) != 0 || len(l.Sites) != 0 {
		t.Errorf("%+v", l)
	}
	if err := CreateLibrary(dir, "Autre"); err == nil || !strings.Contains(err.Error(), "contient déjà") {
		t.Errorf("recréation = %v ; rien ne doit être écrasé", err)
	}
	if got := read(t, filepath.Join(dir, "library.yaml")); got != FormatLine()+"name: Ma biblio\n" {
		t.Errorf("library.yaml = %q", got)
	}
	for name, d := range map[string]string{"nom vide": "", "nom multi-ligne": "a\nb"} {
		if err := CreateLibrary(filepath.Join(base, "x"+name), d); err == nil {
			t.Errorf("%s accepté", name)
		}
	}
	solo := tree(t, map[string]string{"topo.yaml": "title: S\n"})
	if err := CreateLibrary(solo, "X"); err == nil {
		t.Error("bibliothèque créée dans un topo")
	}
}

func TestLibraryWrites(t *testing.T) {
	dir := libTree(t, nil)
	l := mustLib(t, dir)

	t.Run("créer un site", func(t *testing.T) {
		slug, rel, err := l.CreateSite("Site C", "", false)
		if err != nil || slug != "site-c" || rel != "sites/site-c/sectors/01-premier-secteur.yaml" {
			t.Fatalf("CreateSite = %q %q %v", slug, rel, err)
		}
		if _, _, err := l.CreateSite("Site C", "", false); err == nil {
			t.Error("site recréé : rien ne doit être écrasé")
		}
		for _, bad := range []string{"", "images", "   "} {
			if _, _, err := l.CreateSite(bad, "", false); err == nil {
				t.Errorf("nom %q accepté", bad)
			}
		}
		if e, _, _ := errCount(mustLib(t, dir).Check()); e != 0 {
			t.Errorf("Check : %s", issueText(mustLib(t, dir).Check()))
		}
	})
	t.Run("créer un topo", func(t *testing.T) {
		slug, err := l.CreateTopo("Mon topo", []string{"site-c", "a"})
		if err != nil || slug != "mon-topo" {
			t.Fatalf("CreateTopo = %q, %v", slug, err)
		}
		topo, err := Load(filepath.Join(dir, "topos", slug))
		if err != nil || topo.Title != "Mon topo" || len(topo.Sites) != 2 || topo.Sites[0].Slug != "site-c" {
			t.Fatalf("topo créé : %v %+v", err, topo)
		}
		cases := []struct {
			name, title string
			sites       []string
			want        string
		}{
			{"déjà là", "Mon topo", []string{"a"}, "existe déjà"},
			{"sans site", "Vide", nil, "au moins un site"},
			{"site inconnu", "Autre", []string{"zz"}, "site inconnu"},
			{"doublon", "Autre", []string{"a", "a"}, "en double"},
			{"titre vide", " ", []string{"a"}, "titre"},
			{"titre sans lettre", "---", []string{"a"}, "au moins une lettre"},
			{"site réservé", "Autre", []string{"images"}, "pas un identifiant"},
		}
		for _, c := range cases {
			if _, err := l.CreateTopo(c.title, c.sites); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s : CreateTopo = %v ; attendu %q", c.name, err, c.want)
			}
		}
		if exists(filepath.Join(dir, "topos", "autre")) || exists(filepath.Join(dir, "topos", "vide")) {
			t.Error("un échec a laissé un dossier")
		}
	})
	t.Run("renommer un topo (titre seulement, commentaires gardés, conflit)", func(t *testing.T) {
		p := filepath.Join(dir, "topos", "t1", "topo.yaml")
		st, _ := os.Stat(p)
		mt, err := l.RenameTopo("t1", "Nouveau titre", st.ModTime().UnixNano())
		if err != nil {
			t.Fatal(err)
		}
		got := read(t, p)
		if !strings.Contains(got, "title: Nouveau titre") || !strings.Contains(got, "# un commentaire") || !exists(p+".bak") {
			t.Errorf("topo.yaml = %q", got)
		}
		if _, err := l.RenameTopo("t1", "Autre", mt-12345); !errors.Is(err, ErrConflict) {
			t.Errorf("date périmée : %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "topos", "t1")); err != nil {
			t.Error("le dossier a changé de nom")
		}
		if mt2, err := l.RenameTopo("t1", "Nouveau titre", mt); err != nil || mt2 != mt {
			t.Errorf("titre inchangé : %d %v ; le fichier ne doit pas être réécrit", mt2, err)
		}
		for _, bad := range []struct{ slug, title string }{{"zz", "X"}, {"t1", ""}, {"t1", "a\nb"}} {
			if _, err := l.RenameTopo(bad.slug, bad.title, 0); err == nil {
				t.Errorf("RenameTopo(%q, %q) accepté", bad.slug, bad.title)
			}
		}
	})
	t.Run("renommer un site (nom affiché seulement)", func(t *testing.T) {
		if _, err := l.RenameSite("a", "Alpha", 0); err != nil {
			t.Fatal(err)
		}
		if got := mustLib(t, dir).Site("a"); got.Name != "Alpha" || got.Slug != "a" {
			t.Errorf("site : %+v", got)
		}
		if _, err := l.RenameSite("a", "", 0); err == nil {
			t.Error("nom vide accepté")
		}
		if _, err := l.RenameSite("a", "X", 1); !errors.Is(err, ErrConflict) {
			t.Errorf("conflit : %v", err)
		}
	})
	t.Run("liste de sites d'un topo", func(t *testing.T) {
		p := filepath.Join(dir, "topos", "t2", "topo.yaml")
		cases := []struct {
			name  string
			sites []string
			want  string // erreur attendue ; vide = succès
		}{
			{"réordonner", []string{"a", "b"}, ""},
			{"retirer", []string{"b"}, ""},
			{"ajouter", []string{"b", "site-c"}, ""},
			{"vider", nil, "au moins un site"},
			{"doublon", []string{"b", "b"}, "en double"},
			{"inconnu", []string{"zz"}, "site inconnu"},
		}
		for _, c := range cases {
			_, err := l.SetTopoSites("t2", c.sites, 0)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("%s : %v ; attendu %q", c.name, err, c.want)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s : %v", c.name, err)
			}
			topo, err := Load(filepath.Join(dir, "topos", "t2"))
			if err != nil {
				t.Fatalf("%s : %v", c.name, err)
			}
			var got []string
			for _, st := range topo.Sites {
				got = append(got, st.Slug)
			}
			if strings.Join(got, ",") != strings.Join(c.sites, ",") {
				t.Errorf("%s : %v ; attendu %v", c.name, got, c.sites)
			}
		}
		if !strings.Contains(read(t, p), "cover: images/cover.jpg") {
			t.Error("les autres clés de topo.yaml doivent être conservées")
		}
		if _, err := l.SetTopoSites("t2", []string{"b"}, 1); !errors.Is(err, ErrConflict) {
			t.Errorf("conflit : %v", err)
		}
		// t1 garde son commentaire
		if _, err := l.SetTopoSites("t1", []string{"a", "b"}, 0); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(read(t, filepath.Join(dir, "topos", "t1", "topo.yaml")), "# un commentaire") {
			t.Error("commentaire perdu")
		}
	})
	t.Run("dupliquer un topo", func(t *testing.T) {
		src := filepath.Join(dir, "topos", "t2")
		if err := os.MkdirAll(filepath.Join(src, "build", "site"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "build", "site", "index.html"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		slug, err := l.DuplicateTopo("t2", "Copie de T2")
		if err != nil || slug != "copie-de-t2" {
			t.Fatalf("DuplicateTopo = %q, %v", slug, err)
		}
		dst := filepath.Join(dir, "topos", slug)
		orig, _ := Load(src)
		cp, err := Load(dst)
		if err != nil || cp.Title != "Copie de T2" || len(cp.Sites) != len(orig.Sites) || cp.Sites[0].Dir != orig.Sites[0].Dir {
			t.Fatalf("copie : %v %+v", err, cp)
		}
		if !exists(filepath.Join(dst, "images", "cover.jpg")) || exists(filepath.Join(dst, "build")) || exists(filepath.Join(dst, "topo.yaml.bak")) {
			t.Error("copie : images reprises, build et .bak exclus")
		}
		if orig.Title != "T2" {
			t.Error("l'original a changé")
		}
		if _, err := l.DuplicateTopo("t2", "Copie de T2"); err == nil || !strings.Contains(err.Error(), "existe déjà") {
			t.Errorf("doublon = %v", err)
		}
		if _, err := l.DuplicateTopo("zz", "Autre"); err == nil {
			t.Error("source inconnue acceptée")
		}
		if ents, _ := os.ReadDir(filepath.Join(dir, "topos")); func() bool {
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), ".copie") {
					return true
				}
			}
			return false
		}() {
			t.Error("dossier temporaire laissé")
		}
	})
	t.Run("copie refusée si un lien symbolique est présent", func(t *testing.T) {
		src := filepath.Join(dir, "topos", "t2")
		if err := os.Symlink("/etc/hostname", filepath.Join(src, "lien.txt")); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(filepath.Join(src, "lien.txt")) }() // fichier d'essai
		if _, err := l.DuplicateTopo("t2", "Avec lien"); err == nil || !strings.Contains(err.Error(), "lien symbolique") {
			t.Errorf("DuplicateTopo = %v", err)
		}
		if exists(filepath.Join(dir, "topos", "avec-lien")) {
			t.Error("copie partielle laissée")
		}
	})
}

func TestLibraryDeletes(t *testing.T) {
	dir := libTree(t, func(f map[string]string) {
		f["sites/c/site.yaml"] = "name: C\n"
		f["sites/c/sectors/01-z.yaml"] = fmt.Sprintf(libSector, "Z")
		f["sites/c/images/p.jpg"] = ""
		f["topos/casse/topo.yaml"] = "title: [oups\n" // illisible : son `sites:` n'est pas lu
		f["topos/t4/topo.yaml"] = "title: T4\nsites: [b]\n"
	})
	l := mustLib(t, dir)

	// un site utilisé est refusé, avec la liste des topos (même cassés si lisibles)
	_, err := l.DeleteSite("a")
	var inUse *SiteInUseError
	if !errors.As(err, &inUse) || fmt.Sprint(inUse.Topos) != "[t1 t2]" || !strings.Contains(err.Error(), "t1, t2") {
		t.Fatalf("DeleteSite(a) = %v", err)
	}
	var ie *InvalidError
	if !errors.As(err, &ie) {
		t.Error("le refus doit être reconnu comme une donnée refusée (InvalidError)")
	}
	if !exists(filepath.Join(dir, "sites", "a", "site.yaml")) {
		t.Fatal("site utilisé supprimé")
	}
	// un topo.yaml illisible bloque toute suppression : on ne sait pas s'il utilise le site
	_, err = l.DeleteSite("c")
	if err == nil || !errors.As(err, &ie) || !strings.Contains(err.Error(), "topos/casse/topo.yaml") || !strings.Contains(err.Error(), "illisible") {
		t.Fatalf("DeleteSite(c) avec un topo.yaml illisible = %v", err)
	}
	if !exists(filepath.Join(dir, "sites", "c", "site.yaml")) {
		t.Fatal("site supprimé malgré un topo.yaml illisible")
	}
	// une fois le topo réparé (et lisible), le site inutilisé peut partir
	if err := os.WriteFile(filepath.Join(dir, "topos", "casse", "topo.yaml"), []byte("title: Casse\nsites: [b]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// site inutilisé : à la corbeille de la bibliothèque, jamais détruit
	tr, err := l.DeleteSite("c")
	if err != nil || !strings.HasPrefix(tr, ".corbeille/") || !strings.HasSuffix(tr, "-site-c") {
		t.Fatalf("DeleteSite(c) = %q, %v", tr, err)
	}
	if exists(filepath.Join(dir, "sites", "c")) || !exists(filepath.Join(dir, filepath.FromSlash(tr), "site.yaml")) {
		t.Error("le site doit être déplacé dans la corbeille")
	}
	// retirer le site du dernier topo qui l'utilise le libère
	if _, err := l.SetTopoSites("t1", []string{"b"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := l.SetTopoSites("t2", []string{"b"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := l.DeleteSite("a"); err != nil {
		t.Errorf("DeleteSite(a) après retrait : %v", err)
	}
	if _, err := l.DeleteSite("zz"); err == nil {
		t.Error("site inconnu accepté")
	}
	// topo : corbeille, ses sites restent
	tr, err = l.DeleteTopo("t4")
	if err != nil || !strings.HasSuffix(tr, "-topo-t4") || exists(filepath.Join(dir, "topos", "t4")) || !exists(filepath.Join(dir, filepath.FromSlash(tr), "topo.yaml")) {
		t.Errorf("DeleteTopo = %q, %v", tr, err)
	}
	if !exists(filepath.Join(dir, "sites", "b", "site.yaml")) {
		t.Error("le site d'un topo supprimé doit rester")
	}
	// deux suppressions à la même seconde : noms distincts
	if _, err := l.CreateTopo("T4", []string{"b"}); err != nil {
		t.Fatal(err)
	}
	if tr2, err := l.DeleteTopo("t4"); err != nil || tr2 == tr {
		t.Errorf("DeleteTopo = %q (%q), %v", tr2, tr, err)
	}
	if _, err := l.DeleteTopo("zz"); err == nil {
		t.Error("topo inconnu accepté")
	}
}

// Deux écritures concurrentes de la liste de sites : jamais de fichier invalide.
func TestLibraryConcurrentSetSites(t *testing.T) {
	dir := libTree(t, nil)
	l := mustLib(t, dir)
	done := make(chan error, 8)
	for i := range 8 {
		go func() {
			list := []string{"a", "b"}
			if i%2 == 0 {
				list = []string{"b", "a"}
			}
			_, err := l.SetTopoSites("t2", list, 0)
			done <- err
		}()
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if _, err := Load(filepath.Join(dir, "topos", "t2")); err != nil {
		t.Error(err)
	}
}

// ---------------------------------------------------------------------------
// Conversion
// ---------------------------------------------------------------------------

// fingerprint : chemin -> empreinte (contenu et mode) de tout ce que contient dir.
func fingerprint(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		st, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel] = "dossier"
			return nil
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			tg, _ := os.Readlink(p)
			out[rel] = "lien " + tg
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = fmt.Sprintf("%x %v %d", sha256.Sum256(b), st.Mode(), st.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameFingerprint(t *testing.T, what string, before, after map[string]string) {
	t.Helper()
	var diffs []string
	for k, v := range before {
		if after[k] != v {
			diffs = append(diffs, "modifié/supprimé "+k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			diffs = append(diffs, "ajouté "+k)
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Errorf("%s a changé :\n%s", what, strings.Join(diffs, "\n"))
	}
}

// srcTopos : deux topos autonomes (alpha : s1, s2 ; beta : s3) dans un même dossier.
func srcTopos(t *testing.T, mod func(map[string]string)) (root string) {
	t.Helper()
	files := map[string]string{
		"alpha/topo.yaml":                      "title: Alpha\ngrading: french\ncover: images/cover.jpg\nintro: intro.md\n# note\nsites: [s1, s2]\n",
		"alpha/intro.md":                       "Intro d'Alpha\n",
		"alpha/images/cover.jpg":               "",
		"alpha/sites/s1/site.yaml":             "name: Site un\n",
		"alpha/sites/s1/sectors/01-a.yaml":     fmt.Sprintf(libSector, "A"),
		"alpha/sites/s1/images/p.jpg":          "",
		"alpha/sites/s2/site.yaml":             "name: Site deux\n",
		"alpha/sites/s2/sectors/01-b.yaml":     fmt.Sprintf(libSector, "B"),
		"alpha/sites/s2/images/p.jpg":          "",
		"alpha/sites/s2/sectors/01-b.yaml.bak": "ancienne version",
		"beta/topo.yaml":                       "title: Beta\ngrading: french\ncover: images/cover.jpg\n",
		"beta/images/cover.jpg":                "",
		"beta/sites/s3/site.yaml":              "name: Site trois\n",
		"beta/sites/s3/sectors/01-c.yaml":      fmt.Sprintf(libSector, "C"),
		"beta/sites/s3/images/p.jpg":           "",
	}
	if mod != nil {
		mod(files)
	}
	for n, c := range files {
		if c == "<supprimé>" {
			delete(files, n)
		}
	}
	return tree(t, files)
}

func TestConvertCopy(t *testing.T) {
	src := srcTopos(t, nil)
	before := fingerprint(t, src)
	target := filepath.Join(t.TempDir(), "neuve", "biblio") // parents à créer aussi
	p, err := ConvertToLibrary(target, []string{filepath.Join(src, "alpha"), filepath.Join(src, "beta")}, ConvertOptions{Name: "Ma biblio"}, false)
	if err != nil {
		t.Fatal(err)
	}
	sameFingerprint(t, "les sources", before, fingerprint(t, src))
	if len(p.Topos) != 2 || len(p.Sites) != 3 || !p.NewLibrary {
		t.Errorf("plan : %+v", p)
	}
	l := mustLib(t, target)
	if l.Name != "Ma biblio" || len(l.Topos) != 2 || len(l.Sites) != 3 {
		t.Fatalf("bibliothèque : %+v", l)
	}
	if e, _, _ := errCount(l.Check()); e != 0 {
		t.Errorf("Check : %s", issueText(l.Check()))
	}
	alpha, err := Load(filepath.Join(target, "topos", "alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if alpha.Title != "Alpha" || alpha.NumSectors() != 2 || len(alpha.Sites) != 2 || alpha.Sites[1].Slug != "s2" || alpha.Intro != "Intro d'Alpha\n" {
		t.Errorf("alpha : %+v", alpha)
	}
	if got := read(t, filepath.Join(target, "topos", "alpha", "topo.yaml")); !strings.Contains(got, "# note") || !strings.Contains(got, "sites: [s1, s2]") {
		t.Errorf("topo.yaml converti = %q (commentaires et sites: attendus)", got)
	}
	if exists(filepath.Join(target, "topos", "alpha", "sites")) {
		t.Error("un topo de bibliothèque n'a pas de sites/")
	}
	if exists(filepath.Join(target, "sites", "s2", "sectors", "01-b.yaml.bak")) {
		t.Error("les .bak ne sont pas copiés")
	}
	for _, d := range []string{".convert-"} {
		ents, _ := os.ReadDir(target)
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), d) {
				t.Errorf("dossier de préparation laissé : %s", e.Name())
			}
		}
	}
	// route par route : mêmes voies que la source
	orig, _ := Load(filepath.Join(src, "alpha"))
	for i, st := range orig.Sites {
		if st.NumRoutes() != alpha.Sites[i].NumRoutes() || st.Sectors[0].Routes[0].Name != alpha.Sites[i].Sectors[0].Routes[0].Name {
			t.Errorf("site %s : voies différentes", st.Slug)
		}
	}
	// compléter la bibliothèque existante avec un troisième topo
	src2 := srcTopos(t, func(f map[string]string) {
		for k := range f {
			delete(f, k)
		}
		f["gamma/topo.yaml"] = "title: Gamma\ncover: images/cover.jpg\n"
		f["gamma/images/cover.jpg"] = ""
		f["gamma/sites/s9/site.yaml"] = "name: Neuf\n"
		f["gamma/sites/s9/sectors/01-n.yaml"] = fmt.Sprintf(libSector, "N")
		f["gamma/sites/s9/images/p.jpg"] = ""
	})
	if _, err := ConvertToLibrary(target, []string{filepath.Join(src2, "gamma")}, ConvertOptions{}, false); err != nil {
		t.Fatal(err)
	}
	if l := mustLib(t, target); len(l.Topos) != 3 || len(l.Sites) != 4 {
		t.Errorf("après complément : %d topos, %d sites", len(l.Topos), len(l.Sites))
	}
}

func TestConvertRefusals(t *testing.T) {
	cases := []struct {
		name    string
		mod     func(map[string]string)
		target  func(src, tmp string) string // dossier cible
		sources []string                     // relatifs à src
		opt     ConvertOptions
		want    string
	}{
		{"cible dans une source", nil, func(src, _ string) string { return filepath.Join(src, "alpha", "out") }, []string{"alpha"}, ConvertOptions{}, "ne doivent pas s'emboîter"},
		{"source dans la cible", nil, func(src, _ string) string { return src }, []string{"alpha"}, ConvertOptions{}, "ne doivent pas s'emboîter"},
		{"cible non vide qui n'est pas une bibliothèque", nil, func(src, _ string) string { return filepath.Join(src, "..", "autre") }, []string{"alpha"}, ConvertOptions{}, "n'est pas vide"},
		{"source donnée deux fois", nil, nil, []string{"alpha", "alpha"}, ConvertOptions{}, "deux fois"},
		{"source qui n'est pas un topo", nil, nil, []string{"alpha/sites"}, ConvertOptions{}, "n'est pas un topo autonome"},
		{"conflit de site entre sources", func(f map[string]string) {
			f["beta/sites/s1/site.yaml"] = "name: Doublon\n"
			f["beta/sites/s1/sectors/01-c.yaml"] = fmt.Sprintf(libSector, "C")
			f["beta/sites/s1/images/p.jpg"] = ""
		}, nil, []string{"alpha", "beta"}, ConvertOptions{}, "--rename-site"},
		{"conflit de topo entre sources", func(f map[string]string) { f["beta/topo.yaml"] = "title: ALPHA\ncover: images/cover.jpg\n" },
			nil, []string{"alpha", "beta"}, ConvertOptions{}, "--rename-topo"},
		{"renommage vers un identifiant invalide", nil, nil, []string{"alpha"}, ConvertOptions{RenameSite: map[string]string{"s1": "Pas Valide"}}, "invalide"},
		{"renommage de site sans objet", nil, nil, []string{"alpha"}, ConvertOptions{RenameSite: map[string]string{"zz": "autre"}}, "aucun site source"},
		{"renommage de topo sans objet", nil, nil, []string{"alpha"}, ConvertOptions{RenameTopo: map[string]string{"zz": "autre"}}, "aucun topo source"},
		{"source invalide", func(f map[string]string) { f["alpha/sites/s1/images/p.jpg"] = "<supprimé>" }, nil, []string{"alpha"}, ConvertOptions{}, "est invalide"},
		{"lien symbolique dans la source", func(f map[string]string) { f["alpha/images/lien.jpg"] = "-> cover.jpg" }, nil, []string{"alpha"}, ConvertOptions{}, "lien symbolique"},
		{"thème hors du topo", func(f map[string]string) {
			f["alpha/topo.yaml"] = "title: Alpha\ntheme: ../themes-ext\ncover: images/cover.jpg\nsites: [s1]\n"
			f["themes-ext/theme.yaml"] = "name: ext\n"
		}, nil, []string{"alpha"}, ConvertOptions{}, "hors du dossier du topo"},
		{"aucune source", nil, nil, nil, ConvertOptions{}, "aucun topo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := srcTopos(t, func(f map[string]string) {
				if c.mod != nil {
					c.mod(f)
				}
			})
			// lien symbolique : tree écrit un fichier ; on le remplace ici
			if strings.HasPrefix(c.name, "lien symbolique") {
				lp := filepath.Join(src, "alpha", "images", "lien.jpg")
				_ = os.Remove(lp)
				if err := os.Symlink("cover.jpg", lp); err != nil {
					t.Fatal(err)
				}
			}
			tmp := t.TempDir()
			target := filepath.Join(tmp, "biblio")
			if c.target != nil {
				target = c.target(src, tmp)
				if strings.HasSuffix(target, "autre") {
					if err := os.MkdirAll(target, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(target, "fichier.txt"), []byte("x"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			var srcs []string
			for _, s := range c.sources {
				srcs = append(srcs, filepath.Join(src, s))
			}
			before := fingerprint(t, src)
			_, err := ConvertToLibrary(target, srcs, c.opt, false)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("ConvertToLibrary = %v ; attendu %q", err, c.want)
			}
			sameFingerprint(t, "les sources", before, fingerprint(t, src))
			if c.target == nil && exists(target) {
				t.Errorf("la cible %s a été créée malgré le refus", target)
			}
		})
	}
}

func TestConvertConflictWithExistingLibrary(t *testing.T) {
	src := srcTopos(t, nil)
	lib := libTree(t, func(f map[string]string) { f["sites/s1/site.yaml"] = "name: Déjà là\n" })
	before := fingerprint(t, lib)
	_, err := ConvertToLibrary(lib, []string{filepath.Join(src, "alpha")}, ConvertOptions{}, false)
	if err == nil || !strings.Contains(err.Error(), "--rename-site s1=") {
		t.Fatalf("conflit de site : %v", err)
	}
	sameFingerprint(t, "la bibliothèque", before, fingerprint(t, lib))
	// avec le renommage demandé : accepté, le site garde son contenu sous le nouvel identifiant
	if _, err := ConvertToLibrary(lib, []string{filepath.Join(src, "alpha")}, ConvertOptions{RenameSite: map[string]string{"s1": "premier"}}, false); err != nil {
		t.Fatal(err)
	}
	l := mustLib(t, lib)
	if l.Site("premier") == nil || l.Site("s1").Name != "Déjà là" || fmt.Sprint(l.Topo("alpha").SiteSlugs) != "[premier s2]" {
		t.Errorf("après renommage : %+v %v", l.Site("s1"), l.Topo("alpha").SiteSlugs)
	}
	// conflit de topo
	if _, err := ConvertToLibrary(lib, []string{filepath.Join(src, "beta")}, ConvertOptions{RenameTopo: map[string]string{"beta": "t1"}}, false); err == nil || !strings.Contains(err.Error(), "--rename-topo") {
		t.Errorf("conflit de topo : %v", err)
	}
	if _, err := ConvertToLibrary(lib, []string{filepath.Join(src, "beta")}, ConvertOptions{RenameTopo: map[string]string{"beta": "bêta"}}, false); err == nil {
		t.Error("identifiant de topo invalide accepté")
	}
	if _, err := ConvertToLibrary(lib, []string{filepath.Join(src, "beta")}, ConvertOptions{RenameTopo: map[string]string{"beta": "beta-2"}}, false); err != nil {
		t.Fatal(err)
	}
	if mustLib(t, lib).Topo("beta-2") == nil {
		t.Error("topo renommé absent")
	}
}

// Clé qualifiée « topo/site » : ne renomme que le site de ce topo.
func TestConvertRenameQualified(t *testing.T) {
	src := srcTopos(t, func(f map[string]string) {
		f["beta/sites/s1/site.yaml"] = "name: Autre s1\n"
		f["beta/sites/s1/sectors/01-c.yaml"] = fmt.Sprintf(libSector, "C1")
		f["beta/sites/s1/images/p.jpg"] = ""
	})
	target := filepath.Join(t.TempDir(), "b")
	srcs := []string{filepath.Join(src, "alpha"), filepath.Join(src, "beta")}
	if _, err := ConvertToLibrary(target, srcs, ConvertOptions{RenameSite: map[string]string{"beta/s1": "s1-beta"}}, false); err != nil {
		t.Fatal(err)
	}
	l := mustLib(t, target)
	if l.Site("s1").Name != "Site un" || l.Site("s1-beta").Name != "Autre s1" || fmt.Sprint(l.Topo("beta").SiteSlugs) != "[s1-beta s3]" {
		t.Errorf("sites : %v %v", l.Site("s1"), l.Topo("beta").SiteSlugs)
	}
}

func TestConvertDryRun(t *testing.T) {
	src := srcTopos(t, nil)
	before := fingerprint(t, src)
	target := filepath.Join(t.TempDir(), "biblio")
	p, err := ConvertToLibrary(target, []string{filepath.Join(src, "alpha")}, ConvertOptions{}, true)
	if err != nil {
		t.Fatal(err)
	}
	d := p.Describe()
	for _, want := range []string{"nouvelle bibliothèque", "topo alpha", "site s1", "site s2"} {
		if !strings.Contains(d, want) {
			t.Errorf("Describe ne contient pas %q :\n%s", want, d)
		}
	}
	if exists(target) {
		t.Error("--dry-run a créé la cible")
	}
	sameFingerprint(t, "les sources", before, fingerprint(t, src))
}

// Échec simulé : tout ce qui a été créé est retiré, la bibliothèque existante est intacte.
func TestConvertFailureCleansUp(t *testing.T) {
	for _, point := range []string{"afterStage", "afterMove"} {
		for _, existing := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s existante=%v", point, existing), func(t *testing.T) {
				src := srcTopos(t, nil)
				beforeSrc := fingerprint(t, src)
				var target string
				var beforeTarget map[string]string
				if existing {
					target = libTree(t, nil)
					beforeTarget = fingerprint(t, target)
				} else {
					target = filepath.Join(t.TempDir(), "x", "y", "biblio")
				}
				boom := errors.New("panne simulée")
				fn := func() error { return boom }
				switch point {
				case "afterStage":
					convertHooks.afterStage = fn
				default:
					convertHooks.afterMove = fn
				}
				defer func() { convertHooks.afterStage, convertHooks.afterMove = nil, nil }()
				_, err := ConvertToLibrary(target, []string{filepath.Join(src, "alpha"), filepath.Join(src, "beta")}, ConvertOptions{}, false)
				if !errors.Is(err, boom) {
					t.Fatalf("erreur = %v", err)
				}
				sameFingerprint(t, "les sources", beforeSrc, fingerprint(t, src))
				if existing {
					sameFingerprint(t, "la bibliothèque existante", beforeTarget, fingerprint(t, target))
				} else if first := filepath.Dir(filepath.Dir(target)); exists(first) {
					t.Errorf("la cible neuve ou les dossiers créés pour elle subsistent : %s", first)
				}
			})
		}
	}
}

func TestConvertLegacySource(t *testing.T) {
	src := tree(t, map[string]string{
		"vieux/topo.yaml":         "title: Vieux Topo\ncover: images/cover.jpg\nlocation: {lat: 45, lon: 5}\n",
		"vieux/images/cover.jpg":  "",
		"vieux/images/p.jpg":      "",
		"vieux/sectors/01-a.yaml": fmt.Sprintf(libSector, "A"),
	})
	// la photo du secteur est ../images/p.jpg : relatif à sectors/ → images/ du topo
	before := fingerprint(t, src)
	target := filepath.Join(t.TempDir(), "biblio")
	p, err := ConvertToLibrary(target, []string{filepath.Join(src, "vieux")}, ConvertOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	sameFingerprint(t, "la source (le topo hérité n'est pas migré sur place)", before, fingerprint(t, src))
	if !p.Topos[0].Legacy || p.Topos[0].Slug != "vieux-topo" || p.Sites[0].Slug != "vieux-topo" {
		t.Errorf("plan : %+v %+v", p.Topos[0], p.Sites[0])
	}
	l := mustLib(t, target)
	if e, _, _ := errCount(l.Check()); e != 0 {
		t.Errorf("Check : %s", issueText(l.Check()))
	}
	topo, err := Load(filepath.Join(target, "topos", "vieux-topo"))
	if err != nil || topo.Sites[0].Location == nil || topo.Sites[0].Name != "Vieux Topo" || topo.Sites[0].NumRoutes() != 1 {
		t.Fatalf("topo converti : %v %+v", err, topo.Sites)
	}
	left, _ := filepath.Glob(filepath.Join(os.TempDir(), "topo-migrate-*", "topo", "topo.yaml"))
	for _, f := range left {
		if b, err := os.ReadFile(f); err == nil && strings.Contains(string(b), "Vieux Topo") {
			t.Errorf("copie temporaire de migration laissée : %s", f)
		}
	}
}

// Une image partagée avec le topo (« ../../../images/x.jpg ») est copiée dans le site.
func TestConvertSharedImages(t *testing.T) {
	src := tree(t, map[string]string{
		"t/topo.yaml":                  "title: Partage\ncover: images/cover.jpg\nsites: [a, b]\n",
		"t/images/cover.jpg":           "",
		"t/images/commune.jpg":         "",
		"t/images/pano.jpg":            "",
		"t/sites/a/site.yaml":          "name: A\npanorama: { image: ../../images/pano.jpg, caption: vue }\n",
		"t/sites/a/images/p.jpg":       "",
		"t/sites/a/sectors/01-x.yaml":  strings.Replace(fmt.Sprintf(libSector, "X"), "../images/p.jpg", "../../../images/commune.jpg", 1),
		"t/sites/b/site.yaml":          "name: B\n",
		"t/sites/a/images/pano.jpg":    "", // le nom pris : l'image partagée prendra un autre nom
		"t/sites/b/images/commune.jpg": "",
		"t/sites/b/sectors/01-y.yaml":  strings.Replace(fmt.Sprintf(libSector, "Y"), "../images/p.jpg", "../../a/images/p.jpg", 1),
	})
	before := fingerprint(t, src)
	target := filepath.Join(t.TempDir(), "biblio")
	p, err := ConvertToLibrary(target, []string{filepath.Join(src, "t")}, ConvertOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	sameFingerprint(t, "la source", before, fingerprint(t, src))
	if len(p.Sites[0].External) != 2 || len(p.Sites[1].External) != 1 {
		t.Errorf("images partagées : %v | %v", p.Sites[0].External, p.Sites[1].External)
	}
	if got := read(t, filepath.Join(target, "sites", "a", "sectors", "01-x.yaml")); !strings.Contains(got, "file: ../images/commune.jpg") {
		t.Errorf("secteur de a réécrit = %q", got)
	}
	if got := read(t, filepath.Join(target, "sites", "a", "site.yaml")); !strings.Contains(got, "image: images/pano-2.jpg") || !strings.Contains(got, "caption: vue") {
		t.Errorf("site.yaml de a = %q", got)
	}
	// b lisait l'image du site a : copiée sous un nom libre
	if got := read(t, filepath.Join(target, "sites", "b", "sectors", "01-y.yaml")); !strings.Contains(got, "file: ../images/p.jpg") {
		t.Errorf("secteur de b réécrit = %q", got)
	}
	l := mustLib(t, target)
	if e, _, _ := errCount(l.Check()); e != 0 {
		t.Errorf("Check : %s", issueText(l.Check()))
	}
	for _, f := range []string{"sites/a/images/commune.jpg", "sites/a/images/pano.jpg", "sites/a/images/pano-2.jpg", "sites/b/images/p.jpg", "sites/b/images/commune.jpg", "topos/partage/images/commune.jpg"} {
		if !exists(filepath.Join(target, f)) {
			t.Errorf("%s manque", f)
		}
	}
}
