package model

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/picto"
)

// Types d'annotation (Annotation.Kind).
const (
	AnnotPath  = "path"  // tracé libre (sentier, flèche, limite)
	AnnotText  = "text"  // texte d'indication
	AnnotPicto = "picto" // pictogramme (internal/picto)
	AnnotZone  = "zone"  // zone hachurée (interdiction, arrêté de protection…)
	AnnotBelay = "belay" // relais posé hors des voies (relais de rappel, arbre, sortie…), symboles d'internal/belay
)

// Styles d'un tracé libre (Annotation.Style ; vide = sentier).
const (
	StyleTrail = "sentier" // pointillés
	StyleArrow = "fleche"  // trait plein terminé par une pointe
	StyleLimit = "limite"  // tirets rouges
	StyleBoth  = "double"  // trait plein, une pointe à chaque bout
	StyleAbsei = "rappel"  // descente en rappel : trait mixte, pointe au bout
)

// Remplissages d'une zone (Annotation.Fill ; vide = hachures).
const (
	FillHatch   = "hachures"
	FillTint    = "teinte"  // aplat transparent
	FillOutline = "contour" // contour seul
)

// Plafonds des annotations.
const (
	MaxAnnotations    = 500
	MaxAnnotPoints    = 500
	MaxAnnotText      = 200
	MinAnnotSize      = 0.25
	MaxAnnotSize      = 4
	annotCoordMargin  = 0.05 // tolérance hors cadre des coordonnées normalisées
	DefaultAnnotSize  = 1.0
	defaultAnnotStyle = StyleTrail
)

// Annotation : élément libre dessiné sur une photo de secteur ou sur un
// panorama, hors des voies. Coordonnées normalisées (x fraction de la largeur,
// y fraction de la hauteur), comme les tracés.
//
//   - path : Points (2 au moins, lissés au rendu), Style ;
//   - zone : Points (3 au moins, polygone fermé), Text (motif), Period ;
//   - text : At, Text, Size ;
//   - picto : At, Picto, Size, Text (précision facultative, légende) ;
//   - belay : At, Belay (type de relais), Size, Text (précision facultative, légende).
//
// Color (#rrggbb) change la couleur d'un tracé, d'une zone ou d'un texte (vide : celle
// du style) ; Fill, le remplissage d'une zone.
type Annotation struct {
	Kind   string       `yaml:"kind" json:"kind"`
	Style  string       `yaml:"style,omitempty" json:"style,omitempty"`
	Picto  string       `yaml:"picto,omitempty" json:"picto,omitempty"`
	Belay  string       `yaml:"belay,omitempty" json:"belay,omitempty"`
	At     *[2]float64  `yaml:"at,omitempty" json:"at,omitempty"`
	Points [][2]float64 `yaml:"points,omitempty" json:"points,omitempty"`
	Text   string       `yaml:"text,omitempty" json:"text,omitempty"`
	Period string       `yaml:"period,omitempty" json:"period,omitempty"`
	Size   float64      `yaml:"size,omitempty" json:"size,omitempty"`
	Color  string       `yaml:"color,omitempty" json:"color,omitempty"`
	Fill   string       `yaml:"fill,omitempty" json:"fill,omitempty"`
	// Locked : verrouillée dans l'éditeur (ne se choisit plus sur la photo) ; sans effet sur le rendu.
	Locked bool `yaml:"locked,omitempty" json:"locked,omitempty"`
}

// AnnotStyles liste les styles de tracé libre.
func AnnotStyles() []string {
	return []string{StyleTrail, StyleArrow, StyleBoth, StyleAbsei, StyleLimit}
}

// AnnotFills liste les remplissages d'une zone.
func AnnotFills() []string { return []string{FillHatch, FillTint, FillOutline} }

// Couleurs par défaut des annotations (tracé selon son style, zone, texte).
var annotDefaultColor = map[string]string{
	StyleTrail: "#7a4a12", StyleArrow: "#111111", StyleBoth: "#111111", StyleAbsei: "#1565c0", StyleLimit: "#d40000",
	AnnotZone: "#d40000", AnnotText: "#111111",
}

// EffColor renvoie la couleur effective (#rrggbb) d'un tracé, d'une zone ou d'un texte ("" sinon).
func (a Annotation) EffColor() string {
	if a.Color != "" && (a.Kind == AnnotPath || a.Kind == AnnotZone || a.Kind == AnnotText) {
		return strings.ToLower(a.Color)
	}
	switch a.Kind {
	case AnnotPath:
		return annotDefaultColor[a.EffStyle()]
	case AnnotZone, AnnotText:
		return annotDefaultColor[a.Kind]
	}
	return ""
}

// EffFill renvoie le remplissage effectif d'une zone (hachures si vide).
func (a Annotation) EffFill() string {
	if a.Fill == "" {
		return FillHatch
	}
	return a.Fill
}

// ColorOK indique si s est une couleur #rrggbb.
func ColorOK(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// EffStyle renvoie le style effectif d'un tracé (sentier si vide).
func (a Annotation) EffStyle() string {
	if a.Style == "" {
		return defaultAnnotStyle
	}
	return a.Style
}

// EffSize renvoie le facteur de taille effectif (1 si absent).
func (a Annotation) EffSize() float64 {
	if a.Size == 0 {
		return DefaultAnnotSize
	}
	return a.Size
}

func coordOK(p [2]float64) bool {
	for _, v := range p {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -annotCoordMargin || v > 1+annotCoordMargin {
			return false
		}
	}
	return true
}

func annotText(field, s string, required bool) error {
	t := strings.TrimSpace(s)
	if required && t == "" {
		return fmt.Errorf("%s vide", field)
	}
	if utf8.RuneCountInString(t) > MaxAnnotText || !utf8.ValidString(t) || strings.ContainsAny(t, "\x00\n\r") {
		return fmt.Errorf("%s invalide (une ligne, %d caractères au plus)", field, MaxAnnotText)
	}
	return nil
}

// Validate contrôle une annotation (type, géométrie, textes).
func (a Annotation) Validate() error {
	if a.Size != 0 && !(a.Size >= MinAnnotSize && a.Size <= MaxAnnotSize) {
		return fmt.Errorf("size %v hors de [%v, %v]", a.Size, MinAnnotSize, MaxAnnotSize)
	}
	if len(a.Points) > MaxAnnotPoints {
		return fmt.Errorf("trop de points (%d au plus)", MaxAnnotPoints)
	}
	for i, p := range a.Points {
		if !coordOK(p) {
			return fmt.Errorf("point %d hors de la photo", i+1)
		}
	}
	if a.At != nil && !coordOK(*a.At) {
		return fmt.Errorf("position hors de la photo")
	}
	if err := annotText("period", a.Period, false); err != nil {
		return err
	}
	if a.Color != "" && !ColorOK(a.Color) {
		return fmt.Errorf("couleur %q invalide (#rrggbb)", a.Color)
	}
	if a.Fill != "" && (a.Kind != AnnotZone || !slices.Contains(AnnotFills(), a.Fill)) {
		return fmt.Errorf("remplissage %q invalide (zone : %s)", a.Fill, strings.Join(AnnotFills(), "|"))
	}
	switch a.Kind {
	case AnnotPath:
		if len(a.Points) < 2 {
			return fmt.Errorf("tracé : 2 points au moins")
		}
		if !slices.Contains(AnnotStyles(), a.EffStyle()) {
			return fmt.Errorf("style %q inconnu (%s)", a.Style, strings.Join(AnnotStyles(), "|"))
		}
		return annotText("text", a.Text, false)
	case AnnotZone:
		if len(a.Points) < 3 {
			return fmt.Errorf("zone : 3 points au moins")
		}
		return annotText("text", a.Text, false)
	case AnnotText:
		if a.At == nil {
			return fmt.Errorf("texte sans position (at)")
		}
		return annotText("text", a.Text, true)
	case AnnotPicto:
		if a.At == nil {
			return fmt.Errorf("pictogramme sans position (at)")
		}
		if !picto.Valid(a.Picto) {
			return fmt.Errorf("pictogramme %q inconnu (%s)", a.Picto, strings.Join(picto.IDs(), "|"))
		}
		return annotText("text", a.Text, false)
	case AnnotBelay:
		if a.At == nil {
			return fmt.Errorf("relais sans position (at)")
		}
		if !belay.Valid(a.Belay) {
			return fmt.Errorf("relais %q inconnu (%s)", a.Belay, strings.Join(belay.IDs(), "|"))
		}
		return annotText("text", a.Text, false)
	}
	return fmt.Errorf("type %q inconnu (path|text|picto|zone|belay)", a.Kind)
}

// ValidateAnnotations contrôle une liste d'annotations.
func ValidateAnnotations(list []Annotation) error {
	if len(list) > MaxAnnotations {
		return fmt.Errorf("trop d'annotations (%d au plus)", MaxAnnotations)
	}
	for i, a := range list {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("annotation %d : %w", i+1, err)
		}
	}
	return nil
}

