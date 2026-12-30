package theme

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/themes"
)

// Variantes embarquées : de simples theme.yaml (themes/<nom>/theme.yaml) posés sur le thème
// par défaut, dont ils reprennent les gabarits et les polices. On les choisit par
// « theme: <nom> » dans topo.yaml, ou comme base d'un thème local (« base: <nom> » dans son
// theme.yaml, ce que fait l'onglet Apparence de l'éditeur).

// Variant : une variante embarquée, pour l'éditeur.
type Variant struct {
	Name        string      `json:"name"`
	Label       string      `json:"label"`
	Description string      `json:"description"`
	Look        VariantLook `json:"look"`
}

// VariantLook : de quoi dessiner une vignette de la variante dans l'éditeur (couleurs résolues sur le
// thème par défaut, disposition de la liste, forme des pastilles, style des titres).
type VariantLook struct {
	Text       string      `json:"text"`
	Muted      string      `json:"muted"`
	Background string      `json:"background"`
	Accent     string      `json:"accent"`
	Badge      string      `json:"badge"`
	Bands      [][2]string `json:"bands"` // [fond, texte] des niveaux 3 à 8
	Layout     string      `json:"layout"`
	BadgeShape string      `json:"badge_shape"`
	Titles     string      `json:"titles"`
	Corners    float64     `json:"corners"`
	Duotone    bool        `json:"duotone,omitempty"`
	Pattern    string      `json:"pattern,omitempty"`
	Schema     bool        `json:"schema,omitempty"`
}

// variantOrder : ordre de présentation dans l'éditeur (les styles sobres d'abord) ; les autres suivent par nom.
var variantOrder = []string{"default", "sobre", "compact", "balisage", "relief", "affiche", "schema"}

func variantLook(name string) VariantLook {
	th, err := FromYAML([]byte("base: " + name + "\n"))
	if err != nil {
		return VariantLook{}
	}
	c := th.Colors
	l := VariantLook{Text: c.Text, Muted: c.Muted, Background: c.Background, Accent: c.Accent, Badge: c.Badge,
		Layout: th.RouteLayout(), BadgeShape: th.BadgeShape(), Titles: th.PDF.Titles, Corners: th.PDF.Corners,
		Duotone: len(th.Look.Duotone) == 2, Pattern: th.Look.Pattern, Schema: th.Look.Schema}
	for _, k := range []string{"3", "4", "5", "6", "7", "8"} {
		if b, ok := c.Bands[k]; ok {
			l.Bands = append(l.Bands, [2]string{b.BG, b.Text})
		}
	}
	return l
}

// Variants renvoie les variantes embarquées, « default » d'abord puis par nom.
func Variants() []Variant {
	out := []Variant{}
	ents, _ := fs.ReadDir(themes.FS, ".")
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		b, err := fs.ReadFile(themes.FS, e.Name()+"/theme.yaml")
		if err != nil {
			continue
		}
		var d struct {
			Label       string `yaml:"label"`
			Description string `yaml:"description"`
		}
		_ = yaml.Unmarshal(b, &d)
		out = append(out, Variant{e.Name(), d.Label, d.Description, variantLook(e.Name())})
	}
	rank := func(n string) int {
		if i := slices.Index(variantOrder, n); i >= 0 {
			return i
		}
		return len(variantOrder)
	}
	slices.SortStableFunc(out, func(a, b Variant) int { return rank(a.Name) - rank(b.Name) })
	return out
}

// VariantNames : noms des variantes embarquées.
func VariantNames() []string {
	var out []string
	for _, v := range Variants() {
		out = append(out, v.Name)
	}
	return out
}

// IsVariant indique si name est une variante embarquée autre que « default ».
func IsVariant(name string) bool {
	if name == "" || name == "default" || !fs.ValidPath(name) {
		return false
	}
	_, err := fs.Stat(themes.FS, name+"/theme.yaml")
	return err == nil
}

// addVariant pose la variante embarquée name sur t (fichiers et valeurs).
func (t *Theme) addVariant(name string) error {
	sub, err := fs.Sub(themes.FS, name)
	if err != nil {
		return err
	}
	t.layers = append([]fs.FS{sub}, t.layers...)
	if err := t.overlayYAML(sub); err != nil {
		return i18n.Errorf("variante %q : %w", name, err)
	}
	t.Base = ""
	return nil
}

// readBase lit la clé base du theme.yaml de f (vide si absent).
func readBase(f fs.FS) (string, error) {
	b, err := fs.ReadFile(f, "theme.yaml")
	if err != nil {
		return "", nil
	}
	var d struct {
		Base string `yaml:"base"`
	}
	if err := yaml.NewDecoder(bytes.NewReader(b)).Decode(&d); err != nil && !errors.Is(err, io.EOF) {
		return "", i18n.Errorf("theme.yaml : %w", err)
	}
	return d.Base, nil
}

// BaseDefaults renvoie le thème de référence d'un thème local de base base : le thème par
// défaut, ou la variante embarquée (valeurs « d'origine » de l'onglet Apparence).
func BaseDefaults(base string) (*Theme, error) {
	if IsVariant(base) {
		return Load("", base, false)
	}
	return Defaults()
}

// HostedOK : le thème name du topo topoDir est permis dans le service hébergé. Un thème est
// du code (gabarits, JavaScript, Typst) : seuls sont permis le thème intégré, ses variantes et
// un thème local réduit à des réglages (theme.yaml, la sauvegarde .bak et un dossier fonts/),
// tel que la page Apparence le crée. Règle commune à l'aperçu et à la publication.
func HostedOK(topoDir, name string) bool {
	if name == "" || name == "default" || IsVariant(name) {
		return true
	}
	if Resolve(topoDir, name).Mode != ModeLocal {
		return false
	}
	dir := name
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(topoDir, dir)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		switch e.Name() {
		case "theme.yaml", "theme.yaml.bak":
			if !e.Type().IsRegular() {
				return false
			}
		case "fonts":
		default:
			return false
		}
	}
	return true
}

// Builtin dit si le fichier name du thème est celui d'un thème embarqué (et non une surcharge
// d'un thème utilisateur) : la mention « Réalisé avec croquis » n'est garantie que par les
// gabarits embarqués, croquis l'ajoute lui-même aux autres.
func (t *Theme) Builtin(name string) bool {
	b, err := t.ReadFile(name)
	if err != nil {
		return false
	}
	ents, _ := fs.ReadDir(themes.FS, ".")
	for _, e := range ents {
		if e.IsDir() {
			if eb, err := fs.ReadFile(themes.FS, e.Name()+"/"+name); err == nil && bytes.Equal(b, eb) {
				return true
			}
		}
	}
	return false
}
