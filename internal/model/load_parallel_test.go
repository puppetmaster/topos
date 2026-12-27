package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/grade"
)

// Les secteurs se lisent en parallèle : l'ordre reste celui de la liste, et l'erreur rendue est celle du premier
// fichier fautif, pas de la première lecture finie.
func TestLoadSectorsOrder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sectors")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var files []string
	write := func(i int, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, files[i]), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 40 {
		files = append(files, fmt.Sprintf("s%02d.yaml", i))
		write(i, fmt.Sprintf("name: Secteur %d\n", i))
	}
	sys, err := grade.Get("french")
	if err != nil {
		t.Fatal(err)
	}
	st := &Site{Dir: root}
	if err := st.loadSectors(root, &Draft{}, files, sys, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(st.Sectors) != len(files) {
		t.Fatalf("%d secteurs, %d attendus", len(st.Sectors), len(files))
	}
	for i, s := range st.Sectors {
		if want := fmt.Sprintf("Secteur %d", i); s.Name != want {
			t.Errorf("secteur %d : %q, %q attendu", i, s.Name, want)
		}
	}
	write(7, "name: Sept\ninconnue7: 1\n")
	write(30, "name: Trente\ninconnue30: 1\n")
	for range 20 {
		err := (&Site{Dir: root}).loadSectors(root, &Draft{}, files, sys, "", "")
		if err == nil || !strings.Contains(err.Error(), "inconnue7") {
			t.Fatalf("erreur du premier fichier fautif attendue : %v", err)
		}
	}
}
