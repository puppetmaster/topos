package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/editor"
)

// topo serve change de dossier sans redémarrer : même adresse, l'éditeur sert l'autre dossier.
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
	go func() { done <- serveLoop(ctx, editor.Options{Dir: a, Addr: addr}) }()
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
