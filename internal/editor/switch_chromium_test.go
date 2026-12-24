package editor

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/puppetmaster/topos/internal/recent"
)

// TestSwitchChromium : menu « Mes topos » de l'en-tête et liste des sites du fil d'Ariane dans Chromium, voir
// testdata/switch_chromium.mjs. Le topo
// ouvert (copie de la démo), un autre topo dans un dossier au long chemin, un dossier disparu ; un clic ou Entrée
// sur l'autre topo doit le faire ouvrir (Switch), un clic sur le dossier disparu le retirer des récents.
func TestSwitchChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	// second site dans la démo : le fil d'Ariane propose alors la liste des sites
	copyTree(t, filepath.Join(demo, "sites", "demo"), filepath.Join(demo, "sites", "rocher"))
	if err := os.WriteFile(filepath.Join(demo, "sites", "rocher", "site.yaml"), []byte("name: Rocher des Essais\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(work, "ailleurs", "un", "assez", "long", "chemin", "falaise")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), other)
	b, err := os.ReadFile(filepath.Join(other, "topo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	b = append([]byte("title: Falaise du Lointain\n"), b...) // première clé « title: » : celle que lit le menu
	if err := os.WriteFile(filepath.Join(other, "topo.yaml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(work, "disparu", "vieux-topo")
	rec := &recent.List{}
	rec.Add(gone)
	rec.Add(other)

	var mu sync.Mutex
	var opened []string
	sw := &LocalSwitcher{Recent: rec, Current: func() string { return demo }, NoRoot: true, PathAllowed: true,
		Switch: func(d string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			opened = append(opened, d)
			return "/api/workspace?ouvert=falaise", nil // page sans redirection : l'adresse reste lisible
		}}
	runChromiumWith(t, "switch_chromium.mjs", demo, work, Options{Switcher: sw})

	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 2 || opened[0] != other || opened[1] != other {
		t.Errorf("topos ouverts depuis le menu : %q, attendu deux fois %q", opened, other)
	}
	if slices.Contains(rec.Paths(), gone) {
		t.Errorf("le dossier disparu est resté dans les récents : %q", rec.Paths())
	}
}
