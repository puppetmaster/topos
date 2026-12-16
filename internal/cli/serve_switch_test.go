package cli

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/editor"
)

// croquis serve change de dossier sans redémarrer : même adresse, l'éditeur sert l'autre dossier.
func TestServeSwitch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	mk := func(title string) string {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "topo.yaml"), []byte("title: "+title+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	a, b := mk("Premier"), mk("Second")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveLoop(ctx, editor.Options{Dir: a, Addr: addr}, "", false) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	get := func(path string) (*http.Response, error) {
		req, _ := http.NewRequest("GET", "http://"+addr+path, nil)
		return http.DefaultClient.Do(req)
	}
	name := func() string {
		for i := 0; i < 100; i++ {
			if r, err := get("/api/workspace"); err == nil {
				var w struct{ Name string }
				_ = json.NewDecoder(r.Body).Decode(&w)
				r.Body.Close()
				if r.StatusCode == 200 {
					return w.Name
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		return ""
	}
	if n := name(); n == "" {
		t.Fatal("éditeur injoignable")
	}
	req, _ := http.NewRequest("POST", "http://"+addr+"/api/switch/open", strings.NewReader(`{"path":"`+b+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	r, err := http.DefaultClient.Do(req)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("ouverture : %v %v", r, err)
	}
	r.Body.Close()
	for i := 0; i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
		if rr, err := get("/api/switch"); err == nil {
			var p editor.Places
			_ = json.NewDecoder(rr.Body).Decode(&p)
			rr.Body.Close()
			if p.Current == b {
				if len(p.Items) < 2 {
					t.Errorf("récents : %+v", p.Items)
				}
				return
			}
		}
	}
	t.Fatal("le serveur n'a pas changé de dossier")
}

// croquis serve sans dossier : l'accueil ; « Nouveau topo » ouvre l'éditeur sur le topo créé ;
// « Accueil » y revient ; un Host étranger est refusé (DNS rebinding).
func TestServeHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveLoop(ctx, editor.Options{Addr: addr}, "", false) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	call := func(method, path, host, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		if host != "" {
			req.Host = host
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(editor.HomeHeader, "1")
		req.Header.Set("Origin", "http://"+addr)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer r.Body.Close()
		var b strings.Builder
		_, _ = io.Copy(&b, r.Body)
		return r.StatusCode, b.String()
	}
	wait := func(path string) bool {
		for i := 0; i < 100; i++ {
			if c, _ := call("GET", path, "", ""); c == 200 {
				return true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}
	if !wait("/action/places") {
		t.Fatal("accueil injoignable")
	}
	if c, b := call("GET", "/", "", ""); c != 200 || !strings.Contains(b, "Nouveau topo") {
		t.Fatalf("page d'accueil : %d", c)
	}
	if c, _ := call("GET", "/action/places", "evil.example:80", ""); c != 403 {
		t.Errorf("hôte étranger : %d", c)
	}
	dir := filepath.Join(t.TempDir(), "essai")
	if c, b := call("POST", "/action/new", "", `{"kind":"topo","title":"Essai","path":"`+dir+`"}`); c != 200 {
		t.Fatalf("nouveau topo : %d %s", c, b)
	}
	if !wait("/api/workspace") {
		t.Fatal("éditeur du nouveau topo injoignable")
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml")); err != nil {
		t.Fatal(err)
	}
	if c, b := call("POST", "/api/switch/home", "", `{}`); c != 200 || !strings.Contains(b, `"/"`) {
		t.Fatalf("retour à l'accueil : %d %s", c, b)
	}
	if !wait("/action/places") {
		t.Fatal("accueil non revenu")
	}
}
