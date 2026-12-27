package site

import (
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
	"github.com/puppetmaster/topos/internal/render"
)

// AnnotView : une annotation dans la page (tracés et zones dans le SVG de
// l'image, textes et pictogrammes en éléments posés en pourcentage).
type AnnotView struct {
	Kind, Style, Picto string
	Belay              string // type de relais (belay)
	Path               string // d du tracé ou du contour de la zone (viewBox)
	// Heads : pointes d'un tracé fléché (d des polygones pleins, d de la polyligne d'un chevron) ; Dot : rond plein
	// au départ (centre et rayon, viewBox).
	Heads      []HeadView
	Dot        bool
	DotX, DotY float64
	DotR       float64
	Color      string // couleur effective (#rrggbb) : tracé, zone, texte
	ZoneFill   string // remplissage d'une zone (motif hachuré, teinte ou none)
	// Texte : classes (fond, alignement, graisse, italique), police (déclaration CSS sûre), rotation (degrés),
	// trait de rappel (d dans la viewBox, bout, couleur).
	TextClass        string
	FontCSS          template.CSS
	Rotate           float64
	LeaderD          string
	LeaderX, LeaderY float64
	LeaderColor      string
	X, Y             float64
	Size             float64
	Text             string
	Label            string // libellé du pictogramme (title / aria)
}

// HeadView : une pointe de flèche dans la viewBox (Fill : polygones pleins ; Open : polyligne, chevron).
type HeadView struct{ Fill, Open string }

// AnnotSet : les annotations d'une image et leur légende.
type AnnotSet struct {
	VBW, VBH int
	Items    []*AnnotView
	Legend   []render.AnnotLegendItem
	Pictos   []string
	Belays   []string
	Hatches  []string // couleurs (sans #) des zones hachurées : motifs annot-hatch-<couleur>
}

// HatchURL : motif hachuré d'une couleur (#rrggbb).
func HatchURL(color string) string { return "url(#annot-hatch-" + strings.TrimPrefix(color, "#") + ")" }

// zoneFill : remplissage SVG d'une zone.
func zoneFill(color, fill string) string {
	switch fill {
	case model.FillTint:
		return color
	case model.FillOutline:
		return "none"
	}
	return HatchURL(color)
}

