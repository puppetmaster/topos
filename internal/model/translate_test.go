package model

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// demoCopy : une copie de examples/demo (jamais l'original), ramenée à sa seule langue principale : sans langs ni
// fichiers de traduction (les tests ajoutent ceux dont ils ont besoin).
func demoCopy(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", "demo"))); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(dir, "build"))
	monolingual(t, dir)
	return dir
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func issuesText(is []Issue) string {
	var b strings.Builder
	for _, i := range is {
		b.WriteString(i.String() + "\n")
	}
	return b.String()
}

// Un topo sans langs ni fichiers de traduction : rien de lu, aucun message nouveau, chaque texte reste le sien.
func TestTranslationsMonolingual(t *testing.T) {
	topo, err := Load(demoCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	if topo.Tr != nil || topo.IntroTr != nil || len(topo.TranslationLangs()) != 0 {
		t.Errorf("traductions lues pour un topo monolingue : %v %v %v", topo.Tr, topo.IntroTr, topo.TranslationLangs())
	}
	for _, st := range topo.Sites {
		if st.Tr != nil {
			t.Errorf("site %s : traductions lues", st.Slug)
		}
	}
	if got := topo.Text("en", topo.Title); got != topo.Title {
		t.Errorf("Text sans traduction = %q", got)
	}
	if got := topo.IntroIn("en"); got != topo.Intro {
		t.Error("IntroIn sans traduction : pas l'originale")
	}
	out := issuesText(topo.Check())
	for _, w := range []string{"i18n", "langs", "tradu"} {
		if strings.Contains(out, w) {
			t.Errorf("message de traduction pour un topo monolingue :\n%s", out)
		}
	}
}

func TestTranslationsLoadAndResolve(t *testing.T) {
	dir := demoCopy(t)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	writeFile(t, yml, "format: 5\n"+strings.Replace(string(b), "lang: fr\n", "lang: fr\nlangs: [en]\n", 1))
	writeFile(t, filepath.Join(dir, "i18n", "en.yaml"), `lang: en
texts:
  # titre
  "Topo de démonstration": "Demo topo"
  "Auteur": "Author"
`)
	writeFile(t, filepath.Join(dir, "sites", "demo", "i18n", "en.yaml"), `lang: en
texts:
  "10 min de marche depuis le parking fictif.": "10 min walk from the fictitious car park."
  "Dalle facile aux bonnes prises.": {text: "Easy slab with good holds.", review: true}
  "Un texte qui n'existe plus": "Gone"
`)
	intro, _ := os.ReadFile(filepath.Join(dir, "intro.md"))
	writeFile(t, filepath.Join(dir, "intro.en.md"), SourceLine(string(intro))+"This topo is a fictitious example.\n")

	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := topo.TranslationLangs(); len(got) != 1 || got[0] != "en" {
		t.Errorf("TranslationLangs = %v", got)
	}
	if got := topo.Text("en", "Topo de démonstration"); got != "Demo topo" {
		t.Errorf("titre en anglais = %q", got)
	}
	if got := topo.Text("fr", "Topo de démonstration"); got != "Topo de démonstration" {
		t.Errorf("titre dans la langue principale = %q", got)
	}
	st := topo.Sites[0]
	if got := st.Text("en", "Dalle facile aux bonnes prises."); got != "Easy slab with good holds." {
		t.Errorf("description de voie en anglais = %q", got)
	}
	if got := st.Text("en", "Mur d'échauffement"); got != "Mur d'échauffement" {
		t.Errorf("nom sans entrée traduit : %q", got)
	}
	if got := topo.IntroIn("en"); got != "This topo is a fictitious example.\n" {
		t.Errorf("introduction en anglais = %q", got)
	}
	if topo.IntroTr["en"].Stale(topo.Intro) {
		t.Error("introduction traduite à jour signalée à revoir")
	}

	out := issuesText(topo.Check())
	for _, want := range []string{
		"i18n/en.yaml: 1 traduction(s) à revoir",
		"i18n/en.yaml: 1 traduction(s) dont le texte d'origine n'existe plus : \"Un texte qui n'existe plus\"",
		"information: topo.yaml: en : ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("check sans %q :\n%s", want, out)
		}
	}
	if strings.Contains(out, "format: 5") || strings.Contains(out, "intro.en.md") {
		t.Errorf("message en trop :\n%s", out)
	}

	// l'original change : la traduction de l'introduction est à revoir
	writeFile(t, filepath.Join(dir, "intro.md"), string(intro)+"\nUne phrase de plus.\n")
	topo, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out := issuesText(topo.Check()); !strings.Contains(out, "intro.en.md: traduction à revoir : intro.md a changé depuis") {
		t.Errorf("introduction changée non signalée :\n%s", out)
	}
}

func TestLangsCheck(t *testing.T) {
	dir := demoCopy(t)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	writeFile(t, yml, strings.Replace(string(b), "lang: fr\n", "lang: fr\nlangs: [fr, xx, en, en]\n", 1))
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := issuesText(topo.Check())
	for _, want := range []string{
		"langs : fr est déjà la langue principale",
		`langs : langue "xx" sans traduction des textes générés`,
		"langs : en en double",
		"langs demande « format: 5 »",
		"information: topo.yaml: en : 0 texte(s) traduit(s) sur",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("check sans %q :\n%s", want, out)
		}
	}
	for _, i := range topo.Check() {
		if strings.Contains(i.Msg, "langs") && !i.Warning {
			t.Errorf("langs bloque : %s", i)
		}
	}
}

