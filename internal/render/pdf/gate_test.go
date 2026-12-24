package pdf

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// N+k rendus simulés : jamais plus de N en parallèle, et tous finissent.
func TestGateNeverExceedsLimit(t *testing.T) {
	const n, k = 3, 9
	g := newGate(n)
	var cur, peak, done atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n+k; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rel, err := g.acquire(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			c := cur.Add(1)
			for p := peak.Load(); c > p && !peak.CompareAndSwap(p, c); p = peak.Load() {
			}
			time.Sleep(10 * time.Millisecond)
			cur.Add(-1)
			rel()
			done.Add(1)
		}()
	}
	wg.Wait()
	if peak.Load() > n || peak.Load() < 1 {
		t.Errorf("pic de %d rendus simultanés (plafond %d)", peak.Load(), n)
	}
	if done.Load() != n+k {
		t.Errorf("%d rendus finis sur %d", done.Load(), n+k)
	}
}

// Une attente annulée rend la main sans jeton, et ne vole rien aux suivants.
func TestGateCancelWhileWaiting(t *testing.T) {
	g := newGate(1)
	rel, err := g.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan error, 1)
	go func() { _, err := g.acquire(ctx); res <- err }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-res:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("attente non annulée")
	}
	// un contexte déjà annulé ne prend pas de jeton
	if _, err := g.acquire(ctx); err == nil {
		t.Error("contexte annulé : jeton accordé")
	}
	rel()
	rel2, err := g.acquire(context.Background())
	if err != nil {
		t.Fatalf("jeton perdu après annulation : %v", err)
	}
	rel2()
	if g.used != 0 || len(g.waiters) != 0 {
		t.Errorf("état résiduel : used=%d waiters=%d", g.used, len(g.waiters))
	}
}

func TestGateSetLimitWakesWaiters(t *testing.T) {
	g := newGate(1)
	rel, _ := g.acquire(context.Background())
	defer rel()
	got := make(chan struct{})
	go func() {
		r, err := g.acquire(context.Background())
		if err == nil {
			r()
			close(got)
		}
	}()
	time.Sleep(20 * time.Millisecond)
	g.setLimit(2)
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("limite relevée : l'attente n'est pas réveillée")
	}
}
