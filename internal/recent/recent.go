// Package recent : les dossiers ouverts récemment (topos, bibliothèques), partagés par
// l'application de bureau et `topo serve` (menu « Mes topos » de l'éditeur). Le plus récent
// en tête, sans doublon, Max au plus, dans <dossier de configuration>/topo/recent.json.
package recent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Max : nombre de dossiers gardés.
const Max = 12

// List : la liste, relue à chaque lecture (un autre programme a pu l'écrire).
type List struct {
	mu   sync.Mutex
	Path string // fichier ; vide : en mémoire seulement
	mem  []string
}

// Default : la liste de l'utilisateur. legacy : ancien fichier dont la clé « recent » sert
// de point de départ quand recent.json n'existe pas encore (desktop.json de l'application).
func Default(legacy ...string) *List {
	base, err := os.UserConfigDir()
	if err != nil {
		return &List{}
	}
	l := &List{Path: filepath.Join(base, "topo", "recent.json")}
	if _, err := os.Stat(l.Path); os.IsNotExist(err) {
		for _, f := range legacy {
			var old struct {
				Recent []string `json:"recent"`
			}
			if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &old) == nil && len(old.Recent) > 0 {
				l.save(old.Recent)
				break
			}
		}
	}
	return l
}

// Paths : copie de la liste.
func (l *List) Paths() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.load()
}

// Add place dir en tête.
func (l *List) Add(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ps := slices.DeleteFunc(l.load(), func(s string) bool { return s == dir })
	ps = append([]string{dir}, ps...)
	if len(ps) > Max {
		ps = ps[:Max]
	}
	l.save(ps)
}

// Forget retire dir.
func (l *List) Forget(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.save(slices.DeleteFunc(l.load(), func(s string) bool { return s == dir }))
}

func (l *List) load() []string {
	if l.Path == "" {
		return slices.Clone(l.mem)
	}
	var v struct {
		Recent []string `json:"recent"`
	}
	if b, err := os.ReadFile(l.Path); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	return v.Recent
}

func (l *List) save(ps []string) {
	if l.Path == "" {
		l.mem = slices.Clone(ps)
		return
	}
	b, _ := json.MarshalIndent(map[string][]string{"recent": ps}, "", "  ")
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return
	}
	tmp := l.Path + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, l.Path)
	}
}
