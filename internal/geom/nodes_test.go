package geom

import (
	"math"
	"testing"
)

// refSmooth est l'ancienne implémentation de SmoothAspect (avant les nœuds),
// gardée telle quelle pour vérifier que SmoothNodes sans nœud est identique bit à bit.
func refSmooth(pts []Point, aspect float64) []Bezier {
	if aspect <= 0 {
		aspect = 1
	}
	var p []Point
	for _, q := range pts {
		q = q.scaleX(aspect)
		if len(p) == 0 || dist(p[len(p)-1], q) > 1e-9 {
			p = append(p, q)
		}
	}
	n := len(p)
	if n < 2 {
		return nil
	}
	back := func(b Point) Point { return b.scaleX(1 / aspect) }
	out := make([]Bezier, 0, n-1)
	for i := 0; i < n-1; i++ {
		p1, p2 := p[i], p[i+1]
		var p0, p3 Point
		if i == 0 {
			p0 = p1.mul(2).sub(p2)
		} else {
			p0 = p[i-1]
		}
		if i == n-2 {
			p3 = p2.mul(2).sub(p1)
		} else {
			p3 = p[i+2]
		}
		d1sq, d2sq, d3sq := dist(p0, p1), dist(p1, p2), dist(p2, p3)
		d1, d2, d3 := math.Sqrt(d1sq), math.Sqrt(d2sq), math.Sqrt(d3sq)
		c1 := p2.mul(d1sq).sub(p0.mul(d2sq)).add(p1.mul(2*d1sq + 3*d1*d2 + d2sq)).mul(1 / (3 * d1 * (d1 + d2)))
		c2 := p1.mul(d3sq).sub(p3.mul(d2sq)).add(p2.mul(2*d3sq + 3*d3*d2 + d2sq)).mul(1 / (3 * d3 * (d3 + d2)))
		out = append(out, Bezier{back(p1), back(c1), back(c2), back(p2)})
	}
	return out
}

func sameBeziers(a, b []Bezier) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSmoothNodesSansNoeudIdentique(t *testing.T) {
	pts := []Point{{0.12, 0.95}, {0.13, 0.6}, {0.13, 0.6}, {0.3, 0.4}, {0.28, 0.2}, {0.5, 0.05}}
	for _, aspect := range []float64{0, 1, 1.55, 0.66} {
		for _, nodes := range [][]Node{nil, {}} {
			if !sameBeziers(SmoothNodes(pts, nodes, aspect), refSmooth(pts, aspect)) {
				t.Errorf("aspect %v : SmoothNodes sans nœud diffère de l'ancien lissage", aspect)
			}
		}
		if !sameBeziers(SmoothAspect(pts, aspect), refSmooth(pts, aspect)) {
			t.Errorf("aspect %v : SmoothAspect diffère", aspect)
		}
	}
}

