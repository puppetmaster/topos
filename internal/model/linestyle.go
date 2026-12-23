package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Style d'un tracé : épaisseur, trait et liseré. Réglé dans le thème (lines), puis par photo
// (line_style) et par tracé de voie (line.style) : l'épaisseur se multiplie d'un niveau à
// l'autre, le trait et le liseré du niveau le plus précis l'emportent.

// Bornes du facteur d'épaisseur.
const (
	MinLineWidth = 0.3
	MaxLineWidth = 3.0
)

// Valeurs de LineStyle.Dash.
const (
	DashSolid  = "solid"
	DashDotted = "dotted"
	DashDashed = "dashed"
)

// Valeurs particulières de LineStyle.Halo (sinon une couleur #rrggbb).
const (
	HaloAuto = "auto" // blanc, presque noir sous une couleur claire
	HaloNone = "none"
)

// Dashes : valeurs admises de LineStyle.Dash.
var Dashes = []string{DashSolid, DashDotted, DashDashed}

// LineStyle : style d'un tracé. Champs vides (0, "") : hérités du niveau au-dessus.
type LineStyle struct {
	// Width : facteur d'épaisseur du trait (0 = 1), multiplié par celui des niveaux au-dessus.
	Width float64 `yaml:"width,omitempty" json:"width,omitempty"`
	// Dash : solid | dotted | dashed.
	Dash string `yaml:"dash,omitempty" json:"dash,omitempty"`
	// Halo : liseré autour du trait : auto | none | #rrggbb.
	Halo string `yaml:"halo,omitempty" json:"halo,omitempty"`
}

// IsZero indique un style vide (tout hérité).
func (s LineStyle) IsZero() bool { return s == LineStyle{} }

// Validate vérifie les valeurs (vides admises).
func (s LineStyle) Validate() error {
	if s.Width != 0 && !(s.Width >= MinLineWidth && s.Width <= MaxLineWidth) {
		return i18n.Errorf("width %v hors de [%v, %v]", s.Width, MinLineWidth, MaxLineWidth)
	}
	if s.Dash != "" && !slices.Contains(Dashes, s.Dash) {
		return i18n.Errorf("dash %q inconnu (%s)", s.Dash, strings.Join(Dashes, "|"))
	}
	if s.Halo != "" && s.Halo != HaloAuto && s.Halo != HaloNone && !isHexColor(s.Halo) {
		return i18n.Errorf("halo %q invalide (auto | none | #rrggbb)", s.Halo)
	}
	return nil
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// Normalized : style aux valeurs arrondies et en minuscules (couleur), pour l'écriture.
func (s LineStyle) Normalized() LineStyle {
	s.Width = math.Round(s.Width*100) / 100
	if s.Width == 1 {
		s.Width = 0
	}
	s.Halo = strings.ToLower(s.Halo)
	return s
}

// setLineStyle écrit la table key ({ width, dash, halo } en flux) ; clé retirée si le style
// est vide, nœud inchangé si la valeur est la même.
func setLineStyle(n *yaml.Node, key string, st *LineStyle, order []string) error {
	if st == nil {
		mapDel(n, key)
		return nil
	}
	if err := st.Validate(); err != nil {
		return fmt.Errorf("%s : %w", key, err)
	}
	s := st.Normalized()
	if s.IsZero() {
		mapDel(n, key)
		return nil
	}
	if _, cur := mapGet(n, key); cur != nil {
		var old LineStyle
		if cur.Decode(&old) == nil && old.Normalized() == s {
			return nil
		}
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	if s.Width != 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "width"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: fmtNum(s.Width)})
	}
	if s.Dash != "" {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "dash"}, &yaml.Node{Kind: yaml.ScalarNode, Value: s.Dash})
	}
	if s.Halo != "" {
		v := &yaml.Node{Kind: yaml.ScalarNode, Value: s.Halo}
		if strings.HasPrefix(s.Halo, "#") {
			v.Style = yaml.DoubleQuotedStyle // sinon un commentaire
		}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "halo"}, v)
	}
	mapSet(n, key, m, order)
	return nil
}
