package model

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// CoverDesign : couverture composée dans l'éditeur (clé `cover_design:` de topo.yaml et de site.yaml) :
// cadrage de l'image de couverture, fond sans image, et textes posés librement. Les positions et les
// tailles sont relatives à la page (elles valent pour tous les formats).
type CoverDesign struct {
	// Focus : point de l'image gardé au centre du cadrage ([x, y] de 0 à 1 ; absent : le centre).
	Focus []float64 `yaml:"focus,omitempty,flow" json:"focus,omitempty"`
	// Color : fond de la couverture sans image (#rrggbb ; vide : la couleur d'accent du thème).
	Color string      `yaml:"color,omitempty" json:"color,omitempty"`
	Texts []CoverText `yaml:"texts,omitempty" json:"texts,omitempty"`
}

// CoverText : un texte de la couverture.
type CoverText struct {
	Text string `yaml:"text" json:"text"`
	// X : abscisse du point d'ancrage (de 0 à 1) : bord gauche, milieu ou bord droit du bloc selon Align.
	X float64 `yaml:"x" json:"x"`
	// Y : ordonnée du haut du bloc (de 0 à 1).
	Y float64 `yaml:"y" json:"y"`
	// W : largeur du bloc (de 0,05 à 1 de la largeur de la page) ; le texte y revient à la ligne.
	W float64 `yaml:"w,omitempty" json:"w,omitempty"`
	// Size : taille du texte, en pour cent de la hauteur de la page (0,5 à 40).
	Size float64 `yaml:"size" json:"size"`
	// Font : famille de police (thème ou système) ; vide : celle des titres du thème.
	Font   string `yaml:"font,omitempty" json:"font,omitempty"`
	Bold   bool   `yaml:"bold,omitempty" json:"bold,omitempty"`
	Italic bool   `yaml:"italic,omitempty" json:"italic,omitempty"`
	// Align : left | center | right (vide : center).
	Align string `yaml:"align,omitempty" json:"align,omitempty"`
	// Color : couleur du texte (#rrggbb ; vide : blanc). Outline : contour (vide : aucun).
	Color   string `yaml:"color,omitempty" json:"color,omitempty"`
	Outline string `yaml:"outline,omitempty" json:"outline,omitempty"`
	// Shadow : ombre portée, pour rester lisible sur une photo.
	Shadow bool `yaml:"shadow,omitempty" json:"shadow,omitempty"`
}

// Limites d'une couverture composée.
const (
	MaxCoverTexts    = 20
	MaxCoverTextLen  = 300
	MaxCoverFontName = 80
)

// CoverAligns : alignements d'un texte de couverture.
var CoverAligns = []string{"left", "center", "right"}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Validate vérifie une couverture composée (lue d'un fichier ou envoyée par l'éditeur).
func (d *CoverDesign) Validate() error {
	if d == nil {
		return nil
	}
	if len(d.Focus) != 0 && (len(d.Focus) != 2 || !in01(d.Focus[0]) || !in01(d.Focus[1])) {
		return fmt.Errorf("cover_design.focus : deux nombres de 0 à 1 attendus")
	}
	if d.Color != "" && !hexColor.MatchString(d.Color) {
		return fmt.Errorf("cover_design.color : couleur #rrggbb attendue (reçu %q)", d.Color)
	}
	if len(d.Texts) > MaxCoverTexts {
		return fmt.Errorf("cover_design : %d textes au plus", MaxCoverTexts)
	}
	for i, t := range d.Texts {
		w := fmt.Sprintf("cover_design.texts[%d]", i)
		switch {
		case strings.TrimSpace(t.Text) == "":
			return fmt.Errorf("%s : texte vide", w)
		case len([]rune(t.Text)) > MaxCoverTextLen:
			return fmt.Errorf("%s : %d caractères au plus", w, MaxCoverTextLen)
		case !in01(t.X) || !in01(t.Y):
			return fmt.Errorf("%s : x et y de 0 à 1", w)
		case t.W != 0 && (t.W < 0.05 || t.W > 1 || math.IsNaN(t.W)):
			return fmt.Errorf("%s : largeur (w) de 0,05 à 1", w)
		case !(t.Size >= 0.5 && t.Size <= 40):
			return fmt.Errorf("%s : taille de 0,5 à 40 (pour cent de la hauteur de la page)", w)
		case t.Align != "" && indexOf(CoverAligns, t.Align) < 0:
			return fmt.Errorf("%s : alignement left, center ou right", w)
		case t.Color != "" && !hexColor.MatchString(t.Color), t.Outline != "" && !hexColor.MatchString(t.Outline):
			return fmt.Errorf("%s : couleurs #rrggbb attendues", w)
		case len(t.Font) > MaxCoverFontName || strings.IndexFunc(t.Font, unicode.IsControl) >= 0 || strings.ContainsAny(t.Font, `"\`):
			return fmt.Errorf("%s : nom de police invalide", w)
		}
		for _, r := range t.Text {
			if unicode.IsControl(r) && r != '\n' {
				return fmt.Errorf("%s : caractère de contrôle", w)
			}
		}
	}
	return nil
}

func in01(x float64) bool { return x >= 0 && x <= 1 }

// Empty : rien à écrire (ni cadrage, ni fond, ni texte).
func (d *CoverDesign) Empty() bool {
	return d == nil || (len(d.Focus) == 0 && d.Color == "" && len(d.Texts) == 0)
}

// normalized : copie arrondie et nettoyée (valeurs par défaut omises), prête à écrire.
func (d *CoverDesign) normalized() *CoverDesign {
	c := &CoverDesign{Color: strings.ToLower(d.Color)}
	if len(d.Focus) == 2 && (Round4(d.Focus[0]) != 0.5 || Round4(d.Focus[1]) != 0.5) {
		c.Focus = []float64{Round4(d.Focus[0]), Round4(d.Focus[1])}
	}
	for _, t := range d.Texts {
		t.Text = strings.TrimRight(strings.ReplaceAll(t.Text, "\r", ""), "\n ")
		t.X, t.Y, t.W, t.Size = Round4(t.X), Round4(t.Y), Round4(t.W), Round2(t.Size)
		t.Font = strings.TrimSpace(t.Font)
		if t.Align == "center" {
			t.Align = ""
		}
		t.Color, t.Outline = strings.ToLower(t.Color), strings.ToLower(t.Outline)
		if t.Color == "#ffffff" {
			t.Color = ""
		}
		c.Texts = append(c.Texts, t)
	}
	return c
}

// setCoverDesign écrit (ou retire, si vide) la clé cover_design de root ; chaque texte sur une ligne.
func setCoverDesign(root *yaml.Node, d *CoverDesign, order []string) error {
	if d.Empty() {
		mapDel(root, "cover_design")
		return nil
	}
	var n yaml.Node
	if err := n.Encode(d.normalized()); err != nil {
		return err
	}
	if _, texts := mapGet(&n, "texts"); texts != nil {
		for _, t := range texts.Content {
			t.Style = yaml.FlowStyle
		}
	}
	mapSet(root, "cover_design", &n, order)
	return nil
}
