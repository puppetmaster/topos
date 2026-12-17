package site

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Texte cherché : description, avertissement et longueurs, sans balisage Markdown ni
// cible de lien.
func TestSearchText(t *testing.T) {
	r := &model.Route{
		Description: "Belle **dalle** à _réglettes_, voir [le topo](https://exemple.org/x).",
		Warning:     "Nidification : `fermée` au printemps",
		Pitches:     []model.Pitch{{Name: "Le dièdre"}, {Description: "Sortie en dévers"}},
	}
	got := searchText(r)
	for _, want := range []string{"dalle", "réglettes", "le topo", "Nidification", "fermée", "Le dièdre", "Sortie en dévers"} {
		if !strings.Contains(got, want) {
			t.Errorf("texte cherché sans %q : %q", want, got)
		}
	}
	for _, bad := range []string{"**", "_", "`", "](", "exemple.org"} {
		if strings.Contains(got, bad) {
			t.Errorf("texte cherché avec %q : %q", bad, got)
		}
	}
	if searchText(&model.Route{}) != "" {
		t.Error("voie sans texte : texte cherché non vide")
	}
}

// Fourchette de cotation : une entrée par rang, dans l'ordre, sans les voies non cotées.
func TestGradeSteps(t *testing.T) {
	got := gradeSteps([]*RouteView{{Grade: "6b", Rank: 620}, {Grade: "5c", Rank: 540}, {Grade: "6b", Rank: 620}, {Grade: "?", Rank: 0}, {Grade: "6a/b", Rank: 600}})
	want := []GradeStep{{"5c", 540}, {"6a/b", 600}, {"6b", 620}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d : %v, attendu %v", i, got[i], want[i])
		}
	}
}

const searchSector = `name: A
routes:
  - { num: "1", name: "Dalle", grade: 5c, description: "Belle **dalle** grise" }
  - num: "2"
    name: Pilier
    grade: 6a
    pitches: [{ grade: 5c, name: Dièdre }, { grade: 6a }]
  - { num: "3", name: Projet, status: project, warning: "Blocs instables" }
`

// Index des voies : texte, état, grandes voies et avertissements portés par chaque ligne ;
// fourchette de cotation ; la recherche de l'en-tête sur les autres pages seulement.
func TestRouteIndexSearchData(t *testing.T) {
	dir := writeTree(t, map[string]string{"topo.yaml": "title: T\nlang: fr\n", "sectors/01-a.yaml": searchSector})
	out, _ := renderDir(t, dir)
	files := fileList(t, out)
	voies := string(files["voies.html"])
	for _, want := range []string{
		`data-text="Belle dalle grise"`, `data-text="Dièdre"`, `data-status="project"`, ` data-multi`, ` data-warn`,
		`data-grade-min`, `<option value="540">5c</option>`, `<option value="600">6a</option>`,
		`data-only-multi`, `data-only-warn`, `data-hide-closed`,
	} {
		if !strings.Contains(voies, want) {
			t.Errorf("voies.html sans %q", want)
		}
	}
	if strings.Contains(voies, "data-nav-search") {
		t.Error("voies.html : recherche de l'en-tête en double avec celle de la page")
	}
	for _, page := range []string{"index.html", "secteurs/a.html"} {
		s := string(files[page])
		if !strings.Contains(s, `data-nav-search`) || !strings.Contains(s, `action="`) {
			t.Errorf("%s : recherche de l'en-tête absente", page)
		}
	}
}
