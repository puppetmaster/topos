package geom

import (
	"math"
	"testing"
)

func near1(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestPointAlongStraightLine(t *testing.T) {
	// segment droit vertical de (0.5,1) à (0.5,0)
	segs := Smooth([]Point{{0.5, 1}, {0.5, 0}})
	for _, c := range []struct{ frac, y float64 }{{0, 1}, {0.25, 0.75}, {0.5, 0.5}, {1, 0}} {
		p := PointAlong(segs, c.frac, 1)
		if !near1(p.X, 0.5, 1e-9) || !near1(p.Y, c.y, 1e-3) {
			t.Errorf("frac %.2f : %+v, want (0.5, %.2f)", c.frac, p, c.y)
		}
	}
}

func TestPointAlongUsesRealAspect(t *testing.T) {
	// L : 0.5 de large puis 0.5 de haut en coordonnées normalisées. Sur une
	// photo 2:1, la branche horizontale est 2× plus longue à l'écran : le
	// milieu visuel tombe donc sur la branche horizontale, pas au coude.
	segs := []Bezier{
		{P0: Point{0, 1}, C1: Point{1.0 / 6, 1}, C2: Point{2.0 / 6, 1}, P1: Point{0.5, 1}},
		{P0: Point{0.5, 1}, C1: Point{0.5, 5.0 / 6}, C2: Point{0.5, 4.0 / 6}, P1: Point{0.5, 0.5}},
	}
	p := PointAlong(segs, 0.5, 2)
	if !near1(p.Y, 1, 1e-9) || !near1(p.X, 0.375, 1e-3) {
		t.Errorf("milieu visuel = %+v, want (0.375, 1)", p)
	}
}

func TestPointAlongDegenerate(t *testing.T) {
	if p := PointAlong(nil, 0.5, 1); p != (Point{}) {
		t.Errorf("tracé vide : %+v", p)
	}
	pt := Point{0.3, 0.4}
	if p := PointAlong([]Bezier{{pt, pt, pt, pt}}, 0.5, 1); !near1(p.X, pt.X, 1e-12) || !near1(p.Y, pt.Y, 1e-12) {
		t.Errorf("tracé ponctuel : %+v", p)
	}
}
