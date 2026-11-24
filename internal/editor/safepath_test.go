package editor

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/puppetmaster/topos/internal/safefs"
	"testing"
)

func TestSafeJoin(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "evil")); err != nil {
		t.Fatal(err)
	}
	bad := []string{"", "..", "../x", "images/../../x", "/etc/passwd", "images/../..", "evil", "evil/secret.jpg", "a\\..\\b", "x\x00y"}
	for _, p := range bad {
		if got, err := SafeJoin(root, p); !errors.Is(err, ErrEscape) {
			t.Errorf("SafeJoin(%q) = %q, %v ; attendu ErrEscape", p, got, err)
		}
	}
	good := []string{"images/a.jpg", "sectors/01-x.yaml", "images/../sectors/a.yaml", "nouveau/dossier/f.jpg"}
	for _, p := range good {
		got, err := SafeJoin(root, p)
		if err != nil {
			t.Errorf("SafeJoin(%q) : %v", p, err)
			continue
		}
		if !safefs.Within(root, got) {
			t.Errorf("SafeJoin(%q) = %q hors de la racine", p, got)
		}
	}
}
