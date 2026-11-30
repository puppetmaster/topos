package pdf_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// Illustrations : « none » absente du PDF ; emplacement et taille transmis, par défaut auto et l.
func TestPDFIllustrationPlace(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": strings.Replace(pdfSectorFor("X", "Aigle"), "routes:", "illustrations:\n  - { file: ../images/p.jpg, place: none }\n  - { file: ../images/p.jpg, place: full, size: s }\n  - { file: ../images/p.jpg }\nroutes:", 1),
	})
	d, _, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	ils := d.Sectors[0].Illustrations
	if len(ils) != 2 || ils[0].Place != "full" || ils[0].Size != "s" || ils[1].Place != "auto" || ils[1].Size != "l" {
		t.Fatalf("illustrations : %+v", ils)
	}
}
