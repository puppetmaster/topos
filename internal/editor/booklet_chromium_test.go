package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Menu « Aperçu » et fenêtre « Publier » d'un topo bilingue : un fascicule des voies choisies par site et par
// langue publiée (voir testdata/booklet_chromium.mjs).
func TestBookletMenuChromium(t *testing.T) {
	if !typstAvailable() {
		t.Skip("typst introuvable")
	}
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	edit := func(rel, old, repl string) {
		p := filepath.Join(demo, rel)
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), old) {
			t.Fatalf("%s : %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), old, repl, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("topo.yaml", "pdf: {paper: a4, orientation: landscape}", "pdf: {paper: a4, orientation: landscape, booklet: true}")
	edit("sites/demo/sectors/01-mur-echauffement.yaml", "    grade: 4c\n", "    grade: 4c\n    choice: { draws: 2 }\n")
	runChromium(t, "booklet_chromium.mjs", demo, work)
}
