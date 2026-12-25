package render

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
	"strings"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
)

// AnnotGeom : une annotation prête à dessiner (coordonnées normalisées).
type AnnotGeom struct {
	Kind, Style, Picto string
	Belay              string // type de relais (belay)
	Text, Period       string
	// Color : couleur effective (#rrggbb) d'un tracé, d'une zone, d'un texte ; Fill : remplissage d'une zone.
	Color, Fill string
	Size        float64 // facteur effectif (1 = taille de base)
	// Segs : tracé lissé (path) ; Poly : contour fermé (zone).
	Segs []geom.Bezier
	Poly [][2]float64
	// Arrow : pointe d'une flèche (sommet, côté gauche, côté droit) ; Arrow0 : celle du départ (double).
	Arrow, Arrow0 *[3][2]float64
	// At : position (text, picto) ; centre approximatif d'une zone.
	At [2]float64
	// Texte : lignes, police (vide : celle des titres), gras, italique, fond, alignement, rotation (degrés),
	// bout du trait de rappel.
	Lines        []string
	Font         string
	Bold, Italic bool
	Bg, Align    string
	Rotate       float64
	Leader       *[2]float64
}

// Tailles de base, en fraction de la largeur de l'image.
const (
	AnnotPictoSize = 0.045  // côté d'un pictogramme
	AnnotTextSize  = 0.0175 // corps d'un texte (celui des cotations)
	annotArrowLen  = 0.022  // longueur de la pointe d'une flèche
)

// AnnotLayout calcule la géométrie des annotations d'une image de rapport
// aspect = largeur / hauteur. Les annotations invalides sont ignorées.
func AnnotLayout(list []model.Annotation, aspect float64) []AnnotGeom {
	if aspect <= 0 || math.IsNaN(aspect) || math.IsInf(aspect, 0) {
		aspect = 1
	}
	var out []AnnotGeom
	for _, a := range list {
		if a.Validate() != nil {
			continue
		}
		g := AnnotGeom{Kind: a.Kind, Style: a.EffStyle(), Picto: a.Picto, Belay: a.Belay, Text: strings.TrimSpace(a.Text), Period: strings.TrimSpace(a.Period), Size: a.EffSize(), Color: a.EffColor()}
		if a.Kind != model.AnnotPath {
			g.Style = ""
		}
		if a.Kind == model.AnnotZone {
			g.Fill = a.EffFill()
		}
		if a.Kind == model.AnnotText {
			g.Lines, g.Font, g.Bold, g.Italic, g.Bg, g.Rotate, g.Leader = a.Lines(), strings.TrimSpace(a.Font), a.Bold(), a.Italic, a.EffBg(), a.Rotate, a.Leader
			g.Text = strings.Join(g.Lines, "\n")
			if g.Align = a.Align; g.Align == "" {
				g.Align = "center"
			}
		}
		if a.At != nil {
			g.At = *a.At
		}
		switch a.Kind {
		case model.AnnotPath:
			pts := make([]geom.Point, len(a.Points))
			for i, p := range a.Points {
				pts[i] = geom.Point{X: p[0], Y: p[1]}
			}
			g.Segs = geom.SmoothAspect(pts, aspect)
			if len(g.Segs) == 0 {
				continue
			}
			switch g.Style {
			case model.StyleArrow, model.StyleAbsei, model.StyleLink:
				g.Arrow = arrowHead(g.Segs[len(g.Segs)-1], aspect)
			case model.StyleBoth:
				g.Arrow = arrowHead(g.Segs[len(g.Segs)-1], aspect)
				g.Arrow0 = arrowHead(reverse(g.Segs[0]), aspect)
			}
		case model.AnnotZone:
			g.Poly = append([][2]float64(nil), a.Points...)
			var cx, cy float64
			for _, p := range a.Points {
				cx, cy = cx+p[0], cy+p[1]
			}
			n := float64(len(a.Points))
			g.At = [2]float64{cx / n, cy / n}
		}
		out = append(out, g)
	}
	return out
}

// reverse : le segment b parcouru à l'envers (pointe au départ d'un tracé).
func reverse(b geom.Bezier) geom.Bezier {
	return geom.Bezier{P0: b.P1, C1: b.C2, C2: b.C1, P1: b.P0}
}

// arrowHead : pointe au bout du segment b, orientée selon sa tangente finale
// (calculée en pixels : x multiplié par aspect).
func arrowHead(b geom.Bezier, aspect float64) *[3][2]float64 {
	tip := b.P1
	from := b.C2
	if math.Hypot((tip.X-from.X)*aspect, tip.Y-from.Y) < 1e-6 {
		from = b.C1
	}
	if math.Hypot((tip.X-from.X)*aspect, tip.Y-from.Y) < 1e-6 {
		from = b.P0
	}
	dx, dy := (tip.X-from.X)*aspect, tip.Y-from.Y
	l := math.Hypot(dx, dy)
	if l < 1e-9 {
		return nil
	}
	dx, dy = dx/l, dy/l
	// longueur en fraction de la largeur : en pixels normalisés par la hauteur, × aspect
	L := annotArrowLen * aspect
	W := L * 0.55
	bx, by := tip.X*aspect-dx*L, tip.Y-dy*L
	left := [2]float64{(bx - dy*W) / aspect, by + dx*W}
	right := [2]float64{(bx + dy*W) / aspect, by - dx*W}
	return &[3][2]float64{{tip.X, tip.Y}, left, right}
}

