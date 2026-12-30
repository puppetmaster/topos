package schema

import (
	"image"
	"math"
	"slices"

	"github.com/puppetmaster/topos/internal/model"
)

// Propose dégrossit un schéma d'après la photo : la végétation (et les îlots de rocher qu'elle entoure) et la crête
// sur le ciel. routes : les tracés des voies, qui passent sur le rocher et apprennent sa couleur. Le résultat est une
// ébauche à corriger ; vide si rien ne se distingue.
func Propose(img image.Image, routes [][][2]float64) []model.SchemaItem {
	b := img.Bounds()
	if b.Dx() < 40 || b.Dy() < 40 {
		return nil
	}
	const long = 360 // grand côté de l'image étudiée
	k := math.Min(1, long/float64(max(b.Dx(), b.Dy())))
	w, h := max(8, int(float64(b.Dx())*k)), max(8, int(float64(b.Dy())*k))
	px := shrink(img, w, h)
	sky := findSky(px, w, h)
	veg := findWoods(px, sky, w, h, routes)
	if veg == nil {
		return nil
	}
	var out []model.SchemaItem
	total := float64(w * h)
	for _, l := range loops(veg) {
		if math.Abs(area(l.p)) < 0.006*total {
			continue
		}
		kind := model.SchemaForest
		if l.hole {
			kind = model.SchemaClearing
		}
		if pts := simplify(l.p, 0.9, w, h, true); len(pts) >= 3 {
			out = append(out, model.SchemaItem{Kind: kind, Points: pts})
		}
	}
	// les zones avant leurs clairières, les grandes d'abord
	slices.SortStableFunc(out, func(a, b model.SchemaItem) int {
		if a.Kind != b.Kind {
			if a.Kind == model.SchemaForest {
				return -1
			}
			return 1
		}
		return 0
	})
	return append(out, crests(sky, veg, w, h)...)
}

// grid : une image d'un canal.
type grid struct {
	w, h int
	v    []float64
}

func newGrid(w, h int) *grid { return &grid{w, h, make([]float64, w*h)} }

func (g *grid) at(x, y int) float64 {
	return g.v[min(max(y, 0), g.h-1)*g.w+min(max(x, 0), g.w-1)]
}

// shrink : couleurs moyennes, en luminance et deux écarts de couleur (rouge moins vert, jaune moins bleu).
func shrink(img image.Image, w, h int) [3]*grid {
	b := img.Bounds()
	out := [3]*grid{newGrid(w, h), newGrid(w, h), newGrid(w, h)}
	for y := range h {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			var r, g, bl, n float64
			for j := y0; j < max(y1, y0+1); j++ {
				for i := x0; i < max(x1, x0+1); i++ {
					R, G, B, _ := img.At(i, j).RGBA()
					r, g, bl, n = r+float64(R), g+float64(G), bl+float64(B), n+65535
				}
			}
			r, g, bl = r/n, g/n, bl/n
			i := y*w + x
			out[0].v[i], out[1].v[i], out[2].v[i] = 0.299*r+0.587*g+0.114*bl, r-g, (r+g)/2-bl
		}
	}
	for i := range out {
		out[i] = blur(out[i], 1.3)
	}
	return out
}

func blur(g *grid, s float64) *grid {
	r := int(math.Ceil(3 * s))
	k, sum := make([]float64, 2*r+1), 0.0
	for i := range k {
		d := float64(i - r)
		k[i] = math.Exp(-d * d / (2 * s * s))
		sum += k[i]
	}
	a, b := newGrid(g.w, g.h), newGrid(g.w, g.h)
	for y := range g.h {
		for x := range g.w {
			v := 0.0
			for i := range k {
				v += k[i] * g.at(x+i-r, y)
			}
			a.v[y*g.w+x] = v / sum
		}
	}
	for y := range g.h {
		for x := range g.w {
			v := 0.0
			for i := range k {
				v += k[i] * a.at(x, y+i-r)
			}
			b.v[y*g.w+x] = v / sum
		}
	}
	return b
}

