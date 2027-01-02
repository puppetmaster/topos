package render_test

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

// startsSector : la voie 1 a un second pied, qui la rejoint en son point 1.
const startsSector = `name: A
photos:
  - { id: p, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Deux pieds
    grade: 6a
    line:
      photo: p
      points: [[0.3, 0.9], [0.3, 0.6], [0.32, 0.2]]
      starts: [{ at: 1, points: [[0.45, 0.92], [0.4, 0.75]] }]
  - num: "2"
    name: Autre
    grade: 5c
    line: { photo: p, points: [[0.7, 0.9], [0.7, 0.2]] }
`

// Un autre départ va de son pied à la jonction, et n'ajoute pas de pastille.
func TestLinesStarts(t *testing.T) {
	rc, _ := topoWith(t, startsSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lvs := render.Lines(rc, s, &s.Photos[0])
	if len(lvs) != 2 || len(lvs[0].Starts) != 1 || len(lvs[1].Starts) != 0 {
		t.Fatalf("départs : %+v", lvs)
	}
	st := lvs[0].Starts[0]
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if p := st[0].P0; !near(p.X, 0.45) || !near(p.Y, 0.92) {
		t.Errorf("pied de l'autre départ : %+v", p)
	}
	if p := st[len(st)-1].P1; !near(p.X, 0.3) || !near(p.Y, 0.6) {
		t.Errorf("jonction : %+v", p)
	}
	if p := lvs[0].Segs[0].P0; p.X != 0.3 || p.Y != 0.9 {
		t.Errorf("tracé principal changé : %+v", p)
	}
}

func TestPDFStarts(t *testing.T) {
	rc, _ := topoWith(t, startsSector, "title: T\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	l := d.Sectors[0].Photos[0].Lines[0]
	if len(l.Starts) != 1 || math.Abs(l.Starts[0].Start[0]-0.45) > 1e-9 || len(l.Starts[0].Segs) == 0 || l.Starts[0].Color != l.Color {
		t.Fatalf("PDF, autres départs : %+v", l.Starts)
	}
	if len(d.Sectors[0].Photos[0].Lines[1].Starts) != 0 {
		t.Error("PDF : départ en trop sur la voie 2")
	}
}

func TestSiteStarts(t *testing.T) {
	rc, out := topoWith(t, startsSector, "title: T\n")
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	// le second pied : halo, trait et zone de clic de la voie 1, dans son groupe
	if n := strings.Count(string(b), `d="M450.0 690.0 `); n < 3 {
		t.Errorf("site : %d chemins pour l'autre départ :\n%s", n, b)
	}
}

// Vue d'ensemble d'un secteur découpé en sous-secteurs : tracés seuls par défaut dans data.json ;
// la vue zoomée et une photo réglée à la main gardent leur overlay.
func TestPDFOverviewLines(t *testing.T) {
	sec := `name: A
photos:
  - { id: tout, file: ../images/p.jpg }
  - { id: z, file: ../images/p.jpg, part: Gauche, zoom: { of: tout, rect: [0, 0, 0.5, 1] } }
  - { id: f, file: ../images/p.jpg, overlay: badges }
routes:
  - { num: "1", name: Un, grade: 5a, lines: [{ photo: tout, points: [[0.2, 0.9], [0.2, 0.1]] }, { photo: z, points: [[0.4, 0.9], [0.4, 0.1]] }] }
`
	rc, _ := topoWith(t, sec, "title: T\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range d.Sectors[0].Photos {
		got[p.ID] = p.Overlay
	}
	if got["tout"] != "lines" || got["z"] != "full" || got["f"] != "badges" {
		t.Errorf("overlay : %v", got)
	}
	for _, p := range d.Sectors[0].Photos {
		if hasNum := len(p.Lines) > 0 && p.Lines[0].NumPos != nil; hasNum != (p.ID == "tout") || (p.NumSize > 0) != (p.ID == "tout") {
			t.Errorf("photo %s : numéro seul %v, num_size %v", p.ID, hasNum, p.NumSize)
		}
	}
}

// Tracés seuls : chaque numéro est posé dans la photo, sans chevaucher un autre, même pour
// des pieds serrés.
func TestPlaceNums(t *testing.T) {
	var lvs []render.LineView
	for i := range 8 {
		x := 0.40 + 0.004*float64(i)
		lvs = append(lvs, render.LineView{Route: &model.Route{Num: fmt.Sprint(10 + i)},
			Segs: []geom.Bezier{{P0: geom.Point{X: x, Y: 0.8}, C1: geom.Point{X: x, Y: 0.7}, C2: geom.Point{X: x + 0.05*float64(i%3), Y: 0.4}, P1: geom.Point{X: x + 0.05*float64(i%3), Y: 0.1}}}})
	}
	const aspect = 3.6
	if many := slices.Repeat(lvs, 9); render.NumsCrowded(lvs, aspect, 1) || !render.NumsCrowded(many, aspect, 1) {
		t.Error("8 numéros tiennent sur la largeur, 72 non")
	}
	render.PlaceNums(lvs, aspect, 1)
	for i, a := range lvs {
		hw, hh := render.NumBox(a.Route.Num, aspect, 1)
		if foot := a.Segs[0].P0; math.Abs(a.NumPos.X-foot.X) > 3*hw || a.NumPos.Y < foot.Y {
			t.Errorf("%s loin de son pied : %+v / %+v", a.Route.Num, a.NumPos, foot)
		}
		if a.NumPos.X-hw < -1e-9 || a.NumPos.X+hw > 1+1e-9 || a.NumPos.Y-hh < -1e-9 || a.NumPos.Y+hh > 1+1e-9 {
			t.Errorf("%s déborde : %+v", a.Route.Num, a.NumPos)
		}
		for _, b := range lvs[i+1:] {
			bw, bh := render.NumBox(b.Route.Num, aspect, 1)
			if math.Abs(a.NumPos.X-b.NumPos.X) < hw+bw && math.Abs(a.NumPos.Y-b.NumPos.Y) < hh+bh {
				t.Errorf("%s et %s se chevauchent : %+v %+v", a.Route.Num, b.Route.Num, a.NumPos, b.NumPos)
			}
		}
	}
}
