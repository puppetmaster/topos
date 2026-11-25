package editor

import (
	"testing"
	"time"
)

// Les changements de fichier (enregistrement automatique) attendent le calme avant de reconstruire ;
// une première demande de page web ou de PDF n'attend pas.
func TestBuildQuietWait(t *testing.T) {
	s := &Server{dirty: map[string]bool{}, urgent: map[string]bool{}, trigger: make(chan struct{}, 1), opts: Options{BuildQuiet: 300 * time.Millisecond}}
	if s.quietWait() <= 0 {
		// lastSoft nul : rien n'a changé depuis longtemps
		t.Log("calme déjà atteint")
	}
	s.markDirtySoft("a")
	w1 := s.quietWait()
	if w1 <= 0 || w1 > 300*time.Millisecond {
		t.Fatalf("attente après un changement = %v ; attendu ]0, 300ms]", w1)
	}
	time.Sleep(120 * time.Millisecond)
	s.markDirtySoft("a") // une nouvelle écriture relance le calme
	if w2 := s.quietWait(); w2 <= w1-120*time.Millisecond {
		t.Errorf("le calme n'a pas été relancé : %v", w2)
	}
	s.markDirty("b") // demande explicite : sans attente
	if w := s.quietWait(); w != 0 {
		t.Errorf("une demande explicite ne doit pas attendre : %v", w)
	}
	keys := s.takeDirty()
	if len(keys) != 2 || len(s.urgent) != 0 {
		t.Errorf("takeDirty : %v, urgent restant %d", keys, len(s.urgent))
	}
	s.opts.BuildQuiet = 0
	s.markDirtySoft("c")
	if w := s.quietWait(); w != 0 {
		t.Errorf("sans BuildQuiet : aucune attente, reçu %v", w)
	}
}