// findSky : le bleu ou le blanc uni relié au bord haut (1 : ciel).
func findSky(px [3]*grid, w, h int) *grid {
	s := newGrid(w, h)
	is := func(i int) bool {
		l, rg, yb := px[0].v[i], px[1].v[i], px[2].v[i]
		return l > 0.88 || (yb < -0.05 && l > 0.42) || (l > 0.78 && math.Abs(rg) < 0.05 && math.Abs(yb) < 0.05) // bleu, blanc ou nuage
	}
	calm := func(i int) bool { // uni : la roche bleutée a du grain
		x, y := i%w, i/w
		return math.Abs(px[0].at(x+2, y)-px[0].at(x-2, y))+math.Abs(px[0].at(x, y+2)-px[0].at(x, y-2)) < 0.09
	}
	var st []int
	for x := range w {
		if is(x) && calm(x) {
			s.v[x] = 1
			st = append(st, x)
		}
	}
	if len(st) < w/12 {
		return newGrid(w, h)
	}
	spread(s, st, func(i int) bool { return is(i) && calm(i) })
	// nuages : leur contour (dessin, bord gris) referme la zone ; ce que le ciel entoure est du ciel
	r := max(1, max(w, h)/90)
	s = morph(morph(s, r, math.Max), r, math.Min)
	fillHoles(s)
	n := 0
	for _, v := range s.v {
		n += int(v)
	}
	if n > w*h*7/10 { // tout serait ciel : image blanche, dessin
		return newGrid(w, h)
	}
	return s
}

// fillHoles marque les zones à 0 qui ne touchent pas le bord de l'image.
func fillHoles(g *grid) {
	out := newGrid(g.w, g.h)
	var st []int
	for i, v := range g.v {
		if x, y := i%g.w, i/g.w; v == 0 && (x == 0 || y == 0 || x == g.w-1 || y == g.h-1) {
			out.v[i] = 1
			st = append(st, i)
		}
	}
	spread(out, st, func(i int) bool { return g.v[i] == 0 })
	for i := range g.v {
		if out.v[i] == 0 {
			g.v[i] = 1
		}
	}
}

// spread étend la zone marquée 1 aux voisins qui vérifient ok.
func spread(g *grid, st []int, ok func(i int) bool) {
	for len(st) > 0 {
		i := st[len(st)-1]
		st = st[:len(st)-1]
		for _, k := range around(i, g.w, g.h) {
			if k >= 0 && g.v[k] == 0 && ok(k) {
				g.v[k] = 1
				st = append(st, k)
			}
		}
	}
}

func around(i, w, h int) [4]int {
	out := [4]int{-1, -1, -1, -1}
	if i%w > 0 {
		out[0] = i - 1
	}
	if i%w < w-1 {
		out[1] = i + 1
	}
	if i >= w {
		out[2] = i - w
	}
	if i < w*(h-1) {
		out[3] = i + w
	}
	return out
}

const clusters = 8

// findWoods sépare la végétation du rocher : les couleurs de la photo sont réparties en groupes ; un groupe est du
// rocher s'il est clair et peu coloré, ou si les voies y passent souvent. Renvoie un champ lissé (> 0,5 : végétation),
// nil si la photo ne se partage pas.
func findWoods(px [3]*grid, sky *grid, w, h int, routes [][][2]float64) *grid {
	var idx []int
	for i := range sky.v {
		if sky.v[i] == 0 {
			idx = append(idx, i)
		}
	}
	if len(idx) < w*h/10 {
		return nil
	}
	feat := func(i int) [3]float64 { return [3]float64{px[0].v[i], 2.2 * px[1].v[i], 1.4 * px[2].v[i]} }
	cen := kmeans(idx, feat)
	near := func(i int) int { return nearest(cen, feat(i)) }
	rocky := func(c [3]float64) float64 { // clair, gris ou bleuté : rocher ; vert, brun, sombre : végétation
		rg, yb := c[1]/2.2, c[2]/1.4
		sat := math.Max(0, yb) / (c[0] + 0.12)
		// un vert se reconnaît à sa teinte autant qu'à son ombre : une dalle grise à l'ombre reste du rocher
		return 0.75*math.Min(c[0], 0.55) - 0.42*sat - 3.2*math.Max(0, 0.02-rg)*math.Min(1, sat*4) - 0.25*math.Max(0, rg)
	}
	var size, hits [clusters]float64
	lab := make([]int, w*h)
	for i := range lab {
		lab[i] = -1
	}
	for _, i := range idx {
		lab[i] = near(i)
		size[lab[i]]++
	}
	n := 0.0
	for _, r := range routes { // sans le premier quart : le pied est souvent dans les arbres
		for j := len(r) / 4; j+1 < len(r); j++ {
			for t := 0.0; t < 1; t += 0.1 {
				x, y := int((r[j][0]+(r[j+1][0]-r[j][0])*t)*float64(w)), int((r[j][1]+(r[j+1][1]-r[j][1])*t)*float64(h))
				if x >= 0 && y >= 0 && x < w && y < h && lab[y*w+x] >= 0 {
					hits[lab[y*w+x]]++
					n++
				}
			}
		}
	}
	th := otsu(cen, size, rocky)
	var rock [clusters]bool
	for c := range cen {
		rock[c] = rocky(cen[c]) > th
		if n >= 60 && size[c] > 0 {
			switch q := hits[c] / n / (size[c] / float64(len(idx))); {
			case q > 1.15:
				rock[c] = true
			case q < 0.12:
				rock[c] = false
			}
		}
	}
	m, veg := newGrid(w, h), 0
	for _, i := range idx {
		if !rock[lab[i]] {
			m.v[i] = 1
			veg++
		}
	}
	if veg < w*h/200 {
		return newGrid(w, h)
	}
	if veg > len(idx)*97/100 {
		return nil
	}
	u := float64(max(w, h)) / 360
	bin := func(g *grid) *grid {
		for i, v := range g.v {
			g.v[i] = 0
			if v >= 0.5 && sky.v[i] == 0 {
				g.v[i] = 1
			}
		}
		return g
	}
	m = bin(blur(m, 2.6*u))
	specks(m, 0.004)
	// un arbre maigre devant le rocher ne le coupe pas ; un sentier clair dans l'herbe n'est pas du rocher
	m = morph(morph(m, int(5*u), math.Min), int(5*u), math.Max)
	m = morph(morph(m, int(3*u), math.Max), int(3*u), math.Min)
	specks(m, 0.012)
	return blur(m, 1.4*u)
}

func nearest(cen [][3]float64, f [3]float64) int {
	best, bd := 0, math.Inf(1)
	for c, q := range cen {
		if d := sq(f, q); d < bd {
			best, bd = c, d
		}
	}
	return best
}

func sq(a, b [3]float64) float64 {
	return (a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2])
}

// kmeans : groupes de couleurs, départs les plus éloignés les uns des autres (résultat toujours le même).
func kmeans(idx []int, feat func(int) [3]float64) [][3]float64 {
	step := max(1, len(idx)/6000)
	var fs [][3]float64
	var mean [3]float64
	for j := 0; j < len(idx); j += step {
		f := feat(idx[j])
		fs = append(fs, f)
		for k := range mean {
			mean[k] += f[k]
		}
	}
	for k := range mean {
		mean[k] /= float64(len(fs))
	}
	cen := [][3]float64{mean}
	for len(cen) < clusters {
		var far [3]float64
		fd := -1.0
		for _, f := range fs {
			if d := sq(f, cen[nearest(cen, f)]); d > fd {
				far, fd = f, d
			}
		}
		cen = append(cen, far)
	}
	for range 14 {
		sum, n := make([][3]float64, clusters), make([]float64, clusters)
		for _, f := range fs {
			c := nearest(cen, f)
			n[c]++
			for k := range f {
				sum[c][k] += f[k]
			}
		}
		for c := range cen {
			if n[c] > 0 {
				cen[c] = [3]float64{sum[c][0] / n[c], sum[c][1] / n[c], sum[c][2] / n[c]}
			}
		}
	}
	return cen
}

// otsu : seuil qui partage au mieux les groupes selon score.
func otsu(cen [][3]float64, size [clusters]float64, score func([3]float64) float64) float64 {
	type item struct{ s, n float64 }
	var it []item
	tot, sum := 0.0, 0.0
	for c := range cen {
		if size[c] > 0 {
			it = append(it, item{score(cen[c]), size[c]})
			tot += size[c]
			sum += score(cen[c]) * size[c]
		}
	}
	slices.SortFunc(it, func(a, b item) int {
		if a.s < b.s {
			return -1
		}
		return 1
	})
	best, th, n0, s0 := -1.0, 0.0, 0.0, 0.0
	for i := 0; i+1 < len(it); i++ {
		n0 += it[i].n
		s0 += it[i].s * it[i].n
		d := s0/n0 - (sum-s0)/(tot-n0)
		if q := n0 * (tot - n0) * d * d; q > best {
			best, th = q, (it[i].s+it[i+1].s)/2
		}
	}
	return th
}

// specks bascule les îlots plus petits que part de l'image.
func specks(g *grid, part float64) {
	least := int(part * float64(len(g.v)))
	for _, val := range []float64{1, 0} {
		seen := make([]bool, len(g.v))
		for s := range g.v {
			if seen[s] || g.v[s] != val {
				continue
			}
			comp := []int{s}
			seen[s] = true
			for q := 0; q < len(comp); q++ {
				for _, k := range around(comp[q], g.w, g.h) {
					if k >= 0 && !seen[k] && g.v[k] == val {
						seen[k] = true
						comp = append(comp, k)
					}
				}
			}
			if len(comp) < least {
				for _, i := range comp {
					g.v[i] = 1 - val
				}
			}
		}
	}
}

// morph : minimum ou maximum dans un disque de rayon r (érosion, dilatation).
func morph(g *grid, r int, f func(a, b float64) float64) *grid {
	out := newGrid(g.w, g.h)
	for y := range g.h {
		for x := range g.w {
			v := g.at(x, y)
			for d := -r; d <= r; d++ {
				e := int(math.Sqrt(float64(r*r - d*d)))
				for k := -e; k <= e; k++ {
					v = f(v, g.at(x+k, y+d))
				}
			}
			out.v[y*g.w+x] = v
		}
	}
	return out
}

type loop struct {
	p    []pt
	hole bool
}

func area(p []pt) float64 {
	a := 0.0
	for i, q := range p {
		z := p[(i+1)%len(p)]
		a += q.X*z.Y - z.X*q.Y
	}
	return a / 2
}

// loops : les contours fermés du champ g au niveau 0,5 (le dehors de l'image vaut 0).
func loops(g *grid) []loop {
	type key struct{ x, y, o int }
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= g.w || y >= g.h {
			return 0
		}
		return g.v[y*g.w+x]
	}
	pos := func(k key) pt {
		a, b := at(k.x, k.y), at(k.x+1-k.o, k.y+k.o)
		t := (0.5 - a) / (b - a)
		if k.o == 0 {
			return pt{X: float64(k.x) + t, Y: float64(k.y)}
		}
		return pt{X: float64(k.x), Y: float64(k.y) + t}
	}
	next := map[key][]key{}
	var order []key
	link := func(a, b key) {
		for _, k := range []key{a, b} {
			if next[k] == nil {
				order = append(order, k)
			}
		}
		next[a], next[b] = append(next[a], b), append(next[b], a)
	}
	for y := -1; y < g.h; y++ {
		for x := -1; x < g.w; x++ {
			a, b, c, d := at(x, y) >= 0.5, at(x+1, y) >= 0.5, at(x+1, y+1) >= 0.5, at(x, y+1) >= 0.5
			var e []key
			if a != b {
				e = append(e, key{x, y, 0})
			}
			if b != c {
				e = append(e, key{x + 1, y, 1})
			}
			if d != c {
				e = append(e, key{x, y + 1, 0})
			}
			if a != d {
				e = append(e, key{x, y, 1})
			}
			for i := 0; i+1 < len(e); i += 2 {
				link(e[i], e[i+1])
			}
		}
	}
	seen := map[key]bool{}
	var out []loop
	for _, s := range order {
		if seen[s] {
			continue
		}
		var l loop
		for k, more := s, true; more; {
			seen[k] = true
			l.p = append(l.p, pos(k))
			more = false
			for _, z := range next[k] {
				if !seen[z] {
					k, more = z, true
					break
				}
			}
		}
		if len(l.p) < 8 {
			continue
		}
		// un trou : juste à l'intérieur du contour, le champ est bas
		z := zone{p: l.p, x0: math.Inf(-1), y0: math.Inf(-1), x1: math.Inf(1), y1: math.Inf(1)}
		in, n := 0.0, 0.0
		for i := 0; i < len(l.p); i += 3 {
			nn := normal(l.p, i)
			for _, k := range []float64{-1.5, 1.5} {
				if q := (pt{X: l.p[i].X + nn.X*k, Y: l.p[i].Y + nn.Y*k}); z.contains(q) {
					in += at(int(math.Round(q.X)), int(math.Round(q.Y)))
					n++
				}
			}
		}
		l.hole = n > 0 && in/n < 0.5
		out = append(out, l)
	}
	return out
}

