package render

import (
	"math"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

// Pointes des tracés fléchés (model.AnnotHeads). Leur taille suit l'épaisseur du trait (AnnotLineW), jamais celle
// de la photo ; le trait est raccourci pour finir sous la pointe, qui suit la direction réelle de la courbe.

// HeadGeom : une pointe dessinée (coordonnées normalisées de la photo). Fill : polygones pleins, à la couleur du
// trait ; Open : polyligne tracée à l'épaisseur du trait, bouts ronds (chevron).
type HeadGeom struct {
	Fill [][][2]float64
	Open [][2]float64
}

// AnnotLineW : épaisseur nominale du trait d'un tracé, en fraction de la largeur de la photo (celle du site :
// 4 px sur une vue de 1000, linkup 5,2, sentier 3,5), avant le facteur de taille.
func AnnotLineW(style string) float64 {
	switch style {
	case model.StyleLink:
		return 0.0052
	case model.StyleTrail, "":
		return 0.0035
	}
	return 0.004
}

// headShape : forme d'une pointe dans son repère (unités : épaisseur du trait ; x vers l'arrière depuis la
// pointe, y sur la normale), sa longueur et le raccourci du trait (le bout rond du trait reste caché sous la pointe).
type headShape struct {
	fill [][][2]float64
	open [][2]float64
	len  float64
	trim float64
}

// quadPts : courbe du second degré de a à b (contrôle c), échantillonnée (a exclu).
func quadPts(a, c, b [2]float64, n int) [][2]float64 {
	var out [][2]float64
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		out = append(out, [2]float64{u*u*a[0] + 2*u*t*c[0] + t*t*b[0], u*u*a[1] + 2*u*t*c[1] + t*t*b[1]})
	}
	return out
}

// roundPoly : polygone aux coins arrondis (rayon r), arcs échantillonnés.
func roundPoly(p [][2]float64, r float64) [][2]float64 {
	var out [][2]float64
	n := len(p)
	for i := range p {
		a, b, c := p[(i+n-1)%n], p[i], p[(i+1)%n]
		u1 := [2]float64{a[0] - b[0], a[1] - b[1]}
		u2 := [2]float64{c[0] - b[0], c[1] - b[1]}
		l1, l2 := math.Hypot(u1[0], u1[1]), math.Hypot(u2[0], u2[1])
		if l1 == 0 || l2 == 0 {
			out = append(out, b)
			continue
		}
		u1 = [2]float64{u1[0] / l1, u1[1] / l1}
		u2 = [2]float64{u2[0] / l2, u2[1] / l2}
		half := math.Acos(math.Max(-1, math.Min(1, u1[0]*u2[0]+u1[1]*u2[1]))) / 2
		d := math.Min(r/math.Tan(half), math.Min(l1, l2)/2) // recul des points de tangence
		s := [2]float64{b[0] + u1[0]*d, b[1] + u1[1]*d}
		e := [2]float64{b[0] + u2[0]*d, b[1] + u2[1]*d}
		out = append(out, s)
		out = append(out, quadPts(s, b, e, 4)...)
	}
	return out
}

func shapeOf(head string) headShape {
	switch head {
	case model.HeadTriangle:
		L, B := 3.2, 1.6
		return headShape{fill: [][][2]float64{{{0, 0}, {L, B}, {L, -B}}}, len: L, trim: 0.7 * L}
	case model.HeadChevron, model.HeadDot:
		L, B := 3.0, 2.2
		return headShape{open: [][2]float64{{L, B}, {0, 0}, {L, -B}}, len: L, trim: 0.6}
	case model.HeadRound:
		L, B := 3.6, 2.0
		p := roundPoly([][2]float64{{0, 0}, {L, B}, {L, -B}}, 0.45)
		x0 := math.Inf(1)
		for _, q := range p {
			x0 = math.Min(x0, q[0])
		}
		for i := range p { // l'arrondi recule le sommet : la forme est avancée jusqu'au bout du tracé
			p[i][0] -= x0
		}
		return headShape{fill: [][][2]float64{p}, len: L, trim: 0.6 * L}
	case model.HeadHarpoon:
		L, B := 3.8, 2.1
		return headShape{fill: [][][2]float64{{{0, 0}, {L, B}, {0.72 * L, 0}}}, len: L, trim: 0.5}
	case model.HeadConcave:
		L, B := 4.0, 2.0
		tip, l, r, m := [2]float64{0, 0}, [2]float64{L, B}, [2]float64{L, -B}, [2]float64{0.8 * L, 0}
		p := [][2]float64{tip}
		p = append(p, quadPts(tip, [2]float64{0.45 * L, 0.3 * B}, l, 8)...)
		p = append(p, m, r)
		p = append(p, quadPts(r, [2]float64{0.45 * L, -0.3 * B}, tip, 8)...)
		return headShape{fill: [][][2]float64{p[:len(p)-1]}, len: L, trim: 2.6}
	}
	// effilée (défaut) : triangle à base creusée
	L, B := 4.0, 1.8
	return headShape{fill: [][][2]float64{{{0, 0}, {L, B}, {0.7 * L, 0}, {L, -B}}}, len: L, trim: 2.4}
}

