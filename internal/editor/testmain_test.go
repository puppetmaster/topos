package editor

import (
	"os"
	"testing"
)

// Les tests ne touchent jamais au cache d'images de l'utilisateur.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "topo-test-cache-")
	if err != nil {
		panic(err)
	}
	os.Setenv("TOPO_CACHE_DIR", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
