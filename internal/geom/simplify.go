package geom

import (
	"math"
	"sort"
)

// SimplifyResult est le résultat de Simplify : un tracé à moins de points, avec
// des nœuds à poignées explicites qui reproduisent la courbe d'origine à la
// tolérance près.
type SimplifyResult struct {
	// Points : nouveaux points (coordonnées normalisées, 4 décimales).
	Points []Point
	// Nodes : un nœud par point utile (smooth ou corner), poignées explicites
	// (décalages relatifs normalisés, 4 décimales). Node.At indexe Points.
	Nodes []Node
	// Index : indice d'origine d'un point obligatoire (relais) -> indice dans Points.
	Index map[int]int
	// MaxErr : écart maximal mesuré, en pixels de la photo, entre la courbe
	// d'origine et la courbe du résultat (distance de Hausdorff dans les deux
	// sens, mesurée par échantillonnage dense, arrondi à 4 décimales compris).
	MaxErr float64
}

const (
	simplifyStep    = 0.4   // pas d'échantillonnage des courbes, en pixels
	simplifyMaxSamp = 60000 // échantillons au plus pour tout le tracé (le pas grossit au besoin)
	simplifyBudget  = 3.0e7 // travail d'ajustement borné (échantillons x niveaux de récursion)
	simplifySmooth  = 0.04  // sinus de l'écart d'alignement toléré pour écrire un nœud « smooth »
	simplifyTurn    = 0.9 * math.Pi
)

var simplifyFactors = [...]float64{0.9, 0.6, 0.35, 0.2}

func round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

func dot(a, b Point) float64 { return a.X*b.X + a.Y*b.Y }

func unit(a Point) (Point, bool) {
	l := math.Hypot(a.X, a.Y)
	if !(l > 1e-12) {
		return Point{}, false
	}
	return Point{a.X / l, a.Y / l}, true
}

func bezPx(b Bezier, w, h float64) Bezier {
	f := func(p Point) Point { return Point{p.X * w, p.Y * h} }
	return Bezier{f(b.P0), f(b.C1), f(b.C2), f(b.P1)}
}

func ctrlLen(b Bezier) float64 { return dist(b.P0, b.C1) + dist(b.C1, b.C2) + dist(b.C2, b.P1) }

// appendSamples ajoute à out les points de b (pixels) espacés d'environ step,
// sans le premier point (déjà présent) sauf si out est vide.
func appendSamples(out []Point, b Bezier, step float64) []Point {
	n := int(math.Ceil(ctrlLen(b) / step))
	if n < 2 {
		n = 2
	}
	if n > 6000 {
		n = 6000
	}
	if len(out) == 0 {
		out = append(out, b.P0)
	}
	for i := 1; i <= n; i++ {
		out = append(out, b.At(float64(i)/float64(n)))
	}
	return out
}

// ---- mesure de l'écart ----

type polyGrid struct {
	c     float64
	cells map[[2]int32][]int32
	pts   []Point
}

func newPolyGrid(pts []Point, c float64) *polyGrid {
	g := &polyGrid{c: c, cells: make(map[[2]int32][]int32, len(pts)), pts: pts}
	cell := func(v float64) int32 { return int32(math.Floor(v / c)) }
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		x0, x1 := cell(math.Min(a.X, b.X)), cell(math.Max(a.X, b.X))
		y0, y1 := cell(math.Min(a.Y, b.Y)), cell(math.Max(a.Y, b.Y))
		if x1-x0 > 200 || y1-y0 > 200 { // segment anormalement long : ne devrait pas arriver
			x1, y1 = x0+200, y0+200
		}
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				g.cells[[2]int32{x, y}] = append(g.cells[[2]int32{x, y}], int32(i))
			}
		}
	}
	return g
}

func segDist(p, a, b Point) float64 { return math.Sqrt(segDist2(p, a, b)) }

func segDist2(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l))
	}
	qx, qy := p.X-(a.X+t*dx), p.Y-(a.Y+t*dy)
	return qx*qx + qy*qy
}

