// Package theme charge un thème : le thème embarqué sert de base, un dossier de
// thème utilisateur surcharge fichier par fichier.
package theme

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/themes"
)

// Theme est un thème résolu.
type Theme struct {
	Name   string `yaml:"name"`
	Fonts  Fonts  `yaml:"fonts"`
	Colors Colors `yaml:"colors"`

	layers []fs.FS // du plus prioritaire au moins prioritaire
}

// Fonts : familles de polices.
type Fonts struct {
	Title string `yaml:"title" json:"title"`
	Body  string `yaml:"body" json:"body"`
}

// Colors : couleurs du thème.
type Colors struct {
	Text       string            `yaml:"text"`
	Muted      string            `yaml:"muted"`
	Background string            `yaml:"background"`
	Accent     string            `yaml:"accent"`
	Badge      string            `yaml:"badge"`
	Bands      map[string]string `yaml:"bands"`
}

// Load charge le thème "name" : nom embarqué ou chemin (relatif à baseDir).
func Load(baseDir, name string) (*Theme, error) {
	def, err := fs.Sub(themes.FS, "default")
	if err != nil {
		return nil, err
	}
	t := &Theme{}
	if err := yaml.Unmarshal(mustRead(def, "theme.yaml"), t); err != nil {
		return nil, fmt.Errorf("theme.yaml embarqué : %w", err)
	}
	t.layers = []fs.FS{def}
	if name == "" || name == "default" {
		return t, nil
	}
	if sub, err := fs.Sub(themes.FS, name); err == nil {
		if _, err := fs.Stat(sub, "theme.yaml"); err == nil {
			t.layers = append([]fs.FS{sub}, t.layers...)
			return t, t.overlayYAML(sub)
		}
	}
	dir := name
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(baseDir, dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("thème %q introuvable (%s)", name, dir)
	}
	sub := os.DirFS(dir)
	t.layers = append([]fs.FS{sub}, t.layers...)
	return t, t.overlayYAML(sub)
}

func (t *Theme) overlayYAML(f fs.FS) error {
	b, err := fs.ReadFile(f, "theme.yaml")
	if err != nil {
		return nil // pas de theme.yaml : on garde les valeurs par défaut
	}
	return yaml.Unmarshal(b, t) // fusionne dans les valeurs existantes
}

func mustRead(f fs.FS, name string) []byte {
	b, err := fs.ReadFile(f, name)
	if err != nil {
		panic(err)
	}
	return b
}

// ReadFile lit un fichier du thème (surcharge utilisateur prioritaire).
func (t *Theme) ReadFile(name string) ([]byte, error) {
	for _, l := range t.layers {
		if b, err := fs.ReadFile(l, name); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("fichier de thème introuvable : %s", name)
}

// Files liste les fichiers (chemins relatifs, séparateur "/") sous prefix, union des couches.
func (t *Theme) Files(prefix string) []string {
	set := map[string]bool{}
	for _, l := range t.layers {
		_ = fs.WalkDir(l, prefix, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				set[p] = true
			}
			return nil
		})
	}
	var out []string
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Export écrit les fichiers du thème sous prefix dans dstDir (en gardant les chemins).
func (t *Theme) Export(prefix, dstDir string) error {
	for _, f := range t.Files(prefix) {
		b, err := t.ReadFile(f)
		if err != nil {
			return err
		}
		dst := filepath.Join(dstDir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// BandColor renvoie la couleur d'une bande (gris pour une bande inconnue).
func (t *Theme) BandColor(band string) string {
	if c, ok := t.Colors.Bands[band]; ok {
		return c
	}
	return t.Colors.Bands["?"]
}

// TextOn renvoie "#ffffff" ou "#111111" selon le contraste avec le fond hex.
func TextOn(hex string) string {
	r, g, b := parseHex(hex)
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	if l > 0.30 {
		return "#111111"
	}
	return "#ffffff"
}

func parseHex(h string) (r, g, b float64) {
	h = strings.TrimPrefix(h, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)
}
