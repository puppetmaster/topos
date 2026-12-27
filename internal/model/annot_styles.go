package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Styles d'annotation enregistrés (`annot_styles:` de topo.yaml) : des réglages nommés, partagés par toutes les
// photos et tous les panoramas du topo (« Sentier d'accès » brun épais, « Avertissement » rouge sur étiquette…).
// Un style porte le type et ses réglages, jamais de position ni de texte.

// Plafonds des styles enregistrés.
const (
	MaxAnnotStyles    = 50
	MaxAnnotStyleName = 40
)

// AnnotStyle : un style d'annotation enregistré.
type AnnotStyle struct {
	Name string `yaml:"name" json:"name"`
	// Kind : path | text | picto | belay | zone ; les autres champs, ceux d'Annotation.
	Kind   string  `yaml:"kind" json:"kind"`
	Style  string  `yaml:"style,omitempty" json:"style,omitempty"`
	Head   string  `yaml:"head,omitempty" json:"head,omitempty"`
	Picto  string  `yaml:"picto,omitempty" json:"picto,omitempty"`
	Belay  string  `yaml:"belay,omitempty" json:"belay,omitempty"`
	Size   float64 `yaml:"size,omitempty" json:"size,omitempty"`
	Color  string  `yaml:"color,omitempty" json:"color,omitempty"`
	Fill   string  `yaml:"fill,omitempty" json:"fill,omitempty"`
	Font   string  `yaml:"font,omitempty" json:"font,omitempty"`
	Weight string  `yaml:"weight,omitempty" json:"weight,omitempty"`
	Italic bool    `yaml:"italic,omitempty" json:"italic,omitempty"`
	Bg     string  `yaml:"bg,omitempty" json:"bg,omitempty"`
	Align  string  `yaml:"align,omitempty" json:"align,omitempty"`
}

var annotStyleKeyOrder = []string{"name", "kind", "style", "head", "picto", "belay", "size", "color", "fill", "font", "weight", "italic", "bg", "align"}

// Validate contrôle un style : nom, puis ses réglages comme ceux d'une annotation du même type.
func (s AnnotStyle) Validate() error {
	n := strings.TrimSpace(s.Name)
	if n == "" || utf8.RuneCountInString(n) > MaxAnnotStyleName || strings.IndexFunc(n, unicode.IsControl) >= 0 {
		return i18n.Errorf("nom de style %q invalide (1 à %d caractères)", s.Name, MaxAnnotStyleName)
	}
	at := [2]float64{0.5, 0.5}
	a := Annotation{Kind: s.Kind, Style: s.Style, Head: s.Head, Picto: s.Picto, Belay: s.Belay, Size: s.Size, Color: s.Color, Fill: s.Fill,
		Font: s.Font, Weight: s.Weight, Italic: s.Italic, Bg: s.Bg, Align: s.Align}
	switch s.Kind {
	case AnnotPath:
		a.Points = [][2]float64{{0, 0}, {1, 1}}
	case AnnotZone:
		a.Points = [][2]float64{{0, 0}, {1, 0}, {1, 1}}
	case AnnotText:
		a.At, a.Text = &at, "x"
	case AnnotPicto, AnnotBelay:
		a.At = &at
	}
	if err := a.Validate(); err != nil {
		return i18n.Errorf("style « %s » : %w", n, err)
	}
	return nil
}

// ValidateAnnotStyles contrôle une liste de styles (noms uniques sans égard à la casse).
func ValidateAnnotStyles(list []AnnotStyle) error {
	if len(list) > MaxAnnotStyles {
		return i18n.Errorf("trop de styles d'annotation (%d au plus)", MaxAnnotStyles)
	}
	seen := map[string]bool{}
	for _, s := range list {
		if err := s.Validate(); err != nil {
			return err
		}
		k := strings.ToLower(strings.TrimSpace(s.Name))
		if seen[k] {
			return i18n.Errorf("style « %s » en double", strings.TrimSpace(s.Name))
		}
		seen[k] = true
	}
	return nil
}

func annotStyleNode(s AnnotStyle) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	set := func(k, v string) { setStr(m, k, v, true, annotStyleKeyOrder) }
	set("name", strings.TrimSpace(s.Name))
	set("kind", s.Kind)
	set("style", s.Style)
	if s.Head != HeadDefault {
		set("head", s.Head)
	}
	set("picto", s.Picto)
	set("belay", s.Belay)
	if s.Size != 0 && s.Size != DefaultAnnotSize {
		setScalar(m, "size", fmtNum(s.Size), "!!float", annotStyleKeyOrder)
	}
	set("color", strings.ToLower(s.Color))
	if s.Kind != AnnotZone || s.Fill != FillHatch {
		set("fill", s.Fill)
	}
	set("font", strings.TrimSpace(s.Font))
	if s.Weight == "regular" {
		set("weight", s.Weight)
	}
	if s.Italic {
		setScalar(m, "italic", "true", "!!bool", annotStyleKeyOrder)
	}
	if s.Bg != BgLabel {
		set("bg", s.Bg)
	}
	if s.Align != "center" {
		set("align", s.Align)
	}
	return m
}

// SaveTopoAnnotStyles écrit la clé `annot_styles:` de topo.yaml (liste vide : clé retirée), en gardant le reste du
// fichier et ses commentaires. modTimeNano : date du fichier lu par le client (0 : sans contrôle) ; renvoie la
// nouvelle date.
func SaveTopoAnnotStyles(topoDir string, list []AnnotStyle, modTimeNano int64) (int64, error) {
	if err := ValidateAnnotStyles(list); err != nil {
		return 0, invalid(err)
	}
	path := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if len(list) == 0 {
		mapDel(root, "annot_styles")
	} else {
		seq := &yaml.Node{Kind: yaml.SequenceNode}
		for _, s := range list {
			seq.Content = append(seq.Content, annotStyleNode(s))
		}
		mapSet(root, "annot_styles", seq, topoKeyOrder)
		for _, s := range list {
			if s.Head != "" && s.Head != HeadDefault {
				raiseFormat(root, FormatHead)
			}
		}
	}
	return writeDocValid(path, doc, base, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}
