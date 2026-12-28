package render_test

import (
	"math"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
)

const fadeSector = `name: X
photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: A, grade: 6c/7a, line: { photo: main, points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]] } }
  - { num: "2", name: B, grade: 6a/b, line: { photo: main, points: [[0.2, 0.9], [0.2, 0.1]] } }
  - { num: "3", name: C, grade: 5c/6a, line: { photo: main, points: [[0.3, 0.5], [0.9, 0.52]] } }
  - { num: "4", name: D, grade: 6c/7a, status: closed, line: { photo: main, points: [[0.4, 0.9], [0.4, 0.1]] } }
  - { num: "5", name: E, pitches: [{ grade: 5b }, { grade: 6c/7a }], line: { photo: main, points: [[0.5, 0.9], [0.5, 0.5], [0.5, 0.1]], belays: [1] } }
`

// Cotation à cheval sur deux niveaux : tracé et liseré de la pastille en dégradé ; une seule couleur sinon.
func TestFade(t *testing.T) {
	rc, _ := topoWith(t, fadeSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lvs := render.Lines(rc, s, &s.Photos[0])
	col := rc.Theme.BandColor
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if f := lvs[0].Fade; f == nil || f.Color != col("7") || f.Horizontal || !near(f.A, 0.7) || !near(f.B, 0.3) {
		t.Errorf("6c/7a : dégradé vertical, du pied au sommet : %+v", f)
	}
	if lvs[0].BadgeEasy != col("6") || lvs[0].BadgeHard != col("7") {
		t.Errorf("6c/7a : liseré %q → %q", lvs[0].BadgeEasy, lvs[0].BadgeHard)
	}
	if lvs[1].Fade != nil || lvs[1].BadgeEasy != "" {
		t.Errorf("6a/b : une seule couleur : %+v", lvs[1].Fade)
	}
	if f := lvs[2].Fade; f == nil || !f.Horizontal || !near(f.A, 0.45) || !near(f.B, 0.75) {
		t.Errorf("traversée : dégradé horizontal : %+v", f)
	}
	if lvs[3].Fade != nil || lvs[3].BadgeEasy != "" {
		t.Errorf("voie fermée : grise : %+v", lvs[3].Fade)
	}
	pcs := lvs[4].PitchPieces
	if len(pcs) != 2 || pcs[0].Fade != nil || pcs[1].Fade == nil || !near(pcs[1].Fade.A, 0.4) || !near(pcs[1].Fade.B, 0.2) {
		t.Errorf("grande voie : seule la longueur 6c/7a est en dégradé : %+v", pcs)
	}
	if pl := lvs[4].PitchLabels; len(pl) != 2 || pl[0].ColorTo != "" || pl[1].ColorTo != col("7") {
		t.Errorf("étiquettes des longueurs : %+v", pl)
	}
	if lvs[4].BadgeEasy != col("5") || lvs[4].BadgeHard != col("7") {
		t.Errorf("grande voie 5b, 6c/7a : liseré %q → %q", lvs[4].BadgeEasy, lvs[4].BadgeHard)
	}
}
