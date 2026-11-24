// Package geom contient la géométrie partagée par les rendus PDF et web :
// lissage des tracés en courbes de Bézier cubiques (coordonnées normalisées).
package geom

import "math"

// Point en coordonnées normalisées (0..1, origine en haut à gauche).
type Point struct{ X, Y float64 }

// Bezier est un segment cubique P0 -> P1 avec points de contrôle C1, C2.
type Bezier struct{ P0, C1, C2, P1 Point }

func (a Point) add(b Point) Point      { return Point{a.X + b.X, a.Y + b.Y} }
func (a Point) sub(b Point) Point      { return Point{a.X - b.X, a.Y - b.Y} }
func (a Point) mul(k float64) Point    { return Point{a.X * k, a.Y * k} }
func dist(a, b Point) float64          { return math.Hypot(a.X-b.X, a.Y-b.Y) }
func (a Point) scaleX(k float64) Point { return Point{a.X * k, a.Y} }

// Smooth convertit une polyligne en spline Catmull-Rom centripète (alpha=0,5)
// exprimée en segments de Bézier cubiques. La courbe passe exactement par
// chaque point fourni. Les points consécutifs identiques sont fusionnés.
func Smooth(pts []Point) []Bezier { return SmoothAspect(pts, 1) }

// SmoothAspect est comme Smooth mais calcule les distances dans l'espace
// "pixels" (x multiplié par aspect = largeur/hauteur de l'image), ce qui évite
// les boucles dues à des photos non carrées.
func SmoothAspect(pts []Point, aspect float64) []Bezier {
	return SmoothNodes(pts, nil, aspect)
}

// merge convertit pts en espace pixels (x * aspect) et fusionne les points
// consécutifs identiques (le premier de chaque groupe est gardé). first[k] et
// last[k] sont les indices d'origine du premier et du dernier point du groupe k.
func merge(pts []Point, aspect float64) (p []Point, first, last []int) {
	for i, q := range pts {
		q = q.scaleX(aspect)
		if len(p) > 0 && dist(p[len(p)-1], q) <= 1e-9 {
			last[len(last)-1] = i
			continue
		}
		p = append(p, q)
		first = append(first, i)
		last = append(last, i)
	}
	return p, first, last
}

func normAspect(aspect float64) float64 {
	if aspect <= 0 || math.IsNaN(aspect) || math.IsInf(aspect, 0) {
		return 1
	}
	return aspect
}

// Span relie un segment lissé aux indices des points d'origine (avant fusion
// des points identiques) : le segment k va du dernier point du groupe k au
// premier du groupe k+1. Sans doublon, To == From+1.
type Span struct{ From, To int }

// Spans renvoie la correspondance segment <-> indice de point pour pts, dans
// l'ordre des segments renvoyés par SmoothNodes. Insérer un point entre les
// extrémités du segment k se fait à l'indice Spans[k].To.
func Spans(pts []Point, aspect float64) []Span {
	_, first, last := merge(pts, normAspect(aspect))
	if len(first) < 2 {
		return nil
	}
	out := make([]Span, len(first)-1)
	for k := range out {
		out[k] = Span{From: last[k], To: first[k+1]}
	}
	return out
}

// SmoothNodes est SmoothAspect avec des nœuds à poignées (voir Node). Les
// nœuds auto (absents de nodes) gardent exactement la tangente Catmull-Rom
// calculée sur les positions voisines ; les poignées imposées remplacent les
// points de contrôle correspondants. Sans nœud, le résultat est identique à
// celui de SmoothAspect d'origine.
//
// nodes est indexé par les indices d'origine de pts. Quand des points
// consécutifs identiques sont fusionnés, le groupe prend le premier nœud défini
// parmi ses indices (celui de plus petit indice) ; les autres sont ignorés. Les
// nœuds dont At est hors de pts, ou dont les valeurs ne sont pas finies, sont
// ignorés (poignée non finie : comme absente).
func SmoothNodes(pts []Point, nodes []Node, aspect float64) []Bezier {
	aspect = normAspect(aspect)
	p, first, last := merge(pts, aspect)
	n := len(p)
	if n < 2 {
		return nil
	}
	// nœud effectif de chaque point fusionné
	var ov []*Node
	if len(nodes) > 0 {
		ov = make([]*Node, n)
		byAt := make(map[int]*Node, len(nodes))
		for i := range nodes {
			if _, dup := byAt[nodes[i].At]; !dup {
				byAt[nodes[i].At] = &nodes[i]
			}
		}
		for k := 0; k < n; k++ {
			for at := first[k]; at <= last[k]; at++ {
				if nd := byAt[at]; nd != nil {
					ov[k] = nd
					break
				}
			}
		}
	}
	// handle : poignée imposée du point k, en pixels (relative), côté out ou in.
	handle := func(k int, out bool) (Point, bool) {
		if ov == nil || ov[k] == nil {
			return Point{}, false
		}
		nd := ov[k]
		h, has := nd.In, nd.HasIn
		if out {
			h, has = nd.Out, nd.HasOut
		}
		if has && (!finite(h.X) || !finite(h.Y)) {
			has = false
		}
		if has {
			return h.scaleX(aspect), true
		}
		if nd.Kind == KindCorner {
			return Point{}, true // corner sans poignée : contrôle confondu avec le nœud
		}
		return Point{}, false
	}
	back := func(b Point) Point { return b.scaleX(1 / aspect) }
	out := make([]Bezier, 0, n-1)
	for i := 0; i < n-1; i++ {
		p1, p2 := p[i], p[i+1]
		var p0, p3 Point
		if i == 0 {
			p0 = p1.mul(2).sub(p2) // réflexion aux extrémités
		} else {
			p0 = p[i-1]
		}
		if i == n-2 {
			p3 = p2.mul(2).sub(p1)
		} else {
			p3 = p[i+2]
		}
		// d_k² = distance (alpha = 0,5 => d = dist^0,5)
		d1sq, d2sq, d3sq := dist(p0, p1), dist(p1, p2), dist(p2, p3)
		d1, d2, d3 := math.Sqrt(d1sq), math.Sqrt(d2sq), math.Sqrt(d3sq)
		c1 := p2.mul(d1sq).sub(p0.mul(d2sq)).add(p1.mul(2*d1sq + 3*d1*d2 + d2sq)).mul(1 / (3 * d1 * (d1 + d2)))
		c2 := p1.mul(d3sq).sub(p3.mul(d2sq)).add(p2.mul(2*d3sq + 3*d3*d2 + d2sq)).mul(1 / (3 * d3 * (d3 + d2)))
		if h, ok := handle(i, true); ok {
			c1 = p1.add(h)
		}
		if h, ok := handle(i+1, false); ok {
			c2 = p2.add(h)
		}
		out = append(out, Bezier{back(p1), back(c1), back(c2), back(p2)})
	}
	return out
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// At évalue le segment au paramètre t dans [0,1].
func (b Bezier) At(t float64) Point {
	u := 1 - t
	return b.P0.mul(u * u * u).add(b.C1.mul(3 * u * u * t)).add(b.C2.mul(3 * u * t * t)).add(b.P1.mul(t * t * t))
}

// Clamp01 borne x dans [0,1].
func Clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }
