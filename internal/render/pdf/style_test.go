package pdf_test

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// L'allure du thème (section pdf) arrive dans data.json, et le gabarit compile avec chaque
// variante embarquée et chaque style de titre et de pied de page ; une échelle plus petite
// ne donne jamais plus de pages.
func TestPDFStyles(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	pages := map[string]int{}
	for _, c := range []struct{ name, theme, local string }{
		{"default", "", ""},
		{"sobre", "sobre", ""},
		{"compact", "compact", ""},
		{"schema", "schema", ""},
		{"plain-none", "theme", "pdf: { titles: plain, footer: none, corners: 0, margin: 20 }\n"},
		{"band-number", "theme", "base: sobre\npdf: { titles: band, footer: number, scale: 1.25 }\n"},
	} {
		files := map[string]string{
			"topo.yaml":         "title: T\n" + map[bool]string{true: "theme: " + c.theme + "\n", false: ""}[c.theme != ""],
			"sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
			"sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"), "sites/a/sectors/02-y.yaml": pdfSectorFor("Y", "Bison"),
		}
		if c.local != "" {
			files["theme/theme.yaml"] = c.local
		}
		dir := writeSites(t, files)
		topo, err := model.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		out := filepath.Join(t.TempDir(), "pdf")
		rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10}
		rd := *rc
		rd.OutDir = filepath.Join(t.TempDir(), "data")
		d, err := pdf.BuildData(&rd)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(d.Style, th.PDF) {
			t.Errorf("%s : style %+v, attendu %+v", c.name, d.Style, th.PDF)
		}
		if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		pngs, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
		pages[c.name] = len(pngs)
		_ = th.Close()
		_ = cache.Close()
		_ = os.RemoveAll(out)
	}
	if pages["compact"] > pages["default"] || pages["default"] == 0 {
		t.Errorf("pages : %v", pages)
	}
	t.Logf("pages : %v", pages)
}

// pdf.portrait : dans un document paysage, couverture, table des secteurs, pages des sites et index passent en
// vraies pages portrait ; une page longue continue sur plusieurs pages portrait (rien n'est coupé) et le reste
// du document reste en paysage. Sans pdf.portrait, aucune page portrait.
func TestPDFPortraitPages(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	long := strings.Repeat("Un paragraphe d'histoire du site, assez long pour remplir une page portrait. ", 40)
	long = strings.Repeat(long+"\n\n", 6)
	shapes := func(local string) (portrait, landscape int) {
		files := map[string]string{
			"topo.yaml":         "title: T\ntheme: theme\n",
			"theme/theme.yaml":  local,
			"sites/a/site.yaml": "name: A\npages:\n  - { title: Histoire, file: pages/h.md }\n", "sites/a/pages/h.md": long,
			"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
		}
		dir := writeSites(t, files)
		topo, err := model.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = th.Close() }()
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		defer func() { _ = cache.Close() }()
		out := filepath.Join(t.TempDir(), "pdf")
		rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10}
		if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
			t.Fatal(err)
		}
		pngs, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
		for _, f := range pngs {
			r, err := os.Open(f)
			if err != nil {
				t.Fatal(err)
			}
			c, err := png.DecodeConfig(r)
			_ = r.Close()
			if err != nil {
				t.Fatal(err)
			}
			if c.Height > c.Width {
				portrait++
			} else {
				landscape++
			}
		}
		return portrait, landscape
	}
	if p, l := shapes("pdf: { portrait: [] }\n"); p != 0 || l == 0 {
		t.Errorf("pdf.portrait vide : %d pages portrait, %d paysage", p, l)
	}
	// par défaut (thème par défaut) : rotation automatique, toutes en portrait sauf les secteurs
	p, l := shapes("pdf: { footer: pages }\n")
	t.Logf("pdf.portrait : %d pages portrait, %d paysage", p, l)
	// couverture 1 + table 1 + histoire (au moins 2 : elle continue) + index 1 ; le secteur reste en paysage
	if p < 5 || l == 0 {
		t.Errorf("pdf.portrait : %d pages portrait, %d paysage (attendu au moins 5 portrait, et du paysage)", p, l)
	}
}

// Site en construction : le PDF publié (Topo.WithoutDrafts) le nomme dans la table des sites (draft_sites),
// sans ses secteurs ni ses voies ; le gabarit compile.
func TestPDFDraftSite(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml":         "title: T\n",
		"sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
		"sites/b/site.yaml": "name: Bêta\ndraft: true\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-y.yaml": pdfSectorFor("Y", "Bison"),
	})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo, err = topo.WithoutDrafts(); err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "data"), Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10}
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.DraftSites, []string{"Bêta"}) || len(d.Sites) != 1 || len(d.Sectors) != 1 || d.Sectors[0].Name != "X" {
		t.Errorf("data : draft_sites %v, %d site(s), secteurs %+v", d.DraftSites, len(d.Sites), d.Sectors)
	}
	for _, e := range d.Index {
		if e.Name == "Bison" {
			t.Error("index : voie du site en construction")
		}
	}
	if _, err := exec.LookPath("typst"); err != nil {
		return
	}
	rc.OutDir = filepath.Join(t.TempDir(), "pdf")
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
}

