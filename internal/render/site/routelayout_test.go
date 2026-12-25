package site

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const layoutSector = `name: Mur
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "1", name: Alpha, grade: 6a, line: { photo: main, points: [[0.2, 0.9], [0.25, 0.2]] } }
  - { num: "2", name: Bravo, grade: 4c, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.3]] } }
  - { num: "3", name: Charlie, grade: 7a, line: { photo: main, points: [[0.8, 0.9], [0.75, 0.1]] } }
`

// Disposition de la liste et forme des pastilles posées sur <body> ; profil de la paroi sous la photo
// pour « legend » seulement ; photo en deux tons quand le style le demande (fichier publié différent).
func TestSiteRouteLayouts(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 60, 40))
	for x := range 60 {
		for y := range 40 {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 6), 120, 255})
		}
	}
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, img, nil); err != nil {
		t.Fatal(err)
	}
	page := func(yaml string) (string, string) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "site")
		files := map[string]string{"theme.yaml": "name: th\n" + yaml, "../images/p.jpg": jb.String()}
		if _, err := buildSiteWith(t, files, layoutSector, out); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`<img src="\.\./([^"]+)"`).FindStringSubmatch(string(b))
		if m == nil {
			t.Fatal("photo absente")
		}
		ph, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(m[1])))
		if err != nil {
			t.Fatal(err)
		}
		return string(b), string(ph)
	}
	h, plain := page("")
	if !strings.Contains(h, `data-layout="classic" data-badge="square"`) || strings.Contains(h, "wall-profile") {
		t.Error("classic, pastilles carrées et pas de profil par défaut")
	}
	h, duo := page("routes:\n  layout: legend\nlook:\n  badge: disc\n  duotone: [\"#1b2f4a\", \"#f3efe4\"]\n")
	if !strings.Contains(h, `data-layout="legend" data-badge="disc"`) {
		t.Error("legend / disc absents de <body>")
	}
	var bars []string
	for _, m := range regexp.MustCompile(`class="wp-bar" style="left:([0-9.]+)%[^"]*"><span class="wp-grade">([^<]+)<`).FindAllStringSubmatch(h, -1) {
		bars = append(bars, m[1]+" "+m[2])
	}
	if got := strings.Join(bars, ", "); got != "20.000 6a, 50.000 4c, 80.000 7a" {
		t.Errorf("profil : %q", got)
	}
	if duo == plain {
		t.Error("photo en deux tons attendue")
	}
}
