package editor

import (
	"strings"
	"sync"
	"testing"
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
