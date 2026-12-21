package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// memBus : bus de présence en mémoire reliant plusieurs serveurs (comme NOTIFY).
type memBus struct {
	mu   sync.Mutex
	subs []func(PresenceUpdate)
}

func (b *memBus) Publish(u PresenceUpdate) {
	b.mu.Lock()
	subs := append([]func(PresenceUpdate){}, b.subs...)
	b.mu.Unlock()
	for _, f := range subs {
		f(u)
	}
}

func (b *memBus) Subscribe(fn func(PresenceUpdate)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs = append(b.subs, fn)
}

func liveServer(t *testing.T, dir string, bus PresenceBus) *httptest.Server {
	t.Helper()
	s, err := Start(context.Background(), Options{Dir: dir, Authorizer: &fakeAuthz{}, AutoVersion: -1, Presence: bus,
		Hosted: &Hosted{EditorOrigin: "https://club.topos.test", PreviewOrigin: "https://club--pages.topos.test"},
		Identify: func(r *http.Request) (string, string, bool) {
			id, name, ok := strings.Cut(r.Header.Get("X-User"), ":")
			return id, name, ok
		}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() { ts.Close(); s.Close() })
	return ts
}

// stream : abonné au flux ; les messages arrivent sur un canal.
func stream(t *testing.T, ts *httptest.Server, user, where string) (<-chan map[string]any, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // même après un échec : sinon le serveur de test attend la fin du flux
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/events?where="+where, nil)
	req.Host = "club.topos.test"
	req.Header.Set("X-Role", "viewer")
	req.Header.Set("X-User", user)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("flux : %d", resp.StatusCode)
	}
	out := make(chan map[string]any, 32)
	go func() {
		defer func() { _ = resp.Body.Close() }()
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var m map[string]any
				if json.Unmarshal([]byte(d), &m) == nil {
					out <- m
				}
			}
		}
	}()
	return out, cancel
}

// next attend un message du type voulu (et, pour la présence, ce nombre de personnes).
func next(t *testing.T, ch <-chan map[string]any, typ string, people int) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-ch:
			if m["type"] != typ {
				continue
			}
			if typ == "presence" {
				if ps, _ := m["people"].([]any); len(ps) != people {
					continue
				}
			}
			return m
		case <-deadline:
			t.Fatalf("aucun message %q (%d personnes)", typ, people)
			return nil
		}
	}
}

func writeLib(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for n, c := range libFiles() {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEventsChangeAndPresence(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := writeLib(t)
	ts := liveServer(t, dir, nil)

	a, stopA := stream(t, ts, "1:Anne", "sector:a/x")
	defer stopA()
	if m := next(t, a, "hello", 0); m["you"] != "1" {
		t.Errorf("hello : %v", m)
	}
	next(t, a, "presence", 1)
	b, stopB := stream(t, ts, "2:Bruno", "sector:a/x")
	next(t, b, "presence", 2)
	next(t, a, "presence", 2) // Anne voit Bruno arriver
	c, stopC := stream(t, ts, "3:Chloé", "sector:b/y")
	defer stopC()
	next(t, c, "presence", 1) // autre page : seule

	// une modification de l'espace est poussée à tous
	if err := os.WriteFile(filepath.Join(dir, "sites", "a", "sectors", "01-x.yaml"), []byte("name: X modifié\nroutes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	next(t, a, "change", 0)
	next(t, c, "change", 0)

	stopB() // Bruno part
	next(t, a, "presence", 1)

	// page invalide
	req, _ := http.NewRequest("GET", ts.URL+"/api/events?where=%3Cscript%3E", nil)
	req.Host = "club.topos.test"
	req.Header.Set("X-Role", "viewer")
	if resp, err := ts.Client().Do(req); err != nil || resp.StatusCode != 400 {
		t.Errorf("page invalide : %v %v", resp, err)
	} else {
		_ = resp.Body.Close()
	}
}

// Deux instances du service (même espace) : la présence passe par le bus.
func TestPresenceAcrossInstances(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	bus := &memBus{}
	ts1 := liveServer(t, writeLib(t), bus)
	ts2 := liveServer(t, writeLib(t), bus)
	a, stopA := stream(t, ts1, "1:Anne", "sector:a/x")
	defer stopA()
	next(t, a, "presence", 1)
	b, stopB := stream(t, ts2, "2:Bruno", "sector:a/x")
	next(t, a, "presence", 2) // Bruno, sur l'autre instance
	next(t, b, "presence", 2) // et Bruno voit Anne : son arrivée a demandé l'état des autres instances
	stopB()
	next(t, a, "presence", 1)
}

// Un compte ne peut pas occuper toutes les places du flux d'un espace : au-delà de
// maxSubscribersPerAccount, ses flux sont refusés ; les autres membres passent encore.
func TestEventsQuotaPerAccount(t *testing.T) {
	ts := liveServer(t, writeLib(t), nil)
	open := func(user string) (int, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/events?where=x", nil)
		req.Host = "club.topos.test"
		req.Header.Set("X-Role", "viewer")
		req.Header.Set("X-User", user)
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 {
			_ = resp.Body.Close()
		}
		return resp.StatusCode, cancel
	}
	for i := range maxSubscribersPerAccount {
		if code, _ := open("u1:Une"); code != 200 {
			t.Fatalf("flux %d : %d", i, code)
		}
	}
	if code, _ := open("u1:Une"); code != http.StatusServiceUnavailable {
		t.Errorf("flux en trop : %d", code)
	}
	if code, _ := open("u2:Deux"); code != 200 {
		t.Errorf("autre compte : %d", code)
	}
}
