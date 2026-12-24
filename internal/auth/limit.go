package auth

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"sync"
	"time"
)

// ErrTooManyAttempts : trop d'échecs de connexion récents (adresse IP ou compte).
var ErrTooManyAttempts = i18n.New("trop de tentatives de connexion : patientez quelques minutes avant de réessayer")

// ErrTooManyRequests : trop de demandes récentes sur une page à coût (réinitialisation, invitation).
var ErrTooManyRequests = i18n.New("trop de demandes : patientez quelques minutes avant de réessayer")

// Limiter compte les échecs par clé (adresse IP, adresse e-mail) sur une fenêtre
// glissante : au-delà de Max échecs dans la fenêtre, la clé est bloquée jusqu'à ce que
// le plus ancien sorte de la fenêtre. Sûr pour un usage concurrent.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time // horloge (remplaçable dans les tests)

	mu        sync.Mutex
	fails     map[string][]time.Time
	lastPrune time.Time
}

// NewLimiter : au plus n échecs par clé sur window.
func NewLimiter(n int, window time.Duration) *Limiter {
	return &Limiter{max: n, window: window, now: time.Now, fails: map[string][]time.Time{}}
}

// recent : échecs de key encore dans la fenêtre (verrou tenu).
func (l *Limiter) recent(key string, now time.Time) []time.Time {
	fs := l.fails[key]
	i := 0
	for i < len(fs) && now.Sub(fs[i]) >= l.window {
		i++
	}
	fs = fs[i:]
	if len(fs) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = fs
	}
	return fs
}

// prune oublie les clés sans échec récent, au plus une fois par fenêtre (verrou tenu) :
// la table ne grossit pas avec les adresses de passage.
func (l *Limiter) prune(now time.Time) {
	if now.Sub(l.lastPrune) < l.window {
		return
	}
	l.lastPrune = now
	for k := range l.fails {
		l.recent(k, now)
	}
}

// Blocked : key a atteint la limite d'échecs (clé vide : jamais).
func (l *Limiter) Blocked(key string) bool {
	if key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key, l.now())) >= l.max
}

// Fail compte un échec pour key.
func (l *Limiter) Fail(key string) {
	if key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.prune(now)
	l.fails[key] = append(l.recent(key, now), now)
}

// Reset oublie les échecs de key (connexion réussie).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

// Hit compte une demande pour key et dit si elle passe : faux quand la clé a déjà Max
// demandes dans la fenêtre (la demande refusée n'est pas comptée). Test et inscription
// sont atomiques. Clé vide : toujours acceptée.
func (l *Limiter) Hit(key string) bool {
	if key == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.prune(now)
	fs := l.recent(key, now)
	if len(fs) >= l.max {
		return false
	}
	l.fails[key] = append(fs, now)
	return true
}
