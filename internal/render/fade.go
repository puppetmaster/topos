package render

import (
	"math"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/grade"
)

// Fade : dégradé d'un tracé dont la cotation double est à cheval sur deux niveaux (« 8c+/9a ») : de la couleur du
// tracé, au pied, à Color, au sommet. Il suit un seul axe de la photo, vertical ou horizontal (traversée), pour que le
// PDF, le site et l'éditeur le dessinent pareil : couleur du tracé jusqu'à A, Color à partir de B (positions
// normalisées, 0..1), mélange entre les deux.
type Fade struct {
	Color      string
	Horizontal bool
	A, B       float64
}

// fadeEdge : part du tracé, à chaque bout, qui garde sa couleur franche (même valeur dans sector-render.js).
const fadeEdge = 0.25

// SplitGrade coupe une cotation double après la barre (« 8c+/ » et « 9a ») : à cheval sur deux niveaux, chaque moitié
// est écrite sur la photo dans sa couleur.
func SplitGrade(g string) (head, tail string) {
	i := strings.IndexByte(g, '/')
	return g[:i+1], g[i+1:]
}

// newFade renvoie le dégradé du chemin segs pour la cotation g (nil : une seule couleur) ; aspect = largeur/hauteur.
func newFade(rc *Context, g grade.Grade, segs []geom.Bezier, aspect float64) *Fade {
	if g.BandTo == "" || len(segs) == 0 {
		return nil
	}
	to := rc.Theme.BandColor(g.BandTo)
	if to == rc.Theme.BandColor(g.Band) {
		return nil
	}
	p, q := segs[0].P0, segs[len(segs)-1].P1
	f := &Fade{Color: to, Horizontal: math.Abs(q.X-p.X)*aspect > math.Abs(q.Y-p.Y)}
	a, b := p.Y, q.Y
	if f.Horizontal {
		a, b = p.X, q.X
	}
	f.A, f.B = a+(b-a)*fadeEdge, b-(b-a)*fadeEdge
	return f
}
