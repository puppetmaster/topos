package geom

import "math"

// OffsetStep est l'espacement approximatif (fraction de la largeur de la photo)
// des points de OffsetAlong : assez fin pour qu'un texte suive la courbe.
const OffsetStep = 0.008

// OffsetMaxRadius : l'écart n'excède jamais cette part du rayon de courbure
// local, du côté intérieur d'un coude (au-delà, la parallèle se replie).
const OffsetMaxRadius = 0.8

// OffsetOpts règle le nettoyage d'une parallèle de texte (valeurs nulles : aucun).
type OffsetOpts struct {
	// Smooth : largeur (fraction de la largeur de la photo, ~2 corps de texte)
	// de la moyenne glissante appliquée quand la parallèle a dû être corrigée.
	Smooth float64
	// MinRadius : rayon de courbure en deçà duquel la parallèle est lissée même si
	// elle ne se replie pas (des lettres plus hautes que le rayon s'écrasent à
	// l'intérieur du coude) ; 0 = pas de contrôle. Environ 2,5 corps de texte.
	MinRadius float64
	// MinLen : longueur minimale du chemin (le texte à y écrire) : un chemin plus
	// court est prolongé en ligne droite à chaque bout pour ne couper aucune lettre.
	MinLen float64
}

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
// le tracé est dégénéré. Du côté intérieur d'un coude, l'écart est borné à
// OffsetMaxRadius × le rayon de courbure local, et les points dont le sens
// s'inverse sont retirés : la parallèle ne se replie jamais. Un tracé droit ou
// peu courbe est rendu tel quel.
func OffsetAlong(segs []Bezier, aspect, center, offset, textLen float64) []Point {
	return OffsetAlongOpts(segs, aspect, center, offset, textLen, OffsetOpts{})
}

// OffsetAlongOpts est OffsetAlong avec lissage et prolongement des bouts
// (voir OffsetOpts), appliqués seulement si la parallèle a dû être corrigée
// (ou si elle est plus courte que opt.MinLen).
func OffsetAlongOpts(segs []Bezier, aspect, center, offset, textLen float64, opt OffsetOpts) []Point {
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
	// position et tangente à l'abscisse curviligne s
	i := 1
	at := func(s float64) (Point, Point) {
		if s < cum[i-1] {
			i = 1
		}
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
		return p, d
	}
	s0 := Clamp01(center)*total - textLen/2
	s1 := s0 + textLen
	s0, s1 = math.Max(s0, 0), math.Min(s1, total)
	if s1-s0 < 1e-9 {
		return nil
	}
	count := max(int(math.Ceil((s1-s0)/OffsetStep)), 2)
	// écart admis à chaque échantillon : borné par le rayon de courbure du côté
	// intérieur d'un coude (angle des tangentes sur une fenêtre ~ l'écart)
	ss := make([]float64, count+1)
	lim := make([]float64, count+1)
	ao := math.Abs(offset)
	clamped := false
	win := math.Max(ao, 2*OffsetStep)
	for k := range ss {
		ss[k] = s0 + (s1-s0)*float64(k)/float64(count)
		lim[k] = ao
		if ao == 0 {
			continue
		}
		// plusieurs fenêtres : un coude très serré n'est vu que par la plus fine
		for w := win; w >= 2*OffsetStep-1e-12 && w >= win/4-1e-12; w /= 2 {
			lo, hi := math.Max(ss[k]-w/2, 0), math.Min(ss[k]+w/2, total)
			_, d0 := at(lo)
			_, d1 := at(hi)
			cross := d0.X*d1.Y - d0.Y*d1.X
			// le coude tourne vers le côté de l'écart (gauche = (dy, -dx))
			if cross*offset >= 0 || hi-lo < 1e-9 {
				continue
			}
			if th := math.Atan2(math.Abs(cross), d0.X*d1.X+d0.Y*d1.Y); th > 1e-6 {
				if r := OffsetMaxRadius * (hi - lo) / th; r < lim[k] {
					lim[k] = r
				}
			}
		}
	}
	for _, v := range lim {
		if v < ao-1e-12 {
			clamped = true
		}
	}
	if clamped { // adoucit les à-coups de la borne (jamais au-dessus de la borne brute)
		m := max(int(math.Ceil(win/2/((s1-s0)/float64(count)))), 1)
		for pass := 0; pass < 2; pass++ {
			avg := make([]float64, len(lim))
			for k := range lim {
				a, b := max(k-m, 0), min(k+m, len(lim)-1)
				var sum float64
				for j := a; j <= b; j++ {
					sum += lim[j]
				}
				avg[k] = math.Min(lim[k], sum/float64(b-a+1))
			}
			lim = avg
		}
	}
	sgn := 1.0
	if offset < 0 {
		sgn = -1
	}
	out := make([]Point, 0, count+1)
	reversed := false
	for k := range ss {
		p, d := at(ss[k])
		// gauche de (dx, dy) quand y descend : (dy, -dx)
		q := p.add(Point{d.Y, -d.X}.mul(sgn * lim[k]))
		if len(out) > 0 {
			// sens inversé (par rapport au tracé ou au segment précédent) : point retiré
			v := q.sub(out[len(out)-1])
			if v.X*d.X+v.Y*d.Y < -1e-12 || (len(out) > 1 && dot(v, out[len(out)-1].sub(out[len(out)-2])) < -1e-12) {
				reversed = true
				continue
			}
		}
		out = append(out, q)
	}
	if len(out) < 2 {
		out = out[:0]
		for _, e := range []float64{s0, s1} {
			p, d := at(e)
			out = append(out, p.add(Point{d.Y, -d.X}.mul(sgn*lim[0])))
		}
	}
	length := pathLen(out)
	tight := opt.MinRadius > 0 && opt.Smooth > 0 && minRadius(out, opt.Smooth/2) < opt.MinRadius
	short := opt.MinLen > 0 && length < opt.MinLen
	if (clamped || reversed || tight) && opt.Smooth > 0 {
		out = smoothPath(out, opt.Smooth)
	}
	if clamped || reversed || tight || short {
		ext := 0.0
		if opt.MinLen > 0 {
			ext = math.Max(0, (opt.MinLen-length)/2)
			ext += 0.12 * length
		}
		out = extendEnds(out, ext)
	}
	for k, p := range out {
		out[k] = Point{p.X, p.Y * aspect}
	}
	return out
}

