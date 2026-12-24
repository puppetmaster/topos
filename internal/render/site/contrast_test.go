package site

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// Contraste du thème par défaut (WCAG AA : 4,5 : 1 pour le texte) : les couples texte / fond
// principaux du CSS, en clair et en sombre.

func luminance(hex string) float64 {
	ch := func(s string) float64 {
		v, _ := strconv.ParseUint(s, 16, 8)
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(hex[1:3]) + 0.7152*ch(hex[3:5]) + 0.0722*ch(hex[5:7])
}

func ratio(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// mixWhite : color-mix(in srgb, c p%, #fff).
func mixWhite(c string, p float64) string {
	out := "#"
	for i := 1; i < 7; i += 2 {
		v, _ := strconv.ParseUint(c[i:i+2], 16, 8)
		out += strconv.FormatUint(uint64(math.Round(float64(v)*p+255*(1-p))), 16)
	}
	return out
}

func TestDefaultThemeContrast(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "themes", "default", "web", "assets", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	v := func(blockRe, name string) string {
		blk := regexp.MustCompile(blockRe).FindString(css)
		m := regexp.MustCompile(`--` + name + `:\s*(#[0-9a-fA-F]{6})`).FindStringSubmatch(blk)
		if m == nil {
			t.Fatalf("variable --%s introuvable dans %q", name, blockRe)
		}
		return m[1]
	}
	light := `(?s):root \{.*?\n\}`
	dark := `(?s)@media \(prefers-color-scheme: dark\) \{\s*:root \{.*?\}`
	accent := v(light, "accent")
	warning := v(light, "warning")
	for _, c := range []struct {
		name, fg, bg string
	}{
		{"texte / fond (clair)", v(light, "fg"), v(light, "bg")},
		{"texte / carte (clair)", v(light, "fg"), v(light, "surface")},
		{"texte secondaire / fond (clair)", v(light, "muted"), v(light, "bg")},
		{"texte secondaire / carte (clair)", v(light, "muted"), v(light, "surface")},
		{"lien / fond (clair)", accent, v(light, "bg")},
		{"lien / carte (clair)", accent, v(light, "surface")},
		{"avertissement / fond (clair)", warning, v(light, "bg")},
		{"texte / fond (sombre)", v(dark, "fg"), v(dark, "bg")},
		{"texte secondaire / fond (sombre)", v(dark, "muted"), v(dark, "bg")},
		{"texte secondaire / carte (sombre)", v(dark, "muted"), v(dark, "surface")},
		{"lien / fond (sombre)", mixWhite(accent, 0.55), v(dark, "bg")},
		{"lien / carte (sombre)", mixWhite(accent, 0.55), v(dark, "surface")},
		{"avertissement / fond (sombre)", mixWhite(warning, 0.45), v(dark, "bg")},
	} {
		if r := ratio(c.fg, c.bg); r < 4.5 {
			t.Errorf("%s : contraste %.2f : 1 (4,5 : 1 attendu)", c.name, r)
		}
	}
	// l'accent brut (bleu moyen) ne passe pas en sombre : pas de texte en var(--accent) seul
	if regexp.MustCompile(`[^-]color:\s*var\(--accent\)`).MatchString(css) {
		t.Error("texte en var(--accent) : en mode sombre, utiliser var(--link) (contraste < 4,5 : 1)")
	}
}
