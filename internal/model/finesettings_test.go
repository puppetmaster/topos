package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/testimg"
)

const fineSample = `name: Fin
illustrations:
  - file: ../a.png   # schéma
    caption: Légende
routes:
  - { num: "1", name: Un, grade: 5a }
  - { num: "2", name: Deux, grade: 5b }
  - { num: "3", name: Trois, grade: 5c }
`

func writeFine(t *testing.T, sector string) (string, *Topo) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, s := range map[string]string{
		"topo.yaml": "title: T\ncover: a.png\n", "a.png": string(testimg.BombPNG(1, 1)), "sectors/01-fin.yaml": sector,
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "sectors", "01-fin.yaml"), topo
}

func fineIssues(topo *Topo, warning bool) string {
	var b strings.Builder
	for _, is := range topo.Check() {
		if is.Warning == warning {
			b.WriteString(is.String() + "\n")
		}
	}
	return b.String()
}

// Lecture, valeurs effectives, écriture (ordre des clés, commentaires, arrondis).
func TestFineSettingsRoundTrip(t *testing.T) {
	p, _ := writeFine(t, fineSample)
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if il := s.Illustrations[0]; il.EffScale() != 1 || il.EffOffset() != (IllOffset{}) || len(s.PageBreaks) != 0 {
		t.Fatalf("défauts : %+v %v", il, s.PageBreaks)
	}
	e := edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "after", Size: "m", Route: "2",
		Scale: f64(0.456), Offset: &IllOffset{X: 3.456, Y: -2}}}
	br := []string{"3", " 2 ", "3", ""}
	e.PageBreaks = &br
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# schéma", "scale: 0.46\n", "offset: {x: 3.46, y: -2.0}", `page_breaks: ["3", "2"]`} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent :\n%s", want, out)
		}
	}
	// ordre : size, scale, offset ; page_breaks entre name et illustrations
	idx := func(k string) int { return strings.Index(out, k) }
	for _, pair := range [][2]string{{"size: m", "scale:"}, {"scale:", "offset:"}, {"name: Fin", "page_breaks:"}, {"page_breaks:", "illustrations:"}} {
		if idx(pair[0]) >= idx(pair[1]) {
			t.Errorf("ordre des clés (%s avant %s) :\n%s", pair[0], pair[1], out)
		}
	}
	s, err = LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if il := s.Illustrations[0]; il.Scale != 0.46 || il.EffOffset() != (IllOffset{X: 3.46, Y: -2}) || len(s.PageBreaks) != 2 || s.PageBreaks[0] != "3" {
		t.Fatalf("relecture : %+v %v", il, s.PageBreaks)
	}
	// ré-enregistrement identique : fichier inchangé
	e = edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "after", Size: "m", Route: "2",
		Scale: f64(0.46), Offset: &IllOffset{X: 3.46, Y: -2}}}
	e.PageBreaks = &[]string{"3", "2"}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(p); string(b2) != out {
		t.Errorf("fichier modifié sans changement :\n%s", b2)
	}
	// nil : ne touche pas ; 1 et {0,0} et [] retirent
	e = edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "after", Size: "m", Route: "2"}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(p); string(b2) != out {
		t.Errorf("nil a modifié :\n%s", b2)
	}
	e = edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "after", Size: "m", Route: "2",
		Scale: f64(1.004), Offset: &IllOffset{}}}
	e.PageBreaks = &[]string{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	for _, bad := range []string{"scale", "offset", "page_breaks"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("%s non retiré :\n%s", bad, b)
		}
	}
}

// Valeurs hors bornes : refus, fichier intact.
func TestFineSettingsSaveRejectsOutOfRange(t *testing.T) {
	p, _ := writeFine(t, fineSample)
	before, _ := os.ReadFile(p)
	for _, il := range []IllustrationEdit{
		{Orig: 0, File: "../a.png", Scale: f64(0.1)},
		{Orig: 0, File: "../a.png", Scale: f64(1.7)},
		{Orig: 0, File: "../a.png", Offset: &IllOffset{X: 41}},
		{Orig: 0, File: "../a.png", Offset: &IllOffset{Y: -40.5}},
	} {
		e := edit(t, p)
		e.Illustrations = &[]IllustrationEdit{il}
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("accepté : %+v", il)
		}
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié malgré les erreurs")
	}
	// bornes incluses
	e := edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Scale: f64(1.6), Offset: &IllOffset{X: 40, Y: -40}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Errorf("bornes refusées : %v", err)
	}
}

// Check : échelle et décalage hors bornes en erreur ; voie d'ancrage disparue, saut de page
// sur une voie inconnue ou en double en avertissement.
func TestCheckFineSettings(t *testing.T) {
	_, topo := writeFine(t, fineSample)
	if e, w := fineIssues(topo, false), fineIssues(topo, true); strings.Contains(e+w, "scale") || strings.Contains(e+w, "page_breaks") {
		t.Fatalf("secteur sain signalé : %s %s", e, w)
	}
	bad := strings.Replace(fineSample, "name: Fin\n", "name: Fin\npage_breaks: [\"2\", \"2\", \"9\"]\n", 1)
	bad = strings.Replace(bad, "    caption: Légende\n", "    caption: Légende\n    route: \"7\"\n    scale: 3\n    offset: { x: 50, y: 0 }\n", 1)
	_, topo = writeFine(t, bad)
	errs, warns := fineIssues(topo, false), fineIssues(topo, true)
	for _, want := range []string{"scale 3", "offset (50, 0)"} {
		if !strings.Contains(errs, want) {
			t.Errorf("erreur %q absente : %s", want, errs)
		}
	}
	for _, want := range []string{`route "7"`, `voie "2" en double`, `voie "9"`} {
		if !strings.Contains(warns, want) {
			t.Errorf("avertissement %q absent : %s", want, warns)
		}
	}
	if strings.Contains(errs, "page_breaks") {
		t.Errorf("page_breaks ne doit être qu'un avertissement : %s", errs)
	}
}