// minRadius renvoie le plus petit rayon de courbure de p, estimé par l'angle
// entre les tangentes à une distance w de chaque côté (+Inf : tracé droit).
func minRadius(p []Point, w float64) float64 {
	min := math.Inf(1)
	cum := make([]float64, len(p))
	for i := 1; i < len(p); i++ {
		cum[i] = cum[i-1] + dist(p[i-1], p[i])
	}
	for i := 1; i < len(p)-1; i++ {
		a, b := i, i
		for a > 0 && cum[i]-cum[a] < w {
			a--
		}
		for b < len(p)-1 && cum[b]-cum[i] < w {
			b++
		}
		d0, d1 := p[i].sub(p[a]), p[b].sub(p[i])
		l0, l1 := math.Hypot(d0.X, d0.Y), math.Hypot(d1.X, d1.Y)
		if l0 < 1e-12 || l1 < 1e-12 {
			continue
		}
		th := math.Atan2(math.Abs(d0.X*d1.Y-d0.Y*d1.X), dot(d0, d1))
		if th > 1e-6 {
			min = math.Min(min, (cum[b]-cum[a])/th)
		}
	}
	return min
}

func pathLen(p []Point) float64 {
	var l float64
	for i := 1; i < len(p); i++ {
		l += dist(p[i-1], p[i])
	}
	return l
}

// smoothPath rééchantillonne régulièrement la polyligne p (espace réel) puis la
// lisse par une moyenne glissante de largeur w (deux passes, bouts fixes).
func smoothPath(p []Point, w float64) []Point {
	total := pathLen(p)
	if total < 4*OffsetStep {
		return p
	}
	m := max(int(math.Round(total/OffsetStep)), 4)
	cum := make([]float64, len(p))
	for i := 1; i < len(p); i++ {
		cum[i] = cum[i-1] + dist(p[i-1], p[i])
	}
	rs := make([]Point, m+1)
	for k, j := 0, 1; k <= m; k++ {
		t := total * float64(k) / float64(m)
		for j < len(p)-1 && cum[j] < t {
			j++
		}
		f := 0.0
		if cum[j] > cum[j-1] {
			f = (t - cum[j-1]) / (cum[j] - cum[j-1])
		}
		rs[k] = p[j-1].add(p[j].sub(p[j-1]).mul(f))
	}
	half := max(int(math.Round(w/2/(total/float64(m)))), 1)
	for pass := 0; pass < 2; pass++ {
		next := make([]Point, len(rs))
		for i, q := range rs {
			if i == 0 || i == len(rs)-1 {
				next[i] = q
				continue
			}
			h := min(half, i, len(rs)-1-i)
			var sx, sy float64
			for u := -h; u <= h; u++ {
				sx += rs[i+u].X
				sy += rs[i+u].Y
			}
			c := float64(2*h + 1)
			next[i] = Point{sx / c, sy / c}
		}
		rs = next
	}
	return rs
}

// extendEnds prolonge la polyligne de ext à chaque bout, dans la direction de
// ses derniers segments (mesurée sur ~3 points pour ignorer le bruit).
func extendEnds(p []Point, ext float64) []Point {
	if ext <= 0 || len(p) < 2 {
		return p
	}
	ref := func(e, near Point) Point {
		d := e.sub(near)
		l := math.Hypot(d.X, d.Y)
		if l < 1e-12 {
			return e
		}
		return e.add(d.mul(ext / l))
	}
	k := min(2, len(p)-1)
	first := ref(p[0], p[k])
	last := ref(p[len(p)-1], p[len(p)-1-k])
	return append(append([]Point{first}, p...), last)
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
