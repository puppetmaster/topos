// Package schema dessine le schéma d'une falaise (model.SchemaItem) à la manière des topos des années 80 : trait fin
// et régulier, rocher laissé blanc, végétation semée d'étoiles, un symbole par forme du relief. Le dessin est un SVG
// aux proportions de la photo : le PDF, le site et l'éditeur le montrent à la place de l'image et tracent les voies
// dessus avec les mêmes coordonnées. Il ne dépend que de ses éléments : le même schéma donne toujours le même fichier.
package schema

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

// Width : largeur du dessin, en unités du SVG ; sa hauteur suit les proportions de la photo.
const Width = 1800.0

// refSize : racine de la surface du dessin pour laquelle les tailles ci-dessous sont données. Une photo en hauteur ou
// un panorama gardent ainsi des symboles de même taille apparente.
const refSize = 1540.0

const (
	ink      = "#111"
	penLine  = 2.1 // trait du dessin
	penFine  = 1.6 // barbes, hachures
	starStep = 22.5
)

type pt = geom.Point

// Options : Paper est la couleur du papier (« » : fond transparent) ; ForestOpacity l'opacité du blanc sous la
// végétation (0 : opaque), pour laisser voir la photo dessous dans l'éditeur.
type Options struct {
	Paper         string
	ForestOpacity float64
}

// canvas accumule le SVG d'un dessin.
type canvas struct {
	strings.Builder
	w, h, u float64
}

// Height renvoie la hauteur du dessin d'une photo de proportions aspect (largeur / hauteur).
func Height(aspect float64) float64 {
	if !(aspect > 0) || math.IsInf(aspect, 0) {
		aspect = 1
	}
	return Width / aspect
}

func newCanvas(aspect float64) *canvas {
	h := Height(aspect)
	return &canvas{w: Width, h: h, u: math.Sqrt(Width*h) / refSize}
}

// SVG dessine les éléments (sauf les mots, écrits avec les autres textes de la photo, voir Words) et les sentiers.
func SVG(items []model.SchemaItem, trails [][][2]float64, aspect float64, o Options) string {
	c := newCanvas(aspect)
	fmt.Fprintf(c, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s"><defs><clipPath id="schclip"><rect width="%s" height="%s"/></clipPath></defs>`,
		num(c.w), num(c.h), num(c.w), num(c.h), num(c.w), num(c.h))
	if o.Paper != "" {
		fmt.Fprintf(c, `<rect width="%s" height="%s" fill="%s"/>`, num(c.w), num(c.h), o.Paper)
	}
	fmt.Fprintf(c, `<g clip-path="url(#schclip)" fill="none" stroke="%s" stroke-linecap="round" stroke-linejoin="round">`, ink)
	c.forests(items, o)
	for _, t := range trails {
		c.trail(t)
	}
	for _, it := range items {
		c.item(it)
	}
	_, _ = c.WriteString("</g></svg>")
	return c.String()
}

func (c *canvas) item(it model.SchemaItem) {
	switch it.Kind {
	case model.SchemaCrest, model.SchemaLine:
		c.stroke(c.hand(c.curve(it.Points, false), 1), penLine, false)
	case model.SchemaLedge:
		c.ledge(it)
	case model.SchemaCorner:
		c.corner(it)
	case model.SchemaOverhang:
		c.overhang(it)
	case model.SchemaCave:
		c.cave(it)
	case model.SchemaCrack:
		c.crack(it)
	case model.SchemaBlock:
		c.block(it)
	}
}

func num(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}

func pathD(p []pt, closed bool) string {
	var b strings.Builder
	for i, q := range p {
		sep := "L"
		if i == 0 {
			sep = "M"
		}
		b.WriteString(sep + num(q.X) + " " + num(q.Y))
	}
	if closed {
		b.WriteString("Z")
	}
	return b.String()
}

func (c *canvas) path(d string, w float64) {
	if d != "" {
		fmt.Fprintf(c, `<path stroke-width="%s" d="%s"/>`, num(w*c.u), d)
	}
}

