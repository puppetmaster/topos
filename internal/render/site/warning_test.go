package site

import (
	"strings"
	"testing"
)

func warnFiles(site, sector, route string) map[string]string {
	sec := "name: Ultime atome\n" + sector + `photos:
  - id: main
    file: ../images/p.jpg
routes:
  - { num: "1", name: "Pickwick", grade: 6a, openers: [Moi], ` + route + `line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
  - { num: "2", name: "Autre", grade: 5c, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.2]] } }
  - { num: "3", name: "Libre", grade: 5c }
`
	return map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n" + site,
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sec,
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-y.yaml": sectorFor("Y"),
	}
}

func TestSiteWarningBanners(t *testing.T) {
	out, _ := renderDir(t, writeTree(t, warnFiles(
		"warning: Falaise **fermée** <b>x</b>.\n",
		"warning: \"Secteur interdit du 15/02 au 15/06 pour cause de nidification.\"\n",
		"warning: \"Escalade interdite du 15/02 au 15/06.\", ")))
	files := fileList(t, out)
	page := string(files["a/x.html"])
	// bandeau en haut, avant la photo, accessible, visible sans JS
	i := strings.Index(page, `<div class="warning" role="note" aria-label="Attention">`)
	if i < 0 {
		t.Fatalf("bandeau absent :\n%s", page)
	}
	if j := strings.Index(page, `<figure class="photo">`); j < i {
		t.Error("le bandeau doit précéder la photo")
	}
	if strings.Contains(page[i:i+400], " hidden") {
		t.Error("bandeau masqué")
	}
	ban := page[i : strings.Index(page[i:], "</ul></div></div>")+i]
	// site, secteur, voie : dans cet ordre, la voie préfixée
	a, b, c := strings.Index(ban, "Falaise"), strings.Index(ban, "Secteur interdit"), strings.Index(ban, "Voie 1 :")
	if a < 0 || a >= b || b >= c {
		t.Errorf("ordre du cumul : %d %d %d\n%s", a, b, c, ban)
	}
	if !strings.Contains(ban, "<strong>fermée</strong>") || strings.Contains(ban, "<b>") {
		t.Errorf("Markdown en ligne ou échappement :\n%s", ban)
	}
	// pastille, tracé, liste (symbole et texte)
	for _, want := range []string{`class="line warn"`, `data-warn="`, `class="route-warn"`, `aria-label="voie 1 — Pickwick — Attention"`} {
		if !strings.Contains(page, want) {
			t.Errorf("manque %q", want)
		}
	}
	if n := strings.Count(page, `class="warn-sign" aria-hidden="true"`); n != 1 { // le bandeau
		t.Errorf("%d symboles de bandeau", n)
	}
	// seule la voie 1 porte sa propre interdiction : celles du site et du secteur ont leur
	// bandeau, sans sens interdit répété sur chaque voie
	if n := strings.Count(page, `role="img" aria-label="Attention"`); n != 1 {
		t.Errorf("%d symboles de voie, attendu 1", n)
	}
	if n := strings.Count(page, `data-warn="`); n != 1 {
		t.Errorf("%d pastilles marquées, attendu 1", n)
	}
	// page du site (bandeau du site seul), cartes, index des voies
	if sp := string(files["a/index.html"]); !strings.Contains(sp, `role="note"`) || strings.Contains(sp, "Voie 1 :") || !strings.Contains(sp, `class="card-warn"`) {
		t.Errorf("page du site :\n%s", sp)
	}
	home := string(files["index.html"])
	if strings.Count(home, `class="card-warn"`) != 1 { // seul le site Alpha est concerné
		t.Errorf("cartes de site : %d", strings.Count(home, `class="card-warn"`))
	}
	if strings.Contains(string(files["b/index.html"]), "warning") || strings.Contains(string(files["b/y.html"]), `role="note"`) {
		t.Error("avertissement chez un autre site")
	}
	// l'index des voies, loin du bandeau : les trois voies concernées gardent le symbole
	idx := string(files["voies.html"])
	if strings.Count(idx, `role="img" aria-label="Attention"`) != 3 {
		t.Errorf("index des voies : %d symboles", strings.Count(idx, `role="img" aria-label="Attention"`))
	}
	// la couleur vient du thème, contraste vérifié à son chargement
	if css := string(files["assets/theme.css"]); !strings.Contains(css, "--warning:#b3001b;") {
		t.Errorf("theme.css : %s", css)
	}
}

func TestWarningNeverHiddenByDate(t *testing.T) {
	// aucune logique de date : une interdiction « du 15/02 au 15/06 » s'affiche toute l'année
	out, _ := renderDir(t, writeTree(t, warnFiles("", "warning: \"Interdit du 01/01 au 02/01.\"\n", "")))
	if !strings.Contains(string(fileList(t, out)["a/x.html"]), "Interdit du 01/01 au 02/01.") {
		t.Fatal("avertissement absent")
	}
}

func TestNoWarningRendersNothing(t *testing.T) {
	out, _ := renderDir(t, writeTree(t, warnFiles("", "", "")))
	for n, b := range fileList(t, out) {
		s := string(b)
		if !strings.HasSuffix(n, ".html") {
			continue
		}
		for _, bad := range []string{"warn-sign", `role="note"`, "route-warn", "card-warn", "data-warn", "line warn"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contient %q sans avertissement", n, bad)
			}
		}
	}
}

func TestWarningSingleSiteHome(t *testing.T) {
	files := map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\nwarning: Site fermé.\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sectorFor("X"),
	}
	out, _ := renderDir(t, writeTree(t, files))
	fl := fileList(t, out)
	home := string(fl["index.html"])
	if !strings.Contains(home, `role="note"`) || !strings.Contains(home, "Site fermé.") {
		t.Errorf("accueil d'un topo à un seul site sans bandeau :\n%s", home)
	}
	if !strings.Contains(string(fl["secteurs/x.html"]), "Site fermé.") {
		t.Error("page de secteur sans l'avertissement du site")
	}
}
