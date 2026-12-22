package site

import (
	"strings"
	"testing"
)

// Secteur découpé en sous-secteurs : vue d'ensemble, liens vers chaque zone, une section par zone avec ses photos et
// ses voies ; une voie tracée dans deux zones est listée deux fois, son id une seule.
func TestSiteParts(t *testing.T) {
	files := map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": `name: X
warning: Nidification
photos:
  - { id: tout, file: ../images/p.jpg }
  - { id: o, file: ../images/p.jpg, part: Chauffe Marcel, zoom: { of: tout, rect: [0, 0, 0.5, 1] } }
  - { id: e, file: ../images/p.jpg, part: Année lumière }
routes:
  - { num: "1", name: Un, grade: 5a, line: { photo: o, points: [[0.2, 0.9], [0.2, 0.1]] } }
  - { num: "2", name: Deux, grade: 5b, line: { photo: o, points: [[0.5, 0.9], [0.5, 0.1]] }, lines: [{ photo: e, points: [[0.1, 0.9], [0.1, 0.1]] }] }
  - { num: "3", name: Trois, grade: 5c }
`,
	}
	out, _ := renderDir(t, writeTree(t, files))
	page := string(fileList(t, out)["secteurs/x.html"])
	for _, want := range []string{
		`<section class="part" id="sous-secteur-chauffe-marcel"`, `<section class="part" id="sous-secteur-annee-lumiere"`,
		`href="#sous-secteur-chauffe-marcel">Chauffe Marcel</a> <span class="parts-range">(1–2)</span>`,
		`<span class="parts-range">(2–3)</span>`, `class="sector-overview"`,
		// la zone zoomée sur la vue d'ensemble : cadre (sans trait sur le bord de la photo) et nom
		`<span class="zone e-t e-b e-l" style="left:0.000%;top:0.000%;width:50.000%;height:100.000%"`,
		`<a class="zone-name" href="#sous-secteur-chauffe-marcel" style="left:25.000%;top:0.000%;max-width:50.000%">Chauffe Marcel <span class="zone-range">1–2</span></a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("manque %q", want)
		}
	}
	if n := strings.Count(page, `data-route="voie-2" data-band`); n < 2 {
		t.Errorf("voie 2 listée %d fois dans les fiches", n)
	}
	if n := strings.Count(page, `id="voie-2"`); n != 1 {
		t.Errorf("id voie-2 %d fois", n)
	}
	// vue d'ensemble avec cadres : tracés seuls (automatique) ; vues zoomées : tout
	if n := strings.Count(page, `overlay-lines`); n != 1 {
		t.Errorf("overlay-lines %d fois, attendu 1 (vue d'ensemble)", n)
	}
	if !strings.Contains(page, `<span class="num-tag" data-route=`) {
		t.Error("vue d'ensemble : numéros seuls absents")
	}
	if strings.Contains(page, `href="#sous-secteur-annee-lumiere" style`) {
		t.Error("zone sans zoom dessinée sur la vue d'ensemble")
	}
	if n := strings.Count(page, "Nidification"); n != 1 {
		t.Errorf("interdiction affichée %d fois", n)
	}
	// sans photo nommée : la page d'un seul tenant
	files["sites/a/sectors/01-x.yaml"] = strings.NewReplacer(", part: Chauffe Marcel, zoom: { of: tout, rect: [0, 0, 0.5, 1] }", "", ", part: Année lumière", "").Replace(files["sites/a/sectors/01-x.yaml"])
	out, _ = renderDir(t, writeTree(t, files))
	if page := string(fileList(t, out)["secteurs/x.html"]); strings.Contains(page, `class="part"`) || strings.Contains(page, "parts-nav") {
		t.Error("sous-secteurs sans photo nommée")
	}
}
