package model

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/i18n"
)

// bilingualDemo : une copie de la démo telle que livrée (français et anglais).
func bilingualDemo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", "demo"))); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(dir, "build"))
	return dir
}

func exportPO(t *testing.T, dir string) string {
	t.Helper()
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := topo.ExportPO(&b, "en", i18n.Default); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func importPO(t *testing.T, dir, po string) POImport {
	t.Helper()
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	lang, res, err := topo.ImportPO(strings.NewReader(po), "")
	if err != nil {
		t.Fatal(err)
	}
	if lang != "en" {
		t.Errorf("langue : %q", lang)
	}
	return res
}

// L'export contient chaque texte avec sa traduction, et se relit tel quel : réimporté sans changement, il n'écrit rien.
func TestPOExportRoundTrip(t *testing.T) {
	dir := bilingualDemo(t)
	po := exportPO(t, dir)
	for _, want := range []string{
		"\"Language: en\\n\"",
		"#. Secteur Pilier de la Vigie\n#: sites/demo/sectors/02-pilier-vigie.yaml\nmsgctxt \"site/demo\"\nmsgid \"Belle grande voie en trois longueurs, relais sur chaîne.\"\nmsgstr \"Fine three-pitch route, belays on chains.\"\n",
		"msgctxt \"topo\"\nmsgid \"Topo de démonstration\"\nmsgstr \"Demo topo\"\n",
		"msgctxt \"file/intro\"\nmsgid \"\"\n\"Ce topo est un **exemple fictif**",
		"Nom propre",
	} {
		if !strings.Contains(po, want) {
			t.Errorf("export sans %q :\n%s", want, po)
		}
	}
	es, header, err := parsePO(strings.NewReader(po))
	if err != nil || poHeader(header, "Language") != "en" || len(es) < 18 {
		t.Fatalf("relecture : %v, en-tête %q, %d entrées", err, header, len(es))
	}
	before := snapshot(t, dir)
	if res := importPO(t, dir, po); res.Written != 0 || len(res.Obsolete) != 0 || res.Unchanged != 17 {
		t.Errorf("réimport : %+v", res)
	}
	if after := snapshot(t, dir); after != before {
		t.Error("réimport sans changement : fichiers modifiés")
	}
}

// Ce que le traducteur a changé est écrit : traduction nouvelle, traduction à revoir (fuzzy), introduction ; un texte
// d'origine qui n'existe plus est ignoré et signalé, une traduction vide ne retire rien (dix noms propres sans
// traduction, plus celle effacée).
func TestPOImport(t *testing.T) {
	dir := bilingualDemo(t)
	po := exportPO(t, dir)
	po = strings.Replace(po, "msgid \"Un petit toit à mi-hauteur.\"\nmsgstr \"A small roof halfway up.\"",
		"msgid \"Un petit toit à mi-hauteur.\"\nmsgstr \"A small roof at mid-height.\"", 1)
	po = strings.Replace(po, "#: sites/demo/sectors/01-mur-echauffement.yaml\nmsgctxt \"site/demo\"\nmsgid \"Suit une fissure évidente.\"",
		"#: sites/demo/sectors/01-mur-echauffement.yaml\n#, fuzzy\nmsgctxt \"site/demo\"\nmsgid \"Suit une fissure évidente.\"", 1)
	po = strings.Replace(po, "msgstr \"Short route, abseil down from the belay.\"", "msgstr \"\"", 1)
	po += "\nmsgctxt \"site/demo\"\nmsgid \"Texte disparu.\"\nmsgstr \"Gone.\"\n"
	po = strings.Replace(po, "\"images) are made up.", "\"images) are invented.", 1)
	res := importPO(t, dir, po)
	if res.Written != 3 || res.Empty != 11 || len(res.Obsolete) != 1 || res.Obsolete[0] != "Texte disparu." {
		t.Errorf("bilan : %+v", res)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites", "demo", "i18n", "en.yaml"))
	got := string(b)
	for _, want := range []string{`"Un petit toit à mi-hauteur.": A small roof at mid-height.`, `"Suit une fissure évidente.": {text: Follows an obvious crack., review: true}`, `Short route, abseil down from the belay.`} {
		if !strings.Contains(got, want) {
			t.Errorf("en.yaml sans %q :\n%s", want, got)
		}
	}
	intro, _ := os.ReadFile(filepath.Join(dir, "intro.en.md"))
	if !strings.Contains(string(intro), "images) are invented.") || !strings.HasPrefix(string(intro), "<!-- source: sha256:") {
		t.Errorf("intro.en.md :\n%s", intro)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out := issuesText(topo.Check()); !strings.Contains(out, "1 à revoir") {
		t.Errorf("vérification après import :\n%s", out)
	}
}

// Refus : langue non publiée, catalogue d'une autre langue, msgctxt d'un autre topo, pluriels, chaîne illisible.
func TestPORefused(t *testing.T) {
	dir := bilingualDemo(t)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := topo.ExportPO(&bytes.Buffer{}, "de", "fr"); err == nil {
		t.Error("export dans une langue non publiée")
	}
	head := "msgid \"\"\nmsgstr \"Language: en\\n\"\n\n"
	for name, c := range map[string]struct{ po, lang string }{
		"autre langue": {head, "de"},
		"msgctxt":      {head + "msgctxt \"bogus\"\nmsgid \"x\"\nmsgstr \"y\"\n", ""},
		"pluriel":      {head + "msgid \"x\"\nmsgid_plural \"xs\"\nmsgstr[0] \"y\"\n", ""},
		"illisible":    {head + "msgid \"x\nmsgstr \"y\"\n", ""},
		"sans langue":  {"msgctxt \"topo\"\nmsgid \"x\"\nmsgstr \"y\"\n", ""},
	} {
		if _, _, err := topo.ImportPO(strings.NewReader(c.po), c.lang); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

// Une traduction à revoir est exportée « fuzzy », avec le texte qui avait été traduit ; un texte multiligne se relit.
func TestPOFuzzyAndMultiline(t *testing.T) {
	dir := bilingualDemo(t)
	if _, err := SetTranslation(filepath.Join(dir, "sites", "demo"), "en", "Pilier de la Vigie", Translation{Text: "Lookout pillar", Review: true, From: "Pilier du Guet"}); err != nil {
		t.Fatal(err)
	}
	po := exportPO(t, dir)
	if !strings.Contains(po, "#, fuzzy\n#| msgid \"Pilier du Guet\"\nmsgctxt \"site/demo\"\nmsgid \"Pilier de la Vigie\"\n") {
		t.Errorf("fuzzy :\n%s", po)
	}
	es, _, err := parsePO(strings.NewReader(po))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.id == "Pilier de la Vigie" && (!e.fuzzy || e.prev != "Pilier du Guet") {
			t.Errorf("relu : %+v", e)
		}
		if e.ctx == "file/intro" && !strings.Contains(e.id, "(images\nsynthétiques)") {
			t.Errorf("intro relue : %q", e.id)
		}
	}
}

// snapshot : le contenu de tous les fichiers de traduction d'un topo.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	for _, p := range []string{"i18n/en.yaml", "sites/demo/i18n/en.yaml", "intro.en.md"} {
		c, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(p + "\n" + string(c))
	}
	return b.String()
}

// Un texte long « fuzzy » est importé à revoir ; réimporté sans la marque, il redevient à jour.
func TestPOImportFuzzyFile(t *testing.T) {
	dir := bilingualDemo(t)
	po := exportPO(t, dir)
	fuzzy := strings.Replace(po, "#: intro.md\nmsgctxt \"file/intro\"", "#: intro.md\n#, fuzzy\nmsgctxt \"file/intro\"", 1)
	fuzzy = strings.Replace(fuzzy, "\"images) are made up.", "\"images) are invented.", 1)
	if res := importPO(t, dir, fuzzy); res.Written != 1 {
		t.Fatalf("bilan : %+v", res)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f := topo.IntroTr["en"]; !f.Stale(topo.Intro) || !strings.Contains(f.Text, "are invented.") {
		t.Errorf("intro fuzzy : %+v", f)
	}
	// de nouveau fuzzy, même texte : rien à écrire
	if res := importPO(t, dir, exportPO(t, dir)); res.Written != 0 {
		t.Errorf("réimport : %+v", res)
	}
	revu := strings.Replace(exportPO(t, dir), "#, fuzzy\nmsgctxt \"file/intro\"", "msgctxt \"file/intro\"", 1)
	if res := importPO(t, dir, revu); res.Written != 1 {
		t.Errorf("revu : %+v", res)
	}
	if topo, _ = Load(dir); topo.IntroTr["en"].Stale(topo.Intro) {
		t.Error("intro revue toujours à revoir")
	}
}

// Un contexte de forme inconnue à la fin du catalogue : rien n'est écrit, même pour les entrées valides avant lui.
func TestImportPOAtomic(t *testing.T) {
	dir := bilingualDemo(t)
	po := exportPO(t, dir)
	po = strings.Replace(po, "msgstr \"A small roof halfway up.\"", "msgstr \"A small roof at mid-height.\"", 1)
	po += "\nmsgctxt \"bogus\"\nmsgid \"x\"\nmsgstr \"y\"\n"
	before := snapshot(t, dir)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := topo.ImportPO(strings.NewReader(po), ""); err == nil {
		t.Fatal("contexte inconnu accepté")
	}
	if after := snapshot(t, dir); after != before {
		t.Error("écriture partielle malgré l'erreur")
	}
}

// Une page ou un site supprimé depuis l'export : son contexte est obsolète, le reste du catalogue est importé.
func TestImportPODeletedPage(t *testing.T) {
	dir := bilingualDemo(t)
	po := exportPO(t, dir)
	po = strings.Replace(po, "msgstr \"A small roof halfway up.\"", "msgstr \"A small roof at mid-height.\"", 1)
	po += "\nmsgctxt \"file/page/demo/disparue\"\nmsgid \"x\"\nmsgstr \"y\"\n"
	po += "\nmsgctxt \"site/disparu\"\nmsgid \"x\"\nmsgstr \"y\"\n"
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, res, err := topo.ImportPO(strings.NewReader(po), "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 1 || len(res.Obsolete) != 2 {
		t.Errorf("bilan : %+v", res)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites", "demo", "i18n", "en.yaml"))
	if !strings.Contains(string(b), "A small roof at mid-height.") {
		t.Errorf("traduction non écrite :\n%s", b)
	}
}
