package recent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
)

// Le plus récent en tête, sans doublon, Max au plus, relu d'un programme à l'autre ; une
// ancienne liste (desktop.json) sert de départ quand recent.json n'existe pas.
func TestList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	old := filepath.Join(t.TempDir(), "desktop.json")
	if err := os.WriteFile(old, []byte(`{"recent":["/ancien"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := Default(old)
	if got := l.Paths(); !slices.Equal(got, []string{"/ancien"}) {
		t.Fatalf("reprise : %v", got)
	}
	for i := range Max + 3 {
		l.Add("/d" + strconv.Itoa(i))
	}
	l.Add("/d5")
	got := Default().Paths() // autre lecteur, même fichier
	if len(got) != Max || got[0] != "/d5" || slices.Index(got[1:], "/d5") >= 0 {
		t.Fatalf("liste : %v", got)
	}
	l.Forget("/d5")
	if slices.Contains(l.Paths(), "/d5") {
		t.Error("dossier oublié encore là")
	}
	if fi, err := os.Stat(l.Path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier : %v %v", fi, err)
	}
}

// Deux programmes (deux List sur le même fichier) écrivent en même temps : le fichier reste
// un JSON valide, sans temporaire oublié.
func TestConcurrentWritersKeepValidFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "topo", "recent.json")
	a, b := &List{Path: p}, &List{Path: p}
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(2)
		go func() { defer wg.Done(); a.Add(fmt.Sprintf("/a/%d", i)) }()
		go func() { defer wg.Done(); b.SetRoot(fmt.Sprintf("/racine/%d", i)) }()
	}
	wg.Wait()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var v fileData
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("JSON corrompu : %v\n%s", err, raw)
	}
	es, _ := os.ReadDir(filepath.Dir(p))
	if len(es) != 1 {
		t.Errorf("fichiers restants : %v", es)
	}
	if st, err := os.Stat(p); err == nil && runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("droits : %v", st.Mode().Perm())
	}
}
