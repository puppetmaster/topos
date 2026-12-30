package editor

import (
	"path/filepath"
	"testing"
)

// Outil Schéma : dessiner au doigt, corriger, enregistrer ; voir testdata/schema_chromium.mjs.
func TestSchemaChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "schema_chromium.mjs", demo, work)
}
