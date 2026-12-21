package github

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Dossier de configuration existant trop ouvert : Save le resserre (0700), fichier en 0600.
func TestStoreTightensExistingDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("droits Unix")
	}
	dir := filepath.Join(t.TempDir(), "topo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Store{Path: filepath.Join(dir, "github.json")}
	if err := s.Save(Account{Login: "moi", Token: "jeton"}); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("dossier : %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(s.Path); st.Mode().Perm() != 0o600 {
		t.Errorf("fichier : %v", st.Mode().Perm())
	}
	a, err := s.Load()
	if err != nil || a.Token != "jeton" {
		t.Fatalf("relu : %+v %v", a, err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Errorf("temporaire oublié : %v", es)
	}
}