func (c *canvas) stroke(p []pt, w float64, closed bool) {
	if len(p) > 1 {
		c.path(pathD(thin(p, 2), closed), w)
	}
}

func (c *canvas) fill(p []pt) {
	fmt.Fprintf(c, `<path fill="%s" stroke="none" d="%s"/>`, ink, pathD(thin(p, 2), true))
}

// thin garde un point sur n, et le dernier.
func thin(p []pt, n int) []pt {
	out := make([]pt, 0, len(p)/n+2)
	for i := 0; i < len(p); i += n {
		out = append(out, p[i])
	}
	if len(p) > 0 && (len(p)-1)%n != 0 {
		out = append(out, p[len(p)-1])
	}
	return out
}

func dist(a, b pt) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// edge pousse hors du cadre un point posé à son bord : une forêt tracée jusqu'au bord de la photo n'y a pas de lisière.
func edge(v float64) float64 {
	const near, out = 0.012, 0.03
	switch {
	case v < near:
		return -out
	case v > 1-near:
		return 1 + out
	}
	return v
}

// curve lisse les points (Catmull-Rom, comme les tracés) et les échantillonne en unités du dessin, à pas régulier.
func (c *canvas) curve(points [][2]float64, closed bool) []pt {
	var q []pt
	for _, p := range points {
		x, y := p[0], p[1]
		if closed {
			x, y = edge(x), edge(y)
		}
		v := pt{X: x * c.w, Y: y * c.h}
		if len(q) == 0 || dist(v, q[len(q)-1]) > 0.5 {
			q = append(q, v)
		}
	}
	if closed && len(q) > 1 && dist(q[0], q[len(q)-1]) <= 0.5 {
		q = q[:len(q)-1]
	}
	if len(q) < 2 || (closed && len(q) < 3) {
		return nil
	}
	skip := 0
	if closed { // deux voisins de part et d'autre : la courbe se referme sans pli
		n := len(q)
		skip = 2
		q = append(append([]pt{q[n-2], q[n-1]}, q...), q[0], q[1], q[2%n])
	}
	segs := geom.SmoothNodes(q, nil, 1)
	if closed {
		segs = segs[skip : len(segs)-2]
	}
	return c.sample(segs)
}

// sample : points d'une suite de Bézier, tous les 2,5 unités environ.
func (c *canvas) sample(segs []geom.Bezier) []pt {
	var out []pt
	step := 2.5 * c.u
	for _, s := range segs {
		n := max(1, int(math.Ceil((dist(s.P0, s.C1)+dist(s.C1, s.C2)+dist(s.C2, s.P1))/step)))
		for k := 0; k < n; k++ {
			out = append(out, s.At(float64(k)/float64(n)))
		}
	}
	if len(segs) > 0 {
		out = append(out, segs[len(segs)-1].P1)
	}
	return out
}

// seed : un nombre propre à un trait (son premier et son dernier point), pour que sa main ne change pas quand on en
// retouche un autre.
func seed(p []pt) float64 {
	if len(p) == 0 {
		return 0
	}
	a, b := p[0], p[len(p)-1]
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "%.0f %.0f %.0f %.0f", a.X, a.Y, b.X, b.Y)
	return float64(h.Sum32()%6283) / 1000
}

// hand : léger tremblé de la plume, d'amplitude a.
func (c *canvas) hand(p []pt, a float64) []pt {
	out, o, s := make([]pt, len(p)), seed(p), 0.0
	a *= c.u
	for i, q := range p {
		if i > 0 {
			s += dist(p[i-1], q) / c.u
		}
		out[i] = pt{X: q.X + a*math.Sin(s/23+o) + a/2*math.Sin(s/7.7+2*o), Y: q.Y + a*math.Cos(s/29+o) + a/2*math.Sin(s/9.1)}
	}
	return out
}

// along appelle f tous les step unités de la ligne : point, normale (à droite du sens de tracé, y vers le bas) et
// part du chemin parcouru (0 à 1).
func (c *canvas) along(p []pt, step float64, f func(q, n pt, t float64)) {
	total := length(p)
	if total == 0 {
		return
	}
	step *= c.u
	s, next := 0.0, step/2
	for i := 1; i < len(p); i++ {
		s += dist(p[i-1], p[i])
		if s >= next {
			next += step
			f(p[i], normal(p, i), s/total)
		}
	}
}

