package geom

import (
	"math"
	"testing"
)

// voie13 : tracé réel de 33 points (Les Enfants rois, photo de 4638 x 2982 px).
var voie13 = []Point{{0.3933, 0.985}, {0.3938, 0.9668}, {0.3934, 0.9334}, {0.3958, 0.9082}, {0.393, 0.8895}, {0.3981, 0.8683}, {0.4031, 0.8563}, {0.4054, 0.8413}, {0.4006, 0.8157}, {0.3953, 0.8048}, {0.3938, 0.7901}, {0.3927, 0.7711}, {0.394, 0.7487}, {0.3972, 0.7167}, {0.4009, 0.6974}, {0.4054, 0.6785}, {0.4098, 0.66}, {0.4113, 0.6507}, {0.4156, 0.6357}, {0.4186, 0.6206}, {0.4219, 0.6063}, {0.4261, 0.5872}, {0.4308, 0.5812}, {0.432, 0.5713}, {0.4248, 0.5651}, {0.4236, 0.5547}, {0.4246, 0.541}, {0.4271, 0.5281}, {0.4296, 0.5143}, {0.4295, 0.5016}, {0.4303, 0.4829}, {0.4304, 0.4662}, {0.4307, 0.4531}}

const w13, h13 = 4638.0, 2982.0

// courbe effective échantillonnée finement, en pixels (mesure indépendante de Simplify)
func denseCurve(pts []Point, nodes []Node, w, h float64) []Point {
	var out []Point
	for _, b := range SmoothNodes(pts, nodes, w/h) {
		for i := 0; i <= 160; i++ {
			q := b.At(float64(i) / 160)
			out = append(out, Point{q.X * w, q.Y * h})
		}
	}
	return out
}

// écart de Hausdorff par force brute (distance à la polyligne), dans les deux sens
func bruteHausdorff(a, b []Point) float64 {
	one := func(a, b []Point) float64 {
		worst := 0.0
		for _, p := range a {
			best := math.Inf(1)
			for i := 0; i+1 < len(b); i++ {
				if d := segDist(p, b[i], b[i+1]); d < best {
					best = d
				}
			}
			if len(b) == 1 {
				best = dist(p, b[0])
			}
			worst = math.Max(worst, best)
		}
		return worst
	}
	return math.Max(one(a, b), one(b, a))
}

func checkSimplified(t *testing.T, name string, pts []Point, nodes []Node, must []int, w, h, tol float64) SimplifyResult {
	t.Helper()
	r := Simplify(pts, nodes, must, w, h, tol)
	if len(r.Points) > len(pts) {
		t.Errorf("%s : %d points > %d d'origine", name, len(r.Points), len(pts))
	}
	for i, p := range r.Points {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || p.X != round4(p.X) || p.Y != round4(p.Y) {
			if r.Points[i] != pts[min(i, len(pts)-1)] { // identité : valeurs d'origine
				t.Errorf("%s : point %d non arrondi/NaN : %v", name, i, p)
			}
		}
	}
	if r.Points[0] != pts[0] || r.Points[len(r.Points)-1] != pts[len(pts)-1] {
		t.Errorf("%s : extrémités modifiées", name)
	}
	for _, m := range must {
		if m < 0 || m >= len(pts) {
			continue
		}
		ni, ok := r.Index[m]
		if !ok || r.Points[ni] != pts[m] {
			t.Errorf("%s : point obligatoire %d perdu ou déplacé (%v)", name, m, ok)
		}
	}
	for _, nd := range r.Nodes {
		if nd.At < 0 || nd.At >= len(r.Points) {
			t.Errorf("%s : nœud hors des points : %d", name, nd.At)
		}
		for _, v := range []Point{nd.In, nd.Out} {
			if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.Abs(v.X) > 1 || math.Abs(v.Y) > 1 {
				t.Errorf("%s : poignée invalide %v", name, v)
			}
		}
		if nd.Kind != KindCorner && nd.At != 0 && nd.At != len(r.Points)-1 && (!nd.HasIn || !nd.HasOut) {
			t.Errorf("%s : nœud lisse %d sans ses deux poignées", name, nd.At)
		}
	}
	// mesure indépendante, brute, sur la courbe réellement rendue
	got := bruteHausdorff(denseCurve(pts, nodes, w, h), denseCurve(r.Points, r.Nodes, w, h))
	if got > tol+1e-6 {
		t.Errorf("%s : écart mesuré %.3f px > tolérance %.3f (annoncé %.3f)", name, got, tol, r.MaxErr)
	}
	if r.MaxErr > tol+1e-6 {
		t.Errorf("%s : MaxErr annoncé %.3f > tolérance %.3f", name, r.MaxErr, tol)
	}
	// l'écart annoncé ne sous-estime pas l'écart mesuré de plus de la finesse d'échantillonnage
	if got > r.MaxErr+0.5 {
		t.Errorf("%s : écart annoncé %.3f très inférieur au mesuré %.3f", name, r.MaxErr, got)
	}
	return r
}

