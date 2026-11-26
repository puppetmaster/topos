package editor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// pdfRender : faux moteur ; écrit un PDF minimal, compte les appels, peut attendre ou échouer.
func pdfRender(calls *atomic.Int32, gate chan struct{}, fail error) func(context.Context, *render.Context) error {
	return func(ctx context.Context, rc *render.Context) error {
		calls.Add(1)
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if fail != nil {
			return fail
		}
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, rc.Topo.Slug+".pdf", []byte("%PDF-1.7 test"), 0o644)
	}
}

func TestPDFOnDemandBuildsServesAndGoesStale(t *testing.T) {
	s, dir := newTestServer(t)
	var calls atomic.Int32
	s.renderPDF = pdfRender(&calls, nil, nil)

	// sans construction : rien à servir
	if w := doPreview(s, "GET", "/topo.pdf", nil, ""); w.Code != 404 || !strings.Contains(w.Body.String(), "PDF absent") {
		t.Fatalf("avant : %d %s", w.Code, w.Body)
	}
	m := post(t, s, "/api/pdf", `{}`, 200)
	url, _ := m["url"].(string)
	if !strings.HasPrefix(url, "/topo.pdf?v=") || calls.Load() != 1 {
		t.Fatalf("réponse %v, appels %d", m, calls.Load())
	}
	if w := doPreview(s, "GET", url, nil, ""); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Fatalf("service : %d %s", w.Code, w.Body)
	}
	// à jour : pas de reconstruction
	post(t, s, "/api/pdf", `{}`, 200)
	if calls.Load() != 1 {
		t.Fatalf("PDF à jour reconstruit : %d appels", calls.Load())
	}
	// fichier modifié : le PDF est obsolète, jamais servi comme à jour, puis reconstruit
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(dir+"/topo.yaml", []byte("title: T2\n"), 0o644))
	s.invalidateAll() // ce que fait la surveillance des fichiers
	if w := doPreview(s, "GET", "/topo.pdf", nil, ""); w.Code != 404 {
		t.Fatalf("PDF obsolète servi : %d", w.Code)
	}
	post(t, s, "/api/pdf", `{}`, 200)
	if calls.Load() != 2 {
		t.Fatalf("appels : %d", calls.Load())
	}
	if w := doPreview(s, "GET", "/topo.pdf", nil, ""); w.Code != 200 {
		t.Fatalf("après reconstruction : %d", w.Code)
	}
}

func TestPDFOnDemandSingleFlight(t *testing.T) {
	s, _ := newTestServer(t)
	var calls atomic.Int32
	gate := make(chan struct{})
	s.renderPDF = pdfRender(&calls, gate, nil)
	var wg sync.WaitGroup
	codes := make([]int, 3)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = do(s, "POST", "/api/pdf", nil, `{}`).Code
		}()
	}
	// la première construction commence ; les autres demandes l'attendent
	for range 200 {
		if calls.Load() > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	close(gate)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("%d constructions pour 3 demandes simultanées", calls.Load())
	}
	for i, c := range codes {
		if c != 200 {
			t.Errorf("demande %d : %d", i, c)
		}
	}
}

func TestPDFOnDemandErrorIsReadable(t *testing.T) {
	s, dir := newTestServer(t)
	var calls atomic.Int32
	s.renderPDF = pdfRender(&calls, nil, errors.New("typst compile : exit status 1\nerror: boom\n  ┌─ "+dir+"/topo.typ:3:1"))
	w := do(s, "POST", "/api/pdf", nil, `{}`)
	if w.Code != 422 {
		t.Fatalf("code %d %s", w.Code, w.Body)
	}
	var m map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	if !strings.Contains(m["error"], "boom") || strings.Contains(m["error"], dir) {
		t.Errorf("message : %q", m["error"])
	}
	// typst absent : 501
	s.renderPDF = pdfRender(&calls, nil, errors.Join(errors.New("typst introuvable"), execNotFound()))
	if w := do(s, "POST", "/api/pdf", nil, `{}`); w.Code != 501 {
		t.Errorf("typst absent : %d %s", w.Code, w.Body)
	}
	// un échec n'est pas mémorisé : la demande suivante réessaie
	s.renderPDF = pdfRender(&calls, nil, nil)
	post(t, s, "/api/pdf", `{}`, 200)
}

func TestPDFOnDemandSecurity(t *testing.T) {
	s, _ := newTestServer(t)
	var calls atomic.Int32
	s.renderPDF = pdfRender(&calls, nil, nil)
	if w := do(s, "POST", "/api/pdf", map[string]string{"Content-Type": "text/plain"}, `{}`); w.Code != 415 && w.Code != 400 && w.Code != 403 {
		t.Errorf("sans JSON : %d", w.Code)
	}
	if w := do(s, "POST", "/api/pdf", map[string]string{"Origin": "http://evil.example"}, `{}`); w.Code != 403 {
		t.Errorf("autre origine : %d", w.Code)
	}
	if w := do(s, "POST", "/api/pdf", map[string]string{"Host": "evil.example:8080"}, `{}`); w.Code != 403 {
		t.Errorf("autre hôte : %d", w.Code)
	}
	if w := do(s, "GET", "/api/pdf", nil, ""); w.Code == 200 {
		t.Errorf("GET accepté : %d", w.Code)
	}
	if calls.Load() != 0 {
		t.Errorf("construction lancée par une requête refusée : %d", calls.Load())
	}
	// l'éditeur ne sert pas le PDF lui-même (port d'aperçu séparé)
	post(t, s, "/api/pdf", `{}`, 200)
	if w := do(s, "GET", "/topo.pdf", nil, ""); w.Code == 200 {
		t.Errorf("PDF servi par l'éditeur : %d", w.Code)
	}
}

func execNotFound() error { return exec.ErrNotFound }
