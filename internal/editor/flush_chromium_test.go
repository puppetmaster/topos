package editor

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Changement de dossier dans l'application de bureau : une modification faite juste avant
// (formulaire du topo, page de texte) est écrite par croquisFlush, signalée par
// /api/desktop/flushed, et reste sur le disque une fois l'éditeur arrêté. Voir
// testdata/flush_chromium.mjs.
func TestFlushChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	var mu sync.Mutex
	var got []bool
	runChromiumWith(t, "flush_chromium.mjs", demo, work, Options{Flushed: func(ok bool) {
		mu.Lock()
		got = append(got, ok)
		mu.Unlock()
	}})
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || !got[0] || !got[1] {
		t.Errorf("enregistrements vidés signalés : %v (attendu : deux fois vrai)", got)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(demo, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if y := read("topo.yaml"); !strings.Contains(y, "Falaise vidée") {
		t.Errorf("sous-titre perdu après l'arrêt de l'éditeur :\n%s", y)
	}
	if md := read("intro.md"); !strings.Contains(md, "Mot de la dernière seconde.") {
		t.Errorf("introduction perdue après l'arrêt de l'éditeur :\n%s", md)
	}
}
