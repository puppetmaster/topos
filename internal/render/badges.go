package render

import (
	"math"
	"sort"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
)

// Placement des pastilles numérotées au pied des tracés.
//
// Une pastille se pose sur le pied de sa voie (ou sur la position imposée
// `line.label`, qui ne bouge jamais : les autres s'écartent d'elle). Quand deux
// pastilles se recouvriraient, la seconde prend la place libre la plus proche de
// son pied. Les pastilles automatiques sont traitées de gauche à droite (x du
// pied, puis rang de la voie). Pour chacune on part du pied ; si la place est
// prise, on essaie, à côté de chaque pastille gênante, la place libre à gauche, à
// droite, en dessous et au-dessus (puis, de proche en proche, à côté de celles
// qui gênent à leur tour) et on garde la moins éloignée du pied. Descendre coûte
// moins cher qu'aller de côté (badgeDownBias) : des pieds confondus donnent donc
// une colonne vers le bas, des pieds simplement serrés un léger écart horizontal.
// Les pastilles écartées restent dans la photo. Aucun hasard : mêmes entrées,
// mêmes positions ; le PDF, la page web et l'éditeur (/api/smooth) affichent le
// même résultat. Une pastille éloignée de son pied reçoit un trait de rappel.
const (
	// badgeGapRatio : écart minimal entre deux pastilles, en part de leur taille.
	badgeGapRatio = 0.12
	// badgeLeaderRatio : distance (en taille de pastille) au-delà de laquelle une
	// pastille écartée de son pied reçoit un trait de rappel.
	badgeLeaderRatio = 0.75
	// badgeDownBias, badgeUpBias : poids d'un déplacement vers le bas, vers le haut,
	// par rapport à un déplacement horizontal (1), dans le choix de la place la plus
	// proche : descendre est le moins cher.
	badgeDownBias = 0.5
	badgeUpBias   = 1.0
	// badgeMaxTries : bornes de la recherche d'une place libre pour une pastille.
	badgeMaxTries = 600
)

// badgeWidthFactor : largeur d'une pastille relative à sa hauteur. Carrée jusqu'à
// deux caractères, élargie pour un numéro long (« 16bis », « 25bis ») comme le
// font le PDF et la page web.
func badgeWidthFactor(num string) float64 {
	n := utf8.RuneCountInString(num)
	if n <= 2 {
		return 1
	}
	return 0.36*float64(n) + 0.3
}