// near renvoie la distance de p à la polyligne si elle dépasse worst (et est <= c) ; si elle
// est <= worst elle ne peut pas faire monter l'écart maximal : worst est alors renvoyé tel quel
// (la recherche s'arrête dès qu'un segment assez proche est trouvé). +Inf si > c.
func (g *polyGrid) near(p Point, worst float64) float64 {
	cx, cy := int32(math.Floor(p.X/g.c)), int32(math.Floor(p.Y/g.c))
	w2, best := worst*worst, math.Inf(1)
	for x := cx - 1; x <= cx+1; x++ {
		for y := cy - 1; y <= cy+1; y++ {
			for _, i := range g.cells[[2]int32{x, y}] {
				d := segDist2(p, g.pts[i], g.pts[i+1])
				if d <= w2 {
					return worst
				}
				if d < best {
					best = d
				}
			}
		}
	}
	if best > g.c*g.c {
		return math.Inf(1)
	}
	return math.Sqrt(best)
}

// deviation : écart de Hausdorff (dans les deux sens) entre deux polylignes ;
// +Inf dès qu'il dépasse la taille de cellule c = max(tol, 0,5).
func deviation(a, b []Point, tol float64) float64 {
	c := math.Max(tol, 0.5)
	worst := 0.0
	for _, pair := range [2][2][]Point{{a, b}, {b, a}} {
		g := newPolyGrid(pair[1], c)
		for _, p := range pair[0] {
			if d := g.near(p, worst); d > worst {
				worst = d
				if math.IsInf(d, 1) {
					return d
				}
			}
		}
	}
	return worst
}

// ---- ajustement de courbes (Schneider, Graphics Gems I) ----

type simp struct {
	w, h, tol float64
	budget    float64
}

func (s *simp) bezierOK(b Bezier) bool {
	// poignées dans [-1, 1] en normalisé
	for _, c := range [2]Point{b.C1.sub(b.P0), b.C2.sub(b.P1)} {
		if math.Abs(c.X)/s.w > 1 || math.Abs(c.Y)/s.h > 1 || !finite(c.X) || !finite(c.Y) {
			return false
		}
	}
	// pas de boucle : la tangente ne tourne jamais de presque un demi-tour
	prev, have, turn := Point{}, false, 0.0
	for i := 0; i <= 24; i++ {
		t := float64(i) / 24
		u := 1 - t
		d := b.C1.sub(b.P0).mul(u * u).add(b.C2.sub(b.C1).mul(2 * u * t)).add(b.P1.sub(b.C2).mul(t * t))
		d, ok := unit(d)
		if !ok {
			continue
		}
		if have {
			turn += math.Abs(math.Atan2(prev.X*d.Y-prev.Y*d.X, dot(prev, d)))
		}
		prev, have = d, true
	}
	return turn <= simplifyTurn
}

func chordParams(d []Point) []float64 {
	u := make([]float64, len(d))
	for i := 1; i < len(d); i++ {
		u[i] = u[i-1] + dist(d[i], d[i-1])
	}
	tot := u[len(u)-1]
	if !(tot > 0) {
		for i := range u {
			u[i] = float64(i) / float64(len(u)-1)
		}
		return u
	}
	for i := range u {
		u[i] /= tot
	}
	return u
}

func bern(t float64) (b0, b1, b2, b3 float64) {
	u := 1 - t
	return u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t
}

func genBezier(d []Point, u []float64, t1, t2 Point) Bezier {
	last := len(d) - 1
	var c00, c01, c11, x0, x1 float64
	for i, p := range d {
		b0, b1, b2, b3 := bern(u[i])
		a1, a2 := t1.mul(b1), t2.mul(b2)
		c00 += dot(a1, a1)
		c01 += dot(a1, a2)
		c11 += dot(a2, a2)
		tmp := p.sub(d[0].mul(b0 + b1)).sub(d[last].mul(b2 + b3))
		x0 += dot(a1, tmp)
		x1 += dot(a2, tmp)
	}
	det := c00*c11 - c01*c01
	var al, ar float64
	if math.Abs(det) > 1e-12 {
		al, ar = (x0*c11-x1*c01)/det, (c00*x1-c01*x0)/det
	}
	seg := dist(d[0], d[last])
	if !(al >= 1e-6*seg) || !(ar >= 1e-6*seg) || !finite(al) || !finite(ar) {
		al, ar = seg/3, seg/3
	}
	return Bezier{d[0], d[0].add(t1.mul(al)), d[last].add(t2.mul(ar)), d[last]}
}

// maxSqErr : plus grand carré d'écart (aux paramètres u) et indice de l'échantillon concerné.
func maxSqErr(d []Point, b Bezier, u []float64) (float64, int) {
	worst, at := 0.0, len(d)/2
	for i := 1; i < len(d)-1; i++ {
		q := b.At(u[i]).sub(d[i])
		if e := dot(q, q); e > worst {
			worst, at = e, i
		}
	}
	return worst, at
}

