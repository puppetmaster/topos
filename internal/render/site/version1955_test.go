package site

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const drawnTree1955 = `name: B
photos:
  - id: main
    file: ../images/p.jpg
    schema:
      - {kind: corner, points: [[0.5, 0.1], [0.5, 0.6]]}
      - {kind: word, at: [0.4, 0.3], text: vire}
  - {id: nue, file: ../images/q.jpg}
routes:
  - {num: "1", name: Un, grade: 6a, line: {photo: main, points: [[0.3, 0.9], [0.3, 0.5], [0.3, 0.2]]}}
  - {num: "2", name: Deux, grade: 5a, line: {photo: nue, points: [[0.3, 0.9], [0.3, 0.5], [0.3, 0.2]]}}
`

// version_1955 : la page garde la photo et le style du topo, et porte en plus, cachée, la vue dessinée de chaque photo
// dessinée avec son bouton ; un second PDF s'ajoute aux téléchargements. Sans le réglage, ou dans le style 1955, rien.
func TestVersion1955(t *testing.T) {
	pdfFile := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(pdfFile, []byte("%PDF-1.7"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		yaml string
		on   bool
	}{
		{"format: 13\ntitle: T\nlangs: [en]\nversion_1955: true\n", true},
		{"format: 12\ntitle: T\nlangs: [en]\n", false},
		{"format: 13\ntitle: T\nlangs: [en]\ntheme: \"1955\"\nversion_1955: true\n", false},
	} {
		dir := writeTree(t, map[string]string{"topo.yaml": c.yaml, "sectors/01-b.yaml": drawnTree1955, "images/p.jpg": "", "images/q.jpg": ""})
		r := Renderer{PDF: pdfFile}
		if c.on {
			r.PDF1955 = pdfFile
		}
		out, _ := renderDirWith(t, dir, r)
		for _, l := range []struct{ dir, button string }{{"", "Dessin 1955"}, {"en/", "1955 drawing"}} {
			page := read1955(t, filepath.Join(out, l.dir, "secteurs", "b.html"))
			drawn := regexp.MustCompile(`<div class="photo-wrap drawn" data-drawing hidden`).FindAllString(page, -1)
			if (len(drawn) == 1) != c.on || strings.Contains(page, "data-photo-switch") != c.on || strings.Contains(page, l.button) != c.on {
				t.Errorf("%q %s : %d vue(s) dessinée(s)", c.yaml, l.dir, len(drawn))
			}
			if !c.on {
				continue
			}
			if !strings.Contains(page, `data-layout="classic"`) {
				t.Errorf("%s : le style du topo a changé", l.dir)
			}
			// la photo d'abord, le dessin ensuite, avec ses mots ; l'image du dessin existe
			i, j := strings.Index(page, `-main-800.jpg`), strings.Index(page, `-main-schema.svg`)
			if i < 0 {
				i = strings.Index(page, `-main-60.jpg`)
			}
			if i < 0 || j < i || !strings.Contains(page[j:], ">vire</span>") || strings.Contains(page[:j], ">vire</span>") {
				t.Errorf("%s : photo %d, dessin %d", l.dir, i, j)
			}
			m := regexp.MustCompile(`src="((?:\.\./)+images/[^"]*-schema\.svg)"`).FindStringSubmatch(page)
			if m == nil {
				t.Fatalf("%s : image du dessin absente", l.dir)
			}
			if _, err := os.Stat(filepath.Join(out, l.dir, "secteurs", filepath.FromSlash(m[1]))); err != nil {
				t.Error(err)
			}
			ids := regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(page, -1)
			seen := map[string]bool{}
			for _, id := range ids {
				if seen[id[1]] {
					t.Errorf("%s : id %q en double", l.dir, id[1])
				}
				seen[id[1]] = true
			}
		}
		home := read1955(t, filepath.Join(out, "index.html"))
		if strings.Contains(home, "-1955.pdf") != c.on {
			t.Errorf("%q : téléchargement 1955", c.yaml)
		}
		css := read1955(t, filepath.Join(out, "assets", "theme.css"))
		if strings.Contains(css, ".drawn{") != c.on {
			t.Errorf("%q : police des dessins", c.yaml)
		}
		if _, err := os.Stat(filepath.Join(out, "assets", "fonts", "OFL-Jost.txt")); c.on && err != nil {
			t.Error(err)
		}
	}
}

func read1955(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
