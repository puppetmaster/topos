// Package pathlock : un verrou par chemin de fichier, retiré de la table quand plus personne ne le tient
// ni ne l'attend (la table ne grossit pas avec les chemins déjà écrits).
package pathlock

import (
	"path/filepath"
	"sync"
)

// Set : table de verrous par chemin. La valeur zéro est prête à l'emploi.
type Set struct {
	mu sync.Mutex
	m  map[string]*entry
}

type entry struct {
	mu   sync.Mutex
	refs int
}

// Lock verrouille path (nettoyé) et renvoie la fonction de déverrouillage.
func (s *Set) Lock(path string) (unlock func()) {
	key := filepath.Clean(path)
	s.mu.Lock()
	if s.m == nil {
		s.m = map[string]*entry{}
	}
	e := s.m[key]
	if e == nil {
		e = &entry{}
		s.m[key] = e
	}
	e.refs++
	s.mu.Unlock()
	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		s.mu.Lock()
		if e.refs--; e.refs == 0 {
			delete(s.m, key)
		}
		s.mu.Unlock()
	}
}

// Len : nombre de chemins suivis (pour les tests).
func (s *Set) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}
