package editor

import (
	"os"
	"path/filepath"
	"testing"
)

// Les tests ne touchent jamais au cache d'images ni à la configuration de l'utilisateur (compte GitHub,
// topos récents) : tout le paquet tourne avec des dossiers XDG jetables. Fixés ici une fois pour toutes,
// ils laissent les parcours Chromium tourner en parallèle (t.Setenv l'interdit).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "topo-test-cache-")
	if err != nil {
		panic(err)
	}
	os.Setenv("TOPO_CACHE_DIR", dir)
	os.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "xdg-cache"))
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
