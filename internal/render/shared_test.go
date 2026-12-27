package render_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

// sharedSector : 41b (même tranche que 41) et 41c (une autre) rejoignent 41 en son point 2.
const sharedSector = `name: A
photos:
  - { id: p, file: ../images/p.jpg }
routes:
  - num: "41"
    name: Reference
    grade: 6a
    line: { photo: p, points: [[0.3, 0.9], [0.3, 0.7], [0.31, 0.5], [0.3, 0.1]] }
  - num: "41b"
    name: Meme couleur
    grade: 6b
    line:
      photo: p
      points: [[0.5, 0.9], [0.45, 0.7], [0.31, 0.5]]
      join: { route: "41", point: 2 }
  - num: "41c"
    name: Autre couleur
    grade: 7a
    line:
      photo: p
      points: [[0.1, 0.9], [0.2, 0.7], [0.31, 0.5]]
      join: { route: "41", point: 2 }
`

// Tronçon commun de deux voies de couleurs différentes : la voie le repasse en tirets
// de sa couleur (site et PDF) ; rien quand les deux voies ont la même couleur.
func TestSharedDashes(t *testing.T) {
	rc, out := topoWith(t, sharedSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lvs := render.Lines(rc, s, &s.Photos[0])
	if len(lvs) != 3 {
		t.Fatalf("%d tracés", len(lvs))
	}
	same, other := lvs[1], lvs[2]
	if same.Common == nil || same.Common.Mixed(same.Color) {
		t.Errorf("41b, même couleur que 41 : %+v", same.Common)
	}
	if other.Common == nil || !other.Common.Mixed(other.Color) {
		t.Errorf("41c, autre couleur : %+v (couleur %s)", other.Common, other.Color)
	}
	var none *render.CommonPart
	if none.Mixed("#000") {
		t.Error("sans partie commune : pas de tirets")
	}

	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if n := strings.Count(html, `<g class="line shared" data-route="voie-41c"`); n != 1 {
		t.Errorf("%d tronçons repassés pour 41c", n)
	}
	if strings.Contains(html, `<g class="line shared" data-route="voie-41b"`) {
		t.Error("41b ne doit pas repasser le tronçon commun")
	}

	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range d.Sectors[0].Photos[0].Lines {
		switch l.Num {
		case "41b", "41":
			if len(l.Shared) != 0 {
				t.Errorf("PDF, %s : tronçon repassé %+v", l.Num, l.Shared)
			}
		case "41c":
			if len(l.Shared) != 1 || l.Shared[0].Color != l.Color || l.Shared[0].Start != [2]float64{0.31, 0.5} {
				t.Errorf("PDF, 41c : %+v", l.Shared)
			}
		}
	}
}

func TestRuns(t *testing.T) {
	p := func(x float64) geom.Point { return geom.Point{X: x} }
	segs := []geom.Bezier{{P0: p(0), P1: p(1)}, {P0: p(1), P1: p(2)}, {P0: p(5), P1: p(6)}}
	runs := render.Runs(segs)
	if len(runs) != 2 || len(runs[0]) != 2 || len(runs[1]) != 1 {
		t.Errorf("morceaux : %+v", runs)
	}
	if render.Runs(nil) != nil {
		t.Error("rien à découper")
	}
}
