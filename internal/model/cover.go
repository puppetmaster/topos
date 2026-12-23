package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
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
	// Shapes : formes et dessins à main levée, dans l'ordre du dessin (derrière les textes, sauf Front).
	Shapes []CoverShape `yaml:"shapes,omitempty" json:"shapes,omitempty"`
}

// CoverShape : une forme de la couverture. Coordonnées relatives à la page (x à sa largeur, y à sa hauteur ; un peu
// au-delà de 0 à 1 pour déborder dans le fond perdu), épaisseurs et rayons en pour cent de sa hauteur.
type CoverShape struct {
	// Kind : rect | ellipse | image (boîte X, Y, W, H) ; line (deux points) ; path (tracé à main levée : courbe
	// lisse passant par Points).
	Kind   string       `yaml:"kind" json:"kind"`
	X      float64      `yaml:"x,omitempty" json:"x,omitempty"`
	Y      float64      `yaml:"y,omitempty" json:"y,omitempty"`
	W      float64      `yaml:"w,omitempty" json:"w,omitempty"`
	H      float64      `yaml:"h,omitempty" json:"h,omitempty"`
	Points [][2]float64 `yaml:"points,omitempty,flow" json:"points,omitempty"`
	// Fill : remplissage (rect, ellipse ; vide : aucun). Stroke, Width : couleur et épaisseur du trait (vide ou 0 : aucun).
	Fill   string  `yaml:"fill,omitempty" json:"fill,omitempty"`
	Stroke string  `yaml:"stroke,omitempty" json:"stroke,omitempty"`
	Width  float64 `yaml:"width,omitempty" json:"width,omitempty"`
	// Opacity : de 0,05 à 1 (0 ou absent : opaque).
	Opacity float64 `yaml:"opacity,omitempty" json:"opacity,omitempty"`
	// Radius : coins arrondis d'un rectangle.
	Radius float64 `yaml:"radius,omitempty" json:"radius,omitempty"`
	// Arrow : pointe de flèche au bout d'un trait (line).
	Arrow bool `yaml:"arrow,omitempty" json:"arrow,omitempty"`
	// Front : dessinée devant les textes.
	Front bool `yaml:"front,omitempty" json:"front,omitempty"`
	// File : image posée (kind image), relative au dossier du topo ou du site, comme cover. Abs : chemin
	// résolu au chargement ; URL : adresse pour l'éditeur (ni l'une ni l'autre ne s'écrit).
	File string `yaml:"file,omitempty" json:"file,omitempty"`
	Abs  string `yaml:"-" json:"-"`
	URL  string `yaml:"-" json:"url,omitempty"`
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
	MaxCoverShapes   = 100
	MaxCoverPoints   = 20000 // points de tous les tracés à main levée
)

// CoverShapeKinds : sortes de formes de couverture.
var CoverShapeKinds = []string{"rect", "ellipse", "image", "line", "path"}