func TestSimplifyRealRoute(t *testing.T) {
	prev := len(voie13) + 1
	tols := []float64{0.5, 1, 2, 3, 6, 12, 25}
	if testing.Short() {
		tols = []float64{1, 6, 25} // -short : sous-ensemble ; la CI complète garde toute la série
	}
	for _, tol := range tols {
		r := checkSimplified(t, "voie 13", voie13, nil, nil, w13, h13, tol)
		t.Logf("tolérance %5.1f px : %d -> %d points, écart max %.2f", tol, len(voie13), len(r.Points), r.MaxErr)
		if len(r.Points) > prev {
			t.Errorf("plus de points à tolérance %v (%d) qu'à la précédente (%d)", tol, len(r.Points), prev)
		}
		prev = len(r.Points)
	}
	if r := Simplify(voie13, nil, nil, w13, h13, 6); len(r.Points) >= 20 {
		t.Errorf("tolérance 6 px : %d points (simplification insuffisante)", len(r.Points))
	}
}

func TestSimplifyMustKeep(t *testing.T) {
	must := []int{10, 20, 25}
	nodes := []Node{{At: 15, Kind: KindCorner, In: Point{-0.003, 0.002}, Out: Point{0.004, -0.001}, HasIn: true, HasOut: true}, {At: 5, Kind: KindCorner}}
	r := checkSimplified(t, "relais et angles", voie13, nodes, must, w13, h13, 8)
	for _, at := range []int{15, 5} {
		found := false
		for _, p := range r.Points {
			found = found || p == voie13[at]
		}
		if !found {
			t.Errorf("point d'angle %d perdu", at)
		}
	}
	corners := 0
	for _, nd := range r.Nodes {
		if nd.Kind == KindCorner {
			corners++
		}
	}
	if corners < 2 {
		t.Errorf("les nœuds corner n'ont pas été conservés (%d corner)", corners)
	}
}