// badgeBoxNum : boîte d'une pastille portant num, centrée en c.
func badgeBoxNum(c geom.Point, num string, aspect, scale float64) box {
	hw, hh := scale*badgeSize*badgeWidthFactor(num)/2, scale*badgeSize*aspect/2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

type badgeItem struct {
	pos, foot geom.Point
	start     geom.Point // point de départ de la recherche : le pied, ramené dans la photo s'il est en conflit
	hw, hh    float64
	fixed     bool
	placed    bool
}

// placeBadges déplace lines[i].Label pour que les pastilles ne se recouvrent pas.
// À l'appel, Label est la position souhaitée (pied, ou position imposée si
// fixed[i]) ; au retour Foot la rappelle. nums : texte de chaque pastille
// (largeur). Renvoie, par tracé, vrai si la pastille s'est assez éloignée de son
// pied pour recevoir un trait de rappel.
// avoid : zones fixes à ne pas recouvrir (cotations à position imposée) : traitées comme
// des pastilles déjà posées qui ne bougent pas.
func placeBadges(lines []LineView, nums []string, fixed []bool, aspect, scale float64, avoid ...box) []bool {
	if aspect <= 0 {
		aspect = 1
	}
	n := len(lines)
	leaders := make([]bool, n)
	it := make([]badgeItem, n, n+len(avoid))
	for i, lv := range lines {
		b := badgeBoxNum(lv.Label, nums[i], aspect, scale)
		it[i] = badgeItem{pos: lv.Label, foot: lv.Label, hw: (b.x1 - b.x0) / 2, hh: (b.y1 - b.y0) / 2, fixed: fixed[i], placed: fixed[i]}
	}
	for _, a := range avoid {
		c := geom.Point{X: (a.x0 + a.x1) / 2, Y: (a.y0 + a.y1) / 2}
		it = append(it, badgeItem{pos: c, foot: c, start: c, hw: (a.x1 - a.x0) / 2, hh: (a.y1 - a.y0) / 2, fixed: true, placed: true})
	}
	gx := badgeGapRatio * badgeSize * scale
	gy := gx * aspect
	clash := func(a geom.Point, ai *badgeItem, bi *badgeItem) bool {
		return math.Abs(a.X-bi.pos.X) < ai.hw+bi.hw+gx-1e-9 && math.Abs(a.Y-bi.pos.Y) < ai.hh+bi.hh+gy-1e-9
	}
	// distance au pied, en largeurs de photo, descendre étant moins cher qu'aller de côté
	cost := func(it *badgeItem, p geom.Point) float64 {
		w := badgeDownBias
		if p.Y < it.start.Y {
			w = badgeUpBias
		}
		return math.Hypot(p.X-it.start.X, w*(p.Y-it.start.Y)/aspect)
	}
	// une pastille dont le pied en gêne une autre (ou est gênée) est ramenée dans la photo ;
	// les autres restent exactement sur leur pied, même au ras du bord
	order := make([]int, 0, n)
	for i := range it {
		b := &it[i]
		b.start = b.foot
		if b.fixed {
			continue
		}
		order = append(order, i)
		for j := range it {
			if j != i && clash(b.foot, b, &badgeItem{pos: it[j].foot, hw: it[j].hw, hh: it[j].hh}) || j != i && it[j].fixed && clash(b.foot, b, &it[j]) {
				b.start = geom.Point{X: math.Max(b.hw, math.Min(1-b.hw, b.foot.X)), Y: math.Max(b.hh, math.Min(1-b.hh, b.foot.Y))}
				break
			}
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return it[order[a]].start.X < it[order[b]].start.X })
	for _, i := range order {
		b := &it[i]
		// blockers : pastilles déjà posées qui gênent en p
		blockers := func(p geom.Point) []*badgeItem {
			var out []*badgeItem
			for j := range it {
				if j != i && it[j].placed && clash(p, b, &it[j]) {
					out = append(out, &it[j])
				}
			}
			return out
		}
		inside := func(p geom.Point) bool {
			return p.X >= b.hw-1e-9 && p.X <= 1-b.hw+1e-9 && p.Y >= b.hh-1e-9 && p.Y <= 1-b.hh+1e-9
		}
		// le pied lui-même d'abord (même s'il touche le bord de la photo : rien ne change sans conflit)
		best := b.start
		if len(blockers(b.start)) > 0 {
			// recherche de la place libre la plus proche : liste ouverte de candidats, le moins éloigné
			// d'abord (à égalité : le plus bas, puis le plus à gauche) ; un candidat gêné engendre ses voisins
			type cand struct {
				p geom.Point
				c float64
			}
			var open []cand
			seen := map[[2]int64]bool{}
			add := func(p geom.Point) {
				k := [2]int64{int64(math.Round(p.X * 1e7)), int64(math.Round(p.Y * 1e7))}
				if !seen[k] && inside(p) {
					seen[k] = true
					open = append(open, cand{p, cost(b, p)})
				}
			}
			expand := func(from geom.Point, bl []*badgeItem) {
				for _, o := range bl {
					dx, dy := o.hw+b.hw+gx, o.hh+b.hh+gy
					add(geom.Point{X: o.pos.X + dx, Y: from.Y})
					add(geom.Point{X: o.pos.X - dx, Y: from.Y})
					add(geom.Point{X: from.X, Y: o.pos.Y + dy})
					add(geom.Point{X: from.X, Y: o.pos.Y - dy})
				}
			}
			expand(b.start, blockers(b.start))
			found := false
			for try := 0; try < badgeMaxTries && len(open) > 0; try++ {
				m := 0
				for k := 1; k < len(open); k++ {
					a, c := open[k], open[m]
					if a.c < c.c-1e-12 || (math.Abs(a.c-c.c) <= 1e-12 && (a.p.Y > c.p.Y+1e-12 || (math.Abs(a.p.Y-c.p.Y) <= 1e-12 && a.p.X < c.p.X))) {
						m = k
					}
				}
				c := open[m]
				open = append(open[:m], open[m+1:]...)
				bl := blockers(c.p)
				if len(bl) == 0 {
					best, found = c.p, true
					break
				}
				expand(c.p, bl)
			}
			if !found { // aucune place (photo saturée) : au pied, dans la photo
				best = b.start
			}
		}
		b.pos, b.placed = best, true
	}
	for i := range lines {
		lines[i].Label, lines[i].Foot = it[i].pos, it[i].foot
		if it[i].fixed {
			continue
		}
		d := math.Hypot(it[i].pos.X-it[i].foot.X, (it[i].pos.Y-it[i].foot.Y)/aspect)
		leaders[i] = d > badgeLeaderRatio*badgeSize*scale
	}
	return leaders
}