// AnnotLegendItem : une entrée de légende des annotations.
type AnnotLegendItem struct {
	// Kind : picto | belay | path | zone ; Picto : identifiant du pictogramme ; Belay : type de relais ;
	// Style : style d'un chemin.
	Kind, Picto, Belay, Style string
	// Color, Fill : couleur et remplissage d'une zone (symbole de légende).
	Color, Fill string
	// NoClimb : zone interdite (rouge hachurée, celle par défaut) ; elle seule avertit.
	NoClimb bool
	Label   string
	// Detail : motif et période d'une zone, précision d'un pictogramme.
	Detail string
}

// AnnotLegend renvoie les entrées de légende des annotations : un pictogramme
// par type utilisé (ordre canonique ; la précision du premier qui en porte une ;
// pas ceux qui se comprennent seuls, picto.Plain), un relais par type, chaque
// chemin qui porte un libellé (ou une descente en rappel, ou un linkup), une fois par style, couleur et libellé, puis chaque zone (motif,
// période). Une zone rouge hachurée (celle par défaut) est une zone interdite ;
// les autres, une zone.
func AnnotLegend(gs []AnnotGeom, lang string) []AnnotLegendItem {
	var paths []AnnotLegendItem
	pathSeen := map[string]bool{}
	detail := map[string]string{}
	used := map[string]bool{}
	bDetail := map[string]string{}
	bUsed := map[string]bool{}
	var zones []AnnotLegendItem
	for _, g := range gs {
		switch g.Kind {
		case model.AnnotPicto:
			if picto.Plain(g.Picto) {
				continue // un arbre se comprend sans légende
			}
			used[g.Picto] = true
			if detail[g.Picto] == "" {
				detail[g.Picto] = g.Text
			}
		case model.AnnotPath:
			label := g.Text
			if label == "" && g.Style == model.StyleAbsei {
				label = i18n.T(lang, "Descente en rappel")
			}
			if label == "" && g.Style == model.StyleLink {
				label = i18n.T(lang, "Linkup possible")
			}
			if k := g.Style + "\x00" + g.Color + "\x00" + label; label != "" && !pathSeen[k] {
				pathSeen[k] = true
				paths = append(paths, AnnotLegendItem{Kind: model.AnnotPath, Style: g.Style, Color: g.Color, Label: label})
			}
		case model.AnnotBelay:
			bUsed[g.Belay] = true
			if bDetail[g.Belay] == "" {
				bDetail[g.Belay] = g.Text
			}
		case model.AnnotZone:
			d := g.Text
			if g.Period != "" {
				if d != "" {
					d += " — "
				}
				d += g.Period
			}
			zones = append(zones, AnnotLegendItem{Kind: model.AnnotZone, Label: zoneLabel(g, lang), Detail: d, Color: g.Color, Fill: g.Fill, NoClimb: zoneNoClimb(g)})
		}
	}
	var out []AnnotLegendItem
	for _, id := range picto.IDs() {
		if used[id] {
			out = append(out, AnnotLegendItem{Kind: model.AnnotPicto, Picto: id, Label: picto.Label(id, lang), Detail: detail[id]})
		}
	}
	for _, id := range belay.IDs() {
		if bUsed[id] {
			out = append(out, AnnotLegendItem{Kind: model.AnnotBelay, Belay: id, Label: belay.Label(id, lang), Detail: bDetail[id]})
		}
	}
	out = append(out, paths...)
	return append(out, zones...)
}

// zoneNoClimb indique une zone interdite : rouge et hachurée (la zone par défaut).
func zoneNoClimb(g AnnotGeom) bool {
	return g.Color == model.Annotation{Kind: model.AnnotZone}.EffColor() && g.Fill == model.FillHatch
}

func zoneLabel(g AnnotGeom, lang string) string {
	if zoneNoClimb(g) {
		return i18n.T(lang, "Zone interdite")
	}
	return i18n.T(lang, "Zone")
}

// AnnotZoneWarnings renvoie le texte d'avertissement de chaque zone qui porte
// un motif ou une période (« Zone interdite : motif — période »).
func AnnotZoneWarnings(gs []AnnotGeom, lang string) []string {
	var out []string
	for _, it := range AnnotLegend(gs, lang) {
		if it.Kind == model.AnnotZone && it.Detail != "" && it.NoClimb {
			out = append(out, it.Label+" : "+it.Detail)
		}
	}
	return out
}

// AnnotFonts renvoie les polices nommées par les textes (ordre d'apparition, sans doublon).
func AnnotFonts(list []model.Annotation) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range list {
		f := strings.TrimSpace(a.Font)
		if a.Kind == model.AnnotText && f != "" && !seen[strings.ToLower(f)] {
			seen[strings.ToLower(f)] = true
			out = append(out, f)
		}
	}
	return out
}

// AnnotBelays renvoie les types de relais posés en annotation (ordre canonique).
func AnnotBelays(gs []AnnotGeom) []string {
	used := map[string]bool{}
	for _, g := range gs {
		if g.Kind == model.AnnotBelay {
			used[g.Belay] = true
		}
	}
	var out []string
	for _, id := range belay.IDs() {
		if used[id] {
			out = append(out, id)
		}
	}
	return out
}

// AnnotPictos renvoie les pictogrammes utilisés (ordre canonique).
func AnnotPictos(gs []AnnotGeom) []string {
	used := map[string]bool{}
	for _, g := range gs {
		if g.Kind == model.AnnotPicto {
			used[g.Picto] = true
		}
	}
	var out []string
	for _, id := range picto.IDs() {
		if used[id] {
			out = append(out, id)
		}
	}
	return out
}