// CoverAligns : alignements d'un texte de couverture.
var CoverAligns = []string{"left", "center", "right"}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Validate vérifie une couverture composée (lue d'un fichier ou envoyée par l'éditeur).
func (d *CoverDesign) Validate() error {
	if d == nil {
		return nil
	}
	if len(d.Focus) != 0 && (len(d.Focus) != 2 || !in01(d.Focus[0]) || !in01(d.Focus[1])) {
		return i18n.Errorf("cover_design.focus : deux nombres de 0 à 1 attendus")
	}
	if d.Color != "" && !hexColor.MatchString(d.Color) {
		return i18n.Errorf("cover_design.color : couleur #rrggbb attendue (reçu %q)", d.Color)
	}
	if len(d.Texts) > MaxCoverTexts {
		return i18n.Errorf("cover_design : %d textes au plus", MaxCoverTexts)
	}
	for i, t := range d.Texts {
		w := fmt.Sprintf("cover_design.texts[%d]", i)
		switch {
		case strings.TrimSpace(t.Text) == "":
			return i18n.Errorf("%s : texte vide", w)
		case len([]rune(t.Text)) > MaxCoverTextLen:
			return i18n.Errorf("%s : %d caractères au plus", w, MaxCoverTextLen)
		case !in01(t.X) || !in01(t.Y):
			return i18n.Errorf("%s : x et y de 0 à 1", w)
		case t.W != 0 && (t.W < 0.05 || t.W > 1 || math.IsNaN(t.W)):
			return i18n.Errorf("%s : largeur (w) de 0,05 à 1", w)
		case !(t.Size >= 0.5 && t.Size <= 40):
			return i18n.Errorf("%s : taille de 0,5 à 40 (pour cent de la hauteur de la page)", w)
		case t.Align != "" && indexOf(CoverAligns, t.Align) < 0:
			return i18n.Errorf("%s : alignement left, center ou right", w)
		case t.Color != "" && !hexColor.MatchString(t.Color), t.Outline != "" && !hexColor.MatchString(t.Outline):
			return i18n.Errorf("%s : couleurs #rrggbb attendues", w)
		case len(t.Font) > MaxCoverFontName || strings.IndexFunc(t.Font, unicode.IsControl) >= 0 || strings.ContainsAny(t.Font, `"\`):
			return i18n.Errorf("%s : nom de police invalide", w)
		}
		for _, r := range t.Text {
			if unicode.IsControl(r) && r != '\n' {
				return i18n.Errorf("%s : caractère de contrôle", w)
			}
		}
	}
	if len(d.Shapes) > MaxCoverShapes {
		return i18n.Errorf("cover_design : %d formes au plus", MaxCoverShapes)
	}
	npts := 0
	for i, sh := range d.Shapes {
		npts += len(sh.Points)
		if err := sh.validate(); err != nil {
			return i18n.Errorf("cover_design.shapes[%d] : %w", i, err)
		}
	}
	if npts > MaxCoverPoints {
		return i18n.Errorf("cover_design : %d points de tracé au plus", MaxCoverPoints)
	}
	return nil
}

// inPage : coordonnée dans la page ou son voisinage (fond perdu, débord volontaire).
func inPage(x float64) bool { return x >= -0.5 && x <= 1.5 }

func (sh *CoverShape) validate() error {
	for _, c := range []string{sh.Fill, sh.Stroke} {
		if c != "" && !hexColor.MatchString(c) {
			return i18n.Errorf("couleur #rrggbb attendue (reçu %q)", c)
		}
	}
	switch {
	case !(sh.Width >= 0 && sh.Width <= 5):
		return i18n.Errorf("épaisseur de 0 à 5")
	case sh.Opacity != 0 && !(sh.Opacity >= 0.05 && sh.Opacity <= 1):
		return i18n.Errorf("opacité de 0,05 à 1")
	case !(sh.Radius >= 0 && sh.Radius <= 50):
		return i18n.Errorf("rayon de 0 à 50")
	}
	stroked := sh.Stroke != "" && sh.Width > 0
	switch sh.Kind {
	case "rect", "ellipse":
		switch {
		case !inPage(sh.X) || !inPage(sh.Y) || !(sh.W > 0 && sh.W <= 2) || !(sh.H > 0 && sh.H <= 2):
			return i18n.Errorf("position ou taille hors de la page")
		case len(sh.Points) != 0:
			return i18n.Errorf("points inattendus pour un %s", sh.Kind)
		case sh.Fill == "" && !stroked:
			return i18n.Errorf("ni remplissage ni trait : forme invisible")
		}
	case "image":
		switch {
		case len(sh.File) > 512 || !IsRaster(sh.File):
			return i18n.Errorf("image JPEG, PNG, WebP ou GIF attendue (reçu %q)", sh.File)
		case !inPage(sh.X) || !inPage(sh.Y) || !(sh.W > 0 && sh.W <= 2) || !(sh.H > 0 && sh.H <= 2):
			return i18n.Errorf("position ou taille hors de la page")
		case len(sh.Points) != 0 || sh.Fill != "" || sh.Stroke != "" || sh.Radius != 0 || sh.Arrow:
			return i18n.Errorf("une image n'a ni points, ni remplissage, ni trait")
		}
	case "line", "path":
		n := len(sh.Points)
		switch {
		case sh.Kind == "line" && n != 2, sh.Kind == "path" && n < 2:
			return i18n.Errorf("%d point(s) : un trait en a deux, un tracé deux au moins", n)
		case !stroked:
			return i18n.Errorf("trait sans couleur ni épaisseur : invisible")
		case sh.Fill != "":
			return i18n.Errorf("un trait n'a pas de remplissage")
		}
		for _, p := range sh.Points {
			if !inPage(p[0]) || !inPage(p[1]) {
				return i18n.Errorf("point hors de la page")
			}
		}
	default:
		return i18n.Errorf("forme %q inconnue (rect, ellipse, image, line, path)", sh.Kind)
	}
	return nil
}

func in01(x float64) bool { return x >= 0 && x <= 1 }

// Empty : rien à écrire (ni cadrage, ni fond, ni texte).
func (d *CoverDesign) Empty() bool {
	return d == nil || (len(d.Focus) == 0 && d.Color == "" && len(d.Texts) == 0 && len(d.Shapes) == 0)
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
	for _, sh := range d.Shapes {
		sh.X, sh.Y, sh.W, sh.H = Round4(sh.X), Round4(sh.Y), Round4(sh.W), Round4(sh.H)
		sh.Width, sh.Opacity, sh.Radius = Round2(sh.Width), Round2(sh.Opacity), Round2(sh.Radius)
		if sh.Opacity >= 1 {
			sh.Opacity = 0
		}
		sh.Fill, sh.Stroke = strings.ToLower(sh.Fill), strings.ToLower(sh.Stroke)
		pts := make([][2]float64, len(sh.Points))
		for i, p := range sh.Points {
			pts[i] = [2]float64{Round4(p[0]), Round4(p[1])}
		}
		sh.Points = pts
		if len(pts) == 0 {
			sh.Points = nil
		}
		c.Shapes = append(c.Shapes, sh)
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
	for _, k := range []string{"texts", "shapes"} {
		if _, list := mapGet(&n, k); list != nil {
			for _, t := range list.Content {
				t.Style = yaml.FlowStyle
			}
		}
	}
	mapSet(root, "cover_design", &n, order)
	return nil
}

// resolveImages résout les images posées (kind image) : relatives à base, confinées à root, taille contrôlée.
func (d *CoverDesign) resolveImages(root, base, where string) error {
	if d == nil {
		return nil
	}
	for i := range d.Shapes {
		sh := &d.Shapes[i]
		if sh.Kind != "image" || sh.File == "" {
			continue
		}
		field := fmt.Sprintf("cover_design.shapes[%d].file", i)
		abs, err := safefs.Resolve(root, base, sh.File)
		if err != nil {
			return refErr(where, field, sh.File, err)
		}
		if err := checkSize(where, field, abs); err != nil {
			return err
		}
		sh.Abs = abs
	}
	return nil
}

// checkNewImages vérifie (existence, format) les images posées qui ne sont pas déjà dans le fichier (old).
func (d *CoverDesign) checkNewImages(old *yaml.Node, topoDir, baseDir string) error {
	if d == nil {
		return nil
	}
	known := map[string]bool{}
	if _, n := mapGet(old, "cover_design"); n != nil {
		if _, sh := mapGet(n, "shapes"); sh != nil {
			for _, e := range sh.Content {
				if _, f := mapGet(e, "file"); f != nil {
					known[f.Value] = true
				}
			}
		}
	}
	for _, sh := range d.Shapes {
		if sh.Kind == "image" && !known[sh.File] {
			if err := checkImageFileIn(topoDir, baseDir, "image de la couverture", sh.File); err != nil {
				return err
			}
		}
	}
	return nil
}
