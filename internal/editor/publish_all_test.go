package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Publication en un geste avec un faux GitHub : sans compte, le remède « connect » ; puis
// dépôt des données (privé, « t-donnees ») et dépôt du site (public, « t » est pris :
// « t-2 ») créés sans aucun nom à choisir, données envoyées, site publié, mise en ligne
// attendue ; la seconde publication réutilise les mêmes dépôts.
func TestPublishAll(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	old := pagesPoll
	pagesPoll = 20 * time.Millisecond
	defer func() { pagesPoll = old }()

	remotes := t.TempDir()
	bare := func(name string) string { return filepath.Join(remotes, "grimpeur", name+".git") }
	var mu sync.Mutex
	private, creates := map[string]bool{"t": false}, 0 // « t » existe déjà (autre chose)
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	repo := func(n string, priv bool) map[string]any {
		return map[string]any{"name": n, "full_name": "grimpeur/" + n, "private": priv, "owner": map[string]string{"login": "grimpeur"}, "permissions": map[string]bool{"push": true}}
	}
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bon-jeton" {
			js(w, 401, map[string]string{"message": "Bad credentials"})
			return
		}
		js(w, 200, map[string]string{"login": "grimpeur"})
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if p, ok := private[r.PathValue("n")]; ok {
			js(w, 200, repo(r.PathValue("n"), p))
			return
		}
		js(w, 404, map[string]string{"message": "Not Found"})
	})
	mux.HandleFunc("POST /user/repos", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name    string
			Private bool
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if out, err := exec.Command("git", "init", "-q", "--bare", bare(in.Name)).CombinedOutput(); err != nil {
			js(w, 500, map[string]string{"message": string(out)})
			return
		}
		mu.Lock()
		private[in.Name] = in.Private
		creates++
		mu.Unlock()
		js(w, 201, repo(in.Name, in.Private))
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/pages", func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, map[string]string{"html_url": "https://grimpeur.github.io/" + r.PathValue("n") + "/"})
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/pages/builds/latest", func(w http.ResponseWriter, r *http.Request) {
		out, err := exec.Command("git", "--git-dir", bare(r.PathValue("n")), "rev-parse", "gh-pages").Output()
		if err != nil {
			js(w, 404, map[string]string{"message": "Not Found"})
			return
		}
		js(w, 200, map[string]string{"status": "built", "commit": strings.TrimSpace(string(out))})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	s, _ := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "cid", Store: store, Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()},
		Remote: func(o, n string) string { return bare(n) }}
	defer s.wg.Wait()

	// sans compte : le remède dit de se connecter
	w := do(s, "POST", "/api/publish/all", nil, `{"pdf":false}`)
	var e struct{ Error, Fix string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if w.Code != 400 || e.Fix != fixConnect {
		t.Fatalf("sans compte : %d %s", w.Code, w.Body)
	}
	// jeton révoqué : la vérification le dit
	if err := store.Save(github.Account{Login: "grimpeur", Token: "vieux-jeton"}); err != nil {
		t.Fatal(err)
	}
	var chk struct{ OK bool }
	histJSON(t, s, "GET", "/api/github/check", "", &chk)
	if chk.OK {
		t.Fatal("jeton révoqué accepté")
	}
	if err := store.Save(github.Account{Login: "grimpeur", Token: "bon-jeton"}); err != nil {
		t.Fatal(err)
	}
	histJSON(t, s, "GET", "/api/github/check", "", &chk)
	if !chk.OK {
		t.Fatal("jeton valide refusé")
	}

	type info struct {
		Pending int
		Job     *pubJob
		Data    struct{ Repo string }
	}
	publish := func() info {
		t.Helper()
		if w := do(s, "POST", "/api/publish/all", nil, `{"pdf":false}`); w.Code != 202 {
			t.Fatalf("publication : %d %s", w.Code, w.Body)
		}
		var st info
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			st = info{}
			histJSON(t, s, "GET", "/api/publish", "", &st)
			if st.Job != nil && st.Job.State != "running" {
				break
			}
		}
		if st.Job == nil || st.Job.State != "done" {
			t.Fatalf("publication : %+v", st.Job)
		}
		return st
	}
	st := publish()
	j := st.Job
	if j.DataRepo != "grimpeur/t-donnees" || !private["t-donnees"] || j.SiteRepo != "grimpeur/t-2" || private["t-2"] {
		t.Fatalf("dépôts : données %s (privé %v), site %s (privé %v)", j.DataRepo, private["t-donnees"], j.SiteRepo, private["t-2"])
	}
	if !j.Live || j.PagesURL != "https://grimpeur.github.io/t-2/" || j.Data == nil || j.Data.Pushed == 0 || j.TopoMTime == "" {
		t.Fatalf("publication : %+v", j)
	}
	if st.Pending != 0 || st.Data.Repo != "grimpeur/t-donnees" {
		t.Fatalf("après publication : %d en attente, données %q", st.Pending, st.Data.Repo)
	}
	if out, err := exec.Command("git", "--git-dir", bare("t-donnees"), "log", "--all", "--oneline").Output(); err != nil || len(out) == 0 {
		t.Fatalf("données non envoyées : %v", err)
	}

	// une modification : en attente, puis seconde publication dans les mêmes dépôts
	if err := os.WriteFile(filepath.Join(s.dir, "sectors", "01-a.yaml"), []byte("name: A2\nroutes:\n  - num: \"1\"\n    name: V\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var mid info
	histJSON(t, s, "GET", "/api/publish", "", &mid)
	if mid.Pending < 1 {
		t.Fatalf("modification non vue : %d", mid.Pending)
	}
	n := creates
	st = publish()
	if creates != n || st.Job.SiteRepo != "grimpeur/t-2" || st.Pending != 0 {
		t.Fatalf("seconde publication : %d dépôts créés, site %s, %d en attente", creates-n, st.Job.SiteRepo, st.Pending)
	}

	// site réglé sur un autre hébergeur : signalé, jamais remplacé, aucun dépôt créé
	yml := filepath.Join(s.dir, "topo.yaml")
	foreign := []byte("title: T\npublish: {git: 'https://codeberg.org/autre/site.git'}\n")
	if err := os.WriteFile(yml, foreign, 0o644); err != nil {
		t.Fatal(err)
	}
	s.invalidateAll()
	if w := do(s, "POST", "/api/publish/all", nil, `{"pdf":false}`); w.Code != 202 {
		t.Fatalf("publication : %d %s", w.Code, w.Body)
	}
	var fst info
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		fst = info{}
		histJSON(t, s, "GET", "/api/publish", "", &fst)
		if fst.Job != nil && fst.Job.State != "running" {
			break
		}
	}
	if fst.Job == nil || fst.Job.State != "error" || fst.Job.Fix != fixForge || !strings.Contains(fst.Job.Error, "codeberg.org") {
		t.Fatalf("site sur un autre hébergeur : %+v", fst.Job)
	}
	if b, _ := os.ReadFile(yml); string(b) != string(foreign) || creates != n {
		t.Fatalf("réglage remplacé (%d dépôts créés) : %s", creates-n, b)
	}
}