// crests : la crête du rocher sur le ciel, là où la végétation ne la cache pas.
func crests(sky, veg *grid, w, h int) []model.SchemaItem {
	s := blur(sky, 1.6)
	var out []model.SchemaItem
	for _, l := range loops(s) {
		n := len(l.p)
		keep := make([]bool, n)
		start := -1
		for i, q := range l.p {
			nn := normal(l.p, i)
			rock := q.X > 4 && q.Y > 4 && q.X < float64(w-5) && q.Y < float64(h-5) // le cadre de la photo n'est pas une crête
			for _, k := range []float64{-3.5, 3.5} {                               // de l'autre côté du ciel : pas d'arbre
				x, y := int(q.X+nn.X*k), int(q.Y+nn.Y*k)
				rock = rock && !(sky.at(x, y) == 0 && veg.at(x, y) > 0.4)
			}
			keep[i] = rock
			if !rock {
				start = i
			}
		}
		var run []pt
		flush := func() {
			if length(run) > 0.05*float64(w) {
				if pts := simplify(run, 0.7, w, h, false); len(pts) >= 2 {
					out = append(out, model.SchemaItem{Kind: model.SchemaCrest, Points: pts})
				}
			}
			run = nil
		}
		for j := 1; j <= n; j++ {
			i := (start + j + n) % n
			if keep[i] {
				run = append(run, l.p[i])
			} else {
				flush()
			}
		}
		flush()
	}
	return out
}

// simplify (Douglas-Peucker) garde les points qui s'écartent de plus de tol, en coordonnées de la photo ; la tolérance
// monte tant qu'il en reste plus que MaxSchemaPoints.
func simplify(p []pt, tol float64, w, h int, closed bool) [][2]float64 {
	for ; ; tol *= 1.5 {
		var q []pt
		if closed { // deux moitiés : un contour fermé n'a pas de bouts
			half := len(p) / 2
			q = append(rdp(p[:half+1], tol), rdp(append(slices.Clone(p[half:]), p[0]), tol)[1:]...)
			q = q[:len(q)-1]
		} else {
			q = rdp(p, tol)
		}
		if len(q) > 160 {
			continue
		}
		out := make([][2]float64, len(q))
		for i, z := range q {
			out[i] = [2]float64{model.Round4(min(max((z.X+0.5)/float64(w), 0), 1)), model.Round4(min(max((z.Y+0.5)/float64(h), 0), 1))}
		}
		return out
	}
}

func rdp(p []pt, tol float64) []pt {
	if len(p) < 3 {
		return slices.Clone(p)
	}
	a, b := p[0], p[len(p)-1]
	d, k, m := dist(a, b), 0, -1.0
	for i := 1; i < len(p)-1; i++ {
		e := dist(p[i], a)
		if d > 1e-9 {
			e = math.Abs((b.X-a.X)*(a.Y-p[i].Y)-(a.X-p[i].X)*(b.Y-a.Y)) / d
		}
		if e > m {
			k, m = i, e
		}
	}
	if m <= tol {
		return []pt{a, b}
	}
	return append(rdp(p[:k+1], tol), rdp(p[k:], tol)[1:]...)
}
