package github

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Account : compte connecté (rangé sur la machine, jamais envoyé au navigateur).
type Account struct {
	// Forge : hébergeur du compte (vide ou « github » : GitHub ; « forgejo » : Forgejo,
	// Gitea, Codeberg, voir internal/forge) ; URL : adresse de l'instance (forgejo).
	Forge string `json:"forge,omitempty"`
	URL   string `json:"url,omitempty"`
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Token string `json:"token"`
	// Connexion OAuth (Forgejo) : jeton de renouvellement, expiration du jeton (Unix) et
	// application qui l'a obtenu ; vides pour un jeton collé ou GitHub.
	Refresh  string `json:"refresh,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
	ClientID string `json:"client_id,omitempty"`
}

// Store : le compte connecté, dans un fichier lisible par l'utilisateur seul
// (<dossier de configuration>/topo/github.json, droits 0600 dans un dossier 0700).
type Store struct {
	Path string
	mu   sync.Mutex
}

// DefaultStore : fichier du compte dans le dossier de configuration de l'utilisateur.
func DefaultStore() (*Store, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{Path: filepath.Join(d, "topo", "github.json")}, nil
}

// Load : le compte, ou nil si aucun n'est connecté.
func (s *Store) Load() (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(s.Path); err == nil && st.Mode().Perm()&0o077 != 0 {
			return nil, i18n.Errorf("%s est lisible par d'autres utilisateurs : supprimez-le puis reconnectez-vous", s.Path)
		}
	}
	var a Account
	if err := json.Unmarshal(b, &a); err != nil || a.Token == "" {
		return nil, i18n.Errorf("%s illisible : supprimez-le puis reconnectez-vous", s.Path)
	}
	return &a, nil
}

// Save range le compte (remplace l'ancien).
func (s *Store) Save(a Account) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writePrivate(s.Path, b)
}

// pendingPath : connexion commencée, pas encore aboutie (SavePending).
func (s *Store) pendingPath() string { return strings.TrimSuffix(s.Path, ".json") + "-pending.json" }

// SavePending garde une connexion commencée, que LoadPending rend après un redémarrage (Android ferme l'application
// pendant que l'utilisateur donne son accord dans le navigateur). Même protection que le compte.
func (s *Store) SavePending(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writePrivate(s.pendingPath(), b)
}

// LoadPending lit la connexion gardée dans v ; faux s'il n'y en a pas (ou illisible).
func (s *Store) LoadPending(v any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.pendingPath())
	return err == nil && json.Unmarshal(b, v) == nil
}

// DeletePending oublie la connexion gardée.
func (s *Store) DeletePending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.Remove(s.pendingPath())
}

// writePrivate écrit un fichier lisible par l'utilisateur seul, par un temporaire renommé.
func writePrivate(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// MkdirAll ne touche pas un dossier existant : ses droits sont resserrés ici (le jeton
	// y passe par un temporaire)
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".github-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	// données sur le disque avant le renommage : après une panne, jamais de fichier vide
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Delete oublie le compte (déconnexion).
func (s *Store) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