// reparam : un pas de Newton-Raphson sur chaque paramètre.
func reparam(d []Point, u []float64, b Bezier) []float64 {
	out := make([]float64, len(u))
	for i, p := range d {
		t := u[i]
		uu := 1 - t
		pt := b.At(t)
		d1 := b.C1.sub(b.P0).mul(uu * uu).add(b.C2.sub(b.C1).mul(2 * uu * t)).add(b.P1.sub(b.C2).mul(t * t)).mul(3)
		d2 := b.C2.sub(b.C1.mul(2)).add(b.P0).mul(uu).add(b.P1.sub(b.C2.mul(2)).add(b.C1).mul(t)).mul(6)
		diff := pt.sub(p)
		num := dot(diff, d1)
		den := dot(d1, d1) + dot(diff, d2)
		if math.Abs(den) < 1e-12 {
			out[i] = t
			continue
		}
		out[i] = math.Max(0, math.Min(1, t-num/den))
	}
	// les paramètres doivent rester croissants
	for i := 1; i < len(out); i++ {
		if out[i] < out[i-1] {
			out[i] = out[i-1]
		}
	}
	return out
}

func centerTangent(d []Point, c int) Point {
	k := 3
	if c < k {
		k = c
	}
	if len(d)-1-c < k {
		k = len(d) - 1 - c
	}
	if k < 1 {
		k = 1
	}
	t, ok := unit(d[c-k].sub(d[c+k]))
	if !ok {
		t, _ = unit(d[c-1].sub(d[c+1]))
	}
	return t
}

// fit ajuste d par des Bézier cubiques d'extrémités exactes ; t1 : tangente de départ (vers
// l'avant), t2 : tangente d'arrivée (vers l'arrière). nil si le budget de travail est épuisé.
func (s *simp) fit(d []Point, t1, t2 Point, tol float64, depth int) []Bezier {
	m := len(d)
	s.budget -= float64(m)
	if s.budget < 0 || depth > 400 {
		return nil
	}
	if m == 2 {
		dd := dist(d[0], d[1]) / 3
		return []Bezier{{d[0], d[0].add(t1.mul(dd)), d[1].add(t2.mul(dd)), d[1]}}
	}
	u := chordParams(d)
	b := genBezier(d, u, t1, t2)
	e, sp := maxSqErr(d, b, u)
	ok := s.bezierOK(b)
	if ok && e <= tol*tol {
		return []Bezier{b}
	}
	if ok && e <= 16*tol*tol {
		for i := 0; i < 4; i++ {
			u = reparam(d, u, b)
			b = genBezier(d, u, t1, t2)
			e, sp = maxSqErr(d, b, u)
			ok = s.bezierOK(b)
			if ok && e <= tol*tol {
				return []Bezier{b}
			}
			if !ok {
				break
			}
		}
	}
	if sp <= 0 || sp >= m-1 {
		sp = m / 2
	}
	tc := centerTangent(d, sp)
	left := s.fit(d[:sp+1], t1, tc, tol, depth+1)
	if left == nil {
		return nil
	}
	right := s.fit(d[sp:], tc.mul(-1), t2, tol, depth+1)
	if right == nil {
		return nil
	}
	return append(left, right...)
}

// ---- sommets ----

// vtx : un sommet du résultat avec ses poignées (normalisées, arrondies).
type vtx struct {
	P             Point
	In, Out       Point
	HasIn, HasOut bool
	corner        bool  // nœud corner d'origine : reste corner
	must          []int // indices d'origine (points obligatoires) de ce sommet
}

// vertsOf convertit une chaîne de Bézier (pixels) en sommets arrondis à 4 décimales ;
// les deux extrémités reçoivent les coordonnées exactes a et b.
func (s *simp) vertsOf(chain []Bezier, a, b Point) []vtx {
	vs := make([]vtx, len(chain)+1)
	for i, c := range chain {
		vs[i].P = Point{round4(c.P0.X / s.w), round4(c.P0.Y / s.h)}
		o := c.C1.sub(c.P0)
		vs[i].Out, vs[i].HasOut = Point{round4(o.X / s.w), round4(o.Y / s.h)}, true
		in := c.C2.sub(c.P1)
		vs[i+1].In, vs[i+1].HasIn = Point{round4(in.X / s.w), round4(in.Y / s.h)}, true
	}
	last := len(chain)
	vs[last].P = Point{round4(chain[last-1].P1.X / s.w), round4(chain[last-1].P1.Y / s.h)}
	vs[0].P, vs[last].P = a, b
	return vs
}

