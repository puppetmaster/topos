package site

import (
	"strings"
	"testing"
)

// Pieds serrés : la pastille écartée reçoit un trait de rappel (SVG) ; des voies
// espacées n'en ont pas.
func TestSiteBadgeLeader(t *testing.T) {
	files := warnFiles("", "", "")
	files["sites/a/sectors/01-x.yaml"] = `name: Ultime atome
photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: "A", grade: 6a, line: { photo: main, points: [[0.3, 0.9], [0.3, 0.2]] } }
  - { num: "1bis", name: "B", grade: 6a, line: { photo: main, points: [[0.3, 0.9], [0.32, 0.2]] } }
  - { num: "2", name: "C", grade: 5c, line: { photo: main, points: [[0.8, 0.9], [0.8, 0.2]] } }
`
	out, _ := renderDir(t, writeTree(t, files))
	page := string(fileList(t, out)["a/x.html"])
	if n := strings.Count(page, `class="leader"`); n != 1 {
		t.Errorf("%d traits de rappel, attendu 1 (la pastille 1bis écartée de son pied)", n)
	}
	if !strings.Contains(page, `class="leader" data-route="`) || !strings.Contains(page, `<path class="ls" d="M`) {
		t.Errorf("trait de rappel mal formé :\n%s", page)
	}
}

// Grande voie de tranches différentes : pastille data-grad avec les deux couleurs ; même tranche ou voie simple : non.
func TestSiteBadgeGradient(t *testing.T) {
	files := warnFiles("", "", "")
	files["sites/a/sectors/01-x.yaml"] = `name: Ultime atome
photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: "A", pitches: [{ grade: 5b }, { grade: 6c }], line: { photo: main, points: [[0.2, 0.9], [0.2, 0.5], [0.2, 0.2]], belays: [1] } }
  - { num: "2", name: "B", pitches: [{ grade: 6a }, { grade: 6c }], line: { photo: main, points: [[0.5, 0.9], [0.5, 0.5], [0.5, 0.2]], belays: [1] } }
  - { num: "3", name: "C", grade: 5c, line: { photo: main, points: [[0.8, 0.9], [0.8, 0.2]] } }
`
	out, _ := renderDir(t, writeTree(t, files))
	page := string(fileList(t, out)["a/x.html"])
	if n := strings.Count(page, ` data-grad `); n != 1 {
		t.Errorf("%d pastilles en dégradé, attendu 1 (la voie 1, 5b → 6c)", n)
	}
	if !strings.Contains(page, `;--ce:#`) || !strings.Contains(page, `;--ch:#`) {
		t.Errorf("couleurs du dégradé absentes :\n%s", page)
	}
}

// Cotation à cheval sur deux niveaux : le trait pointe vers un dégradé défini une fois dans la photo.
func TestSiteFade(t *testing.T) {
	files := warnFiles("", "", "")
	files["sites/a/sectors/01-x.yaml"] = `name: Ultime atome
photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: "A", grade: 8c+/9a, line: { photo: main, points: [[0.2, 0.9], [0.2, 0.2]] } }
  - { num: "2", name: "B", grade: 6a/b, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.2]] } }
`
	out, _ := renderDir(t, writeTree(t, files))
	page := string(fileList(t, out)["a/x.html"])
	if strings.Count(page, `<linearGradient id="fade-main-0"`) != 1 || strings.Count(page, "<linearGradient") != 1 || strings.Count(page, `style="stroke:url(#fade-main-0)"`) != 1 {
		t.Errorf("dégradé du tracé absent ou en trop :\n%s", page)
	}
	if !strings.Contains(page, `<span class="g2-ink">8c&#43;/<span style="--c:#720072">9a</span></span>`) || strings.Count(page, `class="g2"`) != 1 {
		t.Errorf("8c+/9a : seconde moitié à la couleur du 9 attendue, 6a/b d'une seule couleur :\n%s", page)
	}
	if n := strings.Count(page, ` data-grad `); n != 1 {
		t.Errorf("%d pastilles en dégradé, attendu 1", n)
	}
	// liste : étiquette coupée en deux couleurs, la barre gardée dans le texte
	all := string(fileList(t, out)["voies.html"])
	for name, p := range map[string]string{"secteur": page, "toutes les voies": all} {
		if strings.Count(p, `class="grade two"`) != 1 || !strings.Contains(p, `<span>8c&#43;<span class="g-bar">/</span></span><span style="--c:#720072;`) {
			t.Errorf("%s : étiquette 8c+/9a en deux couleurs attendue une fois :\n%s", name, p)
		}
	}
}
