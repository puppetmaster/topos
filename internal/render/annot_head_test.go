package render

import (
	"math"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Chaque pointe : taille proportionnelle à l'épaisseur du trait (pas à la photo), sommet au bout du tracé, trait
// raccourci sans dépasser la pointe ; « point » ajoute un rond au départ, sauf sur une double flèche.
func TestArrowHeads(t *testing.T) {
	seg := [][2]float64{{0.1, 0.5}, {0.3, 0.5}, {0.6, 0.5}}
	for _, h := range model.AnnotHeads() {
		for _, size := range []float64{1, 2} {
			gs := AnnotLayout([]model.Annotation{{Kind: model.AnnotPath, Style: model.StyleArrow, Head: h, Size: size, Points: seg}}, 2)
			if len(gs) != 1 || len(gs[0].Heads) != 1 {
				t.Fatalf("%s : %+v", h, gs)
			}
			g := gs[0]
			if math.Abs(g.LineW-0.004*size) > 1e-12 {
				t.Errorf("%s : épaisseur %v", h, g.LineW)
			}
			var pts [][2]float64
			for _, p := range g.Heads[0].Fill {
				pts = append(pts, p...)
			}
			pts = append(pts, g.Heads[0].Open...)
			minX, maxX := 1.0, 0.0
			for _, p := range pts {
				minX, maxX = math.Min(minX, p[0]), math.Max(maxX, p[0])
			}
			if math.Abs(maxX-0.6) > 1e-9 {
				t.Errorf("%s : sommet en %v, attendu 0.6", h, maxX)
			}
			// longueur : 3 à 4,5 épaisseurs de trait (en fraction de la largeur)
			if l := (0.6 - minX) / g.LineW; l < 2.9 || l > 4.5 {
				t.Errorf("%s ×%v : pointe de %.2f épaisseurs", h, size, l)
			}
			end := g.Segs[len(g.Segs)-1].P1
			if end.X > 0.6 || end.X < 0.6-4.5*g.LineW {
				t.Errorf("%s : le trait finit en %v", h, end.X)
			}
			if (g.Dot != nil) != (h == model.HeadDot) || (g.Dot != nil && *g.Dot != [2]float64{0.1, 0.5}) {
				t.Errorf("%s : rond de départ %v", h, g.Dot)
			}
		}
	}
	gs := AnnotLayout([]model.Annotation{{Kind: model.AnnotPath, Style: model.StyleBoth, Head: model.HeadDot, Points: seg}}, 2)
	if g := gs[0]; len(g.Heads) != 2 || g.Dot != nil || !(g.Segs[0].P0.X > 0.1) {
		t.Errorf("double flèche « point » : %+v", g)
	}
	// pointe orientée selon la courbe : tracé vertical, pointe vers le bas
	gs = AnnotLayout([]model.Annotation{{Kind: model.AnnotPath, Style: model.StyleAbsei, Head: model.HeadTriangle, Points: [][2]float64{{0.5, 0.1}, {0.5, 0.8}}}}, 1)
	if p := gs[0].Heads[0].Fill[0]; p[0] != [2]float64{0.5, 0.8} || !(p[1][1] < 0.8 && p[2][1] < 0.8) || math.Abs(p[1][0]-0.5) < 1e-4 {
		t.Errorf("pointe d'un tracé vertical : %v", p)
	}
	// tracé minuscule : pointe sans raccourci
	gs = AnnotLayout([]model.Annotation{{Kind: model.AnnotPath, Style: model.StyleArrow, Points: [][2]float64{{0.5, 0.5}, {0.505, 0.5}}}}, 1)
	if len(gs[0].Heads) != 1 || gs[0].Segs[len(gs[0].Segs)-1].P1.X != 0.505 {
		t.Errorf("tracé minuscule : %+v", gs[0])
	}
}
