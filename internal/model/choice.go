// Voies choisies : une voie mise en avant par les rédacteurs (clé `choice:` d'une voie, format 6),
// notée d'une à trois dégaines. Chacune a sa fiche détaillée dans un chapitre du PDF (après les
// secteurs de son site) et, si le topo le demande (pdf.booklet), dans un fascicule à part par site.

package model

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/i18n"
	"gopkg.in/yaml.v3"
)

// FormatChoice : premier format qui connaît `choice:` (voies) et `pdf.booklet` (topo.yaml).
const FormatChoice = 6

// Bornes d'une voie choisie.
const (
	MinDraws = 1
	MaxDraws = 3
	// FullPageDraws : à partir de ce nombre de dégaines, la fiche occupe une page entière (une
	// demi-page en dessous).
	FullPageDraws = 3
	// MaxChoiceText : longueur maximale (caractères) de chaque texte de la fiche.
	MaxChoiceText = 2000
	// MinFrameSide : plus petit côté d'un cadre de zoom, en fraction de la photo.
	MinFrameSide = 0.05
)

// Choice : la voie est choisie. Draws : 1 (belle voie), 2 (très belle), 3 (incontournable).
// Why, Crux, Tips : textes de la fiche (Markdown), facultatifs. Frame : cadre du zoom sur la photo
// du tracé principal (Route.Line), [x, y, largeur, hauteur] en fractions de la photo ; nil : cadre
// automatique autour du tracé (voir AutoFrame).
type Choice struct {
	Draws int         `yaml:"draws" json:"draws"`
	Why   string      `yaml:"why,omitempty" json:"why"`
	Crux  string      `yaml:"crux,omitempty" json:"crux"`
	Tips  string      `yaml:"tips,omitempty" json:"tips"`
	Frame *[4]float64 `yaml:"frame,omitempty" json:"frame"`
}

// FullPage indique une fiche sur une page entière.
func (c *Choice) FullPage() bool { return c != nil && c.Draws >= FullPageDraws }

// Validate : dégaines, longueur des textes, cadre dans la photo.
func (c *Choice) Validate() error {
	if c == nil {
		return nil
	}
	if c.Draws < MinDraws || c.Draws > MaxDraws {
		return i18n.Errorf("choice.draws %d : de %d à %d dégaines", c.Draws, MinDraws, MaxDraws)
	}
	for _, f := range []struct{ key, s string }{{"why", c.Why}, {"crux", c.Crux}, {"tips", c.Tips}} {
		if n := utf8.RuneCountInString(f.s); n > MaxChoiceText {
			return i18n.Errorf("choice.%s : %d caractères, %d au plus", f.key, n, MaxChoiceText)
		}
	}
	if c.Frame != nil && !ValidFrame(*c.Frame) {
		return i18n.Errorf("choice.frame %v : cadre hors de la photo ([x, y, largeur, hauteur] en fractions, côtés de %g au moins)", *c.Frame, MinFrameSide)
	}
	return nil
}

