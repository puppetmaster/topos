package mirror_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/memstore"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (store.Store, func(string)) {
		m, err := mirror.New(memstore.New(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { checkSame(t, m) })
		return m, func(d string) {
			if err := m.Mkdir(context.Background(), d); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// checkSame : la copie locale a exactement les documents du distant, avec date = version.
func checkSame(t *testing.T, m *mirror.Mirror) {
	t.Helper()
	d, err := m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range d {
		t.Error(x)
	}
}

// Une autre instance écrit dans la base : Sync remet la copie locale à jour (et efface
// ce que le distant n'a plus) ; Seed importe un dossier existant.
func TestSyncAndSeed(t *testing.T) {
	ctx := context.Background()
	src := filepath.Join("..", "..", "..", "examples", "demo")
	remote := memstore.New()
	n, err := mirror.Seed(ctx, remote, src)
	if err != nil || n < 5 {
		t.Fatalf("import : %d documents, %v", n, err)
	}
	m, err := mirror.New(remote, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c, err := m.Sync(ctx); err != nil || c != n {
		t.Fatalf("première synchro : %d copiés (attendu %d), %v", c, n, err)
	}
	checkSame(t, m)
	if c, _ := m.Sync(ctx); c != 0 {
		t.Errorf("deuxième synchro : %d copiés (rien n'a changé)", c)
	}
	// autre instance : modification, suppression
	_, v, _ := remote.Read(ctx, "topo.yaml")
	if _, err := remote.Write(ctx, "topo.yaml", []byte("title: Autre\n"), v); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.Dir, "parasite.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := m.Sync(ctx); err != nil || c != 1 {
		t.Errorf("synchro après écriture distante : %d copiés, %v", c, err)
	}
	checkSame(t, m)
	// une écriture fondée sur une version périmée échoue en conflit, sans toucher la copie
	if _, err := m.Write(ctx, "topo.yaml", []byte("title: Périmé\n"), v); err == nil {
		t.Error("écriture sur version périmée acceptée")
	}
	if b, _ := os.ReadFile(filepath.Join(m.Dir, "topo.yaml")); string(b) != "title: Autre\n" {
		t.Errorf("copie locale touchée par un conflit : %q", b)
	}
}
