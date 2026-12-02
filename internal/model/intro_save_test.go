package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SaveIntro (onglet Pages du topo) : un premier texte crée intro.md et le déclare dans topo.yaml ; une date
// périmée est un conflit ; un texte identique ne réécrit rien ; topo.yaml n'est touché qu'à la création.
func TestSaveIntro(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T # mon titre\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveIntro(dir, IntroEdit{Text: "  "}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "intro.md")); err == nil {
		t.Fatal("texte vide : aucun fichier attendu")
	}
	_, mt, err := SaveIntro(dir, IntroEdit{Text: "Bienvenue."})
	if err != nil || mt == 0 {
		t.Fatalf("création : %v", err)
	}
	y, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	b, _ := os.ReadFile(filepath.Join(dir, "intro.md"))
	if !strings.Contains(string(y), "intro: intro.md") || !strings.Contains(string(y), "# mon titre") || string(b) != "Bienvenue.\n" {
		t.Fatalf("topo.yaml :\n%s\nintro : %q", y, b)
	}
	yt, _ := os.Stat(filepath.Join(dir, "topo.yaml"))
	_, mt2, err := SaveIntro(dir, IntroEdit{Text: "Bienvenue à tous.", ModTime: mt})
	if err != nil || mt2 == 0 {
		t.Fatalf("mise à jour : %v", err)
	}
	if yt2, _ := os.Stat(filepath.Join(dir, "topo.yaml")); !yt2.ModTime().Equal(yt.ModTime()) {
		t.Error("topo.yaml réécrit pour une simple mise à jour")
	}
	if _, _, err := SaveIntro(dir, IntroEdit{Text: "Autre.", ModTime: mt}); !errors.Is(err, ErrConflict) {
		t.Errorf("date périmée : %v, conflit attendu", err)
	}
	if _, mt3, err := SaveIntro(dir, IntroEdit{Text: "Bienvenue à tous.", ModTime: mt2}); err != nil || mt3 != mt2 {
		t.Errorf("texte identique : %v, date %d (attendu %d)", err, mt3, mt2)
	}
	if topo, err := Load(dir); err != nil || topo.Intro != "Bienvenue à tous.\n" {
		t.Errorf("relu : %q %v", topo.Intro, err)
	}
}
