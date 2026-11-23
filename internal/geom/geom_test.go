package geom

import (
	"math"
	"testing"
)

func near(a, b Point) bool { return math.Abs(a.X-b.X) < 1e-9 && math.Abs(a.Y-b.Y) < 1e-9 }

func TestSmoothPassesThroughPoints(t *testing.T) {
	in := []Point{{0.1, 0.95}, {0.13, 0.6}, {0.3, 0.4}, {0.28, 0.2}, {0.5, 0.05}}
	for _, aspect := range []float64{1, 1.55} {
		segs := SmoothAspect(in, aspect)
		if len(segs) != len(in)-1 {
			t.Fatalf("segments = %d, attendu %d", len(segs), len(in)-1)
		}
		if !near(segs[0].P0, in[0]) {
			t.Errorf("début %v != %v", segs[0].P0, in[0])
		}
		for i, s := range segs {
			if !near(s.P0, in[i]) || !near(s.P1, in[i+1]) {
				t.Errorf("segment %d ne passe pas par les points d'entrée : %+v", i, s)
			}
			if i > 0 && !near(segs[i-1].P1, s.P0) {
				t.Errorf("segments %d/%d discontinus", i-1, i)
			}
		}
		if !near(segs[len(segs)-1].At(1), in[len(in)-1]) {
			t.Error("la fin ne passe pas par le dernier point")
		}
	}
}

func TestSmoothDegenerate(t *testing.T) {
	if Smooth(nil) != nil || Smooth([]Point{{0, 0}}) != nil || Smooth([]Point{{0, 0}, {0, 0}}) != nil {
		t.Error("moins de deux points distincts doit donner nil")
	}
	segs := Smooth([]Point{{0, 0}, {0, 0}, {1, 1}})
	if len(segs) != 1 || !near(segs[0].P1, Point{1, 1}) {
		t.Errorf("doublons non fusionnés : %+v", segs)
	}
	for _, s := range Smooth([]Point{{0, 0}, {0.5, 0.5}}) {
		if math.IsNaN(s.C1.X) || math.IsNaN(s.C2.Y) {
			t.Error("NaN")
		}
	}
}
