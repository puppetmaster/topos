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
