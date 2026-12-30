package schema

import (
	"fmt"
	"math"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
)

// zone : une zone fermée du dessin, son contour lissé et sa boîte.
type zone struct {
	p              []pt
	x0, y0, x1, y1 float64
}

func (c *canvas) zone(it model.SchemaItem) (zone, bool) {
	p := c.curve(it.Points, true)
	if len(p) < 3 {
		return zone{}, false
	}
	z := zone{p: thin(p, 3), x0: math.Inf(1), y0: math.Inf(1), x1: math.Inf(-1), y1: math.Inf(-1)}
	for _, q := range p {
		z.x0, z.y0, z.x1, z.y1 = min(z.x0, q.X), min(z.y0, q.Y), max(z.x1, q.X), max(z.y1, q.Y)
	}
	return z, true
}

func (z zone) contains(q pt) bool {
	if q.X < z.x0 || q.X > z.x1 || q.Y < z.y0 || q.Y > z.y1 {
		return false
	}
	in, j := false, len(z.p)-1
	for i := range z.p {
		a, b := z.p[i], z.p[j]
		if (a.Y > q.Y) != (b.Y > q.Y) && q.X < (b.X-a.X)*(q.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
		j = i
	}
	return in
}

// near : q est à moins de d du contour.
func (z zone) near(q pt, d float64) bool {
	if q.X < z.x0-d || q.X > z.x1+d || q.Y < z.y0-d || q.Y > z.y1+d {
		return false
	}
	for _, p := range z.p {
		if math.Abs(p.X-q.X) < d && math.Abs(p.Y-q.Y) < d && dist(p, q) < d {
			return true
		}
	}
	return false
}

// forests dessine la végétation : les zones fermées à lisière ondulée, leurs clairières, puis les étoiles. Celles-ci
// viennent d'un semis commun à tout le dessin : deux zones qui se touchent ou une lisière retouchée ne le dérangent pas.
func (c *canvas) forests(items []model.SchemaItem, o Options) {
	var woods, clear []zone
	op := ""
	if o.ForestOpacity > 0 {
		op = fmt.Sprintf(` fill-opacity="%s"`, num(o.ForestOpacity))
	}
	paper := o.Paper
	if paper == "" {
		paper = "#fff"
	}
	shape := func(p []pt) {
		fmt.Fprintf(c, `<path fill="%s"%s stroke-width="%s" d="%s"/>`, paper, op, num(penLine*c.u), pathD(thin(p, 2), true))
	}
	for _, it := range items {
		if it.Kind != model.SchemaForest {
			continue
		}
		if z, ok := c.zone(it); ok {
			woods = append(woods, z)
			shape(c.wavy(c.curve(it.Points, true)))
		}
	}
	for _, it := range items {
		if it.Kind != model.SchemaClearing {
			continue
		}
		if z, ok := c.zone(it); ok {
			clear = append(clear, z)
			p := c.curve(it.Points, true)
			if math.Abs(area(p)) > 0.05*c.w*c.h { // une falaise entourée d'arbres : leur lisière, pas le bord d'un îlot
				p = c.wavy(p)
				shape(p)
				continue
			}
			shape(c.hand(p, 1.2))
		}
	}
	if len(woods) == 0 {
		return
	}
	step, gap := starStep*c.u, 12*c.u
	var b strings.Builder
	row := 0
	for y := step / 2; y < c.h; y += step * 0.9 {
		row++
		for x := float64(row%2) * step / 2; x < c.w; x += step {
			g := pt{X: x, Y: y}
			q := pt{X: x + (noise(g, 1)-0.5)*step*0.62, Y: y + (noise(g, 2)-0.5)*step*0.62}
			if c.wooded(q, woods, clear, gap) {
				c.star(&b, q)
			}
		}
	}
	c.path(b.String(), 1.7)
}

func (c *canvas) wooded(q pt, woods, clear []zone, gap float64) bool {
	in := false
	for _, z := range woods {
		if z.near(q, gap) {
			return false
		}
		in = in || z.contains(q)
	}
	if !in {
		return false
	}
	for _, z := range clear {
		if z.contains(q) || z.near(q, gap) {
			return false
		}
	}
	return true
}

func (c *canvas) star(b *strings.Builder, q pt) {
	n, o := 3, noise(q, 3)*math.Pi
	if noise(q, 4) > 0.75 {
		n = 4
	}
	for k := 0; k < n; k++ {
		a := o + float64(k)*math.Pi/3 + (noise(q, 5+k)-0.5)*0.4
		r1, r2 := (5+3.5*noise(q, 10+k))*c.u, (4+4*noise(q, 20+k))*c.u
		x, y := q.X-r1*math.Cos(a), q.Y-r1*math.Sin(a)
		b.WriteString("M" + num(x) + " " + num(y) + "l" + num((r1+r2)*math.Cos(a)) + " " + num((r1+r2)*math.Sin(a)))
	}
}

// wavy : la lisière, de petites bosses irrégulières.
func (c *canvas) wavy(p []pt) []pt {
	out, o, s := make([]pt, len(p)), seed(p), 0.0
	area := 0.0
	for i, q := range p {
		z := p[(i+1)%len(p)]
		area += q.X*z.Y - z.X*q.Y
	}
	k := 1.0 // les bosses vont vers l'extérieur
	if area > 0 {
		k = -1
	}
	for i, q := range p {
		if i > 0 {
			s += dist(p[i-1], q) / c.u
		}
		n := normal(p, i)
		t := s + 16*math.Sin(s/61+o)
		w := (5.5*math.Abs(math.Sin(t/13+o)) + 2.5*math.Sin(t/37) - 3) * c.u * k
		out[i] = pt{X: q.X + n.X*w, Y: q.Y + n.Y*w}
	}
	return out
}

// Woods : la végétation d'un schéma, pour savoir où une voie en sort.
type Woods struct {
	c            *canvas
	woods, clear []zone
}

// NewWoods renvoie la végétation du schéma d'une photo de proportions aspect (nil s'il n'y en a pas).
func NewWoods(items []model.SchemaItem, aspect float64) *Woods {
	w := &Woods{c: newCanvas(aspect)}
	for _, it := range items {
		if it.Kind != model.SchemaForest && it.Kind != model.SchemaClearing {
			continue
		}
		if z, ok := w.c.zone(it); ok {
			if it.Kind == model.SchemaForest {
				w.woods = append(w.woods, z)
			} else {
				w.clear = append(w.clear, z)
			}
		}
	}
	if len(w.woods) == 0 {
		return nil
	}
	return w
}

// Contains indique si le point p (coordonnées de la photo) est dans la végétation.
func (w *Woods) Contains(p [2]float64) bool {
	q := pt{X: p[0] * w.c.w, Y: p[1] * w.c.h}
	return w.c.wooded(q, w.woods, w.clear, 0)
}

// footReach : une voie dont le pied est à moins de cette part de la hauteur de la végétation part d'elle (du sentier,
// souvent) ; plus loin, la végétation qu'elle traverse est celle d'une vire.
const footReach = 0.08

// Foot : là où la ligne points sort de la végétation qui cache son pied : le nombre de points à laisser avant (k) et le
// nouveau pied, juste sous la lisière. ok faux si elle n'en part pas, ou n'en sort pas.
func (w *Woods) Foot(points [][2]float64) (k int, foot [2]float64, ok bool) {
	if w == nil {
		return 0, foot, false
	}
	step, before, in := 4*w.c.u, 0.0, false
	var last [2]float64
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		d := math.Hypot((b[0]-a[0])*w.c.w, (b[1]-a[1])*w.c.h)
		n := max(1, int(math.Ceil(d/step)))
		for j := 0; j < n; j++ {
			t := float64(j) / float64(n)
			q := [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
			switch now := w.Contains(q); {
			case now && !in:
				in, last = true, q
			case !now && in: // sortie : le pied reste un peu dans la végétation
				t = math.Max(0, t-20*w.c.u/math.Max(d, 1e-6))
				q = [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
				if !w.Contains(q) {
					q = last
				}
				return i, q, true
			case now:
				last = q
			default:
				if before += d / float64(n); before > footReach*w.c.h {
					return 0, foot, false
				}
			}
		}
	}
	return 0, foot, false
}