func length(p []pt) float64 {
	s := 0.0
	for i := 1; i < len(p); i++ {
		s += dist(p[i-1], p[i])
	}
	return s
}

func normal(p []pt, i int) pt {
	a, b := p[max(0, i-3)], p[min(len(p)-1, i+3)]
	d := dist(a, b)
	if d == 0 {
		return pt{Y: 1}
	}
	return pt{X: -(b.Y - a.Y) / d, Y: (b.X - a.X) / d}
}

// noise : valeur entre 0 et 1 propre au point q.
func noise(q pt, k int) float64 {
	h := math.Sin(q.X*12.9898+q.Y*78.233+float64(k)*37.719) * 43758.5453
	return h - math.Floor(h)
}

// side : 1 ou -1, pour que le symbole tombe du même côté quel que soit le sens dans lequel on a tracé : dessous (down)
// ou à gauche ; flip le retourne.
func side(p []pt, down, flip bool) float64 {
	a, b := p[0], p[len(p)-1]
	n := pt{X: -(b.Y - a.Y), Y: b.X - a.X}
	s := 1.0
	if (down && n.Y < 0) || (!down && n.X > 0) {
		s = -1
	}
	if flip {
		s = -s
	}
	return s
}

func (c *canvas) corner(it model.SchemaItem) {
	p := c.hand(c.curve(it.Points, false), 1)
	if len(p) < 2 {
		return
	}
	c.stroke(p, penLine, false)
	k := side(p, false, it.Flip)
	var b strings.Builder
	c.along(p, 5.6, func(q, n pt, _ float64) {
		l := (10 + 3*noise(q, 1)) * c.u
		b.WriteString("M" + num(q.X) + " " + num(q.Y) + "l" + num(n.X*k*l) + " " + num((n.Y*k+0.3)*l))
	})
	c.path(b.String(), penFine)
}

func (c *canvas) overhang(it model.SchemaItem) {
	p := c.curve(it.Points, false)
	k := 1.0
	if it.Flip {
		k = -1
	}
	var b strings.Builder
	c.along(p, 6.6, func(q, _ pt, _ float64) {
		l := (11 + 5*noise(q, 1)) * c.u
		b.WriteString("M" + num(q.X) + " " + num(q.Y) + "q" + num(-2*c.u) + " " + num(k*l/2) + " " + num(-3.5*c.u) + " " + num(k*l))
	})
	c.path(b.String(), penFine)
}

func (c *canvas) ledge(it model.SchemaItem) {
	p := c.curve(it.Points, false)
	if len(p) < 2 {
		return
	}
	k, total, s := side(p, true, it.Flip), length(p), 0.0
	low := make([]pt, len(p))
	for i, q := range p {
		if i > 0 {
			s += dist(p[i-1], q)
		}
		n := normal(p, i)
		w := 11 * c.u * math.Min(1, 5*math.Min(s, total-s)/total) * k
		low[i] = pt{X: q.X + n.X*w, Y: q.Y + n.Y*w}
	}
	var b strings.Builder
	every := max(2, int(7.5*c.u/(total/float64(len(p)))))
	lean := max(1, every)
	for i := lean; i < len(p)-lean; i += every {
		a, z := low[i-lean/2], p[i+(lean+1)/2]
		b.WriteString("M" + num(a.X) + " " + num(a.Y) + "L" + num(z.X) + " " + num(z.Y))
	}
	c.path(b.String(), penFine)
	c.stroke(p, penLine*0.9, false)
	c.stroke(low, penLine*0.9, false)
}