var annotKeyOrder = []string{"kind", "style", "picto", "belay", "at", "points", "text", "period", "size", "color", "fill", "locked"}

// cleanAnnotations arrondit les coordonnées à 4 décimales et retire les espaces
// superflus des textes (forme écrite dans le YAML).
func cleanAnnotations(list []Annotation) []Annotation {
	out := make([]Annotation, len(list))
	r := func(p [2]float64) [2]float64 { return [2]float64{Round4(p[0]), Round4(p[1])} }
	for i, a := range list {
		c := Annotation{Kind: a.Kind, Style: a.Style, Picto: a.Picto, Belay: a.Belay, Color: strings.ToLower(a.Color), Fill: a.Fill, Text: strings.TrimSpace(a.Text), Period: strings.TrimSpace(a.Period), Size: math.Round(a.Size*100) / 100, Locked: a.Locked}
		if c.Kind == AnnotPath && c.Style == defaultAnnotStyle {
			c.Style = ""
		}
		if c.Kind == AnnotZone && c.Fill == FillHatch {
			c.Fill = ""
		}
		if c.Size == DefaultAnnotSize {
			c.Size = 0
		}
		if a.At != nil {
			p := r(*a.At)
			c.At = &p
		}
		for _, p := range a.Points {
			c.Points = append(c.Points, r(p))
		}
		out[i] = c
	}
	return out
}

func annotNode(a Annotation) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	setStr(m, "kind", a.Kind, false, annotKeyOrder)
	setStr(m, "style", a.Style, true, annotKeyOrder)
	setStr(m, "picto", a.Picto, true, annotKeyOrder)
	setStr(m, "belay", a.Belay, true, annotKeyOrder)
	if a.At != nil {
		mapSet(m, "at", pairNode(*a.At), annotKeyOrder)
	}
	if len(a.Points) > 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode}
		for _, p := range a.Points {
			seq.Content = append(seq.Content, pairNode(p))
		}
		mapSet(m, "points", seq, annotKeyOrder)
	}
	setStr(m, "text", a.Text, true, annotKeyOrder)
	setStr(m, "period", a.Period, true, annotKeyOrder)
	if a.Size != 0 {
		setScalar(m, "size", fmtNum(a.Size), "!!float", annotKeyOrder)
	}
	setStr(m, "color", a.Color, true, annotKeyOrder)
	setStr(m, "fill", a.Fill, true, annotKeyOrder)
	if a.Locked {
		setScalar(m, "locked", "true", "!!bool", annotKeyOrder)
	}
	return m
}

// setAnnotations écrit la clé annotations de m (liste vide : clé retirée ;
// liste inchangée : nœud conservé, commentaires compris). La liste est
// contrôlée avant écriture.
func setAnnotations(m *yaml.Node, list []Annotation, order []string) error {
	if err := ValidateAnnotations(list); err != nil {
		return err
	}
	list = cleanAnnotations(list)
	if len(list) == 0 {
		mapDel(m, "annotations")
		return nil
	}
	if _, cur := mapGet(m, "annotations"); cur != nil {
		var old []Annotation
		if cur.Decode(&old) == nil && reflect.DeepEqual(cleanAnnotations(old), list) {
			return nil
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, a := range list {
		seq.Content = append(seq.Content, annotNode(a))
	}
	mapSet(m, "annotations", seq, order)
	return nil
}