// Un fichier de traduction mal nommé ou mal formé est refusé au chargement.
func TestTranslationsInvalid(t *testing.T) {
	dir := demoCopy(t)
	writeFile(t, filepath.Join(dir, "i18n", "en.yaml"), "lang: de\ntexts: {}\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "ne correspond pas") {
		t.Errorf("lang différente du nom du fichier : %v", err)
	}
	writeFile(t, filepath.Join(dir, "i18n", "en.yaml"), "lang: en\ntexte: {}\n")
	if _, err := Load(dir); err == nil {
		t.Error("clé inconnue acceptée")
	}
	writeFile(t, filepath.Join(dir, "i18n", "en.yaml"), "lang: en\ntexts:\n  a: {text: b, review: true}\n  c: d\n")
	writeFile(t, filepath.Join(dir, "i18n", "notes.yaml"), "pas: une langue\n") // ignoré : pas un code de langue
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if tr := topo.Tr["en"].Texts; tr["a"] != (Translation{Text: "b", Review: true}) || tr["c"] != (Translation{Text: "d"}) {
		t.Errorf("traductions lues : %v", tr)
	}
}

func TestSetAndMoveTranslations(t *testing.T) {
	dir := t.TempDir()
	if _, err := SetTranslation(dir, "en", "Dalle", Translation{Text: "Slab"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "i18n", "en.yaml")
	b, _ := os.ReadFile(p)
	if got := string(b); got != "lang: en\ntexts:\n  Dalle: Slab\n" {
		t.Errorf("fichier créé :\n%s", got)
	}
	// commentaires et ordre gardés
	writeFile(t, p, "# traductions anglaises\nlang: en\ntexts:\n  Dalle: Slab # court\n  Fissure: Crack\n")
	if _, err := SetTranslation(dir, "en", "Pilier", Translation{Text: "Pillar"}); err != nil {
		t.Fatal(err)
	}
	if err := MoveTranslations(dir, "Dalle", "Dalle facile", false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	want := "# traductions anglaises\nlang: en\ntexts:\n  Dalle facile: {text: Slab, review: true, from: Dalle} # court\n  Fissure: Crack\n  Pilier: Pillar\n"
	if got := string(b); got != want {
		t.Errorf("après Set et Move :\n%s\nattendu :\n%s", got, want)
	}
	// une traduction vide retire l'entrée ; une traduction déjà là pour le nouveau texte est gardée
	if _, err := SetTranslation(dir, "en", "Pilier", Translation{}); err != nil {
		t.Fatal(err)
	}
	if err := MoveTranslations(dir, "Fissure", "Dalle facile", false); err != nil {
		t.Fatal(err)
	}
	trs, err := readTranslations(dir, dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	texts := trs["en"].Texts
	if _, ok := texts["Pilier"]; ok || len(texts) != 1 || texts["Dalle facile"].Text != "Slab" {
		t.Errorf("traductions : %v", texts)
	}
	// annuler : retour au texte traduit, la traduction est de nouveau à jour ; un second changement garde l'original
	if err := MoveTranslations(dir, "Dalle facile", "Dalle très facile", false); err != nil {
		t.Fatal(err)
	}
	if err := MoveTranslations(dir, "Dalle très facile", "Dalle", false); err != nil {
		t.Fatal(err)
	}
	trs, _ = readTranslations(dir, dir, ".")
	if got := trs["en"].Texts["Dalle"]; got != (Translation{Text: "Slab"}) {
		t.Errorf("après retour au texte traduit : %+v", got)
	}
	// keep : le texte d'origine reste employé ailleurs, sa traduction aussi
	if err := MoveTranslations(dir, "Dalle", "Dalle raide", true); err != nil {
		t.Fatal(err)
	}
	trs, _ = readTranslations(dir, dir, ".")
	if a, b := trs["en"].Texts["Dalle"], trs["en"].Texts["Dalle raide"]; a.Text != "Slab" || a.Review || !b.Review || b.From != "Dalle" {
		t.Errorf("keep : %+v, %+v", a, b)
	}
	if _, err := SetTranslation(dir, "EN", "x", Translation{Text: "y"}); err == nil {
		t.Error("langue invalide acceptée")
	}
}

func TestTranslatedFile(t *testing.T) {
	if got := TranslatedPath("pages/01-histoire.md", "en"); got != "pages/01-histoire.en.md" {
		t.Errorf("TranslatedPath = %q", got)
	}
	dir := t.TempDir()
	orig := filepath.Join(dir, "intro.md")
	writeFile(t, orig, "Bonjour\n")
	if _, err := WriteTranslatedFile(orig, "en", "Bonjour\n", "Hello\n"); err != nil {
		t.Fatal(err)
	}
	f, ok, err := readTranslatedFile(dir, orig, "en", "intro.en.md")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if f.Text != "Hello\n" || f.Stale("Bonjour") || !f.Stale("Bonsoir") {
		t.Errorf("fichier traduit : %+v", f)
	}
	writeFile(t, TranslatedPath(orig, "de"), "Hallo\n") // sans empreinte : à revoir
	if f, _, _ := readTranslatedFile(dir, orig, "de", "intro.de.md"); f.Text != "Hallo\n" || !f.Stale("Bonjour\n") {
		t.Errorf("fichier sans empreinte : %+v", f)
	}
}

// monolingual ramène une copie de la démo (bilingue) à sa seule langue principale : sans langs, sans « format: 5 »
// ajouté pour elle, sans fichiers de traduction.
func monolingual(t *testing.T, dir string) {
	t.Helper()
	yml := filepath.Join(dir, "topo.yaml")
	b, err := os.ReadFile(yml)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(strings.TrimPrefix(string(b), "format: 5\n"), "langs: [en]\n", "", 1)
	if err := os.WriteFile(yml, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"i18n", "intro.en.md", "sites/demo/i18n"} {
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
}

// La démo livrée est bilingue (français, anglais) et entièrement traduite : la vérification ne signale ni texte à
// traduire, ni traduction à revoir ou orpheline.
func TestDemoBilingual(t *testing.T) {
	topo, err := Load(filepath.Join("..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if got := topo.PublishedLangs(); !slices.Equal(got, []string{"fr", "en"}) {
		t.Fatalf("langues publiées : %v", got)
	}
	out := issuesText(topo.Check())
	if !strings.Contains(out, "(100 %), 0 à revoir") || strings.Contains(out, "avertissement") || strings.Contains(out, "erreur") {
		t.Errorf("vérification :\n%s", out)
	}
	if en := topo.Localized("en"); en.Title != "Demo topo" || en.Sites[0].Sectors[1].Name != "Lookout pillar" {
		t.Errorf("anglais : %q, %q", en.Title, en.Sites[0].Sectors[1].Name)
	}
}

// Une seule règle de décompte : croquis check, l'éditeur (API) et l'en-tête de l'export .po lisent
// Topo.TranslationStats.
func TestTranslationStatsOneRule(t *testing.T) {
	dir := demoCopy(t)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	writeFile(t, yml, strings.Replace(string(b), "lang: fr\n", "lang: fr\nlangs: [fr, en]\n", 1))
	first, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var plain, names []TextToTranslate
	for _, tx := range first.TopoTexts() {
		if tx.Name {
			names = append(names, tx)
		} else {
			plain = append(plain, tx)
		}
	}
	if len(plain) < 2 {
		t.Fatalf("textes du topo : %v", first.TopoTexts())
	}
	set := func(text string, tr Translation) {
		if _, err := SetTranslation(dir, "en", text, tr); err != nil {
			t.Fatal(err)
		}
	}
	set(plain[0].Text, Translation{Text: "One"})
	set(plain[1].Text, Translation{Text: "Two", Review: true})
	if len(names) > 0 {
		set(names[0].Text, Translation{Text: "Name"}) // un nom traduit compte comme un texte
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := topo.TranslationStats("en")
	if s.Total == 0 || s.Done == 0 || s.Review == 0 {
		t.Fatalf("décompte inattendu : %+v", s)
	}
	want := fmt.Sprintf("en : %d texte(s) traduit(s) sur %d (%d %%), %d à revoir", s.Translated(), s.Total, s.Percent(), s.Review)
	if out := issuesText(topo.Check()); !strings.Contains(out, want) {
		t.Errorf("check sans %q :\n%s", want, out)
	}
	var po strings.Builder
	if err := topo.ExportPO(&po, "en", "fr"); err != nil {
		t.Fatal(err)
	}
	if hd := fmt.Sprintf("# Avancement : %d texte(s) traduit(s) sur %d (%d %%), %d à revoir.", s.Translated(), s.Total, s.Percent(), s.Review); !strings.Contains(po.String(), hd) {
		t.Errorf("export .po sans %q :\n%.300s", hd, po.String())
	}
	// un nom sans entrée ne compte pas ; une fois traduit, il compte
	if s2 := topo.TranslationStats("de"); s2.Done != 0 || s2.Review != 0 {
		t.Errorf("langue sans traduction : %+v", s2)
	}
}