// trimEnd raccourcit segs de d (fraction de la largeur) à la fin ; renvoie aussi le point situé à la distance back
// de la fin (direction de la pointe). Un tracé trop court est gardé tel quel.
func trimEnd(segs []geom.Bezier, d, back, aspect float64) ([]geom.Bezier, geom.Point) {
	const steps = 64
	type smp struct {
		seg int
		t   float64
		p   geom.Point
	}
	var pts []smp
	last := len(segs) - 1
	pts = append(pts, smp{last, 1, segs[last].P1})
	for i := last; i >= 0; i-- {
		for k := steps - 1; k >= 0; k-- {
			t := float64(k) / steps
			pts = append(pts, smp{i, t, segs[i].At(t)})
		}
	}
	dist := func(a, b geom.Point) float64 { return math.Hypot(a.X-b.X, (a.Y-b.Y)/aspect) }
	at := func(target float64) (smp, bool) {
		acc := 0.0
		for i := 1; i < len(pts); i++ {
			s := dist(pts[i-1].p, pts[i].p)
			if acc+s >= target {
				f := 0.0
				if s > 0 {
					f = (target - acc) / s
				}
				q := pts[i]
				t0 := pts[i-1].t
				if pts[i-1].seg != q.seg {
					t0 = 1
				}
				return smp{q.seg, t0 + (q.t-t0)*f, segs[q.seg].At(t0 + (q.t-t0)*f)}, true
			}
			acc += s
		}
		return pts[len(pts)-1], false
	}
	b, _ := at(back)
	c, ok := at(d)
	if !ok || d <= 0 {
		return segs, b.p
	}
	out := append([]geom.Bezier(nil), segs[:c.seg]...)
	if c.t > 1e-6 {
		out = append(out, split(segs[c.seg], c.t))
	}
	if len(out) == 0 {
		return segs, b.p
	}
	return out, b.p
}

// split : la partie [0, t] du segment b (de Casteljau).
func split(b geom.Bezier, t float64) geom.Bezier {
	lerp := func(a, c geom.Point) geom.Point { return geom.Point{X: a.X + (c.X-a.X)*t, Y: a.Y + (c.Y-a.Y)*t} }
	p01, p12, p23 := lerp(b.P0, b.C1), lerp(b.C1, b.C2), lerp(b.C2, b.P1)
	p012, p123 := lerp(p01, p12), lerp(p12, p23)
	return geom.Bezier{P0: b.P0, C1: p01, C2: p012, P1: lerp(p012, p123)}
}

func reverseSegs(segs []geom.Bezier) []geom.Bezier {
	out := make([]geom.Bezier, len(segs))
	for i, s := range segs {
		out[len(segs)-1-i] = reverse(s)
	}
	return out
}

// placeHead pose la forme s à la pointe tip, orientée de from vers tip, à l'échelle w (fraction de la largeur).
func placeHead(s headShape, tip, from geom.Point, w, aspect float64) *HeadGeom {
	dx, dy := (tip.X-from.X)*aspect, tip.Y-from.Y // pixels de hauteur
	l := math.Hypot(dx, dy)
	if l < 1e-12 {
		return nil
	}
	ux, uy := dx/l, dy/l
	k := w * aspect // une épaisseur, en unités de hauteur
	pt := func(q [2]float64) [2]float64 {
		x := tip.X*aspect - ux*q[0]*k - uy*q[1]*k
		y := tip.Y - uy*q[0]*k + ux*q[1]*k
		return [2]float64{x / aspect, y}
	}
	h := &HeadGeom{}
	for _, poly := range s.fill {
		var p [][2]float64
		for _, q := range poly {
			p = append(p, pt(q))
		}
		h.Fill = append(h.Fill, p)
	}
	for _, q := range s.open {
		h.Open = append(h.Open, pt(q))
	}
	return h
}

// arrowHeads calcule les pointes du tracé g (style fléché, pointe head) et raccourcit ses segments en
// conséquence ; un rond plein marque le départ d'une pointe « point » (sauf double flèche).
func arrowHeads(g *AnnotGeom, head string, aspect float64) {
	w := AnnotLineW(g.Style) * g.Size
	g.LineW, g.Head = w, head
	s := shapeOf(head)
	if total := geom.Length(g.Segs, aspect); total < (s.len+s.trim)*w*1.5 {
		s.trim = 0 // tracé minuscule : pas de raccourci
	}
	segs, from := trimEnd(g.Segs, s.trim*w, s.len*w, aspect)
	if h := placeHead(s, g.Segs[len(g.Segs)-1].P1, from, w, aspect); h != nil {
		g.Heads = append(g.Heads, *h)
	}
	if g.Style == model.StyleBoth {
		rev, from0 := trimEnd(reverseSegs(segs), s.trim*w, s.len*w, aspect)
		if h := placeHead(s, g.Segs[0].P0, from0, w, aspect); h != nil {
			g.Heads = append(g.Heads, *h)
		}
		segs = reverseSegs(rev)
	} else if head == model.HeadDot {
		p := g.Segs[0].P0
		g.Dot = &[2]float64{p.X, p.Y}
	}
	g.Segs = segs
}
