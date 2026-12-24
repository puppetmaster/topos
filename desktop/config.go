package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/recent"
	"github.com/puppetmaster/topos/internal/safefs"
)

const maxRecent = recent.Max

// config : préférences de l'application (dossiers récents, le plus récent en tête),
// dans <dossier de configuration de l'utilisateur>/topo/desktop.json.
type config struct {
	mu   sync.Mutex
	path string
	rec  *recent.List // dossiers récents, partagés avec croquis serve (internal/recent)
	// Recent : ancienne liste (repris une fois dans recent.json), plus écrite.
	Recent []string `json:"recent,omitempty"`
	// MenuHidden : barre de menu masquée (Linux, Windows ; Ctrl+Maj+M la rétablit).
	MenuHidden bool `json:"menu_hidden,omitempty"`
}

// menuHidden : la barre de menu est-elle masquée ?
func (c *config) menuHidden() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.MenuHidden
}

// setMenuHidden enregistre l'état de la barre de menu.
func (c *config) setMenuHidden(h bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.MenuHidden = h
	c.saveLocked()
}

func loadConfig() *config {
	c := &config{}
	base, err := os.UserConfigDir()
	if err != nil {
		return c
	}
	c.path = filepath.Join(base, "topo", "desktop.json")
	if b, err := os.ReadFile(c.path); err == nil {
		if err := json.Unmarshal(b, c); err != nil {
			log.Print(i18n.S("%s illisible, ignoré : %v", c.path, err))
		}
	}
	c.rec = recent.Default(c.path)
	c.Recent = nil
	return c
}

// recent : les dossiers récents, le plus récent en tête.
func (c *config) recent() []string {
	if c.rec == nil {
		return nil
	}
	return c.rec.Paths()
}

// remember place dir en tête des dossiers récents.
func (c *config) remember(dir string) {
	if c.rec != nil {
		c.rec.Add(dir)
	}
}

func (c *config) saveLocked() {
	if c.path == "" {
		return
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := writeConfigFile(c.path, append(b, '\n')); err != nil {
		log.Printf("%s : %v", c.path, err)
	}
}

// writeConfigFile écrit path de façon atomique (fichier temporaire puis renommage) : un arrêt en cours d'écriture
// ne laisse jamais un desktop.json tronqué, que loadConfig ignorerait en perdant les préférences.
func writeConfigFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // écriture terminée
	return safefs.WriteFile(root, filepath.Base(path), data, 0o600)
}

// isTopoDir : dossier que l'éditeur sait ouvrir (topo autonome, bibliothèque, topo
// ou site d'une bibliothèque).
func isTopoDir(dir string) bool {
	kind, _, err := model.Classify(dir)
	return err == nil && kind != model.KindUnknown
}

// createLibrary crée une bibliothèque vide dans dir (dossier vide ou absent) ; son nom
// est celui du dossier. Topos et sites se créent ensuite dans l'éditeur.
func createLibrary(dir string) error {
	name := strings.TrimSpace(strings.ReplaceAll(filepath.Base(filepath.Clean(dir)), "-", " "))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "Topos"
	}
	return model.CreateLibrary(dir, name)
}
