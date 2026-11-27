package pdf

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTypstPathEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bits d'exécution")
	}
	p := filepath.Join(t.TempDir(), "mytypst")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOPO_TYPST", p)
	if got, err := TypstPath(); err != nil || got != p {
		t.Errorf("TOPO_TYPST : %q %v", got, err)
	}
	t.Setenv("TOPO_TYPST", filepath.Dir(p))
	if _, err := TypstPath(); err == nil {
		t.Error("un dossier accepté comme programme")
	}
}
