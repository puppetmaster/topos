package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
)

// flaky : réseau coupé pour les n premières requêtes de chaque chemin, comme le fait Android d'une application en
// arrière-plan (« write: operation not permitted » dès la résolution du nom).
type flaky struct {
	mu   sync.Mutex
	n    int
	seen map[string]int
}

func (f *flaky) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.seen[r.URL.Path]++
	cut := f.seen[r.URL.Path] <= f.n
	f.mu.Unlock()
	if cut {
		return nil, &net.OpError{Op: "dial", Net: "udp", Err: syscall.EPERM}
	}
	return http.DefaultTransport.RoundTrip(r)
}

func waitLogin(t *testing.T, n int, life time.Duration, tokenReply map[string]string) (*Server, *ghLogin) {
	t.Helper()
	mux := http.NewServeMux()
	given := false
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, _ *http.Request) {
		if given { // comme GitHub : le code ne sert qu'une fois
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "expired_token"})
			return
		}
		given = true
		_ = json.NewEncoder(w).Encode(tokenReply)
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"login": "grimpeur"})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	s := &Server{logf: t.Logf}
	s.gh.cfg = &GitHubOptions{ClientID: "id"}
	s.gh.cfg.Client = &github.Client{Web: ts.URL, API: ts.URL, HTTP: &http.Client{Transport: &flaky{n: n, seen: map[string]int{}}}}
	s.gh.cfg.Store = &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	ctx, cancel := context.WithTimeout(context.Background(), life)
	l := &ghLogin{State: "pending", cancel: cancel}
	s.gh.login = l
	s.waitGitHub(ctx, l, github.DeviceCode{DeviceCode: "dev"})
	return s, l
}

// Une coupure pendant la validation du code, puis pendant la lecture du compte, n'abandonne pas la connexion.
func TestGitHubLoginSurvivesOffline(t *testing.T) {
	s, l := waitLogin(t, 3, 20*time.Second, map[string]string{"access_token": "gho_x"})
	a, err := s.gh.cfg.Store.Load()
	if err != nil || a == nil || a.Login != "grimpeur" || a.Token != "gho_x" {
		t.Fatalf("compte : %+v, %v ; connexion : %s %s", a, err, l.State, l.Error)
	}
	if s.gh.login != nil {
		t.Errorf("connexion encore affichée : %+v", s.gh.login)
	}
}

// Réseau jamais revenu : l'erreur dit la coupure, pas seulement un code expiré. Un refus reste immédiat.
func TestGitHubLoginOfflineThenExpired(t *testing.T) {
	_, l := waitLogin(t, 1<<30, 200*time.Millisecond, nil)
	if l.State != "error" || !strings.Contains(l.Error, "injoignable") {
		t.Errorf("coupure : %s %q", l.State, l.Error)
	}
	_, l = waitLogin(t, 0, 20*time.Second, map[string]string{"error": "access_denied"})
	if l.State != "error" || l.Error != github.ErrDenied.Error() {
		t.Errorf("refus : %s %q", l.State, l.Error)
	}
	if noNetwork(errors.New("x")) || noNetwork(github.ErrDenied) {
		t.Error("une réponse de GitHub n'est pas une coupure")
	}
}

// Retour de l'hébergeur pendant une coupure (navigateur devant, croquis en arrière-plan) : la page invite à revenir,
// et la connexion se termine au retour du réseau ; un refus arrivé ensuite est dit dans l'éditeur.
func TestOAuthSurvivesOffline(t *testing.T) {
	defer func(d time.Duration) { oauthRetry = d }(oauthRetry)
	oauthRetry = 10 * time.Millisecond
	var mu sync.Mutex
	used := false
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"version": "11"})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		if used || r.PostForm.Get("code") != "bon" {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		used = true
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 3600})
	})
	mux.HandleFunc("GET /api/v1/user", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"login": "moi"})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()
	host := strings.TrimPrefix(fake.URL, "http://")
	forge.OAuthClients[host] = "cid"
	defer delete(forge.OAuthClients, host)

	s, _ := newTestServer(t)
	defer func() { // plus aucun essai en cours à la fin du test
		s.gh.mu.Lock()
		s.gh.stopOAuth()
		s.gh.mu.Unlock()
	}()
	until := func(what string, cond func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	login := func(code string, cuts int) *github.Store {
		t.Helper()
		store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
		net0 := &flaky{seen: map[string]int{}}
		s.gh.mu.Lock() // un essai précédent peut encore finir
		s.gh.cfg = &GitHubOptions{ClientID: "x", Store: store, Client: github.New(), AllowHTTP: true,
			HTTP: &http.Client{Transport: net0}}
		s.gh.mu.Unlock()
		var start struct{ URL string }
		histJSON(t, s, "POST", "/api/forge/oauth/start", `{"url":"`+fake.URL+`"}`, &start)
		u, err := url.Parse(start.URL)
		if err != nil {
			t.Fatal(err)
		}
		net0.mu.Lock()
		net0.n = cuts // le navigateur est devant : plus de réseau
		net0.mu.Unlock()
		w := do(s, "GET", "/oauth/callback?code="+code+"&state="+u.Query().Get("state"), nil, "")
		if w.Code != 202 || !strings.Contains(w.Body.String(), "Revenez à croquis") {
			t.Fatalf("retour : %d %s", w.Code, w.Body)
		}
		return store
	}
	store := login("bon", 3)
	until("connexion pas terminée au retour du réseau", func() bool { a, _ := store.Load(); return a != nil })
	if a, _ := store.Load(); a.Login != "moi" || a.Token != "a1" || a.Refresh != "r1" {
		t.Fatalf("compte : %+v", a)
	}
	store = login("mauvais", 2)
	failed := func() string {
		s.gh.mu.Lock()
		defer s.gh.mu.Unlock()
		if l := s.gh.login; l != nil && l.State == "error" {
			return l.Error
		}
		return ""
	}
	until("refus non dit", func() bool { return failed() != "" })
	if a, _ := store.Load(); a != nil || strings.Contains(failed(), "injoignable") {
		t.Fatalf("refus : compte %+v, %q", a, failed())
	}
	// déconnexion pendant la coupure : les essais s'arrêtent, le compte n'arrive pas après coup
	mu.Lock()
	used = false
	mu.Unlock()
	store = login("bon", 5)
	if w := do(s, "POST", "/api/github/logout", nil, `{}`); w.Code != 200 {
		t.Fatalf("déconnexion : %d", w.Code)
	}
	time.Sleep(300 * time.Millisecond)
	if a, _ := store.Load(); a != nil || failed() != "" {
		t.Fatalf("après déconnexion : %+v %q", a, failed())
	}
}
