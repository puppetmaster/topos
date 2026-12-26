package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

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
