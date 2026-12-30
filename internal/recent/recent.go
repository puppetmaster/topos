// Package recent : les dossiers ouverts récemment (topos, bibliothèques) et le dossier des
// topos (racine : où se créent les nouveaux, ~/Topos par défaut), partagés par l'application
// de bureau et `croquis serve` (accueil, menu « Mes topos »). Le plus récent en tête, sans
// doublon, Max au plus, dans <dossier de configuration>/topo/recent.json.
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
	mu      sync.Mutex
	Path    string // fichier ; vide : en mémoire seulement
	mem     []string
	memRoot string
	memUI   string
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

// Root : dossier des topos (réglé, sinon ~/Topos).
func (l *List) Root() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.file().Root; r != "" {
		return r
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Topos")
	}
	return ""
}

// SetRoot règle le dossier des topos (vide : ~/Topos).
func (l *List) SetRoot(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.file()
	f.Root = dir
	l.write(f)
}

type fileData struct {
	Recent  []string `json:"recent"`
	Root    string   `json:"root,omitempty"`
	UITheme string   `json:"ui_theme,omitempty"`
}

// UITheme : thème de l'interface choisi sur cette machine (vide : celui du système).
func (l *List) UITheme() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.file().UITheme
}

// SetUITheme garde le thème de l'interface.
func (l *List) SetUITheme(t string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.file()
	f.UITheme = t
	l.write(f)
}

func (l *List) file() fileData {
	if l.Path == "" {
		return fileData{Recent: slices.Clone(l.mem), Root: l.memRoot, UITheme: l.memUI}
	}
	var v fileData
	if b, err := os.ReadFile(l.Path); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	return v
}

func (l *List) load() []string { return l.file().Recent }

func (l *List) save(ps []string) {
	f := l.file()
	f.Recent = ps
	l.write(f)
}

func (l *List) write(f fileData) {
	if l.Path == "" {
		l.mem, l.memRoot, l.memUI = slices.Clone(f.Recent), f.Root, f.UITheme
		return
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return
	}
	// temporaire au nom unique : l'application de bureau et `croquis serve` écrivent le
	// même fichier ; un nom fixe ferait se mêler deux écritures simultanées (JSON corrompu)
	tmp, err := os.CreateTemp(filepath.Dir(l.Path), ".recent-*.json")
	if err != nil {
		return
	}
	name := tmp.Name()
	_, werr := tmp.Write(append(b, '\n'))
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(name, l.Path) != nil {
		_ = os.Remove(name) // liste récente : un échec n'empêche rien
	}
}