// curveOf : la courbe (pixels) que le rendu tracera pour ces sommets, échantillonnée.
func (s *simp) curveOf(vs []vtx, step float64) []Point {
	pts := make([]Point, len(vs))
	nodes := make([]Node, len(vs))
	for i, v := range vs {
		pts[i] = v.P
		nodes[i] = Node{At: i, Kind: KindSmooth, In: v.In, Out: v.Out, HasIn: v.HasIn, HasOut: v.HasOut}
	}
	var out []Point
	for _, b := range SmoothNodes(pts, nodes, s.w/s.h) {
		out = appendSamples(out, bezPx(b, s.w, s.h), step)
	}
	return out
}

// Simplify remplace un tracé par une courbe équivalente à moins de points (ajustement de
// Bézier de type Schneider sur la courbe effective échantillonnée en pixels).
//
//   - pts, nodes : le tracé (coordonnées normalisées, nœuds comme SmoothNodes) ;
//   - must : indices de points obligatoires (relais) : conservés exactement ; les extrémités
//     et les nœuds corner le sont toujours ;
//   - w, h : dimensions de la photo en pixels ; tol : écart maximal admis, en pixels.
//
// Le résultat ne contient jamais plus de points que pts, et l'écart mesuré (MaxErr, arrondi
// à 4 décimales compris) est <= tol dès que l'arrondi le permet : sinon la portion concernée
// reste telle quelle. Moins de 3 points distincts : tracé renvoyé inchangé.
func Simplify(pts []Point, nodes []Node, must []int, w, h, tol float64) SimplifyResult {
	identity := func() SimplifyResult {
		r := SimplifyResult{Points: append([]Point(nil), pts...), Nodes: append([]Node(nil), nodes...), Index: map[int]int{}}
		for _, m := range must {
			if m >= 0 && m < len(pts) {
				r.Index[m] = m
			}
		}
		return r
	}
	if !(w > 0 && h > 0) || !finite(w) || !finite(h) || !finite(tol) || len(pts) < 3 {
		return identity()
	}
	for _, p := range pts {
		if !finite(p.X) || !finite(p.Y) {
			return identity()
		}
	}
	tol = math.Max(tol, 0.05)
	aspect := w / h
	p, first, last := merge(pts, aspect)
	n := len(p)
	if n < 3 {
		return identity()
	}
	eff := SmoothNodes(pts, nodes, aspect)
	if len(eff) != n-1 {
		return identity()
	}
	pxEff := make([]Bezier, len(eff))
	total := 0.0
	for i, b := range eff {
		pxEff[i] = bezPx(b, w, h)
		total += ctrlLen(pxEff[i])
	}
	step := simplifyStep
	if total/step > simplifyMaxSamp {
		step = total / simplifyMaxSamp
	}

	// nœud effectif de chaque groupe de points confondus : le premier défini, comme SmoothNodes
	byAt := map[int]*Node{}
	for i := range nodes {
		if _, dup := byAt[nodes[i].At]; !dup {
			byAt[nodes[i].At] = &nodes[i]
		}
	}
	ov := make([]*Node, n)
	grp := make([]int, len(pts))
	for k := 0; k < n; k++ {
		for at := first[k]; at <= last[k]; at++ {
			grp[at] = k
			if ov[k] == nil {
				ov[k] = byAt[at]
			}
		}
	}
	mark := make([]bool, n)
	mark[0], mark[n-1] = true, true
	mustIdx := make([][]int, n)
	for _, m := range must {
		if m < 0 || m >= len(pts) {
			continue
		}
		g := grp[m]
		mark[g] = true
		dup := false
		for _, x := range mustIdx[g] {
			dup = dup || x == m
		}
		if !dup {
			mustIdx[g] = append(mustIdx[g], m)
		}
	}
	for k := range ov {
		if ov[k] != nil && ov[k].Kind == KindCorner {
			mark[k] = true
		}
	}
	var knots []int
	for k, m := range mark {
		if m {
			knots = append(knots, k)
		}
	}

	sp := &simp{w: w, h: h, tol: tol, budget: simplifyBudget}
	exact := func(g int) Point { return pts[first[g]] }
	var all []vtx
	maxErr := 0.0
	for si := 0; si+1 < len(knots); si++ {
		ka, kb := knots[si], knots[si+1]
		chain := pxEff[ka:kb]
		a, b := exact(ka), exact(kb)
		var A []Point
		for _, c := range chain {
			A = appendSamples(A, c, step)
		}
		// candidat de repli : la portion d'origine, poignées figées
		vs := sp.vertsOf(chain, a, b)
		dev := deviation(A, sp.curveOf(vs, step), tol)
		if kb-ka > 1 {
			t1, ok1 := unit(chain[0].C1.sub(chain[0].P0))
			if !ok1 {
				t1, _ = unit(A[min(3, len(A)-1)].sub(A[0]))
			}
			lc := chain[len(chain)-1]
			t2, ok2 := unit(lc.C2.sub(lc.P1))
			if !ok2 {
				t2, _ = unit(A[max(len(A)-4, 0)].sub(A[len(A)-1]))
			}
			for _, f := range simplifyFactors {
				fitted := sp.fit(A, t1, t2, tol*f, 0)
				if fitted == nil {
					break
				}
				if len(fitted) >= kb-ka {
					continue // pas de gain : plus fin ne fera pas mieux
				}
				cand := sp.vertsOf(fitted, a, b)
				if d := deviation(A, sp.curveOf(cand, step), tol); d <= tol {
					vs, dev = cand, d
					break
				}
			}
		}
		if math.IsInf(dev, 1) { // repli lui-même hors de la cellule de mesure : écart réel inconnu, > tol
			dev = tol * 1.0001
		}
		maxErr = math.Max(maxErr, dev)
		vs[0].corner = ov[ka] != nil && ov[ka].Kind == KindCorner
		vs[len(vs)-1].corner = ov[kb] != nil && ov[kb].Kind == KindCorner
		vs[0].must, vs[len(vs)-1].must = mustIdx[ka], mustIdx[kb]
		if len(all) == 0 {
			all = append(all, vs...)
			continue
		}
		all[len(all)-1].Out, all[len(all)-1].HasOut = vs[0].Out, vs[0].HasOut
		all = append(all, vs[1:]...)
	}

	// sortie : un point (ou plusieurs, pour des relais confondus) par sommet, un nœud explicite chacun
	res := SimplifyResult{Index: map[int]int{}, MaxErr: round4(maxErr)}
	for _, v := range all {
		at := len(res.Points)
		count := max(1, len(v.must))
		for j := 0; j < count; j++ {
			res.Points = append(res.Points, v.P)
		}
		sort.Ints(v.must)
		for j, m := range v.must {
			res.Index[m] = at + j
		}
		res.Nodes = append(res.Nodes, sp.nodeOf(v, at))
	}
	return res
}

