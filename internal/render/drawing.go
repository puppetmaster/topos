package render

import (
	"math"
	"slices"
	"strconv"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/schema"
)

// HasDrawing indique que la photo se montre par son schéma : le style le demande (theme.Look.Schema) et la falaise est
// dessinée (model.Photo.EffSchema). Sinon la photo reste.
func HasDrawing(rc *Context, p *model.Photo) bool {
	return rc.Theme.Look.Schema && len(p.EffSchema()) > 0
}

// drawingInk : couleur unique des annotations posées sur un schéma.
const drawingInk = "#111111"

// drawnTrail : un sentier sans libellé se dessine dans le schéma (deux traits parallèles) ; avec un libellé, il reste
// une annotation, que la légende explique.
func drawnTrail(a model.Annotation) bool {
	return a.Kind == model.AnnotPath && a.EffStyle() == model.StyleTrail && a.Text == ""
}

// Drawing renvoie le schéma de la photo, en SVG, sur le papier du thème, et ses dimensions.
func Drawing(rc *Context, p *model.Photo) (svg string, w, h int) {
	var trails [][][2]float64
	for _, a := range p.SchemaAnnotations() {
		if drawnTrail(a) && a.Validate() == nil {
			trails = append(trails, a.Points)
		}
	}
	paper := rc.Theme.Colors.Background
	if paper == "" {
		paper = "#ffffff"
	}
	return schema.SVG(p.EffSchema(), trails, p.Aspect(), schema.Options{Paper: paper}), int(schema.Width), int(schema.Height(p.Aspect()) + 0.5)
}

// PhotoAnnots renvoie les annotations à écrire sur une photo du secteur s. Sur un schéma : les siennes à l'encre noire
// (les sentiers y sont déjà dessinés), les mots du schéma et le rang de chaque relais intermédiaire (« R1 », « R2 »).
func PhotoAnnots(rc *Context, s *model.Sector, p *model.Photo) []model.Annotation {
	if !HasDrawing(rc, p) {
		return p.Annotations
	}
	var out []model.Annotation
	word := func(text string, at [2]float64, size, rotate float64) model.Annotation {
		return model.Annotation{Kind: model.AnnotText, Text: text, At: &at, Size: size, Rotate: rotate, Color: drawingInk, Bg: model.BgOutline, Font: rc.Theme.Fonts.Body}
	}
	for _, a := range p.Annotations {
		if drawnTrail(a) {
			continue
		}
		if a.Kind == model.AnnotText || a.Kind == model.AnnotPath {
			a.Color = drawingInk
		}
		if a.Kind == model.AnnotText {
			a.Font, a.Bg = rc.Theme.Fonts.Body, model.BgOutline
		}
		out = append(out, a)
	}
	for _, it := range p.EffSchema() {
		if it.Kind == model.SchemaWord && it.At != nil {
			size := it.Size
			if size == 0 {
				size = 1
			}
			out = append(out, word(it.Text, *it.At, max(model.MinAnnotSize, 0.75*size), it.Rotate))
		}
	}
	if s.EffOverlay(p) != model.OverlayFull {
		return out
	}
	// rang des relais : à droite du symbole, une fois par relais partagé
	const dx = 0.019
	seen := map[[2]float64]bool{}
	for _, lv := range Lines(rc, s, p) {
		if !lv.Route.MultiPitch() || lv.Border != nil || len(lv.Relays) == 0 {
			continue
		}
		mid := lv.Relays[:len(lv.Relays)-1]
		first := max(0, len(lv.Route.Pitches)-1-len(mid)) // une voie qui part d'un relais d'une autre n'a que la fin
		for i, r := range mid {
			k := [2]float64{model.Round4(r.Pos.X), model.Round4(r.Pos.Y)}
			if !seen[k] {
				seen[k] = true
				out = append(out, word("R"+strconv.Itoa(first+i+1), [2]float64{min(1, r.Pos.X+dx), r.Pos.Y}, 0.62, 0))
			}
		}
	}
	return out
}

// labelAtFoot : un numéro placé à la main à moins de cette part de la largeur du pied est « au pied ».
const labelAtFoot = 0.06

// trimFeet fait partir les voies de la lisière : sur un schéma, une voie dont le pied est caché par la végétation
// commence là où elle en sort, son numéro avec elle. Le tracé garde ses points (ceux d'avant la lisière s'y
// superposent) : relais, longueurs et départs communs gardent leur rang.
func trimFeet(view []*model.Route, p *model.Photo) {
	woods := schema.NewWoods(p.EffSchema(), p.Aspect())
	if woods == nil {
		return
	}
	for _, r := range view {
		l := r.Line
		if l == nil || l.Photo != p.ID || l.From != nil {
			continue
		}
		k, foot, ok := woods.Foot(l.Points)
		if !ok {
			continue
		}
		c := *l
		c.Points = slices.Clone(l.Points)
		for i := range k {
			c.Points[i] = foot
		}
		c.Nodes = slices.DeleteFunc(slices.Clone(l.Nodes), func(n model.Node) bool { return n.At < k })
		if q := l.Label; q != nil && (woods.Contains(*q) || math.Hypot(q[0]-l.Points[0][0], (q[1]-l.Points[0][1])/p.Aspect()) < labelAtFoot) {
			c.Label = nil // le numéro suit le pied
		}
		r.Line = &c
	}
}
