package main

import (
	"testing"
	"time"
)

// Vidage des enregistrements de la page avant un changement de dossier : sans runtime de
// Wails, rien n'est demandé ; la réponse de la page (Options.Flushed) termine l'attente ;
// sans réponse, l'attente s'arrête au délai ; une réponse que personne n'attend est ignorée.
func TestFlushPage(t *testing.T) {
	d := &desk{}
	var calls []string
	d.execJS = func(js string) { calls = append(calls, js) }
	if d.flushPage() || len(calls) != 0 {
		t.Fatalf("runtime absent : script envoyé (%v)", calls)
	}
	d.pageFlushed(true) // personne n'attend : ne bloque pas

	d.jsReady.Store(true)
	for _, ok := range []bool{true, false} {
		d.execJS = func(string) { go d.pageFlushed(ok) }
		if !d.flushPage() {
			t.Errorf("réponse %v de la page non reçue", ok)
		}
	}

	old := flushTimeout
	flushTimeout = 50 * time.Millisecond
	defer func() { flushTimeout = old }()
	d.execJS = func(string) {}
	t0 := time.Now()
	if d.flushPage() {
		t.Error("sans réponse de la page : vidage tenu pour fait")
	}
	if time.Since(t0) > 2*time.Second {
		t.Error("délai non respecté")
	}
	if d.flushed != nil {
		t.Error("attente encore enregistrée")
	}
}
