package render

import (
	"math"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
)

// AnnotGeom : une annotation prête à dessiner (coordonnées normalisées).
type AnnotGeom struct {
	Kind, Style, Picto string
	Text, Period       string
	Size               float64 // facteur effectif (1 = taille de base)
	// Segs : tracé lissé (path) ; Poly : contour fermé (zone).
	Segs []geom.Bezier
	Poly [][2]float64
	// Arrow : pointe d'une flèche (sommet, côté gauche, côté droit).
	Arrow *[3][2]float64
	// At : position (text, picto) ; centre approximatif d'une zone.
	At [2]float64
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
		g := AnnotGeom{Kind: a.Kind, Style: a.EffStyle(), Picto: a.Picto, Text: strings.TrimSpace(a.Text), Period: strings.TrimSpace(a.Period), Size: a.EffSize()}
		if a.Kind != model.AnnotPath {
			g.Style = ""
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
			if g.Style == model.StyleArrow {
				g.Arrow = arrowHead(g.Segs[len(g.Segs)-1], aspect)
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
	// Kind : picto | zone ; Picto : identifiant du pictogramme.
	Kind, Picto string
	Label       string
	// Detail : motif et période d'une zone, précision d'un pictogramme.
	Detail string
}

// AnnotLegend renvoie les entrées de légende des annotations : un pictogramme
// par type utilisé (ordre canonique ; la précision du premier qui en porte une),
// puis chaque zone (motif, période).
func AnnotLegend(gs []AnnotGeom, lang string) []AnnotLegendItem {
	detail := map[string]string{}
	used := map[string]bool{}
	var zones []AnnotLegendItem
	zoneLabel := "Zone interdite"
	if lang != "fr" {
		zoneLabel = "No-climbing zone"
	}
	for _, g := range gs {
		switch g.Kind {
		case model.AnnotPicto:
			used[g.Picto] = true
			if detail[g.Picto] == "" {
				detail[g.Picto] = g.Text
			}
		case model.AnnotZone:
			d := g.Text
			if g.Period != "" {
				if d != "" {
					d += " — "
				}
				d += g.Period
			}
			zones = append(zones, AnnotLegendItem{Kind: model.AnnotZone, Label: zoneLabel, Detail: d})
		}
	}
	var out []AnnotLegendItem
	for _, id := range picto.IDs() {
		if used[id] {
			out = append(out, AnnotLegendItem{Kind: model.AnnotPicto, Picto: id, Label: picto.Label(id, lang), Detail: detail[id]})
		}
	}
	return append(out, zones...)
}

// AnnotZoneWarnings renvoie le texte d'avertissement de chaque zone qui porte
// un motif ou une période (« Zone interdite : motif — période »).
func AnnotZoneWarnings(gs []AnnotGeom, lang string) []string {
	var out []string
	for _, it := range AnnotLegend(gs, lang) {
		if it.Kind == model.AnnotZone && it.Detail != "" {
			out = append(out, it.Label+" : "+it.Detail)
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
