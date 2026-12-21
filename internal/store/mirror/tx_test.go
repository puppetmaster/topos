package mirror_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/memstore"
	"github.com/puppetmaster/topos/internal/store/mirror"
)

// rollback : Store dont Tx est vraiment annulée (comme PostgreSQL) : fn travaille sur une
// copie, gardée seulement si fn réussit (memstore, lui, ne sait pas annuler).
type rollback struct{ *memstore.Mem }

func copyTree(ctx context.Context, from, to store.Store, dir string) error {
	es, err := from.List(ctx, dir)
	if err != nil {
		return err
	}
	for _, e := range es {
		p := path.Join(dir, e.Name)
		if e.Dir {
			if err := to.Mkdir(ctx, p); err != nil {
				return err
			}
			if err := copyTree(ctx, from, to, p); err != nil {
				return err
			}
			continue
		}
		b, _, err := from.Read(ctx, p)
		if err != nil {
			return err
		}
		if _, err := to.Write(ctx, p, b, store.Any); err != nil {
			return err
		}
	}
	return nil
}

func (r rollback) Tx(ctx context.Context, fn func(store.Store) error) error {
	stage := memstore.New()
	if err := copyTree(ctx, r.Mem, stage, ""); err != nil {
		return err
	}
	if err := fn(stage); err != nil {
		return err // copie jetée : rien n'a changé
	}
	return errors.New("validation non prise en charge par ce double de test")
}

// Transaction annulée : la copie locale, modifiée au fil de fn, revient à l'état de la base
// (documents remis, créés supprimés, dossiers créés retirés, dossier supprimé recréé).
func TestTxRollbackResyncsLocalCopy(t *testing.T) {
	ctx := context.Background()
	base := memstore.New()
	for p, b := range map[string]string{"a/x.yaml": "v1\n", "b/y.yaml": "y\n", "b/c/z.yaml": "z\n"} {
		_ = base.Mkdir(ctx, path.Dir(p))
		if _, err := base.Write(ctx, p, []byte(b), store.Absent); err != nil {
			t.Fatal(err)
		}
	}
	m, err := mirror.New(rollback{base}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.Logf = func(f string, a ...any) { t.Logf(f, a...) }
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("annulée")
	err = m.Tx(ctx, func(tx store.Store) error {
		if _, err := tx.Write(ctx, "a/x.yaml", []byte("v2\n"), store.Any); err != nil {
			return err
		}
		if err := tx.Mkdir(ctx, "nouveau/sous"); err != nil {
			return err
		}
		if _, err := tx.Write(ctx, "nouveau/sous/n.yaml", []byte("n\n"), store.Absent); err != nil {
			return err
		}
		if err := tx.RemoveAll(ctx, "b"); err != nil {
			return err
		}
		if err := tx.Rename(ctx, "a", "a2"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	checkSame(t, m)
	for _, p := range []string{"nouveau", "a2"} {
		if _, err := os.Lstat(filepath.Join(m.Dir, p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s reste dans la copie locale : %v", p, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(m.Dir, "a", "x.yaml")); string(b) != "v1\n" {
		t.Errorf("a/x.yaml = %q", b)
	}
}

// La base accepte l'écriture mais la copie locale échoue : la version est renvoyée (pas
// d'échec d'une écriture faite), l'écart est journalisé, Sync le rattrape.
func TestLocalFailureAfterRemoteWrite(t *testing.T) {
	ctx := context.Background()
	remote := memstore.New()
	m, err := mirror.New(remote, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	m.Logf = func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	// un dossier occupe la place du fichier : le renommage du temporaire échoue
	if err := os.MkdirAll(filepath.Join(m.Dir, "x.yaml", "bloque"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := m.Write(ctx, "x.yaml", []byte("x\n"), store.Absent)
	if err != nil || v == "" {
		t.Fatalf("écriture : %q %v", v, err)
	}
	if _, rv, err := remote.Read(ctx, "x.yaml"); err != nil || rv != v {
		t.Fatalf("base : %q %v", rv, err)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "x.yaml") {
		t.Errorf("journal : %q", logs)
	}
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	checkSame(t, m)
}