// FillOpacity : opacité du remplissage d'une zone (teinte : transparente).
func (a *AnnotView) FillOpacity() string {
	if a.ZoneFill != "" && !strings.HasPrefix(a.ZoneFill, "url(") {
		return ".28"
	}
	return "1"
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
		if a.Kind == model.AnnotText || a.Kind == model.AnnotPicto || a.Kind == model.AnnotBelay {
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
	hatch := map[string]bool{}
	for _, g := range gs {
		v := &AnnotView{Kind: g.Kind, Style: g.Style, Picto: g.Picto, Belay: g.Belay, Color: g.Color, X: g.At[0] * 100, Y: g.At[1] * 100, Size: g.Size, Text: g.Text}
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
			poly := func(p [][2]float64, closed bool) string {
				var b strings.Builder
				for i, q := range p {
					if i == 0 {
						b.WriteString("M" + f(q[0], q[1]))
					} else {
						b.WriteString(" L" + f(q[0], q[1]))
					}
				}
				if closed && len(p) > 0 {
					b.WriteString(" Z")
				}
				return b.String()
			}
			for _, hg := range g.Heads {
				var hv HeadView
				var fill []string
				for _, p := range hg.Fill {
					fill = append(fill, poly(p, true))
				}
				hv.Fill, hv.Open = strings.Join(fill, " "), poly(hg.Open, false)
				v.Heads = append(v.Heads, hv)
			}
			if g.Dot != nil {
				v.Dot, v.DotX, v.DotY, v.DotR = true, g.Dot[0]*w, g.Dot[1]*h, 1.5*g.LineW*w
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
			v.ZoneFill = zoneFill(g.Color, g.Fill)
			if g.Fill == model.FillHatch {
				hatch[strings.TrimPrefix(g.Color, "#")] = true
			}
		case model.AnnotText:
			cls := []string{"bg-" + g.Bg, "al-" + g.Align}
			if !g.Bold {
				cls = append(cls, "rg")
			}
			if g.Italic {
				cls = append(cls, "it")
			}
			v.TextClass = " " + strings.Join(cls, " ")
			if g.Font != "" && model.FontNameOK(g.Font) {
				// nom contrôlé (ni guillemet, ni barre oblique inverse, ni ; { } < >) : déclaration sûre
				v.FontCSS = template.CSS(`font-family:"` + g.Font + `",var(--font-title)`)
			}
			v.Rotate = math.Round(g.Rotate*10) / 10
			if g.Leader != nil {
				v.LeaderD = "M" + f(g.At[0], g.At[1]) + " L" + f(g.Leader[0], g.Leader[1])
				v.LeaderX, v.LeaderY = g.Leader[0]*w, g.Leader[1]*h
				if v.LeaderColor = g.Color; v.LeaderColor == "#ffffff" {
					v.LeaderColor = "#111111"
				}
			}
		case model.AnnotBelay:
			v.Label = belay.Label(g.Belay, lang)
			if g.Text != "" {
				v.Label += " — " + g.Text
			}
		case model.AnnotPicto:
			v.Label = picto.Label(g.Picto, lang)
			if g.Text != "" {
				v.Label += " — " + g.Text
			}
		}
		s.Items = append(s.Items, v)
	}
	s.Legend = render.AnnotLegend(gs, lang)
	for _, it := range s.Legend {
		if it.Kind == model.AnnotZone && it.Fill == model.FillHatch {
			hatch[strings.TrimPrefix(it.Color, "#")] = true
		}
	}
	for c := range hatch {
		s.Hatches = append(s.Hatches, c)
	}
	slices.Sort(s.Hatches)
	s.Pictos = render.AnnotPictos(gs)
	s.Belays = render.AnnotBelays(gs)
	return s
}

// LegendFill : remplissage du symbole de légende d'une zone.
func LegendFill(it render.AnnotLegendItem) string { return zoneFill(it.Color, it.Fill) }

// annotHatch : motif hachuré des zones d'une couleur c (6 chiffres hexadécimaux,
// contrôlés par le modèle) : url(#annot-hatch-<c>).
func annotHatch(c string) string {
	return `<pattern id="annot-hatch-` + c + `" patternUnits="userSpaceOnUse" width="14" height="14" patternTransform="rotate(45)">` +
		`<rect width="5" height="14" fill="#` + c + `" fill-opacity="0.55"/></pattern>`
}

// annotSprite : symboles des pictogrammes et relais utilisés et motifs des
// zones (SVG constant d'internal/picto et d'internal/belay ; couleurs validées
// #rrggbb), à poser une fois dans la page. Les relais y prennent l'identifiant
// anbel-<type>, pour ne pas doubler ceux des voies (bel-<type>).
func annotSprite(sets ...*AnnotSet) template.HTML {
	used, bused, hatch := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, s := range sets {
		if s == nil {
			continue
		}
		for _, id := range s.Pictos {
			used[id] = true
		}
		for _, id := range s.Belays {
			bused[id] = true
		}
		for _, c := range s.Hatches {
			if model.ColorOK("#" + c) {
				hatch[c] = true
			}
		}
	}
	var b strings.Builder
	if len(hatch) > 0 {
		cs := make([]string, 0, len(hatch))
		for c := range hatch {
			cs = append(cs, c)
		}
		slices.Sort(cs)
		b.WriteString("<defs>")
		for _, c := range cs {
			b.WriteString(annotHatch(c))
		}
		b.WriteString("</defs>")
	}
	var ids, bids []string
	for _, id := range picto.IDs() {
		if used[id] {
			ids = append(ids, id)
		}
	}
	for _, id := range belay.IDs() {
		if bused[id] {
			bids = append(bids, id)
		}
	}
	if len(ids) > 0 {
		b.WriteString(picto.Symbols(ids...))
	}
	if len(bids) > 0 {
		b.WriteString(strings.ReplaceAll(belay.Symbols(bids...), `id="bel-`, `id="anbel-`))
	}
	return template.HTML(b.String()) // SVG constant (internal/picto, internal/belay) et couleurs validées
}

// legendSprite : symboles de la page Légende : relais (bel-<type>, comme sur les photos),
// pictogrammes et motifs des zones hachurées (SVG constant, couleurs validées #rrggbb).
func legendSprite(items []render.AnnotLegendItem) template.HTML {
	var b strings.Builder
	var bids, pids []string
	hatch := map[string]bool{}
	for _, it := range items {
		switch it.Kind {
		case model.AnnotBelay:
			bids = append(bids, it.Belay)
		case model.AnnotPicto:
			pids = append(pids, it.Picto)
		case model.AnnotZone:
			if c := strings.TrimPrefix(it.Color, "#"); it.Fill == model.FillHatch && model.ColorOK("#"+c) && !hatch[c] {
				hatch[c] = true
				b.WriteString("<defs>" + annotHatch(c) + "</defs>")
			}
		}
	}
	if len(bids) > 0 {
		b.WriteString(belay.Symbols(bids...))
	}
	if len(pids) > 0 {
		b.WriteString(picto.Symbols(pids...))
	}
	return template.HTML(b.String()) // SVG constant (internal/picto, internal/belay) et couleurs validées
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
