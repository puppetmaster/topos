package editor

import (
	"path/filepath"
	"testing"
)

// Téléphone (375 × 812, écran tactile) : tracé d'une voie au doigt, puis le champ Nom, dans la feuille, reste visible
// et gardé par le curseur, même quand le clavier virtuel rétrécit la fenêtre : voir testdata/mobile_chromium.mjs.
func TestMobileChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "mobile_chromium.mjs", demo, work)
}