// ValidFrame : un cadre [x, y, w, h] dans la photo, côtés d'au moins MinFrameSide.
func ValidFrame(f [4]float64) bool {
	const e = 1e-6
	for _, v := range f {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	x, y, w, h := f[0], f[1], f[2], f[3]
	return x >= -e && y >= -e && w >= MinFrameSide-e && h >= MinFrameSide-e && x+w <= 1+e && y+h <= 1+e
}

// NormChoice : la voie choisie telle qu'elle s'écrit (textes sans espaces autour, cadre arrondi) ;
// nil reste nil.
func NormChoice(c *Choice) *Choice {
	if c == nil {
		return nil
	}
	n := &Choice{Draws: c.Draws, Why: strings.TrimSpace(c.Why), Crux: strings.TrimSpace(c.Crux), Tips: strings.TrimSpace(c.Tips)}
	if c.Frame != nil {
		f := *c.Frame
		for i := range f {
			f[i] = Round4(f[i])
		}
		n.Frame = &f
	}
	return n
}

// Chosen : la voie est choisie.
// Hors de MinDraws à MaxDraws (fichier non vérifié, brouillon), la voie n'est pas choisie : ChoiceLabels n'est jamais indexé hors bornes.
func (r *Route) Chosen() bool {
	return r.Choice != nil && r.Choice.Draws >= MinDraws && r.Choice.Draws <= MaxDraws
}

// AutoFrame : cadre du zoom autour de points (fractions de la photo), avec une marge, au moins
// un quart de la photo de côté, gardé dans la photo. Sans point : la photo entière.
func AutoFrame(pts [][2]float64) [4]float64 {
	if len(pts) == 0 {
		return [4]float64{0, 0, 1, 1}
	}
	x0, y0, x1, y1 := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts[1:] {
		x0, y0 = min(x0, p[0]), min(y0, p[1])
		x1, y1 = max(x1, p[0]), max(y1, p[1])
	}
	const pad, minSide = 0.06, 0.25
	fit := func(a, b float64) (float64, float64) {
		a, b = a-pad, b+pad
		if d := minSide - (b - a); d > 0 {
			a, b = a-d/2, b+d/2
		}
		// gardé dans la photo en le décalant (sa taille reste), rogné seulement s'il la dépasse
		if a < 0 {
			a, b = 0, b-a
		}
		if b > 1 {
			a, b = a-(b-1), 1
		}
		return math.Max(0, a), b
	}
	x0, x1 = fit(x0, x1)
	y0, y1 = fit(y0, y1)
	return [4]float64{Round4(x0), Round4(y0), Round4(x1 - x0), Round4(y1 - y0)}
}

// ChoiceLabels : nom de chaque nombre de dégaines (index 1 à 3), pour le PDF, le site et l'éditeur.
var ChoiceLabels = [MaxDraws + 1]string{"", i18n.K("Belle voie"), i18n.K("Très belle voie"), i18n.K("Incontournable")}

// ChoiceLabel : le nom de n dégaines, vide hors de MinDraws à MaxDraws.
func ChoiceLabel(n int) string {
	if n < MinDraws || n > MaxDraws {
		return ""
	}
	return ChoiceLabels[n]
}

// choiceKeyOrder : ordre des clés de `choice:`.
var choiceKeyOrder = []string{"draws", "why", "crux", "tips", "frame"}

// applyChoice écrit la voie choisie dans le nœud de la voie n (nil : clé retirée). Le nœud `choice:`
// déjà écrit est réutilisé (ses commentaires sont gardés).
func applyChoice(n *yaml.Node, c *Choice) error {
	if c == nil {
		mapDel(n, "choice")
		return nil
	}
	c = NormChoice(c)
	if err := c.Validate(); err != nil {
		return err
	}
	// une fiche se lit mieux en bloc : la voie écrite en flux ({ num: …, name: … }) passe en bloc
	n.Style &^= yaml.FlowStyle
	m := subMap(n, "choice", routeKeyOrder)
	m.Style &^= yaml.FlowStyle
	setScalar(m, "draws", strconv.Itoa(c.Draws), "!!int", choiceKeyOrder)
	setStr(m, "why", c.Why, true, choiceKeyOrder)
	setStr(m, "crux", c.Crux, true, choiceKeyOrder)
	setStr(m, "tips", c.Tips, true, choiceKeyOrder)
	if c.Frame == nil {
		mapDel(m, "frame")
		return nil
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, v := range c.Frame {
		seq.Content = append(seq.Content, scalarNode(fmtFloat(v), "!!float"))
	}
	mapSet(m, "frame", seq, choiceKeyOrder)
	return nil
}

// ChoiceFrame : photo du zoom d'une voie choisie (celle de son tracé principal) et cadre du zoom :
// Choice.Frame, sinon AutoFrame autour du tracé effectif (départ commun compris) et de ses autres
// départs. ok faux sans tracé principal utilisable. routes : les voies du secteur.
func ChoiceFrame(routes []*Route, r *Route) (photo string, frame [4]float64, ok bool) {
	if r.Line == nil || len(r.Line.Points) < 2 {
		return "", frame, false
	}
	if r.Choice != nil && r.Choice.Frame != nil && ValidFrame(*r.Choice.Frame) {
		return r.Line.Photo, *r.Choice.Frame, true
	}
	return r.Line.Photo, AutoFrame(r.FramePoints(routes)), true
}

// FramePoints : points du tracé principal de la voie à garder dans le zoom : tracé effectif
// (départ commun compris, à défaut le tracé propre), autres départs et pastille placée à la main.
func (r *Route) FramePoints(routes []*Route) [][2]float64 {
	if r.Line == nil {
		return nil
	}
	l := r.Line
	if el, err := EffectiveLine(routes, r); err == nil && el != nil {
		l = el
	}
	pts := slices.Clone(l.Points)
	for _, s := range r.Line.Starts {
		pts = append(pts, s.Points...)
	}
	if r.Line.Label != nil {
		pts = append(pts, *r.Line.Label)
	}
	return pts
}

// HasChoices : une voie au moins du site est choisie.
func (st *Site) HasChoices() bool { return st.NumChoices() > 0 }

// NumChoices : nombre de voies choisies du site.
func (st *Site) NumChoices() int {
	n := 0
	for _, s := range st.Sectors {
		for _, r := range s.Routes {
			if r.Chosen() {
				n++
			}
		}
	}
	return n
}
