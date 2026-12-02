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

// Lecture, valeurs effectives, écriture (ordre des clés, commentaires, migration des anciennes clés).
func TestFineSettingsRoundTrip(t *testing.T) {
	p, _ := writeFine(t, fineSample)
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if il := s.Illustrations[0]; il.EffWidth() != IllustrationWidthColumn || il.EffPlace() != "auto" || il.Legacy() || len(s.PageBreaks) != 0 {
		t.Fatalf("défauts : %+v %v", il, s.PageBreaks)
	}
	e := edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Route: "2", Width: 27.4}}
	br := []string{"3", " 2 ", "3", ""}
	e.PageBreaks = &br
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# schéma", "width: 27\n", `page_breaks: ["3", "2"]`} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent :\n%s", want, out)
		}
	}
	if strings.Contains(out, "place:") {
		t.Errorf("place auto écrit :\n%s", out)
	}
	idx := func(k string) int { return strings.Index(out, k) }
	for _, pair := range [][2]string{{"route:", "width:"}, {"name: Fin", "page_breaks:"}, {"page_breaks:", "illustrations:"}} {
		if idx(pair[0]) >= idx(pair[1]) {
			t.Errorf("ordre des clés (%s avant %s) :\n%s", pair[0], pair[1], out)
		}
	}
	s, err = LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if il := s.Illustrations[0]; il.EffWidth() != 27 || il.Route != "2" || len(s.PageBreaks) != 2 || s.PageBreaks[0] != "3" {
		t.Fatalf("relecture : %+v %v", il, s.PageBreaks)
	}
	// ré-enregistrement identique : fichier inchangé
	e = edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Route: "2", Width: 27}}
	e.PageBreaks = &[]string{"3", "2"}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(p); string(b2) != out {
		t.Errorf("fichier modifié sans changement :\n%s", b2)
	}
	// largeur par défaut (ou 0) et [] retirent
	e = edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "page", Width: IllustrationWidthColumn}}
	e.PageBreaks = &[]string{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	for _, bad := range []string{"width", "route:", "page_breaks"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("%s non retiré :\n%s", bad, b)
		}
	}
	if !strings.Contains(string(b), "place: page") {
		t.Errorf("place page absent :\n%s", b)
	}
}

// Anciennes clés : lues (largeur et emplacement effectifs), signalées par check, retirées à
// l'enregistrement.
func TestIllustrationLegacyKeys(t *testing.T) {
	for _, c := range []struct {
		il    Illustration
		w     float64
		place string
	}{
		{Illustration{}, IllustrationWidthColumn, "auto"},
		{Illustration{Size: "m"}, 32, "auto"},
		{Illustration{Size: "s", Scale: 1.6}, 38, "auto"},
		{Illustration{Scale: 1.25, Place: "after"}, 50, "auto"},
		{Illustration{Place: "list", Scale: 0.1}, IllustrationWidthMin, "auto"},
		{Illustration{Place: "photo"}, IllustrationWidthColumn, "auto"},
		{Illustration{Size: "l"}, 40, "auto"},
		{Illustration{Place: "full"}, 100, "page"},
		{Illustration{Place: "none", WidthPct: 30, Size: "s"}, 30, "none"},
	} {
		if w, pl := c.il.EffWidth(), c.il.EffPlace(); w != c.w || pl != c.place {
			t.Errorf("%+v : largeur %v, place %s ; voulu %v, %s", c.il, w, pl, c.w, c.place)
		}
	}
	old := strings.Replace(fineSample, "    caption: Légende\n", "    caption: Légende\n    place: after\n    route: \"2\"\n    size: m\n    scale: 1.5\n    offset: { x: 3, y: -2 }\n", 1)
	p, topo := writeFine(t, old)
	if w := fineIssues(topo, true); !strings.Contains(w, "clés anciennes") || !strings.Contains(w, "width 48") {
		t.Errorf("avertissement de migration absent : %s", w)
	}
	if e := fineIssues(topo, false); e != "" {
		t.Errorf("anciennes clés en erreur : %s", e)
	}
	e := edit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Caption: "Légende", Place: "after", Route: "2", Width: 48}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, bad := range []string{"place:", "size:", "scale:", "offset:"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("%s non retiré :\n%s", bad, b)
		}
	}
	if !strings.Contains(string(b), "width: 48") || !strings.Contains(string(b), "# schéma") {
		t.Errorf("migration :\n%s", b)
	}
}

// Valeurs hors bornes : refus, fichier intact.
func TestFineSettingsSaveRejectsOutOfRange(t *testing.T) {
	p, _ := writeFine(t, fineSample)
	before, _ := os.ReadFile(p)
	for _, il := range []IllustrationEdit{
		{Orig: 0, File: "../a.png", Width: 9},
		{Orig: 0, File: "../a.png", Width: 101},
		{Orig: 0, File: "../a.png", Place: "ailleurs"},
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
	for _, w := range []float64{IllustrationWidthMin, IllustrationWidthMax} {
		e := edit(t, p)
		e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../a.png", Width: w}}
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Errorf("borne %v refusée : %v", w, err)
		}
	}
}

// Check : largeur hors bornes en erreur ; voie d'ancrage disparue, saut de page sur une voie
// inconnue ou en double en avertissement.
func TestCheckFineSettings(t *testing.T) {
	_, topo := writeFine(t, fineSample)
	if e, w := fineIssues(topo, false), fineIssues(topo, true); strings.Contains(e+w, "width") || strings.Contains(e+w, "page_breaks") {
		t.Fatalf("secteur sain signalé : %s %s", e, w)
	}
	bad := strings.Replace(fineSample, "name: Fin\n", "name: Fin\npage_breaks: [\"2\", \"2\", \"9\"]\n", 1)
	bad = strings.Replace(bad, "    caption: Légende\n", "    caption: Légende\n    route: \"7\"\n    width: 120\n", 1)
	_, topo = writeFine(t, bad)
	errs, warns := fineIssues(topo, false), fineIssues(topo, true)
	if !strings.Contains(errs, "width 120") {
		t.Errorf("erreur width absente : %s", errs)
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
