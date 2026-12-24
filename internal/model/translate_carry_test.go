package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestChangedTexts(t *testing.T) {
	before := map[string]string{"a": "Dalle", "b": "Fissure", "c": "Toit", "d": "Pilier", "e": "Dièdre", "f": ""}
	after := map[string]string{
		"a": "Dalle facile", // modifié
		"b": "Toit",         // permutation avec c : rien ne bouge
		"c": "Fissure",
		"d": "Dièdre", // remplacé par un texte qui existait : rien
		"e": "Dièdre",
		"f": "Nouveau", // ajout
		"g": "Autre",   // ajout
	}
	want := []TextChange{{Old: "Dalle", New: "Dalle facile"}}
	if got := ChangedTexts(before, after); !reflect.DeepEqual(got, want) {
		t.Errorf("ChangedTexts = %+v", got)
	}
	// le texte d'origine reste employé ailleurs : sa traduction aussi
	got := ChangedTexts(map[string]string{"a": "Dalle", "b": "Dalle"}, map[string]string{"a": "Dalle raide", "b": "Dalle"})
	if !reflect.DeepEqual(got, []TextChange{{Old: "Dalle", New: "Dalle raide", Keep: true}}) {
		t.Errorf("keep : %+v", got)
	}
}

func TestTextSlotsCoverTexts(t *testing.T) {
	dir := demoCopy(t)
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	slots := map[string]bool{}
	for _, v := range tp.TextSlots() {
		slots[v] = true
	}
	for _, st := range tp.Sites {
		for _, v := range st.TextSlots() {
			slots[v] = true
		}
	}
	// chaque texte à traduire a un emplacement : un changement de n'importe lequel est vu
	texts := tp.TopoTexts()
	for _, st := range tp.Sites {
		texts = append(texts, st.SiteTexts(".")...)
	}
	for _, tx := range texts {
		if !slots[tx.Text] {
			t.Errorf("texte sans emplacement : %q (%s)", tx.Text, tx.Where)
		}
	}
}

// Une description qui se termine par un saut de ligne a la même clé que sans : le fichier reste lisible.
func TestTranslationKeyTrimmed(t *testing.T) {
	dir := t.TempDir()
	if _, err := SetTranslation(dir, "en", "Belle falaise.\n", Translation{Text: "Nice crag."}); err != nil {
		t.Fatal(err)
	}
	trs, err := readTranslations(dir, dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	if got := translate(trs, "en", "Belle falaise.\n"); got != "Nice crag." {
		t.Errorf("traduction : %q", got)
	}
	if _, ok := trs["en"].Texts["Belle falaise."]; !ok {
		t.Errorf("clé : %v", trs["en"].Texts)
	}
}

// langs dans topo.yaml : écrite après lang (le format passe à 5), retirée quand la liste est vide ; la langue
// principale et une langue sans catalogue sont refusées.
func TestTopoEditLangs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/topo.yaml", "title: T\nlang: fr\ngrading: french\n")
	yamlOf := func(langs *[]string) (string, error) {
		b, _, err := TopoYAML(dir, TopoEdit{Title: "T", Lang: "fr", Grading: "french", Langs: langs, CoverTitle: true})
		return string(b), err
	}
	got, err := yamlOf(&[]string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "lang: fr\nlangs: [en]\n") || !strings.HasPrefix(got, "format: 5\n") {
		t.Errorf("langs écrite :\n%s", got)
	}
	writeFile(t, dir+"/topo.yaml", got)
	if got, _ = yamlOf(&[]string{}); strings.Contains(got, "langs") {
		t.Errorf("langs vide non retirée :\n%s", got)
	}
	if got, _ = yamlOf(nil); !strings.Contains(got, "langs: [en]") {
		t.Errorf("langs absente de la requête : la clé doit rester :\n%s", got)
	}
	for _, bad := range [][]string{{"fr"}, {"de"}, {"en", "en"}} {
		if _, err := yamlOf(&bad); err == nil {
			t.Errorf("langs %v acceptée", bad)
		}
	}
}

// Invariant : chaque texte de SiteTexts a un emplacement dans TextSlots, y compris why, crux et tips d'une voie choisie.
func TestTextSlotsCoverSiteTexts(t *testing.T) {
	dir := demoCopy(t)
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := tp.Sites[0]
	r := st.Sectors[0].Routes[0]
	r.Choice = &Choice{Draws: 2, Why: "Pourquoi choisie ZZ1", Crux: "Le pas clé ZZ2", Tips: "Conseils ZZ3"}
	slots := map[string]bool{}
	for _, v := range st.TextSlots() {
		slots[v] = true
	}
	for _, tx := range st.SiteTexts(".") {
		if !slots[tx.Text] {
			t.Errorf("texte sans emplacement : %q (%s)", tx.Text, tx.Where)
		}
	}
	for _, w := range []string{"Pourquoi choisie ZZ1", "Le pas clé ZZ2", "Conseils ZZ3"} {
		if !slots[w] {
			t.Errorf("fiche choisie sans emplacement : %q", w)
		}
	}
}