// Table des sites : 4 sites et 46 secteurs tiennent sur une page A4 portrait, légende comprise ; un topo trois fois plus
// gros continue sur les pages suivantes, et le gabarit compile en paysage comme en A5.
func TestPDFSummaryPages(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	for _, tc := range []struct {
		name, opts string
		times      int
		pages      int // couverture, présentation, table
	}{
		{"A4 portrait", "paper: a4, orientation: portrait", 1, 3},
		{"A4 paysage", "paper: a4, orientation: landscape", 1, 3},
		{"A5 portrait", "paper: a5, orientation: portrait", 1, 3},
		{"gros topo", "paper: a4, orientation: portrait", 3, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"topo.yaml": "title: T\npdf: { " + tc.opts + " }\n"}
			for i, n := range slices.Repeat([]int{13, 14, 11, 8}, tc.times) {
				site := fmt.Sprintf("sites/s%02d/", i)
				files[site+"site.yaml"] = fmt.Sprintf("name: Site %d\n", i)
				files[site+"images/p.jpg"] = ""
				for j := range n {
					body := "routes:\n  - { num: \"1\", name: V, grade: 6a }\n  - { num: \"2\", name: W, grade: 8a }\n"
					if j == 0 {
						body = strings.SplitN(pdfSectorFor("X", "Aigle"), "\n", 2)[1]
					}
					files[fmt.Sprintf("%ssectors/%02d-s%02d.yaml", site, j, j)] = fmt.Sprintf("name: Secteur %d du site\n", j) + body
				}
			}
			topo, err := model.Load(writeSites(t, files))
			if err != nil {
				t.Fatal(err)
			}
			th, err := theme.Load(topo.Dir, topo.Theme, false)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = th.Close() }()
			cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
			defer func() { _ = cache.Close() }()
			rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10, PDFScope: "front"}
			if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
				t.Fatal(err)
			}
			if pngs, _ := filepath.Glob(filepath.Join(rc.OutDir, "p-*.png")); len(pngs) != tc.pages {
				t.Errorf("%d page(s), attendu %d", len(pngs), tc.pages)
			}
		})
	}
}

// Périmètre « page:<site>/<page> » (aperçu de l'éditeur de pages) : la page seule, sans secteur ni couverture ;
// une page introuvable ou vide est une erreur claire ; le gabarit compile sans aucun secteur.
func TestPDFPageScope(t *testing.T) {
	if k, sl, err := pdf.ParseScope("page:a/histoire"); err != nil || k != pdf.ScopePage || sl != "a/histoire" {
		t.Fatalf("ParseScope : %q %q %v", k, sl, err)
	}
	if _, _, err := pdf.ParseScope("page:a"); err == nil {
		t.Error("page sans site accepté")
	}
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\npages:\n  - { title: Histoire, file: pages/h.md }\n  - { title: Vide, file: pages/v.md }\n",
		"sites/a/pages/h.md": "Du texte.\n", "sites/a/pages/v.md": "", "sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
	})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "d"), Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10, PDFScope: "page:a/h"}
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) != 1 || d.Pages[0].Title != "Histoire" || len(d.Sectors) != 0 || len(d.Index) != 0 {
		t.Errorf("page seule : %d page(s), %d secteur(s), %d entrée(s) d'index", len(d.Pages), len(d.Sectors), len(d.Index))
	}
	for _, sc := range []string{"page:a/v", "page:a/nope"} {
		rc.PDFScope = sc
		if _, err := pdf.BuildData(rc); err == nil {
			t.Errorf("%s : erreur attendue", sc)
		}
	}
	if _, err := exec.LookPath("typst"); err != nil {
		return
	}
	rc.PDFScope, rc.OutDir = "page:a/h", filepath.Join(t.TempDir(), "pdf")
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if pngs, _ := filepath.Glob(filepath.Join(rc.OutDir, "p-*.png")); len(pngs) != 1 {
		t.Errorf("%d page(s) rendue(s), attendu 1", len(pngs))
	}
}

// Textes de l'éditeur dans le PDF : passages alignés, listes numérotées et imbriquées, citation, séparateur, code,
// « 1\. » qui n'est pas une liste : le gabarit compile la page (Typst).
func TestPDFPageEditorConstructs(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	text := "## Histoire\n\n::: center\n### Centré\n\nUn texte **centré**.\n:::\n\n::: right\n*Signé : le club*\n:::\n\n::: justify\nUn long paragraphe justifié.\n:::\n\n" +
		"1. premier\n2. second\n   - imbriqué\n\n> Une citation\n> sur deux lignes\n\n---\n\n```\ncode *brut*\n```\n\n1\\. pas une liste\n\n" +
		"![À droite](images/p.jpg){moyenne droite}\n\nUn.\n\nDeux.\n\n![À gauche](images/p.jpg){petite gauche}\n\nTrois.\n\n![Grande](images/p.jpg){grande}\n\n![Seule à côté](images/p.jpg){petite droite}\n"
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\npages:\n  - { title: Histoire, file: pages/h.md }\n",
		"sites/a/pages/h.md": text, "sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
	})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10, PDFScope: "page:a/h"}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
}
