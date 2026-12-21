package pgstore_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
	"github.com/puppetmaster/topos/internal/store/storetest"
)

// Base de test : TOPO_TEST_PG (DSN), par exemple
// postgres://topo:topo@127.0.0.1:55432/topo ; absente, les tests sont ignorés.
func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent (base PostgreSQL de test)")
	}
	ctx := context.Background()
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := pgstore.Migrate(ctx, p); err != nil {
		t.Fatal(err)
	}
	return p
}

var seq atomic.Int64

func workspace(t *testing.T, p *pgxpool.Pool, blobs blob.Store) *pgstore.Store {
	t.Helper()
	ctx := context.Background()
	slug := fmt.Sprintf("t-%d-%d", time.Now().UnixNano()%1e9, seq.Add(1))
	if err := pgstore.CreateWorkspace(ctx, p, slug, "Test"); err != nil {
		t.Fatal(err)
	}
	s, err := pgstore.Open(ctx, p, slug, blobs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConformance(t *testing.T) {
	p := pool(t)
	storetest.Run(t, func(t *testing.T) (store.Store, func(string)) {
		s := workspace(t, p, blob.NewMem())
		return s, func(d string) {
			if err := s.Mkdir(context.Background(), d); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// Miroir sur la vraie base : même suite, et la copie locale reste identique.
func TestMirrorConformance(t *testing.T) {
	p := pool(t)
	storetest.Run(t, func(t *testing.T) (store.Store, func(string)) {
		m, err := mirror.New(workspace(t, p, blob.NewMem()), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			d, err := m.Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range d {
				t.Error(x)
			}
		})
		return m, func(d string) {
			if err := m.Mkdir(context.Background(), d); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// Binaires dans le stockage objet (par empreinte), transaction annulée, notifications.
func TestBlobsTxNotify(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	bs := blob.NewMem()
	s := workspace(t, p, bs)

	got := make(chan pgstore.Notice, 16)
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		_ = pgstore.Listen(lctx, p, func(n pgstore.Notice) {
			if n.Workspace == s.ID() {
				got <- n
			}
		})
	}()
	time.Sleep(200 * time.Millisecond) // LISTEN en place

	img := []byte{0xff, 0xd8, 0xff, 0x00, 0x01}
	v, err := s.Write(ctx, "images/p.jpg", img, store.Absent)
	if err != nil {
		t.Fatal(err)
	}
	if bs.Len() != 1 {
		t.Errorf("binaire hors du stockage objet : %d", bs.Len())
	}
	if b, rv, err := s.Read(ctx, "images/p.jpg"); err != nil || string(b) != string(img) || rv != v {
		t.Errorf("relecture du binaire : %v %q %v", b, rv, err)
	}
	select {
	case n := <-got:
		if n.Path != "images/p.jpg" || n.Version != string(v) {
			t.Errorf("notification : %+v", n)
		}
	case <-time.After(3 * time.Second):
		t.Error("aucune notification")
	}

	// transaction : tout ou rien
	boom := errors.New("boum")
	err = s.Tx(ctx, func(tx store.Store) error {
		if _, err := tx.Write(ctx, "a.yaml", []byte("x: 1\n"), store.Absent); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Tx : %v", err)
	}
	if _, _, err := s.Read(ctx, "a.yaml"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("écriture d'une transaction annulée conservée : %v", err)
	}
}

// Quota : une écriture qui ferait dépasser l'espace alloué est refusée ; rapetisser reste possible.
func TestQuota(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	s := workspace(t, p, blob.NewMem())
	if _, err := p.Exec(ctx, `UPDATE workspaces SET quota_bytes = 100 WHERE id = $1`, s.ID()); err != nil {
		t.Fatal(err)
	}
	v, err := s.Write(ctx, "a.yaml", make([]byte, 80), store.Absent)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(ctx, "b.yaml", make([]byte, 30), store.Absent); !errors.Is(err, store.ErrQuota) {
		t.Errorf("dépassement : %v", err)
	}
	if _, err := s.Write(ctx, "a.yaml", make([]byte, 10), v); err != nil {
		t.Errorf("réduction refusée : %v", err)
	}
	if _, err := s.Write(ctx, "b.yaml", make([]byte, 30), store.Absent); err != nil {
		t.Errorf("après réduction : %v", err)
	}
	if used, quota, err := pgstore.Usage(ctx, p, s.ID()); err != nil || used != 40 || quota != 100 {
		t.Errorf("usage : %d / %d %v", used, quota, err)
	}
}

func TestRejectedBinaryLeavesNoBlob(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	bs := blob.NewMem()
	s := workspace(t, p, bs)
	if _, err := p.Exec(ctx, `UPDATE workspaces SET quota_bytes = 10 WHERE id = $1`, s.ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(ctx, "images/a.jpg", make([]byte, 20), store.Absent); !errors.Is(err, store.ErrQuota) {
		t.Errorf("quota rejeté : %v", err)
	}
	if bs.Len() != 0 {
		t.Errorf("binaire rejeté laissé dans le stockage : %d", bs.Len())
	}
}

// Binaire que seule une révision désigne : une écriture annulée du même contenu ne le
// supprime pas (la révision reste lisible).
func TestFailedWriteKeepsRevisionBlob(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	bs := blob.NewMem()
	s := workspace(t, p, bs)
	a, b := []byte("contenu A"), []byte("contenu B")
	if _, err := s.Write(ctx, "images/a.jpg", a, store.Absent); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(ctx, "images/a.jpg", b, store.Any); err != nil {
		t.Fatal(err)
	}
	if bs.Len() != 2 {
		t.Fatalf("binaires : %d", bs.Len())
	}
	boom := errors.New("annulé")
	err := s.Tx(ctx, func(tx store.Store) error {
		if _, err := tx.Write(ctx, "images/b.jpg", a, store.Absent); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if bs.Len() != 2 {
		t.Errorf("binaire de la révision supprimé : %d binaires", bs.Len())
	}
}