func TestSmoothNodes(t *testing.T) {
	pts := []Point{{0.1, 0.9}, {0.3, 0.6}, {0.2, 0.3}, {0.4, 0.1}}
	ref := refSmooth(pts, 1.5)
	tests := []struct {
		name  string
		nodes []Node
		check func(t *testing.T, got []Bezier)
	}{
		{"nœud auto autre : tangente des voisins inchangée", []Node{{At: 2, Kind: KindSmooth, In: Point{0, 0.05}, Out: Point{0, -0.05}, HasIn: true, HasOut: true}},
			func(t *testing.T, got []Bezier) {
				if got[0].C1 != ref[0].C1 || got[2].C2 != ref[2].C2 || got[1].C1 != ref[1].C1 {
					t.Error("les contrôles des nœuds auto ont changé")
				}
				if got[1].C2 == ref[1].C2 || got[2].C1 == ref[2].C1 {
					t.Error("les poignées imposées n'ont pas été appliquées")
				}
			}},
		{"poignées relatives, pixels", []Node{{At: 1, Kind: KindCorner, In: Point{-0.02, 0}, Out: Point{0.04, 0.01}, HasIn: true, HasOut: true}},
			func(t *testing.T, got []Bezier) {
				want := Point{0.3 + 0.04, 0.6 + 0.01}
				if !near(got[1].C1, want) {
					t.Errorf("out = %v, attendu %v", got[1].C1, want)
				}
				if !near(got[0].C2, Point{0.3 - 0.02, 0.6}) {
					t.Errorf("in = %v", got[0].C2)
				}
			}},
		{"corner sans poignée : contrôle sur le nœud", []Node{{At: 1, Kind: KindCorner}},
			func(t *testing.T, got []Bezier) {
				if got[0].C2 != got[0].P1 || got[1].C1 != got[1].P0 {
					t.Errorf("contrôles %v %v, attendus confondus avec %v", got[0].C2, got[1].C1, got[0].P1)
				}
			}},
		{"deux corner voisins sans poignée : segment droit", []Node{{At: 1, Kind: KindCorner}, {At: 2, Kind: KindCorner}},
			func(t *testing.T, got []Bezier) {
				s := got[1]
				if s.C1 != s.P0 || s.C2 != s.P1 {
					t.Errorf("segment non droit : %+v", s)
				}
			}},
		{"premier : in ignoré, out utilisé", []Node{{At: 0, Kind: KindSmooth, In: Point{9, 9}, Out: Point{0.05, -0.05}, HasIn: true, HasOut: true}},
			func(t *testing.T, got []Bezier) {
				if !near(got[0].C1, Point{0.15, 0.85}) {
					t.Errorf("C1 = %v", got[0].C1)
				}
			}},
		{"dernier : in utilisé", []Node{{At: 3, Kind: KindSmooth, In: Point{-0.05, 0.05}, HasIn: true}},
			func(t *testing.T, got []Bezier) {
				if !near(got[2].C2, Point{0.35, 0.15}) {
					t.Errorf("C2 = %v", got[2].C2)
				}
			}},
		{"smooth sans poignée : retombe sur l'auto", []Node{{At: 1, Kind: KindSmooth}},
			func(t *testing.T, got []Bezier) {
				if !sameBeziers(got, ref) {
					t.Error("différent de l'auto")
				}
			}},
		{"indice hors points, doublon, NaN : ignorés", []Node{{At: 9, Kind: KindCorner}, {At: -1, Kind: KindCorner},
			{At: 1, Kind: KindCorner, Out: Point{math.NaN(), 0}, HasOut: true, In: Point{math.Inf(1), 0}, HasIn: true}},
			func(t *testing.T, got []Bezier) {
				for _, s := range got {
					for _, p := range []Point{s.P0, s.C1, s.C2, s.P1} {
						if !finite(p.X) || !finite(p.Y) {
							t.Fatalf("non fini : %+v", s)
						}
					}
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { tt.check(t, SmoothNodes(pts, tt.nodes, 1.5)) })
	}
}

func TestSmoothNodesFusion(t *testing.T) {
	// indices d'origine : 0 1 2 3 4 ; les points 1 et 2 sont identiques
	pts := []Point{{0.1, 0.9}, {0.3, 0.6}, {0.3, 0.6}, {0.2, 0.3}, {0.4, 0.1}}
	h := func(at int, v float64) Node {
		return Node{At: at, Kind: KindCorner, In: Point{0, v}, Out: Point{0, -v}, HasIn: true, HasOut: true}
	}
	// nœud sur le second doublon seulement : il s'applique au point fusionné
	g := SmoothNodes(pts, []Node{h(2, 0.07)}, 1)
	if len(g) != 3 || !near(g[1].C1, Point{0.3, 0.6 - 0.07}) || !near(g[0].C2, Point{0.3, 0.6 + 0.07}) {
		t.Errorf("nœud du second doublon : %+v", g)
	}
	// nœuds sur les deux : le plus petit indice gagne
	g = SmoothNodes(pts, []Node{h(2, 0.2), h(1, 0.07)}, 1)
	if !near(g[1].C1, Point{0.3, 0.6 - 0.07}) {
		t.Errorf("le plus petit indice devait gagner : %+v", g[1])
	}
	sp := Spans(pts, 1)
	want := []Span{{2, 3}, {3, 4}}
	if len(sp) != 3 {
		t.Fatalf("spans = %v", sp)
	}
	sp = Spans(pts, 1)
	if sp[0] != (Span{0, 1}) || sp[1] != want[0] || sp[2] != want[1] {
		t.Errorf("spans = %v", sp)
	}
	if Spans([]Point{{0.1, 0.1}, {0.1, 0.1}}, 1) != nil {
		t.Error("tracé dégénéré : spans attendus nil")
	}
}

func TestRobustesse(t *testing.T) {
	pts := []Point{{0.2, 0.9}, {0.5, 0.5}, {0.2, 0.9}, {0.5, 0.5}, {0.8, 0.1}} // boucles
	cases := map[string][]Node{
		"corner sans poignée": {{At: 0, Kind: KindCorner}, {At: 1, Kind: KindCorner}, {At: 2, Kind: KindCorner}, {At: 3, Kind: KindCorner}, {At: 4, Kind: KindCorner}},
		"poignées longues": {{At: 1, Kind: KindCorner, In: Point{1, -1}, Out: Point{-1, 1}, HasIn: true, HasOut: true},
			{At: 3, Kind: KindSymmetric, In: Point{-1, 1}, Out: Point{1, -1}, HasIn: true, HasOut: true}},
		"poignées nulles explicites": {{At: 1, Kind: KindSmooth, HasIn: true, HasOut: true}},
	}
	for name, nodes := range cases {
		for _, aspect := range []float64{0.5, 1, 2} {
			segs := SmoothNodes(pts, nodes, aspect)
			for _, s := range segs {
				for _, p := range []Point{s.P0, s.C1, s.C2, s.P1} {
					if !finite(p.X) || !finite(p.Y) {
						t.Fatalf("%s : contrôle non fini %+v", name, s)
					}
				}
			}
			if l := Length(segs, aspect); !finite(l) || l <= 0 {
				t.Errorf("%s : Length = %v", name, l)
			}
			for _, f := range []float64{0, 0.3, 0.5, 1} {
				if p := PointAlong(segs, f, aspect); !finite(p.X) || !finite(p.Y) {
					t.Errorf("%s : PointAlong(%v) = %v", name, f, p)
				}
			}
			for _, off := range []float64{-0.02, 0, 0.02} {
				for _, p := range OffsetAlong(segs, aspect, 0.5, off, 0.2) {
					if !finite(p.X) || !finite(p.Y) {
						t.Errorf("%s : OffsetAlong non fini %v", name, p)
					}
				}
			}
		}
	}
	// tracé entièrement dégénéré : pas de segment, pas de panique
	if s := SmoothNodes([]Point{{0.5, 0.5}, {0.5, 0.5}}, []Node{{At: 0, Kind: KindCorner}}, 1); s != nil {
		t.Errorf("dégénéré : %v", s)
	}
	// corner sans poignée des deux côtés d'un segment : courbe de longueur nulle impossible, mais PointAlong sur segment plat
	flat := []Bezier{{P0: Point{0.5, 0.5}, C1: Point{0.5, 0.5}, C2: Point{0.5, 0.5}, P1: Point{0.5, 0.5}}}
	if p := PointAlong(flat, 0.5, 1.3); !finite(p.X) {
		t.Error("PointAlong sur segment nul")
	}
	if OffsetAlong(flat, 1.3, 0.5, 0.01, 0.1) != nil {
		t.Error("OffsetAlong sur segment nul attendu nil")
	}
	if l := Length(flat, 1.3); l > 1e-9 {
		t.Errorf("Length = %v", l)
	}
}
