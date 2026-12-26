package editor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/github"
)

type appLogin struct {
	Web     bool
	Account *struct{ Login string }
	Login   *struct {
		Web      bool
		State    string
		Error    string
		UserCode string `json:"user_code"`
		URI      string `json:"verification_uri"`
	}
}

// Application Android : la page « Authorize » de GitHub rouvre l'application, sans code à recopier, même si Android l'a
// fermée entre-temps (autre serveur, autre port, même dossier).
func TestAppLoginSurvivesRestart(t *testing.T) {
	const back = "https://exemple.org/connexion/"
	device := false // le code a été validé dans le navigateur
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, _ *http.Request) {
		js(w, map[string]any{"device_code": "dev", "user_code": "WXYZ-0001", "verification_uri": "https://github.com/login/device", "expires_in": 600, "interval": 1})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f := r.PostForm
		switch {
		case f.Get("device_code") == "dev" && device:
			js(w, map[string]string{"access_token": "gho_code"})
		case f.Get("device_code") == "dev":
			js(w, map[string]string{"error": "authorization_pending"})
		case f.Get("code") == "bon" && f.Get("client_secret") == "sec" && f.Get("code_verifier") != "" && f.Get("redirect_uri") == back:
			js(w, map[string]string{"access_token": "gho_web"})
		default:
			js(w, map[string]string{"error": "bad_verification_code"})
		}
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, _ *http.Request) { js(w, map[string]string{"login": "grimpeur"}) })
	fake := httptest.NewServer(mux)
	defer fake.Close()
	store := &github.Store{Path: filepath.Join(t.TempDir(), "topo", "github.json")}
	pending := filepath.Join(filepath.Dir(store.Path), "github-pending.json")
	start := func() (*Server, context.CancelFunc) { // lancement de l'application
		s, _ := newTestServer(t)
		s.gh.cfg = &GitHubOptions{ClientID: "cid", Secret: "sec", AppReturn: back, Store: store,
			Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()}}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		s.bg = ctx
		s.resumeLogin()
		return s, cancel
	}
	get := func(s *Server) (v appLogin) { histJSON(t, s, "GET", "/api/github", "", &v); return v }

	s, kill := start()
	var v appLogin
	histJSON(t, s, "POST", "/api/github/login", `{}`, &v)
	if v.Login == nil || !v.Login.Web || v.Login.State != "pending" || v.Login.UserCode != "" {
		t.Fatalf("connexion : %+v", v.Login)
	}
	u, _ := url.Parse(v.Login.URI)
	q := u.Query()
	if u.Path != "/login/oauth/authorize" || q.Get("redirect_uri") != back || q.Get("code_challenge_method") != "S256" || q.Get("scope") != github.Scope {
		t.Fatalf("page d'autorisation : %s", v.Login.URI)
	}
	if fi, err := os.Stat(pending); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("connexion gardée : %v %v", fi, err)
	}
	kill()

	s, _ = start()
	if v = get(s); v.Login == nil || v.Login.State != "pending" || v.Login.URI == "" {
		t.Fatalf("après réouverture : %+v", v.Login)
	}
	if w := do(s, "GET", "/oauth/callback?code=bon&state=faux", nil, ""); w.Code != 400 || get(s).Account != nil {
		t.Fatalf("autre state : %d", w.Code)
	}
	if w := do(s, "GET", "/oauth/callback?code=bon&state="+q.Get("state"), nil, ""); w.Code != 200 {
		t.Fatalf("retour : %d %s", w.Code, w.Body)
	}
	if v = get(s); v.Account == nil || v.Account.Login != "grimpeur" || v.Login != nil {
		t.Fatalf("compte : %+v", v)
	}
	if a, _ := store.Load(); a == nil || a.Token != "gho_web" || a.Forge != "" {
		t.Fatalf("compte rangé : %+v", a)
	}
	if _, err := os.Stat(pending); err == nil {
		t.Error("connexion gardée après coup")
	}

	// refus sur la page de GitHub : dit dans l'éditeur
	do(s, "POST", "/api/github/logout", nil, `{}`)
	histJSON(t, s, "POST", "/api/github/login", `{}`, &v)
	u, _ = url.Parse(v.Login.URI)
	do(s, "GET", "/oauth/callback?error=access_denied&state="+u.Query().Get("state"), nil, "")
	if v = get(s); v.Login == nil || v.Login.State != "error" || !strings.Contains(v.Login.Error, "autorisation") {
		t.Fatalf("refus : %+v", v.Login)
	}

	// en secours, le code : validé pendant que l'application est fermée, repris à la réouverture
	v = appLogin{}
	histJSON(t, s, "POST", "/api/github/login", `{"code":true}`, &v)
	if v.Login == nil || v.Login.Web || v.Login.UserCode != "WXYZ-0001" {
		t.Fatalf("code : %+v", v.Login)
	}
	s.gh.login.cancel()
	time.Sleep(50 * time.Millisecond)
	device = true
	s, _ = start()
	for end := time.Now().Add(10 * time.Second); get(s).Account == nil; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("code validé non repris")
		}
	}
	if a, _ := store.Load(); a == nil || a.Token != "gho_code" {
		t.Fatalf("compte par code : %+v", a)
	}

	// ailleurs que dans l'application : rien n'est gardé, connexion par code
	do(s, "POST", "/api/github/logout", nil, `{}`)
	s.gh.cfg.AppReturn = ""
	v = appLogin{}
	histJSON(t, s, "POST", "/api/github/login", `{}`, &v)
	if v.Login == nil || v.Login.Web {
		t.Fatalf("ordinateur : %+v", v.Login)
	}
	if _, err := os.Stat(pending); err == nil {
		t.Error("ordinateur : connexion gardée")
	}
}
