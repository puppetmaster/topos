package main

import (
	"os"
	"path/filepath"
	"strings"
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
}

// TestConfigSaveAtomic : desktop.json est remplacé en entier (nouveau fichier, ancien jamais tronqué), en 0600,
// sans temporaire laissé.
func TestConfigSaveAtomic(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	c := loadConfig()
	c.setMenuHidden(true)
	old, err := os.Open(c.path) // garde l'ancien fichier ouvert : son numéro d'inode ne peut pas être réattribué
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	before, err := old.Stat()
	if err != nil {
		t.Fatal(err)
	}
	c.setMenuHidden(false)
	c.setMenuHidden(true)
	after, err := os.Stat(c.path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("desktop.json réécrit en place : l'écriture n'est pas atomique")
	}
	if after.Mode().Perm() != 0o600 {
		t.Errorf("droits : %v", after.Mode().Perm())
	}
	if !loadConfig().menuHidden() {
		t.Error("préférence perdue")
	}
	ents, _ := os.ReadDir(filepath.Dir(c.path))
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp") || strings.HasPrefix(e.Name(), ".topo-") {
			t.Errorf("temporaire laissé : %s", e.Name())
		}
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
