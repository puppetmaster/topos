package site

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
	"github.com/puppetmaster/topos/internal/render"
)

// AnnotView : une annotation dans la page (tracés et zones dans le SVG de
// l'image, textes et pictogrammes en éléments posés en pourcentage).
type AnnotView struct {
	Kind, Style, Picto string
	Path               string // d du tracé ou du contour de la zone (viewBox)
	Arrow              string // d de la pointe d'une flèche
	X, Y               float64
	Size               float64
	Text               string
	Label              string // libellé du pictogramme (title / aria)
}

// AnnotSet : les annotations d'une image et leur légende.
type AnnotSet struct {
	VBW, VBH int
	Items    []*AnnotView
	Legend   []render.AnnotLegendItem
	Pictos   []string
}

// Shapes : tracés et zones (dans le SVG).
func (s *AnnotSet) Shapes() []*AnnotView {
	var out []*AnnotView
	for _, a := range s.Items {
		if a.Kind == model.AnnotPath || a.Kind == model.AnnotZone {
			out = append(out, a)
		}
	}
	return out
}

// Marks : textes et pictogrammes (éléments posés).
func (s *AnnotSet) Marks() []*AnnotView {
	var out []*AnnotView
	for _, a := range s.Items {
		if a.Kind == model.AnnotText || a.Kind == model.AnnotPicto {
			out = append(out, a)
		}
	}
	return out
}

// annotSet construit les annotations d'une image (nil s'il n'y en a pas).
func annotSet(list []model.Annotation, aspect float64, lang string) *AnnotSet {
	gs := render.AnnotLayout(list, aspect)
	if len(gs) == 0 {
		return nil
	}
	s := &AnnotSet{VBW: 1000, VBH: int(1000/aspect + 0.5)}
	w, h := float64(s.VBW), float64(s.VBH)
	f := func(x, y float64) string { return fmt.Sprintf("%.1f %.1f", x*w, y*h) }
	for _, g := range gs {
		v := &AnnotView{Kind: g.Kind, Style: g.Style, Picto: g.Picto, X: g.At[0] * 100, Y: g.At[1] * 100, Size: g.Size, Text: g.Text}
		switch g.Kind {
		case model.AnnotPath:
			var b strings.Builder
			for i, sg := range g.Segs {
				if i == 0 {
					b.WriteString("M" + f(sg.P0.X, sg.P0.Y))
				}
				b.WriteString(" C" + f(sg.C1.X, sg.C1.Y) + " " + f(sg.C2.X, sg.C2.Y) + " " + f(sg.P1.X, sg.P1.Y))
			}
			v.Path = b.String()
			if g.Arrow != nil {
				a := g.Arrow
				v.Arrow = "M" + f(a[0][0], a[0][1]) + " L" + f(a[1][0], a[1][1]) + " L" + f(a[2][0], a[2][1]) + " Z"
			}
		case model.AnnotZone:
			var b strings.Builder
			for i, p := range g.Poly {
				if i == 0 {
					b.WriteString("M" + f(p[0], p[1]))
				} else {
					b.WriteString(" L" + f(p[0], p[1]))
				}
			}
			v.Path = b.String() + " Z"
		case model.AnnotPicto:
			v.Label = picto.Label(g.Picto, lang)
			if g.Text != "" {
				v.Label += " — " + g.Text
			}
		}
		s.Items = append(s.Items, v)
	}
	s.Legend = render.AnnotLegend(gs, lang)
	s.Pictos = render.AnnotPictos(gs)
	return s
}

// annotHatch : motif hachuré des zones (url(#annot-hatch)).
const annotHatch = `<defs><pattern id="annot-hatch" patternUnits="userSpaceOnUse" width="14" height="14" patternTransform="rotate(45)">` +
	`<rect width="5" height="14" fill="#d40000" fill-opacity="0.55"/></pattern></defs>`

// annotSprite : symboles des pictogrammes utilisés et motif des zones (SVG
// constant d'internal/picto), à poser une fois dans la page.
func annotSprite(sets ...*AnnotSet) template.HTML {
	used := map[string]bool{}
	any := false
	for _, s := range sets {
		if s == nil {
			continue
		}
		any = true
		for _, id := range s.Pictos {
			used[id] = true
		}
	}
	if !any {
		return ""
	}
	var ids []string
	for _, id := range picto.IDs() {
		if used[id] {
			ids = append(ids, id)
		}
	}
	out := template.HTML(annotHatch) // SVG constant
	if len(ids) > 0 {
		out += template.HTML(picto.Symbols(ids...)) // SVG constant de internal/picto
	}
	return out
}

// imgAspect : rapport largeur / hauteur d'une image (1 si inconnu).
func imgAspect(im *Image) float64 {
	if im == nil || im.W <= 0 || im.H <= 0 {
		return 1
	}
	return float64(im.W) / float64(im.H)
}

// panoView : arguments du gabarit « panorama ».
type panoView struct {
	Root    string
	Img     *Image
	Caption template.HTML
	Annots  *AnnotSet
	Sprite  template.HTML
}