// Chaque échec mène à un remède.
func TestFixOf(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{github.ErrAuth, fixConnect},
		{errors.New("git push : remote: Invalid username or password. fatal: Authentication failed"), fixConnect},
		{fmt.Errorf("envoi : %w", history.ErrConflict), fixConflict},
		{fmt.Errorf("%w : secteur A", errTopoInvalid), fixTopo},
		{errors.New("fatal: unable to access 'https://github.com/x/y.git/': Could not resolve host: github.com"), fixNetwork},
		{errors.New("fatal: unable to access 'https://codeberg.org/x/y.git/': The requested URL returned error: 403"), fixConnect},
		{errors.New("PDF : typst compile : délai dépassé (5m) ; TOPO_TYPST_TIMEOUT ou --typst-timeout pour l'allonger"), fixTypst},
		{&otherForgeError{What: "Le site", Host: "codeberg.org", Account: "GitHub"}, fixForge},
		{fmt.Errorf("création du dépôt : %w", &forge.ScopeError{Forge: "Codeberg", Msg: "required=[write:user]"}), fixScope},
		{errors.New("autre chose"), fixRetry},
	} {
		if got := fixOf(c.err); got != c.want {
			t.Errorf("%v : %s, attendu %s", c.err, got, c.want)
		}
	}
}

