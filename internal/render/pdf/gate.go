package pdf

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"sync"
)

// Plafond global des appels à typst : un processus (surtout croquis-host, qui sert
// plusieurs espaces) ne lance jamais plus de N typst à la fois, quel que soit le nombre
// d'espaces, d'aperçus, de mesures ou de publications en cours. Le verrou par espace
// (un aperçu à la fois) reste en plus.
//
// Le jeton se prend juste autour de l'appel à typst, jamais pendant qu'on en attend un
// autre : personne ne garde un jeton en attendant le suivant, donc pas d'interblocage.
// L'attente se rend si le contexte est annulé (client parti).

// gate est un sémaphore à limite réglable, dont l'attente est annulable.
type gate struct {
	mu      sync.Mutex
	limit   int
	used    int
	waiters []chan struct{} // dans l'ordre d'arrivée
}

func newGate(n int) *gate {
	if n < 1 {
		n = 1
	}
	return &gate{limit: n}
}

// acquire attend un jeton ; ctx annulé : renvoie ctx.Err() sans jeton.
func (g *gate) acquire(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	if g.used < g.limit && len(g.waiters) == 0 {
		g.used++
		g.mu.Unlock()
		return g.release, nil
	}
	ch := make(chan struct{})
	g.waiters = append(g.waiters, ch)
	g.mu.Unlock()
	select {
	case <-ch: // le jeton nous a été passé
		return g.release, nil
	case <-ctx.Done():
		g.mu.Lock()
		for i, w := range g.waiters {
			if w == ch {
				g.waiters = append(g.waiters[:i], g.waiters[i+1:]...)
				g.mu.Unlock()
				return nil, ctx.Err()
			}
		}
		g.mu.Unlock()
		// le jeton venait d'être passé : on le rend
		g.release()
		return nil, ctx.Err()
	}
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.used--
	g.wake()
}

// wake passe les jetons libres aux premiers en attente (verrou pris).
func (g *gate) wake() {
	for g.used < g.limit && len(g.waiters) > 0 {
		ch := g.waiters[0]
		g.waiters = g.waiters[1:]
		g.used++
		close(ch)
	}
}

func (g *gate) setLimit(n int) {
	if n < 1 {
		n = 1
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.limit = n
	g.wake()
}

// DefaultTypstMax : le plafond par défaut, TOPO_TYPST_MAX ou le nombre de processeurs.
func DefaultTypstMax() int {
	if v := os.Getenv("TOPO_TYPST_MAX"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return runtime.NumCPU()
}

var typstGate = newGate(DefaultTypstMax())

// SetTypstMax règle le plafond global d'appels simultanés à typst (n < 1 : inchangé).
func SetTypstMax(n int) {
	if n >= 1 {
		typstGate.setLimit(n)
	}
}

// acquireTypst prend un jeton du plafond global ; à appeler AVANT de créer le contexte
// à délai de l'appel (l'attente ne doit pas compter dans le délai de typst).
func acquireTypst(ctx context.Context) (release func(), err error) {
	return typstGate.acquire(ctx)
}
