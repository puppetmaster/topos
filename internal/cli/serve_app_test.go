package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/editor"
)

// Android : le dossier choisi est le dossier des topos ; on y ouvre le plus récent, sinon le
// premier ; vide, un premier topo y est créé ; un ancien choix (un topo) s'ouvre tel quel.
func TestAppFolders(t *testing.T) {
	root := filepath.Join(t.TempDir(), "topos")
	open, r, err := appFolders(root, nil)
	if err != nil || r != root || open != filepath.Join(root, "mon-topo") || !workspaceDir(open) {
		t.Fatalf("dossier vide : %q %q %v", open, r, err)
	}
	b := filepath.Join(root, "b")
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "topo.yaml"), []byte("title: B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if open, _, _ = appFolders(root, []string{"/ailleurs/x", b}); open != b {
		t.Errorf("récent : %q", open)
	}
	if open, _, _ = appFolders(root, nil); open != b { // b avant mon-topo
		t.Errorf("premier : %q", open)
	}
	if open, r, _ = appFolders(b, nil); open != b || r != root {
		t.Errorf("ancien choix : %q %q", open, r)
	}
}

// croquis serve --app : jeton exigé, changement de dossier sur le même port (tiré au hasard
// au premier lancement), ni accueil ni chemin tapé.
func TestServeAppSwitch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "topo.yaml"), []byte("title: "+filepath.Base(d)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	addr, token := "", ""
	ready := make(chan struct{}, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	o := editor.Options{Dir: a, Addr: "127.0.0.1:0", RequireToken: true, Ready: func(e, _, tk string) {
		mu.Lock()
		addr, token = e, tk
		mu.Unlock()
		ready <- struct{}{}
	}}
	go func() { done <- serveLoop(ctx, o, root, true) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("éditeur injoignable")
	}
	mu.Lock()
	first, tok := addr, token
	mu.Unlock()
	port := first[strings.LastIndex(first, ":")+1:]
	call := func(method, path, body string, withToken bool) (*http.Response, error) {
		req, _ := http.NewRequest(method, "http://"+first+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+first)
		if withToken {
			req.AddCookie(&http.Cookie{Name: "topo_token_" + port, Value: tok})
		}
		return http.DefaultClient.Do(req)
	}
	if r, err := call("GET", "/api/switch", "", false); err != nil || r.StatusCode != 401 && r.StatusCode != 403 {
		t.Fatalf("sans jeton : %v %v", r, err)
	}
	r, err := call("GET", "/api/switch", "", true)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("places : %v %v", r, err)
	}
	var p editor.Places
	_ = json.NewDecoder(r.Body).Decode(&p)
	r.Body.Close()
	if p.OpenPath || p.HomePage || p.RootSet || !p.NewNamed || !p.Clone || len(p.Items) != 2 {
		t.Fatalf("places : %+v", p)
	}
	if r, err := call("POST", "/api/switch/open", `{"path":"/etc"}`, true); err == nil && r.StatusCode == 200 {
		t.Fatal("chemin hors du dossier des topos accepté")
	}
	if r, err := call("POST", "/api/switch/open", `{"path":"`+b+`"}`, true); err != nil || r.StatusCode != 200 {
		t.Fatalf("ouverture : %v %v", r, err)
	}
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("pas relancé")
	}
	mu.Lock()
	defer mu.Unlock()
	if addr != first || token != tok {
		t.Errorf("adresse ou jeton changés : %s %s", addr, first)
	}
}
