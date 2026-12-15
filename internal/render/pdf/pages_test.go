package pdf_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// Pages libres dans les données du PDF : dans le chapitre de leur site (topo à plusieurs
// sites) et au niveau du document pour le PDF d'un site seul (ForSite), figures préparées ;
// absentes des aperçus partiels.
func TestPDFDataSitePages(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml":            "title: T\n",
		"sites/a/site.yaml":    "name: Alpha\ncover: images/p.jpg\npages:\n  - { title: Histoire, file: pages/h.md }\n",
		"sites/a/pages/h.md":   "Du *texte*.\n\n![Photo](images/p.jpg)\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-x.yaml": pdfSectorFor("X", "Zèbre"),
	})
	d, _, out, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sites) != 2 || len(d.Sites[0].Pages) != 1 || len(d.Pages) != 0 {
		t.Fatalf("pages : sites %+v, document %+v", d.Sites, d.Pages)
	}
	p := d.Sites[0].Pages[0]
	if p.Title != "Histoire" || len(p.Blocks) != 2 || !strings.Contains(p.Blocks[0].Text, "emph") || p.Blocks[1].File == "" || p.Blocks[1].Caption != "Photo" {
		t.Fatalf("page : %+v", p)
	}
	if _, err := os.Stat(filepath.Join(out, p.Blocks[1].File)); err != nil {
		t.Errorf("figure non préparée : %v", err)
	}
	if d, _, _, err := buildData(t, dir, "front"); err != nil || len(d.Sites[0].Pages) != 0 {
		t.Errorf("aperçu partiel avec pages : %v", err)
	}

	// PDF du site seul : pages au niveau du document, couverture du site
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
	rc := &render.Context{Topo: topo.ForSite("a"), Theme: th, OutDir: t.TempDir(), Cache: cache, Logf: func(string, ...any) {}}
	ds, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Title != "Alpha" || ds.Subtitle != "T" || ds.Cover == "" || len(ds.Sites) != 0 || len(ds.Pages) != 1 || len(ds.Sectors) != 1 {
		t.Errorf("PDF du site : titre %q sous-titre %q couverture %q sites %d pages %d secteurs %d",
			ds.Title, ds.Subtitle, ds.Cover, len(ds.Sites), len(ds.Pages), len(ds.Sectors))
	}
}

// Illustrations : « none » absente du PDF ; emplacement et largeur effectifs transmis.
func TestPDFIllustrationPlace(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": strings.Replace(pdfSectorFor("X", "Aigle"), "routes:", "pdf_layout: split\nillustrations:\n  - { file: ../images/p.jpg, place: none }\n  - { file: ../images/p.jpg, place: full, size: s }\n  - { file: ../images/p.jpg, place: photo, route: \"1\" }\nroutes:", 1),
	})
	d, _, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	ils := d.Sectors[0].Illustrations
	if len(ils) != 2 || ils[0].Place != "page" || ils[0].Frac != 1 || ils[1].Place != "auto" || ils[1].Frac != 0 || ils[1].Route != "1" {
		t.Fatalf("illustrations : %+v", ils)
	}
	if d.Sectors[0].Layout != "split" {
		t.Errorf("disposition : %q", d.Sectors[0].Layout)
	}
}

// Le gabarit compile avec toutes les dispositions et tous les emplacements d'illustration
// (ancrée à une voie, libre, page dédiée, anciennes clés), pages libres comprises.
func TestPDFRendersIllustrationPlaces(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	ill := "illustrations:\n  - { file: ../images/p.jpg, route: \"1\", width: 30 }\n  - { file: ../images/p.jpg, place: after, size: s }\n  - { file: ../images/p.jpg, place: full }\n  - { file: ../images/p.jpg, place: page }\n  - { file: ../images/p.jpg, width: 90 }\nroutes:"
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\npages:\n  - { title: Histoire, file: pages/h.md }\n",
		// habillage (meander, embarqué dans le thème) : image moyenne à gauche, petite à droite, texte autour
		"sites/a/pages/h.md": "Texte.\n\n![Légende](images/p.jpg)\n\n![Gauche](images/p.jpg){moyenne gauche}\n\n" +
			strings.Repeat("Un long paragraphe sur la falaise et ses voies. ", 40) + "\n\n![Droite](images/p.jpg){petite droite}\n\n" +
			strings.Repeat("Encore du texte pour habiller la petite image. ", 30) + "\n\n![Milieu](images/p.jpg){petite milieu}\n\n" +
			strings.Repeat("Du texte tout autour de l'image, au-dessus, des deux côtés et dessous. ", 60) + "\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": "pdf_layout: split\n" + strings.Replace(pdfSectorFor("X", "Aigle"), "routes:", ill, 1),
		"sites/a/sectors/02-y.yaml": "pdf_layout: compact\n" + strings.Replace(pdfSectorFor("Y", "Bison"), "routes:", ill, 1),
		"sites/b/site.yaml":         "name: B\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-z.yaml": strings.Replace(pdfSectorFor("Z", "Chat"), "routes:", ill, 1),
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
	out := filepath.Join(t.TempDir(), "pdf")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 20}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if pages, _ := filepath.Glob(filepath.Join(out, "p-*.png")); len(pages) < 8 {
		t.Errorf("%d pages seulement", len(pages))
	}
}
