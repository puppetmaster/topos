package editor

import (
	"path/filepath"
	"testing"
)

// Barre d'outils et en-tête en 1280×800, juste après un tracé : onglets du panneau cliquables, fil d'Ariane gardé
// malgré un message d'état long, messages éphémères hors de la barre (voir testdata/toolbar_chromium.mjs).
func TestToolbarChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "toolbar_chromium.mjs", demo, work)
}
