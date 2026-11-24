package geom

import "math"

// OffsetStep est l'espacement approximatif (fraction de la largeur de la photo)
// des points de OffsetAlong : assez fin pour qu'un texte suive la courbe.
const OffsetStep = 0.008

// OffsetAlong renvoie un tronçon de courbe parallèle au tracé lissé segs,
// échantillonné en polyligne, en coordonnées normalisées.
//
// center est la fraction (0..1) de la longueur du tracé au centre du tronçon,
// textLen sa longueur et offset l'écart perpendiculaire à la courbe ; ces deux
// longueurs sont des fractions de la largeur de la photo. offset > 0 place le
// tronçon à gauche du tracé quand on le parcourt dans son sens (du pied au
// sommet), offset < 0 à droite. aspect = largeur/hauteur de la photo : les
// distances sont mesurées dans l'espace réel de l'image, pas dans l'espace
// normalisé (anisotrope).
//
// Le tronçon est borné aux extrémités du tracé (un texte plus long que le
// tracé est donc tronqué : à l'appelant de réduire sa taille). Il est vide si
// le tracé est dégénéré.
func OffsetAlong(segs []Bezier, aspect, center, offset, textLen float64) []Point {
	if len(segs) == 0 || textLen <= 0 {
		return nil
	}
	if aspect <= 0 {
		aspect = 1
	}
	const steps = 48
	// échantillonnage dense, en unités « largeur de photo » (x, y/aspect)
	real := func(p Point) Point { return Point{p.X, p.Y / aspect} }
	pts := make([]Point, 0, len(segs)*steps+1)
	pts = append(pts, real(segs[0].P0))
	for _, s := range segs {
		for i := 1; i <= steps; i++ {
			pts = append(pts, real(s.At(float64(i)/steps)))
		}
	}
	n := len(pts)
	cum := make([]float64, n)
	for i := 1; i < n; i++ {
		cum[i] = cum[i-1] + dist(pts[i-1], pts[i])
	}
	total := cum[n-1]
	if total < 1e-9 {
		return nil
	}
	// tangente unitaire à chaque sommet (différences centrées)
	tan := make([]Point, n)
	for i := range pts {
		a, b := pts[max(i-1, 0)], pts[min(i+1, n-1)]
		d := b.sub(a)
		if l := math.Hypot(d.X, d.Y); l > 0 {
			d = d.mul(1 / l)
		}
		tan[i] = d
	}
	s0 := Clamp01(center)*total - textLen/2
	s1 := s0 + textLen
	s0, s1 = math.Max(s0, 0), math.Min(s1, total)
	if s1-s0 < 1e-9 {
		return nil
	}
	count := max(int(math.Ceil((s1-s0)/OffsetStep)), 2)
	out := make([]Point, 0, count+1)
	i := 1
	for k := 0; k <= count; k++ {
		s := s0 + (s1-s0)*float64(k)/float64(count)
		for i < n-1 && cum[i] < s {
			i++
		}
		seg := cum[i] - cum[i-1]
		t := 0.0
		if seg > 0 {
			t = (s - cum[i-1]) / seg
		}
		p := pts[i-1].add(pts[i].sub(pts[i-1]).mul(t))
		d := tan[i-1].add(tan[i].sub(tan[i-1]).mul(t))
		if l := math.Hypot(d.X, d.Y); l > 0 {
			d = d.mul(1 / l)
		}
		// gauche de (dx, dy) quand y descend : (dy, -dx)
		p = p.add(Point{d.Y, -d.X}.mul(offset))
		out = append(out, Point{p.X, p.Y * aspect})
	}
	return out
}

// Length renvoie la longueur du tracé lissé en fraction de la largeur de la
// photo (aspect = largeur/hauteur).
func Length(segs []Bezier, aspect float64) float64 {
	if aspect <= 0 {
		aspect = 1
	}
	const steps = 48
	var total float64
	for _, s := range segs {
		prev := s.P0
		for i := 1; i <= steps; i++ {
			q := s.At(float64(i) / steps)
			total += math.Hypot(q.X-prev.X, (q.Y-prev.Y)/aspect)
			prev = q
		}
	}
	return total
}
