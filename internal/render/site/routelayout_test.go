package site

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const layoutSector = `name: Mur
routes:
  - { num: "1", name: Alpha, grade: 6a, length: 20 }
  - { num: "2", name: Bravo, grade: 4c, length: 10 }
  - { num: "3", name: Charlie, grade: 6b, length: 40 }
  - { num: "4", name: Delta }
`

// Disposition de la liste des voies sur la page du secteur : classe de la liste, en-tête de « table »,
// voies rangées par niveau sous leurs bandeaux pour « grouped », longueur relative (--len).
func TestSiteRouteLayouts(t *testing.T) {
	page := func(lay string) string {
		t.Helper()
		out := filepath.Join(t.TempDir(), "site")
		files := map[string]string{"theme.yaml": "name: th\n"}
		if lay != "" {
			files["theme.yaml"] = "name: th\nroutes:\n  layout: " + lay + "\n"
		}
		if _, err := buildSiteWith(t, files, layoutSector, out); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if h := page(""); !strings.Contains(h, `class="routes routes-classic"`) || strings.Contains(h, "route-group") || strings.Contains(h, "routes-thead") {
		t.Error("classic par défaut")
	}
	if h := page("table"); !strings.Contains(h, `class="routes routes-table"`) || !strings.Contains(h, `class="routes-thead"`) {
		t.Error("table : classe ou en-tête manquant")
	}
	h := page("grouped")
	var order []string
	for _, m := range regexp.MustCompile(`route-group"[^>]*>([^<]+)<|route-name">([^<]+)<`).FindAllStringSubmatch(h, -1) {
		order = append(order, m[1]+m[2])
	}
	want := "Niveau 4 Bravo Niveau 6 Alpha Charlie Cotation inconnue Delta"
	if got := strings.Join(order, " "); got != want {
		t.Errorf("grouped : %q, attendu %q", got, want)
	}
	if h := page("infographic"); !strings.Contains(h, "--len:50%") || !strings.Contains(h, "--len:100%") {
		t.Error("infographic : longueurs relatives absentes")
	}
}
