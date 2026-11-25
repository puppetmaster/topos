package main

import (
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
)

func pt(x, y float64) geom.Point { return geom.Point{X: x, Y: y} }

// Un tracé droit à 5 points alignés se réduit à moins de points, extrémités conservées,
// écart mesuré sous la tolérance.
func TestRunSimplifiesStraightLine(t *testing.T) {
	in := input{W: 3000, H: 2000, Tol: 2, Routes: []inRoute{{
		ID:     "1",
		Points: [][2]float64{{0.5, 0.9}, {0.5, 0.7}, {0.5, 0.5}, {0.5, 0.3}, {0.5, 0.1}},
		Must:   []int{4},
	}}}
	out := run(in)
	if len(out) != 1 {
		t.Fatalf("1 tracé attendu, %d obtenus", len(out))
	}
	r := out[0]
	if len(r.Points) < 2 || len(r.Points) >= 5 {
		t.Fatalf("points après simplification : %d (2 à 4 attendus)", len(r.Points))
	}
	if r.Points[0] != [2]float64{0.5, 0.9} || r.Points[len(r.Points)-1] != [2]float64{0.5, 0.1} {
		t.Errorf("extrémités modifiées : %v", r.Points)
	}
	if r.MaxErr > in.Tol {
		t.Errorf("écart %.2f px > tolérance %.1f", r.MaxErr, in.Tol)
	}
}

func TestAligned(t *testing.T) {
	if !aligned(pt(0, 0.1), pt(0, -0.2), 3000, 2000) {
		t.Error("poignées opposées : alignées attendu")
	}
	if aligned(pt(0.1, 0), pt(0, -0.2), 3000, 2000) {
		t.Error("poignées perpendiculaires : non alignées attendu")
	}
}
