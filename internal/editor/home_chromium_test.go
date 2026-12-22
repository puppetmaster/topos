package editor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/recent"
)

// TestHomeChromium parcourt l'accueil dans Chromium : premier lancement (trois choix), « Explorer l'exemple »,
// « Vos topos en ligne » une fois connecté (faux GitHub), voir testdata/home_chromium.mjs. Ignoré sans node ou
// Chromium, et avec -short.
func TestHomeChromium(t *testing.T) {
	node, chromium := chromiumTools(t)
	work := t.TempDir()
	root := filepath.Join(work, "Topos")
	rec := &recent.List{}
	sw := &LocalSwitcher{Recent: rec, Current: func() string { return "" }, RootDir: root, PathAllowed: true,
		Switch: func(d string) (string, error) { rec.Add(d); return "/ouvert", nil }}

	// faux GitHub : un dépôt de données de topo
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	gh := http.NewServeMux()
	gh.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) { js(w, map[string]string{"login": "grimpeur"}) })
	gh.HandleFunc("GET /user/repos", func(w http.ResponseWriter, r *http.Request) {
		js(w, []map[string]any{{"name": "falaise-donnees", "full_name": "grimpeur/falaise-donnees", "private": true,
			"owner": map[string]string{"login": "grimpeur"}, "permissions": map[string]bool{"push": true}}})
	})
	gh.HandleFunc("GET /repos/grimpeur/falaise-donnees/contents", func(w http.ResponseWriter, r *http.Request) {
		js(w, []map[string]string{{"name": "topo.yaml", "type": "file"}, {"name": "sectors", "type": "dir"}})
	})
	gh.HandleFunc("GET /repos/grimpeur/falaise-donnees/contents/topo.yaml", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]string{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("title: Falaise d'Été\n"))})
	})
	fake := httptest.NewServer(gh)
	defer fake.Close()
	store := &github.Store{Path: filepath.Join(work, "github.json")}

	h := HomeHandler(HomeOptions{Switcher: sw, Version: "test",
		GitHub: &GitHubOptions{ClientID: "cid", Store: store, Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()}},
		Extra: map[string]http.HandlerFunc{
			"GET /api/workspace": func(w http.ResponseWriter, r *http.Request) { js(w, map[string]any{}) },
			"GET /ouvert": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte("<!doctype html><title>ouvert</title><p>ouvert"))
			},
			// le scénario connecte le compte (sans passer par GitHub)
			"GET /test/login": func(w http.ResponseWriter, r *http.Request) {
				if err := store.Save(github.Account{Login: "grimpeur", Token: "gho_test"}); err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			},
		}})
	srv := httptest.NewServer(h)
	defer srv.Close()
	runNodeScript(context.Background(), t, node, "home_chromium.mjs", "BASE="+srv.URL, "CHROMIUM="+chromium, "TOPOS_ROOT="+root, "WORK="+filepath.Join(work, "chromium"))
}
