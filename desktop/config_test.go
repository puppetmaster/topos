package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Dossiers récents : le dernier ouvert en tête, sans doublon, au plus maxRecent,
// conservés d'un lancement à l'autre ; un dossier oublié disparaît.
func TestRecent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir()) // macOS : UserConfigDir dépend de HOME
	c := loadConfig()
	for i := range maxRecent + 2 {
		c.remember(filepath.Join("/x", string(rune('a'+i))))
	}
	c.remember("/x/c")
	got := loadConfig().recent()
	n := 0
	for _, p := range got {
		if p == "/x/c" {
			n++
		}
	}
	if len(got) != maxRecent || got[0] != "/x/c" || n != 1 {
		t.Fatalf("récents : %v", got)
	}
	c.forget("/x/c")
	if slices.Contains(loadConfig().recent(), "/x/c") {
		t.Error("dossier oublié encore présent")
	}
}

// Nouvelle bibliothèque : créée dans un dossier vide et reconnue par l'éditeur ;
// jamais par-dessus un topo existant.
func TestCreateLibrary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mes-topos")
	if err := createLibrary(dir); err != nil {
		t.Fatal(err)
	}
	if kind, _, _ := model.Classify(dir); kind != model.KindLibrary || !isTopoDir(dir) {
		t.Fatalf("bibliothèque non reconnue : %v", kind)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "topo.yaml"), []byte("title: T\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := createLibrary(other); err == nil {
		t.Error("bibliothèque créée par-dessus un topo")
	}
	if isTopoDir(t.TempDir()) {
		t.Error("dossier vide pris pour un topo")
	}
}
