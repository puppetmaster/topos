package pdf_test

import (
	"context"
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

const layoutSector = `name: Mur
routes:
  - { num: "1", name: Alpha, grade: 6a, length: 20, description: Belle dalle. }
  - { num: "2", name: Bravo, grade: 4c, length: 10, choice: { draws: 3 } }
  - { num: "3", name: Charlie, pitches: [{ grade: 5b, length: 30 }, { grade: 6b, length: 25, bolts: 9 }] }
  - { num: "4", name: Delta }
`

// Chaque disposition de la liste des voies (routes.layout) compile et montre toutes les voies ; data.json
// porte la disposition, la longueur et la note ; « grouped » écrit un bandeau par niveau.
func TestRouteLayouts(t *testing.T) {
	d, _, _, err := buildData(t, writeSites(t, map[string]string{"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n",
		"sites/a/sectors/01-mur.yaml": layoutSector}), "")
	if err != nil {
		t.Fatal(err)
	}
	rs := d.Sectors[0].Routes
	if d.RouteLayout != "classic" || rs[0].Length != 20 || rs[1].Draws != 3 || rs[2].Length != 55 || rs[3].Length != 0 {
		t.Errorf("data : %q, %+v", d.RouteLayout, rs)
	}
	if testing.Short() {
		t.Skip("-short : PDF ignoré")
	}
	for _, tool := range []string{"typst", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " absent")
		}
	}
	for _, lay := range theme.RouteLayouts {
		t.Run(lay, func(t *testing.T) {
			dir := writeSites(t, map[string]string{"topo.yaml": "title: T\ntheme: th\n", "th/theme.yaml": "routes:\n  layout: " + lay + "\n",
				"sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-mur.yaml": layoutSector})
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
			rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache,
				Logf: func(string, ...any) {}, TypstTimeout: 120 * time.Second}
			if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
				t.Fatal(err)
			}
			pdfs, _ := filepath.Glob(filepath.Join(rc.OutDir, "*.pdf"))
			if len(pdfs) != 1 {
				t.Fatalf("PDF produits : %v", pdfs)
			}
			words := pdfWords(t, pdfs[0])
			for _, n := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
				if !strings.Contains(words, n) {
					t.Errorf("voie %s absente : %q", n, words)
				}
			}
			if lay == "grouped" {
				for _, b := range []string{"Niveau 4", "Niveau 6", "Cotation inconnue"} {
					if !strings.Contains(words, b) {
						t.Errorf("bandeau %q absent : %q", b, words)
					}
				}
				// rangées par niveau : Bravo (4c) avant Alpha (6a), Delta (cotation inconnue) en dernier
				if i, j, k := strings.Index(words, "Bravo"), strings.Index(words, "Alpha"), strings.LastIndex(words, "Delta"); i >= j || j >= k {
					t.Errorf("ordre par niveau : %q", words)
				}
			}
		})
	}
}
