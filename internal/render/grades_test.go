package render

import (
	"math"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
)

func vline(x float64, grade string) LineView {
	segs := geom.Smooth([]geom.Point{{X: x, Y: 0.9}, {X: x, Y: 0.1}})
	return LineView{Segs: segs, Label: geom.Point{X: x, Y: 0.95}, Grade: grade,
		GradePos: geom.PointAlong(segs, 0.5, 1)}
}

func TestPlaceGradesKeepsMiddleWhenFree(t *testing.T) {
	lines := []LineView{vline(0.2, "6a"), vline(0.6, "7b+")}
	placeGrades(lines, []bool{false, false}, 1, nil, Scales{1, 1, 1})
	for _, lv := range lines {
		if d := lv.GradePos.Y - 0.5; d > 1e-3 || d < -1e-3 {
			t.Errorf("cotation %s déplacée sans raison : %+v", lv.Grade, lv.GradePos)
		}
	}
}

func TestPlaceGradesSeparatesNeighbours(t *testing.T) {
	// trois voies très proches : au même niveau, les cotations se chevauchent
	lines := []LineView{vline(0.30, "5a"), vline(0.315, "3a+"), vline(0.33, "5c")}
	placeGrades(lines, []bool{false, false, false}, 1, nil, Scales{1, 1, 1})
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			a := gradeBox(lines[i].Grade, lines[i].GradePos, 1, 1)
			b := gradeBox(lines[j].Grade, lines[j].GradePos, 1, 1)
			if a.overlap(b) > 0 {
				t.Errorf("%s et %s se chevauchent : %+v / %+v", lines[i].Grade, lines[j].Grade, lines[i].GradePos, lines[j].GradePos)
			}
		}
	}
}

func TestPlaceGradesRespectsFixed(t *testing.T) {
	lines := []LineView{vline(0.30, "5a"), vline(0.31, "6b")}
	fixedPos := geom.Point{X: 0.31, Y: 0.5}
	lines[1].GradePos = fixedPos
	placeGrades(lines, []bool{false, true}, 1, nil, Scales{1, 1, 1})
	if lines[1].GradePos != fixedPos {
		t.Errorf("position imposée modifiée : %+v", lines[1].GradePos)
	}
	if gradeBox("5a", lines[0].GradePos, 1, 1).overlap(gradeBox("6b", fixedPos, 1, 1)) > 0 {
		t.Errorf("la cotation libre chevauche la cotation imposée : %+v", lines[0].GradePos)
	}
}

func TestLayoutFixedAndShortLines(t *testing.T) {
	fixed := [2]float64{0.7, 0.4}
	out := Layout([]LineInput{
		{Points: [][2]float64{{0.3, 0.9}, {0.3, 0.1}}, Grade: "6a"},
		{Points: [][2]float64{{0.5, 0.5}}, Grade: "5a"},
		{Points: [][2]float64{{0.6, 0.9}, {0.6, 0.1}}, GradePos: &fixed},
	}, 1, Scales{})
	if out[1].Segs != nil {
		t.Error("un tracé d'un point doit être ignoré")
	}
	if d := out[0].GradePos.Y - 0.5; d > 1e-3 || d < -1e-3 || out[0].Grade != "6a" {
		t.Errorf("cotation automatique : %+v", out[0])
	}
	if out[2].GradePos != (geom.Point{X: 0.7, Y: 0.4}) || out[2].Grade != "?" || out[2].Label != (geom.Point{X: 0.6, Y: 0.9}) {
		t.Errorf("position imposée / « ? » / pastille : %+v", out[2])
	}
}

func TestGradeBoxScales(t *testing.T) {
	c := geom.Point{X: 0.5, Y: 0.5}
	a, b := gradeBox("6a", c, 1, 1), gradeBox("6a", c, 1, 2)
	if w1, w2 := a.x1-a.x0, b.x1-b.x0; math.Abs(w2-2*w1) > 1e-12 {
		t.Errorf("largeur : %v -> %v", w1, w2)
	}
	if h1, h2 := a.y1-a.y0, b.y1-b.y0; math.Abs(h2-2*h1) > 1e-12 {
		t.Errorf("hauteur : %v -> %v", h1, h2)
	}
	p, q := badgeBox(c, 1, 1), badgeBox(c, 1, 0.5)
	if math.Abs((q.x1-q.x0)*2-(p.x1-p.x0)) > 1e-12 {
		t.Errorf("pastille : %+v %+v", p, q)
	}
}

// Avec des cotations deux fois plus grandes, trois voies serrées doivent
// encore être séparées avec les boîtes agrandies.
func TestPlaceGradesWithScaleResolvesOverlap(t *testing.T) {
	sc := Scales{Grade: 2, Name: 1, Badge: 1}
	lines := []LineView{vline(0.30, "5a"), vline(0.33, "3a+"), vline(0.36, "5c")}
	placeGrades(lines, []bool{false, false, false}, 1, nil, sc)
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			a := gradeBox(lines[i].Grade, lines[i].GradePos, 1, 2)
			b := gradeBox(lines[j].Grade, lines[j].GradePos, 1, 2)
			if a.overlap(b) > 0 {
				t.Errorf("%s et %s se chevauchent à l'échelle 2", lines[i].Grade, lines[j].Grade)
			}
		}
	}
}

func TestLayoutExposesScales(t *testing.T) {
	g := Layout([]LineInput{{Points: [][2]float64{{0.5, 0.9}, {0.5, 0.1}}, Grade: "6a"}}, 1, Scales{Grade: 1.5, Badge: 0.8})[0]
	if g.GradeScale != 1.5 || g.BadgeScale != 0.8 {
		t.Errorf("échelles = %v %v", g.GradeScale, g.BadgeScale)
	}
}

// Quand tout le trait est occupé (par exemple par un long nom), la cotation se
// déporte à côté du trait plutôt que de chevaucher l'obstacle.
func TestPlaceGradesSidestepsWhenLineIsFull(t *testing.T) {
	lines := []LineView{vline(0.5, "7a+")}
	full := []box{{0.47, 0, 0.503, 1}} // nom à gauche du trait, sur toute sa hauteur
	placeGrades(lines, []bool{false}, 1, full, Scales{Grade: 1, Name: 1, Badge: 1})
	got := gradeBox("7a+", lines[0].GradePos, 1, 1)
	if got.overlap(full[0]) > 0 {
		t.Errorf("cotation sur l'obstacle : %+v", lines[0].GradePos)
	}
	if d := lines[0].GradePos.Y - 0.5; d > 1e-3 || d < -1e-3 || lines[0].GradePos.X <= 0.5 {
		t.Errorf("la cotation devrait passer à droite du trait, à mi-hauteur : %+v", lines[0].GradePos)
	}
}
