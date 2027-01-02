package editor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Dépôt qui refuse l'accès : compte encore reconnu, croquis réessaie tout seul sans demander de se reconnecter, puis le
// dit ; compte que l'hébergeur ne reconnaît plus : se reconnecter ; hébergeur muet : on ne sait pas, nouvel essai.
func TestAutoPullRetry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	old := pullRetry
	pullRetry = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	defer func() { pullRetry = old }()
	var user, tries atomic.Int32 // réponse de l'API au compte ; demandes de git
	user.Store(200)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			w.WriteHeader(int(user.Load()))
			_, _ = w.Write([]byte(`{"login":"moi"}`))
			return
		}
		tries.Add(1)
		http.Error(w, "refusé", http.StatusForbidden)
	}))
	defer fake.Close()
	s, dir := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "g.json")}
	if err := store.Save(github.Account{Login: "moi", Token: "t"}); err != nil {
		t.Fatal(err)
	}
	cl := github.New()
	cl.API = fake.URL
	s.gh.cfg = &GitHubOptions{ClientID: "x", Store: store, Client: cl, Remote: func(o, n string) string { return fake.URL + "/" + o + "/" + n + ".git" }}
	repo, err := history.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SetRemote(fake.URL + "/moi/topo.git"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.versionAll(""); err != nil {
		t.Fatal(err)
	}
	one := func() pullState { t.Helper(); s.autoPull(t.Context()); return s.gh.getPull() }

	for range pullRetry {
		if p := one(); !p.Retry || p.Auth || p.Error == "" {
			t.Fatalf("compte valable : nouvel essai attendu, %+v", p)
		}
		select {
		case <-s.pullSoon:
		default:
			t.Fatal("nouvel essai non demandé")
		}
	}
	if p := one(); p.Retry || p.Auth || !strings.Contains(p.Error, "bien connecté") {
		t.Fatalf("essais épuisés : %+v", p)
	}
	user.Store(401)
	if p := one(); !p.Auth || p.Retry || s.gh.pullFails != 0 {
		t.Fatalf("compte refusé : %+v", p)
	}
	user.Store(503)
	if p := one(); p.Auth || !p.Retry {
		t.Fatalf("hébergeur en panne : %+v", p)
	}

	// la boucle enchaîne les essais sans attendre son intervalle
	select {
	case <-s.pullSoon:
	default:
	}
	s.gh.pullFails = 0
	s.opts.AutoPull = time.Hour
	user.Store(200)
	tries.Store(0)
	s.lastReq.Store(time.Now().UnixNano())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.autoPullLoop(ctx); close(done) }()
	end := time.Now().Add(20 * time.Second)
	for p := s.gh.getPull(); p.Retry || !strings.Contains(p.Error, "bien connecté"); p = s.gh.getPull() {
		if time.Now().After(end) {
			t.Fatalf("la boucle ne réessaie pas : %+v", p)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if n := tries.Load(); n < 3 {
		t.Errorf("%d essai(s), 3 attendus", n)
	}
}

// Jeton périmé (Codeberg) : un renouvellement coupé ou en panne n'est pas une déconnexion ; un refus en est une.
func TestAccountDeadRefresh(t *testing.T) {
	var code atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(code.Load()))
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
	}))
	defer fake.Close()
	s, _ := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "g.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "x", Store: store, Client: github.New(), HTTP: fake.Client(), AllowHTTP: true}
	if err := store.Save(github.Account{Forge: forge.KindForgejo, URL: fake.URL, Login: "moi", Token: "vieux", Refresh: "r1", ClientID: "cid", Expires: time.Now().Add(-time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []int32{503, 400} {
		want := c == 400
		code.Store(c)
		if a := s.gh.account(); a == nil || s.gh.dead(t.Context(), a) != want {
			t.Errorf("renouvellement %d : compte à reconnecter = %v attendu (%v)", c, want, s.gh.refreshErr)
		}
	}
}
