package editor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
)

// Connexion OAuth à une instance Forgejo : l'assistant la propose, l'autorisation part avec
// un state, le retour avec un mauvais state est refusé, le bon connecte le compte (jeton de
// renouvellement gardé) et ne sert qu'une fois ; un jeton qui expire est renouvelé.
func TestOAuthLogin(t *testing.T) {
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) { js(w, 200, map[string]string{"version": "11"}) })
	mux.HandleFunc("GET /api/v1/user", func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "token a1" && a != "token a2" {
			js(w, 401, map[string]string{"message": "invalid token"})
			return
		}
		js(w, 200, map[string]string{"login": "moi"})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch {
		case r.PostForm.Get("code") == "c" && r.PostForm.Get("code_verifier") != "" && strings.HasSuffix(r.PostForm.Get("redirect_uri"), "/oauth/callback"):
			js(w, 200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 3600})
		case r.PostForm.Get("refresh_token") == "r1":
			js(w, 200, map[string]any{"access_token": "a2", "refresh_token": "r2", "expires_in": 3600})
		default:
			js(w, 400, map[string]string{"error": "invalid_grant"})
		}
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()
	host := strings.TrimPrefix(fake.URL, "http://")
	forge.OAuthClients[host] = "cid"
	defer delete(forge.OAuthClients, host)

	s, _ := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "x", Store: store, Client: github.New(), HTTP: fake.Client(), AllowHTTP: true}
	var probe struct{ OAuth bool }
	histJSON(t, s, "POST", "/api/forge/probe", `{"url":"`+fake.URL+`"}`, &probe)
	if !probe.OAuth {
		t.Fatal("connexion directe non proposée")
	}
	var start struct{ URL string }
	histJSON(t, s, "POST", "/api/forge/oauth/start", `{"url":"`+fake.URL+`"}`, &start)
	u, err := url.Parse(start.URL)
	if err != nil || u.Query().Get("client_id") != "cid" || u.Query().Get("redirect_uri") != "http://127.0.0.1:8080/oauth/callback" {
		t.Fatalf("autorisation : %s", start.URL)
	}
	state := u.Query().Get("state")
	if w := do(s, "GET", "/oauth/callback?code=c&state=faux", nil, ""); w.Code != 400 {
		t.Errorf("mauvais state : %d", w.Code)
	}
	if a, _ := store.Load(); a != nil {
		t.Fatal("compte connecté avec un mauvais state")
	}
	w := do(s, "GET", "/oauth/callback?code=c&state="+state, nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Connecté") {
		t.Fatalf("retour : %d %s", w.Code, w.Body)
	}
	a, _ := store.Load()
	if a == nil || a.Login != "moi" || a.Token != "a1" || a.Refresh != "r1" || a.ClientID != "cid" || a.Expires == 0 {
		t.Fatalf("compte : %+v", a)
	}
	if w := do(s, "GET", "/oauth/callback?code=c&state="+state, nil, ""); w.Code != 400 {
		t.Errorf("state réutilisé : %d", w.Code)
	}
	// jeton qui expire : renouvelé à la lecture du compte
	a.Expires = time.Now().Add(time.Minute).Unix()
	if err := store.Save(*a); err != nil {
		t.Fatal(err)
	}
	if b := s.gh.account(); b == nil || b.Token != "a2" || b.Refresh != "r2" {
		t.Fatalf("renouvellement : %+v", b)
	}
}
