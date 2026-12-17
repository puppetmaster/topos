package editor

import (
	"path/filepath"
	"testing"
)

// Outil Annoter : calques, sélection multiple, copier-coller, verrou, aimant ; voir testdata/annot_chromium.mjs.
func TestAnnotChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "annot_chromium.mjs", demo, work)
}
