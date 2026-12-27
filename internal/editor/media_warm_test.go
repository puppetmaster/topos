package editor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestWarmDir : une photo demandée à une largeur d'affichage fait réduire les autres images de son dossier à la même
// largeur, en arrière-plan ; une vignette ne déclenche rien.
func TestWarmDir(t *testing.T) {
	s, dir := newTestServer(t)
	s.bg = t.Context()                                      // comme sous Serve
	for i, n := range []string{"a.jpg", "b.jpg", "c.jpg"} { // contenus différents : trois variantes (le cache les range par empreinte)
		if err := os.WriteFile(filepath.Join(dir, "images", n), jpegBytes(t, 1500+i, 1000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		ents, _ := os.ReadDir(s.cache.Dir)
		n := 0
		for _, e := range ents {
			if e.Type().IsRegular() {
				n++
			}
		}
		return n
	}
	if w := do(s, "GET", "/media/images/a.jpg?w=640", nil, ""); w.Code != 200 {
		t.Fatalf("vignette : %d", w.Code)
	}
	base := count() // la vignette (et ce que le cache range à côté)
	time.Sleep(200 * time.Millisecond)
	if n := count(); n != base {
		t.Fatalf("une vignette a fait préparer d'autres images : %d dans le cache", n)
	}
	if w := do(s, "GET", "/media/images/a.jpg?w=1024", nil, ""); w.Code != 200 {
		t.Fatalf("photo : %d", w.Code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for count() < base+3 { // a, b et c à 1024
		if time.Now().After(deadline) {
			t.Fatalf("photos voisines pas préparées : %d dans le cache", count())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
