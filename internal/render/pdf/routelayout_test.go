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

const layoutSector = `name: Mur
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "1", name: Alpha, grade: 6a, description: Belle dalle., line: { photo: main, points: [[0.2, 0.9], [0.25, 0.2]] } }
  - { num: "2", name: Bravo, grade: 4c, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.3]] } }
  - { num: "3", name: Charlie, pitches: [{ grade: 5b, length: 30 }, { grade: 7a, length: 25 }], line: { photo: main, points: [[0.8, 0.9], [0.75, 0.1]] } }
  - { num: "4", name: Delta }
`

func layoutTopo(t *testing.T, th string) string {
	return writeSites(t, map[string]string{"topo.yaml": "title: T\ntheme: " + th + "\n", "sites/a/images/p.jpg": "",
		"sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-mur.yaml": layoutSector})
}

// Chaque style porte sa disposition et ses traits dans data.json : profil de la paroi pour « legend »
// seulement (voies tracées, rangées de gauche à droite, plus hautes quand plus dures), photo en deux
// tons pour Affiche (fichier dérivé, pas la photo d'origine).
func TestRouteLayouts(t *testing.T) {
	photos := map[string]string{}
	for th, lay := range map[string]string{"default": "classic", "balisage": "trail", "relief": "legend", "affiche": "poster"} {
		d, _, out, err := buildData(t, layoutTopo(t, th), "")
		if err != nil {
			t.Fatalf("%s : %v", th, err)
		}
		if d.RouteLayout != lay {
			t.Errorf("%s : disposition %q, attendu %q", th, d.RouteLayout, lay)
		}
		ph := d.Sectors[0].Photos[0]
		if (len(ph.Profile) > 0) != (lay == "legend") {
			t.Errorf("%s : profil %+v", th, ph.Profile)
		}
		if lay == "legend" {
			p := ph.Profile
			if len(p) != 3 || p[0].Num != "1" || p[2].Num != "3" || !(p[1].Level < p[0].Level && p[0].Level < p[2].Level) || p[1].Level != render.MinProfileLevel {
				t.Errorf("profil : %+v", p)
			}
		}
		raw, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(ph.File)))
		if err != nil {
			t.Fatalf("%s : %v", th, err)
		}
		photos[th] = string(raw)
	}
	if photos["default"] != photos["balisage"] || photos["default"] == photos["affiche"] {
		t.Error("photo en deux tons attendue pour Affiche seulement")
	}
	if testing.Short() {
		t.Skip("-short : PDF ignoré")
	}
	for _, tool := range []string{"typst", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " absent")
		}
	}
	// chaque style et chaque disposition (sur le thème par défaut) compile et montre toutes les voies
	cases := map[string]string{"balisage": "balisage", "relief": "relief", "affiche": "affiche"}
	for _, lay := range theme.RouteLayouts {
		cases["default/"+lay] = "th\nth/theme.yaml:routes:\n  layout: " + lay + "\n"
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			th, local, _ := strings.Cut(spec, "\n")
			dir := layoutTopo(t, th)
			if local != "" {
				f, body, _ := strings.Cut(local, ":")
				dir = writeSites(t, map[string]string{"topo.yaml": "title: T\ntheme: th\n", "sites/a/images/p.jpg": "", f: body,
					"sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-mur.yaml": layoutSector})
			}
			topo, err := model.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			tt, err := theme.Load(topo.Dir, topo.Theme, false)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tt.Close() }()
			cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
			defer func() { _ = cache.Close() }()
			rc := &render.Context{Topo: topo, Theme: tt, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache,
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
		})
	}
}
