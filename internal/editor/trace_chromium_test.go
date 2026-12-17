package editor

import (
	"path/filepath"
	"testing"
)

// Éditeur de tracé en mode normal et en plein écran : voir testdata/trace_chromium.mjs.
func TestTraceChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "trace_chromium.mjs", demo, work)
}
