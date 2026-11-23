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
		out = append(out, Bezier{back(p1), back(c1), back(c2), back(p2)})
	}
	return out
}

// At évalue le segment au paramètre t dans [0,1].
func (b Bezier) At(t float64) Point {
	u := 1 - t
	return b.P0.mul(u * u * u).add(b.C1.mul(3 * u * u * t)).add(b.C2.mul(3 * u * t * t)).add(b.P1.mul(t * t * t))
}

// Clamp01 borne x dans [0,1].
func Clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }
