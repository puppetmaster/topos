package editor

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Une requête après le calme réveille la surveillance des fichiers (ralentie) ; les suivantes, non.
func TestActiveWakesWatch(t *testing.T) {
	s := &Server{wake: make(chan struct{}, 1)}
	s.lastReq.Store(time.Now().Add(-2 * idleAfter).UnixNano())
	h := s.active(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	get := func() { h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }

	get()
	select {
	case <-s.wake:
	default:
		t.Fatal("première requête après le calme : la surveillance n'est pas réveillée")
	}
	if time.Since(time.Unix(0, s.lastReq.Load())) > time.Second {
		t.Fatal("heure de la dernière requête non mise à jour")
	}
	get()
	select {
	case <-s.wake:
		t.Fatal("requête en période active : réveil inutile")
	default:
	}
}
