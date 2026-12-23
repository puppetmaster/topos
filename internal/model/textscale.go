package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"

	"gopkg.in/yaml.v3"
)

// Bornes admises pour un facteur de taille de texte (thème, photo, voie).
const (
	MinTextScale = 0.3
	MaxTextScale = 3.0
)

// ValidTextScale indique si v est un facteur de taille de texte acceptable
// (NaN refusé).
func ValidTextScale(v float64) bool { return v >= MinTextScale && v <= MaxTextScale }

// TextScale : facteurs multiplicatifs de la taille du texte écrit sur les
// tracés d'une photo. Les clés absentes valent 1. Dans le YAML : un nombre
// (valable pour les trois) ou une table { grade, name, badge }.
type TextScale struct {
	Grade float64 `yaml:"grade" json:"grade"`
	Name  float64 `yaml:"name" json:"name"`
	Badge float64 `yaml:"badge" json:"badge"`
}

// UnmarshalYAML accepte un nombre ou une table ; les valeurs hors bornes sont
// lues telles quelles (Check les signale).
func (s *TextScale) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		var v float64
		if err := n.Decode(&v); err != nil {
			return i18n.Errorf("ligne %d : text_scale doit être un nombre ou une table { grade, name, badge }", n.Line)
		}
		*s = TextScale{v, v, v}
	case yaml.MappingNode:
		*s = TextScale{1, 1, 1}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, vn := n.Content[i], n.Content[i+1]
			var dst *float64
			switch k.Value {
			case "grade":
				dst = &s.Grade
			case "name":
				dst = &s.Name
			case "badge":
				dst = &s.Badge
			default:
				return i18n.Errorf("ligne %d : text_scale : clé inconnue %q (grade|name|badge)", k.Line, k.Value)
			}
			if err := vn.Decode(dst); err != nil {
				return i18n.Errorf("ligne %d : text_scale.%s doit être un nombre", vn.Line, k.Value)
			}
		}
	default:
		return i18n.Errorf("ligne %d : text_scale doit être un nombre ou une table { grade, name, badge }", n.Line)
	}
	return nil
}

// Eff renvoie les facteurs effectifs (1, 1, 1 pour nil).
func (s *TextScale) Eff() TextScale {
	if s == nil {
		return TextScale{1, 1, 1}
	}
	return *s
}

// Valid indique si les trois facteurs sont dans les bornes.
func (s TextScale) Valid() bool {
	return ValidTextScale(s.Grade) && ValidTextScale(s.Name) && ValidTextScale(s.Badge)
}

// round2 arrondit les trois facteurs à 2 décimales.
func (s TextScale) round2() TextScale {
	return TextScale{Round2(s.Grade), Round2(s.Name), Round2(s.Badge)}
}

// IsOne indique si les trois facteurs valent 1 (après arrondi à 2 décimales).
func (s TextScale) IsOne() bool { return s.round2() == TextScale{1, 1, 1} }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