// Autre hébergeur (Forgejo, sans site) : instance reconnue, connexion par jeton, puis
// « Publier » sauvegarde les données seulement ; la publication automatique est refusée.
func TestPublishAllForgejo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	remotes := t.TempDir()
	bare := func(name string) string { return filepath.Join(remotes, "moi", name+".git") }
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	var mu sync.Mutex
	repos := map[string]bool{}
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) { js(w, 200, map[string]string{"version": "11.0.0"}) })
	mux.HandleFunc("GET /api/v1/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token jeton-forgejo" {
			js(w, 401, map[string]string{"message": "invalid token"})
			return
		}
		js(w, 200, map[string]string{"login": "moi", "full_name": "Moi"})
	})
	mux.HandleFunc("GET /api/v1/repos/moi/{n}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if p, ok := repos[r.PathValue("n")]; ok {
			js(w, 200, map[string]any{"name": r.PathValue("n"), "private": p, "owner": map[string]string{"login": "moi"}, "permissions": map[string]bool{"push": true}})
			return
		}
		js(w, 404, map[string]string{"message": "not found"})
	})
	mux.HandleFunc("POST /api/v1/user/repos", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name    string
			Private bool
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if out, err := exec.Command("git", "init", "-q", "--bare", bare(in.Name)).CombinedOutput(); err != nil {
			js(w, 500, map[string]string{"message": string(out)})
			return
		}
		mu.Lock()
		repos[in.Name] = in.Private
		mu.Unlock()
		js(w, 201, map[string]any{"name": in.Name, "private": in.Private, "owner": map[string]string{"login": "moi"}, "permissions": map[string]bool{"push": true}})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	s, _ := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "cid", Store: store, Client: github.New(), HTTP: fake.Client(), AllowHTTP: true,
		Remote: func(o, n string) string { return bare(n) }}
	defer s.wg.Wait()

	var probe struct {
		Name     string
		TokenURL string `json:"token_url"`
		Pages    bool
	}
	histJSON(t, s, "POST", "/api/forge/probe", `{"url":"`+fake.URL+`"}`, &probe)
	if probe.TokenURL != fake.URL+"/user/settings/applications" || probe.Pages {
		t.Fatalf("instance : %+v", probe)
	}
	if w := do(s, "POST", "/api/forge/probe", nil, `{"url":"https://github.com"}`); w.Code != 400 {
		t.Errorf("GitHub par jeton : %d", w.Code)
	}
	if w := do(s, "POST", "/api/forge/token", nil, `{"url":"`+fake.URL+`","token":"faux"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "refuse") {
		t.Fatalf("jeton refusé : %d %s", w.Code, w.Body)
	}
	w := do(s, "POST", "/api/forge/token", nil, `{"url":"`+fake.URL+`","token":"jeton-forgejo"}`)
	if w.Code != 200 || strings.Contains(w.Body.String(), "jeton-forgejo") || !strings.Contains(w.Body.String(), `"kind":"forgejo"`) {
		t.Fatalf("connexion : %d %s", w.Code, w.Body)
	}
	if a, _ := store.Load(); a == nil || a.Forge != "forgejo" || a.URL != fake.URL || a.Login != "moi" {
		t.Fatalf("compte rangé : %+v", a)
	}
	var chk struct{ OK bool }
	histJSON(t, s, "GET", "/api/github/check", "", &chk)
	if !chk.OK {
		t.Fatal("jeton Forgejo refusé à la vérification")
	}

	if w := do(s, "POST", "/api/publish/all", nil, `{"pdf":false}`); w.Code != 202 {
		t.Fatalf("publication : %d %s", w.Code, w.Body)
	}
	var st struct {
		Pending int
		Forge   string
		Job     *pubJob
	}
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		st.Job = nil
		histJSON(t, s, "GET", "/api/publish", "", &st)
		if st.Job != nil && st.Job.State != "running" {
			break
		}
	}
	j := st.Job
	if j == nil || j.State != "done" || !j.NoSite || j.DataRepo != "moi/t-donnees" || !repos["t-donnees"] || j.SiteRepo != "" || st.Forge == "" {
		t.Fatalf("publication : %+v (forge %q)", j, st.Forge)
	}
	if st.Pending != 0 {
		t.Errorf("après sauvegarde : %d en attente", st.Pending)
	}
	if out, err := exec.Command("git", "--git-dir", bare("t-donnees"), "log", "--all", "--oneline").Output(); err != nil || len(out) == 0 {
		t.Fatalf("données non envoyées : %v", err)
	}
	if w := do(s, "POST", "/api/publish/auto", nil, `{"enabled":true}`); w.Code != 400 || !strings.Contains(w.Body.String(), "GitHub") {
		t.Errorf("publication automatique hors GitHub : %d %s", w.Code, w.Body)
	}
}