// nodeOf écrit le nœud d'un sommet : corner si imposé, ou si les poignées ne sont pas alignées
// et opposées (ou nulles) ; smooth sinon. Une poignée nulle d'un corner est omise.
func (s *simp) nodeOf(v vtx, at int) Node {
	nd := Node{At: at, Kind: KindCorner, In: v.In, Out: v.Out, HasIn: v.HasIn, HasOut: v.HasOut}
	zero := func(p Point) bool { return math.Hypot(p.X*s.w, p.Y*s.h) < 1e-9 }
	if !v.corner {
		pi, po := Point{v.In.X * s.w, v.In.Y * s.h}, Point{v.Out.X * s.w, v.Out.Y * s.h}
		li, lo := math.Hypot(pi.X, pi.Y), math.Hypot(po.X, po.Y)
		switch {
		case v.HasIn && v.HasOut && li > 0 && lo > 0:
			if dot(pi, po) < 0 && math.Abs(pi.X*po.Y-pi.Y*po.X)/(li*lo) <= simplifySmooth {
				nd.Kind = KindSmooth
			}
		case !v.HasIn && v.HasOut && lo > 0, !v.HasOut && v.HasIn && li > 0: // extrémités
			nd.Kind = KindSmooth
		}
	}
	if nd.Kind == KindCorner {
		if nd.HasIn && zero(nd.In) {
			nd.HasIn, nd.In = false, Point{}
		}
		if nd.HasOut && zero(nd.Out) {
			nd.HasOut, nd.Out = false, Point{}
		}
	}
	return nd
}
