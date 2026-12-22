package render_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

func TestEffLineStyle(t *testing.T) {
	th := &theme.Theme{Lines: model.LineStyle{Width: 1.2, Dash: model.DashSolid, Halo: model.HaloAuto}}
	ph := &model.Photo{LineStyle: &model.LineStyle{Width: 1.5, Halo: model.HaloNone}}
	for _, c := range []struct {
		name    string
		l       *model.Line
		project bool
		w       float64
		dash    string
		halo    string
	}{
		{"photo", &model.Line{}, false, 1.8, "solid", "none"},
		{"voie", &model.Line{Style: &model.LineStyle{Width: 2, Dash: model.DashDashed, Halo: "#000000"}}, false, 3, "dashed", "#000000"}, // borné à 3
		{"projet", &model.Line{}, true, 1.8, "dotted", "none"},
		{"projet en tirets", &model.Line{Style: &model.LineStyle{Dash: model.DashDashed}}, true, 1.8, "dashed", "none"},
	} {
		w, d, h := render.EffLineStyle(th, ph, c.l, c.project, false)
		if w < c.w-1e-9 || w > c.w+1e-9 || d != c.dash || h != c.halo {
			t.Errorf("%s : %v %q %q, attendu %v %q %q", c.name, w, d, h, c.w, c.dash, c.halo)
		}
	}
}

// Vue d'ensemble : tirets par défaut, même si le thème dit plein ; la photo ou le tracé
// rechoisissent ; un projet reste en pointillés.
func TestEffLineStyleOverview(t *testing.T) {
	th := &theme.Theme{Lines: model.LineStyle{Dash: model.DashSolid}}
	bare, solid := &model.Photo{}, &model.Photo{LineStyle: &model.LineStyle{Dash: model.DashSolid}}
	for _, c := range []struct {
		name    string
		p       *model.Photo
		l       *model.Line
		project bool
		dash    string
	}{
		{"défaut", bare, &model.Line{}, false, "dashed"},
		{"photo en plein", solid, &model.Line{}, false, "solid"},
		{"voie en pointillés", bare, &model.Line{Style: &model.LineStyle{Dash: model.DashDotted}}, false, "dotted"},
		{"projet", bare, &model.Line{}, true, "dotted"},
	} {
		if _, d, _ := render.EffLineStyle(th, c.p, c.l, c.project, true); d != c.dash {
			t.Errorf("%s : %q, attendu %q", c.name, d, c.dash)
		}
	}
}

const styledSector = `name: A
photos:
  - { id: p, file: ../images/p.jpg, line_style: { width: 1.5 } }
routes:
  - { num: "1", name: Un, grade: 5a, line: { photo: p, points: [[0.2, 0.9], [0.2, 0.1]], style: { dash: dashed, halo: "#000000" } } }
  - { num: "2", name: Deux, grade: 5a, line: { photo: p, points: [[0.5, 0.9], [0.5, 0.1]], style: { halo: none } } }
`

func TestPDFLineStyle(t *testing.T) {
	rc, _ := topoWith(t, styledSector, "title: T\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	ls := d.Sectors[0].Photos[0].Lines
	if ls[0].Width != 1.5 || ls[0].Dash != "dashed" || ls[0].Halo != "#000000" || ls[1].Dash != "solid" || ls[1].Halo != "none" {
		t.Errorf("PDF : %+v / %+v", ls[0], ls[1])
	}
}

func TestSiteLineStyle(t *testing.T) {
	rc, out := topoWith(t, styledSector, "title: T\n")
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`class="line dashed"`, `--h:#000000;--lwf:1.50`, `class="line nohalo"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("site : %q absent", want)
		}
	}
}