func (c *canvas) cave(it model.SchemaItem) {
	p := c.curve(it.Points, false)
	if len(p) < 2 {
		return
	}
	a, z, total, s := p[0], p[len(p)-1], length(p), 0.0
	k := 1.0
	if it.Flip {
		k = -1
	}
	in := make([]pt, len(p))
	var b strings.Builder
	next := 0.0
	for i, q := range p {
		if i > 0 {
			s += dist(p[i-1], q)
		}
		t := s / total
		ch := pt{X: a.X + (z.X-a.X)*t, Y: a.Y + (z.Y-a.Y)*t}
		v := pt{X: ch.X - q.X, Y: ch.Y - q.Y + 14*c.u} // vers la corde : l'intérieur ; vers le bas pour un toit plat
		d := math.Max(math.Hypot(v.X, v.Y), 1e-6)
		f := math.Pow(math.Sin(math.Pi*t), 0.75)
		w := math.Min(math.Max(0.34*d, 13*c.u), 40*c.u) * f * k
		in[i] = pt{X: q.X + v.X/d*w, Y: q.Y + v.Y/d*w}
		if s >= next && f > 0.12 {
			next = s + 7.2*c.u
			l := k * 28 * c.u * f * (0.85 + 0.3*noise(q, 1))
			b.WriteString("M" + num(in[i].X) + " " + num(in[i].Y) + "l" + num(-1*c.u) + " " + num(l))
		}
	}
	c.path(b.String(), penFine)
	shape := append([]pt{}, c.hand(p, 0.6)...)
	low := c.hand(in, 0.6)
	for i := len(low) - 1; i >= 0; i-- {
		shape = append(shape, low[i])
	}
	c.fill(shape)
}

func (c *canvas) crack(it model.SchemaItem) {
	p := c.hand(c.curve(it.Points, false), 1.4)
	if len(p) < 2 {
		return
	}
	total, s := length(p), 0.0
	l, r := make([]pt, len(p)), make([]pt, len(p))
	for i, q := range p {
		if i > 0 {
			s += dist(p[i-1], q)
		}
		n := normal(p, i)
		w := 3.2 * c.u * math.Pow(math.Max(0, math.Sin(math.Pi*s/total)), 0.4)
		l[i], r[i] = pt{X: q.X + n.X*w, Y: q.Y + n.Y*w}, pt{X: q.X - n.X*w, Y: q.Y - n.Y*w}
	}
	c.stroke(l, penFine, false)
	c.stroke(r, penFine, false)
}

func (c *canvas) block(it model.SchemaItem) {
	q := make([]pt, len(it.Points))
	area := 0.0
	for i, p := range it.Points {
		q[i] = pt{X: p[0] * c.w, Y: p[1] * c.h}
	}
	for i := range q {
		j := (i + 1) % len(q)
		area += q[i].X*q[j].Y - q[j].X*q[i].Y
	}
	c.path(pathD(q, true), penLine)
	light := 1.0 // face ombrée à droite, ou à gauche
	if it.Flip {
		light = -1
	}
	var b strings.Builder
	for i := range q {
		a, z := q[i], q[(i+1)%len(q)]
		d := dist(a, z)
		if d == 0 {
			continue
		}
		n := pt{X: (z.Y - a.Y) / d, Y: -(z.X - a.X) / d} // vers l'extérieur
		if area < 0 {
			n = pt{X: -n.X, Y: -n.Y}
		}
		if n.X*light < 0.5 {
			continue
		}
		for s := 5 * c.u; s < d-2*c.u; s += 6 * c.u {
			x, y := a.X+(z.X-a.X)*s/d, a.Y+(z.Y-a.Y)*s/d
			b.WriteString("M" + num(x) + " " + num(y) + "l" + num(-13*c.u*light) + " " + num(5*c.u))
		}
	}
	c.path(b.String(), penFine)
}

// trail : un sentier, deux traits parallèles.
func (c *canvas) trail(points [][2]float64) {
	p := c.hand(c.curve(points, false), 1)
	if len(p) < 2 {
		return
	}
	l, r := make([]pt, len(p)), make([]pt, len(p))
	for i, q := range p {
		n := normal(p, i)
		w := 8 * c.u
		l[i], r[i] = pt{X: q.X + n.X*w, Y: q.Y + n.Y*w}, pt{X: q.X - n.X*w, Y: q.Y - n.Y*w}
	}
	c.stroke(l, penLine*0.9, false)
	c.stroke(r, penLine*0.9, false)
}
