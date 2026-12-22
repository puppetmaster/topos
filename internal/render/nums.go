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

// PlaceNums pose le numéro de chaque voie sur le pied de son tracé (point 0), comme une
// pastille ; s'il y chevaucherait un autre numéro ou un autre tracé : juste dessous, à côté,
// ou au-dessus du sommet. Jamais hors de la photo. Les voies sont prises de gauche à droite ; chacune garde la
// première place libre dans cet ordre, sinon la moins encombrée.
func PlaceNums(lvs []LineView, aspect, scale float64) {
	if aspect <= 0 {
		aspect = 1
	}
	// points de chaque tracé (obstacles)
	pts := make([][]geom.Point, len(lvs))
	for i, lv := range lvs {
		for _, b := range lv.Segs {
			for k := range 6 {
				pts[i] = append(pts[i], b.At(float64(k)/6))
			}
		}
		for _, st := range lv.Starts {
			for _, b := range st {
				for k := range 6 {
					pts[i] = append(pts[i], b.At(float64(k)/6))
				}
			}
		}
		if n := len(lv.Segs); n > 0 {
			pts[i] = append(pts[i], lv.Segs[n-1].P1)
		}
	}
	order := make([]int, 0, len(lvs))
	for i, lv := range lvs {
		if len(lv.Segs) > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lvs[a].Segs[0].P0.X, lvs[b].Segs[0].P0.X) })
	type box struct{ x, y, hw, hh float64 }
	var placed []box
	clamp := func(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
	for _, i := range order {
		lv := &lvs[i]
		hw, hh := NumBox(lv.Route.Num, aspect, scale)
		foot, top := lv.Segs[0].P0, lv.Segs[len(lv.Segs)-1].P1
		gx, gy := 0.3*hh/aspect, 0.3*hh // écart au tracé
		cands := []geom.Point{
			foot,                                       // sur le pied (point 0 du tracé), comme une pastille
			{X: foot.X, Y: foot.Y + gy + hh},           // sous le pied
			{X: foot.X - gx - hw, Y: foot.Y - hh},      // à gauche du pied
			{X: foot.X + gx + hw, Y: foot.Y - hh},      // à droite du pied
			{X: foot.X - hw - gx, Y: foot.Y + gy + hh}, // sous le pied, décalé
			{X: foot.X + hw + gx, Y: foot.Y + gy + hh},
			{X: top.X, Y: top.Y - gy - hh},      // au-dessus du sommet
			{X: top.X - gx - hw, Y: top.Y + hh}, // à côté du sommet
			{X: top.X + gx + hw, Y: top.Y + hh},
		}
		best, bestCost := cands[0], math.Inf(1)
		for k, c := range cands {
			c.X, c.Y = clamp(c.X, hw, 1-hw), clamp(c.Y, hh, 1-hh) // dans la photo
			cost := float64(k)
			for _, b := range placed {
				ox := math.Min(c.X+hw, b.x+b.hw) - math.Max(c.X-hw, b.x-b.hw)
				oy := math.Min(c.Y+hh, b.y+b.hh) - math.Max(c.Y-hh, b.y-b.hh)
				if ox > 0 && oy > 0 {
					cost += 1000 + 1e5*ox*oy
				}
			}
			for j, ps := range pts {
				if j == i {
					continue // le sien : le numéro est posé dessus, à son pied
				}
				const w = 30.0 // un autre tracé sous le numéro
				for _, p := range ps {
					if math.Abs(p.X-c.X) < hw && math.Abs(p.Y-c.Y) < hh {
						cost += w
					}
				}
			}
			if cost < bestCost {
				best, bestCost = c, cost
			}
			if cost == float64(k) {
				break // libre : la première place libre gagne
			}
		}
		lv.NumPos = best
		placed = append(placed, box{best.X, best.Y, hw, hh})
	}
}
