package render_test

import (
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// Une voie fermée se dessine en gris (ClosedColor), en tirets, longueurs comprises, sans
// dégradé de pastille ; les autres voies gardent la couleur de leur cotation.
func TestLinesClosed(t *testing.T) {
	const sector = `name: A
photos:
  - { id: g, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Fermée
    status: closed
    pitches: [{ grade: 5a }, { grade: 8a }]
    line: { photo: g, points: [[0.2, 0.9], [0.2, 0.5], [0.2, 0.1]], belays: [1] }
  - num: "2"
    name: Ouverte
    grade: 6c
    line: { photo: g, points: [[0.6, 0.9], [0.6, 0.1]] }
`
	rc, _ := topoWith(t, sector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lines := render.Lines(rc, s, &s.Photos[0])
	if len(lines) != 2 {
		t.Fatalf("%d tracés", len(lines))
	}
	c, o := lines[0], lines[1]
	if !c.Closed || c.Color != render.ClosedColor || c.Dash != model.DashDashed || c.Dotted || c.BadgeEasy != "" {
		t.Errorf("voie fermée : closed %v color %s dash %s easy %q", c.Closed, c.Color, c.Dash, c.BadgeEasy)
	}
	for _, p := range c.PitchPieces {
		if p.Color != render.ClosedColor {
			t.Errorf("longueur de la voie fermée : %s", p.Color)
		}
	}
	for _, p := range c.PitchLabels {
		if p.Color != render.ClosedColor {
			t.Errorf("étiquette de longueur de la voie fermée : %s", p.Color)
		}
	}
	if o.Closed || o.Color == render.ClosedColor {
		t.Errorf("voie ouverte : closed %v color %s", o.Closed, o.Color)
	}
}
