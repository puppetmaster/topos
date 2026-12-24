package hosting_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// gatedBlobs : stockage objet dont les lectures attendent qu'on les libère (une fois armé),
// pour tenir l'ouverture d'un espace en pleine synchronisation.
type gatedBlobs struct {
	*blob.Mem
	mu      sync.Mutex
	gate    chan struct{} // nil : pas de blocage
	entered chan struct{}
	gets    atomic.Int32
}

func (g *gatedBlobs) arm() {
	g.mu.Lock()
	g.gate, g.entered = make(chan struct{}), make(chan struct{}, 8)
	g.mu.Unlock()
}

func (g *gatedBlobs) wait(ctx context.Context) {
	g.mu.Lock()
	gate, entered := g.gate, g.entered
	g.mu.Unlock()
	if gate == nil {
		return
	}
	g.gets.Add(1)
	entered <- struct{}{}
	select {
	case <-gate:
	case <-ctx.Done():
	}
}

func (g *gatedBlobs) Get(ctx context.Context, key string) ([]byte, error) {
	g.wait(ctx)
	return g.Mem.Get(ctx, key)
}

func (g *gatedBlobs) Open(ctx context.Context, key string) (blob.ReadSeekCloser, int64, error) {
	g.wait(ctx)
	return g.Mem.Open(ctx, key)
}

// Deux espaces : l'ouverture de l'un (synchronisation du miroir, ici retenue) ne bloque pas
// l'autre, déjà ouvert ; deux demandes d'ouverture simultanées n'en font qu'une (A-08).
// Ensuite, un espace inactif est refermé, puis rouvert à la demande (A-16).
func TestSpaceOpenDoesNotBlockOthers(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	gb := &gatedBlobs{Mem: blob.NewMem()}
	a := auth.New(pool)
	n := time.Now().UnixNano() % 1e9
	slugA, slugB := fmt.Sprintf("ra%d", n), fmt.Sprintf("rb%d", n)
	mail := slugA + "@exemple.org"
	owner, err := a.CreateUser(ctx, mail, "Anne", false)
	if err != nil {
		t.Fatal(err)
	}
	rt, _ := a.ResetToken(ctx, owner.ID)
	if _, _, err := a.ResetPassword(ctx, rt, "mot-de-passe-d-anne"); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{slugA, slugB} {
		if err := pgstore.CreateWorkspace(ctx, pool, slug, slug); err != nil {
			t.Fatal(err)
		}
		st, err := pgstore.Open(ctx, pool, slug, gb)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Write(ctx, "topo.yaml", []byte("title: T\n"), store.Absent); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Write(ctx, "images/p.jpg", []byte{0xff, 0xd8, 0xff, 0x01}, store.Absent); err != nil {
			t.Fatal(err)
		}
		if err := a.Grant(ctx, mustWS(t, a, slug), owner.ID, auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}, ""); err != nil {
			t.Fatal(err)
		}
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, Blobs: gb, BaseURL: "https://" + base, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	c := &client{t: t, h: h}
	if w := c.do("POST", base, "/connexion", map[string][]string{"email": {mail}, "password": {"mot-de-passe-d-anne"}}); w.Code != 303 {
		t.Fatalf("connexion : %d", w.Code)
	}
	hostA, hostB := slugA+"."+base, slugB+"."+base
	if w := c.do("GET", hostA, "/api/workspace", nil); w.Code != 200 {
		t.Fatalf("espace A : %d %s", w.Code, w.Body)
	}

	// B s'ouvre : sa synchronisation est retenue ; deux demandes en même temps
	gb.arm()
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			cc := &client{t: t, h: h, cookie: c.cookie}
			codes <- cc.do("GET", hostB, "/api/workspace", nil).Code
		}()
	}
	select {
	case <-gb.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("l'ouverture de B n'a pas commencé")
	}
	done := make(chan int, 1)
	go func() { done <- (&client{t: t, h: h, cookie: c.cookie}).do("GET", hostA, "/api/workspace", nil).Code }()
	select {
	case code := <-done:
		if code != 200 {
			t.Errorf("espace A pendant l'ouverture de B : %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l'espace A attend l'ouverture de B (verrou global)")
	}
	close(gb.gate)
	for range 2 {
		select {
		case code := <-codes:
			if code != 200 {
				t.Errorf("espace B : %d", code)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("l'espace B ne s'ouvre pas")
		}
	}
	if g := gb.gets.Load(); g != 1 {
		t.Errorf("synchronisations de B : %d lectures du binaire (une seule ouverture attendue)", g)
	}

	// éviction : rien de refermé pendant le délai ; ensuite les deux espaces partent, puis reviennent
	if n := h.ReapIdle(time.Hour); n != 0 {
		t.Errorf("espaces récents refermés : %d", n)
	}
	time.Sleep(20 * time.Millisecond)
	if n := h.ReapIdle(10 * time.Millisecond); n < 2 || h.OpenSpaces() != 0 {
		t.Errorf("espaces inactifs : %d refermés, %d encore ouverts", n, h.OpenSpaces())
	}
	gb.mu.Lock()
	gb.gate = nil
	gb.mu.Unlock()
	if w := c.do("GET", hostB, "/api/workspace", nil); w.Code != http.StatusOK || h.OpenSpaces() != 1 {
		t.Errorf("réouverture de B : %d, %d espaces ouverts", w.Code, h.OpenSpaces())
	}
}