func TestSimplifyDegenerate(t *testing.T) {
	// 2 points, 1 point, vide : inchangés
	for _, pts := range [][]Point{{{0.1, 0.1}}, {{0.1, 0.1}, {0.5, 0.5}}} {
		r := Simplify(pts, nil, nil, 1000, 800, 3)
		if len(r.Points) != len(pts) {
			t.Errorf("%d points -> %d", len(pts), len(r.Points))
		}
	}
	if r := Simplify(nil, nil, nil, 1000, 800, 3); len(r.Points) != 0 {
		t.Error("vide")
	}
	// tous confondus
	same := []Point{{0.3, 0.3}, {0.3, 0.3}, {0.3, 0.3}, {0.3, 0.3}}
	if r := Simplify(same, nil, nil, 1000, 800, 3); len(r.Points) > 4 {
		t.Errorf("points confondus : %d", len(r.Points))
	}
	// tracé droit de 12 points : 2 points suffisent
	var line []Point
	for i := 0; i < 12; i++ {
		line = append(line, Point{round4(0.1 + 0.05*float64(i)), round4(0.9 - 0.06*float64(i))})
	}
	r := checkSimplified(t, "droit", line, nil, nil, 1000, 800, 1)
	if len(r.Points) != 2 {
		t.Errorf("droite : %d points au lieu de 2", len(r.Points))
	}
	// doublons consécutifs, dont deux relais confondus
	dup := []Point{{0.1, 0.9}, {0.1, 0.9}, {0.2, 0.7}, {0.3, 0.5}, {0.3, 0.5}, {0.35, 0.3}, {0.4, 0.2}, {0.4, 0.2}}
	r = checkSimplified(t, "doublons", dup, nil, []int{3, 4}, 1000, 800, 2)
	if r.Index[3] == r.Index[4] {
		t.Errorf("deux relais confondus fusionnés : %v", r.Index)
	}
	// boucle (huit) : pas de NaN, écart tenu
	var loop []Point
	for i := 0; i <= 40; i++ {
		a := float64(i) / 40 * 2 * math.Pi
		loop = append(loop, Point{round4(0.5 + 0.2*math.Sin(a)), round4(0.5 + 0.15*math.Sin(2*a))})
	}
	huitTols := []float64{1, 4, 15}
	if testing.Short() {
		huitTols = []float64{4}
	}
	for _, tol := range huitTols {
		checkSimplified(t, "huit", loop, nil, nil, 1000, 800, tol)
	}
	// spirale serrée
	var sp []Point
	for i := 0; i <= 60; i++ {
		a := float64(i) / 60 * 6 * math.Pi
		rad := 0.02 + 0.2*float64(i)/60
		sp = append(sp, Point{round4(0.5 + rad*math.Cos(a)), round4(0.5 + rad*math.Sin(a))})
	}
	checkSimplified(t, "spirale", sp, nil, nil, 1200, 900, 3)
	// valeurs non finies : inchangé, sans panique
	bad := []Point{{0, 0}, {math.NaN(), 0.2}, {0.5, 0.5}}
	if r := Simplify(bad, nil, nil, 100, 100, 3); len(r.Points) != 3 {
		t.Error("NaN")
	}
}

func TestSimplifyCost(t *testing.T) {
	// 4000 points bruités : doit rester rapide et tenir la tolérance annoncée
	var pts []Point
	for i := 0; i < 4000; i++ {
		f := float64(i) / 4000
		pts = append(pts, Point{round4(0.1 + 0.8*f + 0.01*math.Sin(f*80)), round4(0.95 - 0.9*f + 0.01*math.Cos(f*53))})
	}
	r := Simplify(pts, nil, []int{100, 2000}, 4638, 2982, 2)
	if len(r.Points) > len(pts) || r.MaxErr > 2+1e-6 {
		t.Errorf("%d points, écart %.3f", len(r.Points), r.MaxErr)
	}
}

func TestSimplifyScribble(t *testing.T) {
	// 5000 points en marche aléatoire (pire cas : rien n'est lisse) : coût borné, tolérance annoncée tenue
	x, y, seed := 0.5, 0.5, uint32(12345)
	rnd := func() float64 { seed = seed*1664525 + 1013904223; return float64(seed>>8)/float64(1<<24) - 0.5 }
	n, tols := 5000, []float64{0.3, 2, 40}
	if testing.Short() {
		n, tols = 1000, []float64{2} // -short : la CI complète garde le pire cas
	}
	var pts []Point
	for i := 0; i < n; i++ {
		x = math.Min(0.99, math.Max(0.01, x+0.02*rnd()))
		y = math.Min(0.99, math.Max(0.01, y+0.02*rnd()))
		pts = append(pts, Point{round4(x), round4(y)})
	}
	for _, tol := range tols {
		r := Simplify(pts, nil, nil, 4638, 2982, tol)
		if len(r.Points) > len(pts) || r.MaxErr > tol+1e-6 {
			t.Errorf("tol %v : %d points, écart %.3f", tol, len(r.Points), r.MaxErr)
		}
	}
}
