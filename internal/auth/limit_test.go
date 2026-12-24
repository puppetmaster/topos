package auth

import (
	"sync"
	"testing"
	"time"
)

// Fenêtre glissante : bloqué au-delà de n échecs, libéré quand le plus ancien sort de la
// fenêtre ; Reset oublie ; une clé ne paie pas pour une autre.
func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	for i := range 3 {
		if l.Blocked("a") {
			t.Fatalf("bloqué après %d échecs", i)
		}
		l.Fail("a")
		now = now.Add(10 * time.Second)
	}
	if !l.Blocked("a") || l.Blocked("b") {
		t.Fatal("limite")
	}
	now = now.Add(31 * time.Second) // le premier échec (t=0) sort de la fenêtre
	if l.Blocked("a") {
		t.Error("fenêtre glissante : toujours bloqué")
	}
	l.Fail("a")
	if !l.Blocked("a") {
		t.Error("nouvel échec non compté")
	}
	l.Reset("a")
	if l.Blocked("a") {
		t.Error("Reset")
	}
	if l.Fail(""); l.Blocked("") {
		t.Error("clé vide bloquée")
	}
	// clés de passage oubliées (la table ne grossit pas)
	l.Fail("x")
	now = now.Add(2 * time.Minute)
	l.Fail("y")
	l.mu.Lock()
	_, kept := l.fails["x"]
	l.mu.Unlock()
	if kept {
		t.Error("clé périmée gardée")
	}
}

func TestLimiterConcurrent(t *testing.T) {
	l := NewLimiter(800, time.Minute)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				l.Fail("k")
				_ = l.Blocked("k")
			}
		})
	}
	wg.Wait()
	if !l.Blocked("k") {
		t.Error("800 échecs non comptés")
	}
}

// Les calculs argon2id simultanés sont bornés (hashSlots) : une rafale attend son tour.
func TestHashSlotsBound(t *testing.T) {
	h, err := HashPassword("mot-de-passe-solide")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range cap(hashSlots) * 3 {
		wg.Go(func() {
			if ok, err := CheckPassword(h, "mot-de-passe-solide"); !ok || err != nil {
				t.Error("vérification")
			}
			if n := len(hashSlots); n > cap(hashSlots) {
				t.Errorf("%d calculs simultanés", n)
			}
		})
	}
	wg.Wait()
	if len(hashSlots) != 0 {
		t.Errorf("places non rendues : %d", len(hashSlots))
	}
}

func TestLimiterHit(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if !l.Hit("a") {
			t.Fatalf("demande %d refusée", i+1)
		}
	}
	if l.Hit("a") {
		t.Fatal("troisième demande acceptée")
	}
	if !l.Hit("b") || !l.Hit("") {
		t.Fatal("autre clé ou clé vide refusée")
	}
	now = now.Add(2 * time.Minute)
	if !l.Hit("a") {
		t.Fatal("fenêtre écoulée : demande refusée")
	}
}
