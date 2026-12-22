package site

import (
	"strings"
	"testing"
)

func gvFiles(theme string) map[string]string {
	f := map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": `name: X
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Grande
    pitches:
      - { grade: 5c, length: 30, bolts: 9 }
      - { grade: 6b, length: 35, bolts: 11, name: Pilier, description: "Beau **pilier** <b>x</b>." }
      - { grade: 6a, length: 25 }
    line:
      photo: main
      points: [[0.2, 0.9], [0.2, 0.7], [0.2, 0.5], [0.2, 0.3], [0.2, 0.1]]
      belays: [1, 3]
  - { num: "2", name: Simple, grade: 6a, length: 20, line: { photo: main, points: [[0.6, 0.9], [0.6, 0.1]] } }
`,
	}
	if theme != "" {
		f["topo.yaml"] = "title: T\ntheme: th\n"
		f["th/theme.yaml"] = theme
	}
	return f
}

func TestSiteGrandeVoie(t *testing.T) {
	out, topo := renderDir(t, writeTree(t, gvFiles("")))
	_ = topo
	files := fileList(t, out)
	page := string(files["secteurs/x.html"])
	// tableau dans la fiche : une ligne par longueur, cotation colorée, mètres, dégaines, description
	if n := strings.Count(page, `<tr class="pitch"`); n != 3 {
		t.Fatalf("%d lignes de tableau\n%s", n, page)
	}
	for _, want := range []string{`data-pitch="L2"`, "35 m", "11 dég.", "<strong>Pilier</strong>", "<strong>pilier</strong>"} {
		if !strings.Contains(page, want) {
			t.Errorf("manque %q", want)
		}
	}
	if strings.Contains(page, "<b>x</b>") {
		t.Error("HTML de la description non échappé")
	}
	// étiquettes et morceaux surlignables sur la photo, liés aux lignes par voie + longueur
	if n := strings.Count(page, `class="pitch-tag"`); n != 3 {
		t.Errorf("%d étiquettes", n)
	}
	if n := strings.Count(page, `class="pitch-seg"`); n != 3 {
		t.Errorf("%d morceaux", n)
	}
	// tracé en morceaux colorés (un trait par longueur, couleur de sa cotation) sous un halo continu
	if n := strings.Count(page, `class="grand-halo"`); n != 1 {
		t.Errorf("%d halos, attendu 1 (la grande voie seule)", n)
	}
	if n := strings.Count(page, `<path class="stroke" style="--c:`); n != 3 {
		t.Errorf("%d morceaux colorés, attendu 3", n)
	}
	if lg := string(files["legende.html"]); !strings.Contains(lg, `class="halo-sym"`) || !strings.Contains(lg, "<span>Grande voie</span>") {
		t.Error("légende : entrée « Grande voie » absente")
	}
	if !strings.Contains(string(files["assets/style.css"]), ".grand-halo") || !strings.Contains(string(files["assets/theme.css"]), "--pitch-halo:#1c1c1c;--pitch-halo-w:2.3;--pitch-halo-o:0.9") {
		t.Error("variables CSS du halo absentes")
	}
	// chaque étiquette porte la cotation de sa longueur ; une seule cotation de tracé (la voie simple)
	for _, want := range []string{`<span class="pt-n">L1</span><span class="pt-g">5c</span>`, `<span class="pt-n">L2</span><span class="pt-g">6b</span>`} {
		if !strings.Contains(page, want) {
			t.Errorf("étiquette absente : %s", want)
		}
	}
	if n := strings.Count(page, `class="grade-tag"`); n != 1 {
		t.Errorf("%d cotations de tracé, attendu 1 (la voie simple)", n)
	}
	// cotation et longueur calculées dans la fiche (6b, 90 m) ; la voie simple n'a ni tableau ni étiquette
	if !strings.Contains(page, `class="route-meta">90 m`) || !strings.Contains(page, ">6b</span>") {
		t.Errorf("valeurs calculées absentes\n%s", page)
	}
	if strings.Count(page, `class="pitches"`) != 1 {
		t.Error("tableau sur une voie simple")
	}
	// le tri et le filtre de l'index utilisent les valeurs calculées
	idx := string(files["voies.html"])
	if !strings.Contains(idx, `data-grade="6b"`) || !strings.Contains(idx, `data-length="90"`) {
		t.Errorf("index : valeurs calculées absentes")
	}
	js, css := string(files["assets/topo.js"]), string(files["assets/style.css"])
	if !strings.Contains(js, "data-pitch") || !strings.Contains(css, ".pitch-seg") {
		t.Error("assets sans comportement de longueur")
	}
}

func TestSitePitchLabelsOption(t *testing.T) {
	out, _ := renderDir(t, writeTree(t, gvFiles("name: th\npitches:\n  labels: false\n")))
	page := string(fileList(t, out)["secteurs/x.html"])
	if strings.Contains(page, `class="pitch-tag"`) || strings.Contains(page, `class="pitch-seg"`) {
		t.Error("étiquettes présentes malgré pitches.labels: false")
	}
	if !strings.Contains(page, `<tr class="pitch"`) {
		t.Error("le tableau doit rester affiché")
	}
	if strings.Contains(page, `class="grand-halo"`) || strings.Contains(page, "halo-sym") {
		t.Error("halo présent malgré pitches.labels: false")
	}
	if n := strings.Count(page, `class="grade-tag"`); n != 2 || !strings.Contains(page, `>6b</span>`) {
		t.Errorf("%d cotations de tracé, attendu 2 (cotation effective 6b incluse)", n)
	}
}

// Coins des illustrations (pdf.illustration_corners du thème) : variable CSS du site, absente à 0.
func TestSiteIllustrationCorners(t *testing.T) {
	out, _ := renderDir(t, writeTree(t, gvFiles("pdf:\n  illustration_corners: 3.5\n")))
	if css := string(fileList(t, out)["assets/theme.css"]); !strings.Contains(css, "--ill-radius:3.5mm;") {
		t.Errorf("variable absente : %s", css)
	}
	out, _ = renderDir(t, writeTree(t, gvFiles("")))
	if css := string(fileList(t, out)["assets/theme.css"]); strings.Contains(css, "--ill-radius") {
		t.Errorf("variable à 0 : %s", css)
	}
	if !strings.Contains(string(fileList(t, out)["assets/style.css"]), "border-radius:var(--ill-radius,0)") {
		t.Error("règle CSS des coins absente")
	}
}
