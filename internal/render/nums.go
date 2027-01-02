package render

import (
	"cmp"
	"math"
	"slices"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
)

// NumSize : corps du numéro écrit seul sur une photo en tracés seuls (overlay lines), en
// fraction de la largeur de la photo, avant le facteur des pastilles (Scales.Badge). Le PDF
// et le site l'écrivent à cette taille : le placement de PlaceNums vaut pour les deux.
const NumSize = 0.012

// NumBox renvoie la demi-largeur et la demi-hauteur (coordonnées normalisées) du numéro num,
// liseré blanc compris, sur une photo de rapport aspect (largeur / hauteur).
func NumBox(num string, aspect, scale float64) (hw, hh float64) {
	sz := NumSize * one(scale)
	n := float64(max(1, utf8.RuneCountInString(num)))
	hw = (n*0.62 + 0.35) * sz / 2
	hh = 0.95 * sz * aspect / 2
	return hw, hh
}

// NumsCrowded : les numéros de ces voies ne tiendraient pas côte à côte sur la largeur de la photo. Une vue d'ensemble s'en
// passe alors : le nom des sous-secteurs et leurs premier et dernier numéros la légendent mieux.
func NumsCrowded(lvs []LineView, aspect, scale float64) bool {
	w := 0.0
	for _, lv := range lvs {
		if len(lv.Segs) > 0 {
			hw, _ := NumBox(lv.Route.Num, aspect, scale)
			w += 2 * hw
		}
	}
	return w > 1
}

// PlaceNums pose le numéro de chaque voie juste sous le pied de son tracé (point 0). Des pieds
// trop serrés pour leurs numéros forment un groupe : ses numéros sont alignés sur une même
// ligne (celle du pied le plus bas), dans l'ordre des pieds de gauche à droite, écartés juste
// assez pour ne pas se toucher, centrés sous le groupe. Jamais hors de la photo.
func PlaceNums(lvs []LineView, aspect, scale float64) {
	if aspect <= 0 {
		aspect = 1
	}
	type item struct {
		i            int
		x, y, hw, hh float64 // place souhaitée (sous le pied) et demi-taille
	}
	var items []item
	for i, lv := range lvs {
		if len(lv.Segs) == 0 {
			continue
		}
		hw, hh := NumBox(lv.Route.Num, aspect, scale)
		f := lv.Segs[0].P0
		items = append(items, item{i, f.X, f.Y + 0.9*hh, hw, hh})
	}
	slices.SortStableFunc(items, func(a, b item) int { return cmp.Compare(a.x, b.x) })
	type group struct {
		its  []item
		xs   []float64 // centres posés
		y    float64
		l, r float64 // bords gauche et droit du groupe posé
	}
	pad := func(it item) float64 { return 0.25 * it.hh / aspect } // espace entre deux numéros
	// lay pose un groupe : sur la ligne de son pied le plus bas, chaque numéro au plus près de son
	// pied, dans l'ordre et sans se toucher (moindres carrés sous contrainte d'écart : centres
	// décalés de leurs écarts cumulés, puis régression isotone par fusion de blocs voisins).
	lay := func(g *group) {
		n := len(g.its)
		off := make([]float64, n) // écart cumulé minimal entre le centre k et le centre 0
		y := 0.0
		for k, it := range g.its {
			if k > 0 {
				p := g.its[k-1]
				off[k] = off[k-1] + p.hw + it.hw + pad(it)
			}
			y = math.Max(y, it.y)
		}
		type block struct{ sum, n float64 }
		var bs []block
		var sizes []int
		for k, it := range g.its {
			bs, sizes = append(bs, block{it.x - off[k], 1}), append(sizes, 1)
			for len(bs) > 1 && bs[len(bs)-2].sum/bs[len(bs)-2].n > bs[len(bs)-1].sum/bs[len(bs)-1].n {
				a, b := bs[len(bs)-2], bs[len(bs)-1]
				bs = append(bs[:len(bs)-2], block{a.sum + b.sum, a.n + b.n})
				sizes = append(sizes[:len(sizes)-2], sizes[len(sizes)-2]+sizes[len(sizes)-1])
			}
		}
		g.xs = g.xs[:0]
		for b, sz := range sizes {
			for range sz {
				g.xs = append(g.xs, bs[b].sum/bs[b].n+off[len(g.xs)])
			}
		}
		// dans la photo : tout le groupe glisse si un bord dépasse
		first, last := g.its[0], g.its[n-1]
		if d := first.hw - g.xs[0]; d > 0 {
			for k := range g.xs {
				g.xs[k] += d
			}
		}
		if d := g.xs[n-1] + last.hw - 1; d > 0 {
			for k := range g.xs {
				g.xs[k] -= d
			}
		}
		g.y = math.Min(y, 1-first.hh)
		g.l, g.r = g.xs[0]-first.hw, g.xs[n-1]+last.hw
	}
	groups := make([]*group, len(items))
	for k, it := range items {
		groups[k] = &group{its: []item{it}}
		lay(groups[k])
	}
	// deux groupes dont les numéros se toucheraient (à peu près à la même hauteur) n'en font qu'un
	touch := func(a, b *group) bool {
		hh := a.its[0].hh
		return a.l < b.r+pad(b.its[0]) && b.l < a.r+pad(a.its[0]) && math.Abs(a.y-b.y) < 3*hh
	}
	for merged := true; merged; {
		merged = false
		for k := 0; k < len(groups) && !merged; k++ {
			for j := k + 1; j < len(groups); j++ {
				if a, b := groups[k], groups[j]; touch(a, b) {
					a.its = append(a.its, b.its...)
					slices.SortStableFunc(a.its, func(p, q item) int { return cmp.Compare(p.x, q.x) })
					lay(a)
					groups = slices.Delete(groups, j, j+1)
					merged = true
					break
				}
			}
		}
	}
	for _, g := range groups {
		// trop serré (un numéro écarté de plus d'une largeur de son pied) : deux rangs en
		// quinconce, un numéro sur deux un peu plus bas, chaque rang posé de même
		far := false
		for k, it := range g.its {
			far = far || math.Abs(g.xs[k]-it.x) > 2*it.hw
		}
		if !far || len(g.its) < 3 {
			for k, it := range g.its {
				lvs[it.i].NumPos = geom.Point{X: g.xs[k], Y: g.y}
			}
			continue
		}
		hh := g.its[0].hh
		var rows [2]group
		for k, it := range g.its {
			rows[k%2].its = append(rows[k%2].its, it)
		}
		y0 := g.y
		y1 := y0 + 2*hh + 0.4*hh
		if y1 > 1-hh { // les deux rangs remontent ensemble
			y0, y1 = y0-(y1-(1-hh)), 1-hh
		}
		for r, y := range []float64{y0, y1} {
			lay(&rows[r])
			for k, it := range rows[r].its {
				lvs[it.i].NumPos = geom.Point{X: rows[r].xs[k], Y: y}
			}
		}
	}
}
