package pdf

import (
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
	"github.com/puppetmaster/topos/internal/render"
)

// Annot : une annotation libre (coordonnées normalisées ; segments = c1x c1y
// c2x c2y x y comme ceux des voies). Textes bruts (jamais évalués par Typst).
type Annot struct {
	Kind  string       `json:"kind"`
	Style string       `json:"style,omitempty"`
	Start *[2]float64  `json:"start,omitempty"`
	Segs  [][6]float64 `json:"segs,omitempty"`
	Poly  [][2]float64 `json:"poly,omitempty"`
	// Heads : pointes d'un tracé fléché (polygones pleins, polyligne d'un chevron) ; Dot : rond plein au départ ;
	// LineW : épaisseur du trait d'un tracé fléché, en fraction de la largeur de l'image (pointes à l'échelle).
	Heads []Head      `json:"heads,omitempty"`
	Dot   *[2]float64 `json:"dot,omitempty"`
	LineW float64     `json:"line_w,omitempty"`
	At    [2]float64  `json:"at"`
	Size  float64     `json:"size"`
	Text  string      `json:"text,omitempty"`
	Picto string      `json:"picto,omitempty"`
	Belay string      `json:"belay,omitempty"`
	Color string      `json:"color,omitempty"`
	Fill  string      `json:"fill,omitempty"`
	// texte : police, gras, italique, fond, alignement, rotation, trait de rappel
	Font   string      `json:"font,omitempty"`
	Bold   bool        `json:"bold"` // toujours écrit : absent vaudrait gras dans le gabarit
	Italic bool        `json:"italic,omitempty"`
	Bg     string      `json:"bg,omitempty"`
	Align  string      `json:"align,omitempty"`
	Rotate float64     `json:"rotate,omitempty"`
	Leader *[2]float64 `json:"leader,omitempty"`
}

// Head : une pointe de flèche (render.HeadGeom).
type Head struct {
	Fill [][][2]float64 `json:"fill,omitempty"`
	Open [][2]float64   `json:"open,omitempty"`
}

// AnnotLegendItem : entrée de la légende (render.TopoLegend) : belay | halo | project |
// closed | picto | path | zone.
type AnnotLegendItem struct {
	Kind   string `json:"kind"`
	Picto  string `json:"picto,omitempty"`
	Belay  string `json:"belay,omitempty"`
	Style  string `json:"style,omitempty"`
	Color  string `json:"color,omitempty"`
	Fill   string `json:"fill,omitempty"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

// annots convertit les annotations d'une image (rapport aspect) pour data.json.
func annots(list []model.Annotation, aspect float64) []Annot {
	gs := render.AnnotLayout(list, aspect)
	out := []Annot{}
	for _, g := range gs {
		a := Annot{Kind: g.Kind, Style: g.Style, At: g.At, Size: g.Size, Text: g.Text, Picto: g.Picto, Belay: g.Belay, Color: g.Color, Fill: g.Fill, Poly: g.Poly,
			Font: g.Font, Bold: g.Bold, Italic: g.Italic, Bg: g.Bg, Align: g.Align, Rotate: g.Rotate, Leader: g.Leader}
		if len(g.Segs) > 0 {
			a.Start = &[2]float64{g.Segs[0].P0.X, g.Segs[0].P0.Y}
			for _, s := range g.Segs {
				a.Segs = append(a.Segs, [6]float64{s.C1.X, s.C1.Y, s.C2.X, s.C2.Y, s.P1.X, s.P1.Y})
			}
		}
		for _, h := range g.Heads {
			a.Heads = append(a.Heads, Head{Fill: h.Fill, Open: h.Open})
		}
		if len(g.Heads) > 0 {
			a.Dot, a.LineW = g.Dot, g.LineW
		}
		out = append(out, a)
	}
	return out
}

// legendItems : la légende du document pour data.json.
func legendItems(items []render.AnnotLegendItem) []AnnotLegendItem {
	out := []AnnotLegendItem{}
	for _, it := range items {
		out = append(out, AnnotLegendItem{Kind: it.Kind, Picto: it.Picto, Belay: it.Belay, Style: it.Style, Color: it.Color, Fill: it.Fill, Label: it.Label})
	}
	return out
}

// pictoSVGs : SVG autonome de chaque pictogramme, lu par le gabarit (image(bytes(…))).
func pictoSVGs() map[string]string {
	m := map[string]string{}
	for _, id := range picto.IDs() {
		m[id] = picto.SVG(id)
	}
	return m
}
