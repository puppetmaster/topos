package editor

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Une panique dans une tâche de fond (un rendu sur une donnée inattendue) est journalisée,
// jamais propagée : elle ferait tomber tout le processus, donc tous les espaces hébergés.
func TestBackgroundPanicsRecovered(t *testing.T) {
	var mu sync.Mutex
	var logs []string
	s, _ := newTestServerOpts(t, Options{Logf: func(f string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		logs = append(logs, f)
	}})
	err := s.safely("la construction", func() error { panic("boum") })
	if err == nil || !strings.Contains(err.Error(), "boum") {
		t.Errorf("panique non convertie en erreur : %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); defer s.recoverTask("essai"); panic("encore") }()
	wg.Wait() // le test continue : la panique n'a pas tué le processus
	mu.Lock()
	defer mu.Unlock()
	if n := strings.Count(strings.Join(logs, "\n"), "panique"); n < 2 {
		t.Errorf("paniques journalisées : %d (%q)", n, logs)
	}
}

// Une boucle de fond (surveillance des fichiers, versions et récupérations automatiques) tombée sur une
// panique est relancée, au lieu de s'arrêter pour de bon ; elle s'arrête avec le serveur.
func TestSuperviseRestartsLoop(t *testing.T) {
	old := loopRestartDelay
	loopRestartDelay = time.Millisecond
	t.Cleanup(func() { loopRestartDelay = old })
	s, _ := newTestServerOpts(t, Options{Logf: func(string, ...any) {}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.supervise(ctx, "essai", func(ctx context.Context) {
			if runs.Add(1) < 3 {
				panic("boum")
			}
			<-ctx.Done() // troisième tour : tourne jusqu'à l'arrêt
		})
	}()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("boucle non relancée")
		case <-time.After(5 * time.Millisecond):
		}
		if runs.Load() >= 3 {
			break
		}
	}
	cancel()
	<-done
}
