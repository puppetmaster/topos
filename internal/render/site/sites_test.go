package site

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte(c)
		if strings.HasSuffix(n, ".jpg") {
			img := image.NewRGBA(image.Rect(0, 0, 60, 40))
			for x := range 60 {
				for y := range 40 {
					img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 6), 120, 255})
				}
			}
			var b bytes.Buffer
			if err := jpeg.Encode(&b, img, nil); err != nil {
				t.Fatal(err)
			}
			data = b.Bytes()
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func renderDir(t *testing.T, dir string) (string, *model.Topo) {
	t.Helper()
	return renderDirWith(t, dir, Renderer{})
}

// renderDirWith : comme renderDir, avec le rendu r (PDF joints).
func renderDirWith(t *testing.T, dir string, r Renderer) (string, *model.Topo) {
	t.Helper()
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range topo.Check() {
		if !is.Warning {
			t.Fatalf("topo invalide : %s", is)
		}
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	out := filepath.Join(t.TempDir(), "site")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := r.Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	return out, topo
}

func fileList(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	m := map[string][]byte{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			r, _ := filepath.Rel(dir, p)
			m[filepath.ToSlash(r)] = b
		}
		return nil
	})
	return m
}

func names(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const siteSector = `name: %s
photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: "Voie %s", grade: 6a, openers: [Moi], line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
  - { num: "2", name: "Autre %s", grade: 5c }
`

func sectorFor(name string) string { return strings.ReplaceAll(siteSector, "%s", name) }

var refRe = regexp.MustCompile(`(?:href|src)="([^"]*)"`)

// checkLinks vérifie que tout lien interne (fichier et ancre) d'un site généré existe.
func checkLinks(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	idRe := regexp.MustCompile(`\sid="([^"]+)"`)
	ids := map[string]map[string]bool{}
	for n, b := range files {
		if strings.HasSuffix(n, ".html") {
			ids[n] = map[string]bool{}
			for _, m := range idRe.FindAllStringSubmatch(string(b), -1) {
				ids[n][m[1]] = true
			}
		}
	}
	for n, b := range files {
		if !strings.HasSuffix(n, ".html") {
			continue
		}
		for _, m := range refRe.FindAllStringSubmatch(string(b), -1) {
			u := m[1]
			if strings.Contains(u, "://") || strings.HasPrefix(u, "mailto:") {
				continue
			}
			path, frag, _ := strings.Cut(u, "#")
			target := n
			if path != "" {
				target = filepath.ToSlash(filepath.Join(filepath.Dir(n), path))
			}
			if _, ok := files[target]; !ok {
				t.Errorf("%s : lien cassé %q (%s)", n, u, target)
				continue
			}
			if frag != "" && strings.HasSuffix(target, ".html") && !ids[target][frag] && !strings.HasPrefix(frag, "bel-") {
				t.Errorf("%s : ancre absente %q", n, u)
			}
		}
	}
}

func TestSingleSiteOutputUnchangedByFormat(t *testing.T) {
	legacy := writeTree(t, map[string]string{
		"topo.yaml":    "title: Mon Topo\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: Vue }\n",
		"images/p.jpg": "", "sectors/01-a.yaml": sectorFor("A"), "sectors/02-b.yaml": sectorFor("B")})
	migrated := writeTree(t, map[string]string{
		"topo.yaml": "title: Mon Topo\n", "sites/mon-topo/site.yaml": "name: Mon Topo\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: Vue }\n",
		"sites/mon-topo/images/p.jpg": "", "sites/mon-topo/sectors/01-a.yaml": sectorFor("A"), "sites/mon-topo/sectors/02-b.yaml": sectorFor("B")})
	outL, tl := renderDir(t, legacy)
	outM, _ := renderDir(t, migrated)
	fl, fm := fileList(t, outL), fileList(t, outM)
	if strings.Join(names(fl), ",") != strings.Join(names(fm), ",") {
		t.Fatalf("fichiers différents :\n%v\n%v", names(fl), names(fm))
	}
	for n, b := range fl {
		if !bytes.Equal(b, fm[n]) {
			t.Errorf("%s diffère entre le format hérité et le format à sites (un seul site)", n)
		}
	}
	if _, ok := fl["assets/sites.css"]; ok {
		t.Error("sites.css n'est plus publié à part")
	}
	if strings.Contains(string(fl["assets/theme.css"]), ".breadcrumb") {
		t.Error("un seul site : la feuille des topos à plusieurs sites ne doit pas être dans theme.css")
	}
	for _, want := range []string{"index.html", "voies.html", "secteurs/a.html", "secteurs/b.html"} {
		if _, ok := fl[want]; !ok {
			t.Errorf("manque %s : %v", want, names(fl))
		}
	}
	if strings.Contains(string(fl["index.html"]), "breadcrumb") || strings.Contains(string(fl["secteurs/a.html"]), "breadcrumb") || tl.MultiSite() {
		t.Error("un seul site : ni fil d'Ariane ni cartes de sites")
	}
	checkLinks(t, outL, fl)
}

func twoSiteTopo(t *testing.T) string {
	return writeTree(t, map[string]string{
		"topo.yaml": "title: Topo\ncover: images/c.jpg\n", "images/c.jpg": "",
		"sites/alpha/site.yaml":    "name: Alpha\ndescription: |\n  Texte **alpha**.\napproach: 5 min\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: Pano }\n",
		"sites/alpha/images/p.jpg": "", "sites/alpha/sectors/01-x.yaml": sectorFor("X Alpha"), "sites/alpha/sectors/02-y.yaml": sectorFor("Y"),
		"sites/beta/site.yaml": "name: Bêta\n", "sites/beta/images/p.jpg": "", "sites/beta/sectors/01-x.yaml": sectorFor("X Bêta"),
	})
}

func TestTwoSitesPagesAndLinks(t *testing.T) {
	out, topo := renderDir(t, twoSiteTopo(t))
	files := fileList(t, out)
	for _, want := range []string{"index.html", "voies.html", "alpha/index.html", "alpha/x.html", "alpha/y.html", "beta/index.html", "beta/x.html"} {
		if _, ok := files[want]; !ok {
			t.Errorf("manque %s : %v", want, names(files))
		}
	}
	for n := range files {
		if strings.HasPrefix(n, "secteurs/") {
			t.Errorf("plusieurs sites : pas de secteurs/ à la racine (%s)", n)
		}
	}
	// images : toutes les sources de cette fixture ont les mêmes octets, une seule
	// copie est publiée ; chaque image référencée par une page existe.
	imgRe := regexp.MustCompile(`images/[^" ,]+\.jpg`)
	for n, b := range files {
		if !strings.HasSuffix(n, ".html") {
			continue
		}
		for _, ref := range imgRe.FindAllString(string(b), -1) {
			if _, ok := files[ref]; !ok {
				t.Errorf("%s référence %s, absent du site", n, ref)
			}
		}
	}
	if th := string(files["assets/theme.css"]); !strings.Contains(th, ".breadcrumb") {
		t.Error("plusieurs sites : la feuille des sites doit être fusionnée dans theme.css")
	}
	nImg := 0
	for n := range files {
		if strings.HasPrefix(n, "images/") && strings.HasSuffix(n, "-60.jpg") {
			nImg++
		}
	}
	if nImg != 1 {
		t.Errorf("%d copies de la même image publiées ; attendu 1", nImg)
	}
	home, siteP, sec, voies := string(files["index.html"]), string(files["alpha/index.html"]), string(files["alpha/x.html"]), string(files["voies.html"])
	for what, c := range map[string][]string{
		"accueil":         {`href="alpha/index.html"`, `href="beta/index.html"`, "2 secteurs · 4 voies", "1 secteur · 2 voies"},
		"page de site":    {`class="breadcrumb"`, "<h1>Alpha</h1>", "Texte <strong>alpha</strong>", `id="fact-approach">Approche</h2>`, "<p>5 min</p>", `class="hero site-hero`, `<div class="hero-facts">`, `class="grade-cols"`, "openstreetmap", `href="../alpha/x.html"`, "Pano", `href="../assets/theme.css"`},
		"secteur":         {`class="breadcrumb"`, `href="../alpha/index.html">Alpha</a>`, `aria-current="page">X Alpha`, `rel="next" href="y.html"`, `class="pager-top"`, `<a class="next" href="y.html"`},
		"index des voies": {`data-sector="Alpha — X Alpha"`, `data-sector="Bêta — X Bêta"`, "Bêta · X Bêta · 1", `href="alpha/x.html#voie-1"`},
	} {
		page := map[string]string{"accueil": home, "page de site": siteP, "secteur": sec, "index des voies": voies}[what]
		for _, w := range c {
			if !strings.Contains(page, w) {
				t.Errorf("%s : manque %q", what, w)
			}
		}
	}
	if !strings.Contains(string(files["alpha/y.html"]), `rel="prev" href="x.html"`) {
		t.Error("précédent/suivant dans le site")
	}
	if strings.Contains(string(files["beta/x.html"]), `rel="next"`) || strings.Contains(string(files["beta/x.html"]), `rel="prev"`) || strings.Contains(string(files["beta/x.html"]), "pager-top") {
		t.Error("le suivant ne doit pas sortir du site")
	}
	if !strings.Contains(string(files["beta/x.html"]), "<title>X Bêta — Bêta — Topo</title>") {
		t.Errorf("titre de page : %s", regexp.MustCompile(`<title>.*</title>`).FindString(string(files["beta/x.html"])))
	}
	// la navigation liste les sites, le site courant est marqué
	if !strings.Contains(string(files["beta/index.html"]), `href="../beta/index.html" aria-current="page"><span class="nav-name">Bêta</span>`) {
		t.Error("site courant non marqué dans la navigation")
	}
	checkLinks(t, out, files)
	if topo.NumSectors() != 3 {
		t.Fatal("secteurs")
	}
}

func TestTwoSitesEnglishLabels(t *testing.T) {
	dir := twoSiteTopo(t)
	b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), append(b, "lang: en\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := renderDir(t, dir)
	files := fileList(t, out)
	if !strings.Contains(string(files["index.html"]), ">Sites</h2>") || !strings.Contains(string(files["alpha/index.html"]), `id="fact-approach">Approach</h2>`) ||
		!strings.Contains(string(files["alpha/index.html"]), `aria-label="Breadcrumb"`) || !strings.Contains(string(files["alpha/index.html"]), "sectors") {
		t.Error("libellés anglais")
	}
}
