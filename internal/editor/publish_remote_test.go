package editor

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"crypto/rand"
	"encoding/base64"
	"github.com/puppetmaster/topos/internal/github"
	"golang.org/x/crypto/nacl/box"
)

// Sans construction (application Android) : « Publier » installe la publication automatique, met une page d'attente,
// envoie les données et suit la construction faite par GitHub ; rien n'est construit ici.
func TestPublishRemote(t *testing.T) {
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
		w.Header().Set("X-OAuth-Scopes", "repo, workflow")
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
	pubKey, _, _ := box.GenerateKey(rand.Reader)
	keys, dispatches, conclusion := 0, 0, "success"
	type run struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		URL        string `json:"html_url"`
		sha        string
	}
	var runs []run // la plus récente d'abord
	rev := func(repo, branch string) string {
		out, err := exec.Command("git", "--git-dir", bare(repo), "rev-parse", "-q", "--verify", branch).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	mux.HandleFunc("GET /repos/grimpeur/{n}/branches/{b}", func(w http.ResponseWriter, r *http.Request) {
		if sha := rev(r.PathValue("n"), r.PathValue("b")); sha != "" {
			js(w, 200, map[string]any{"commit": map[string]string{"sha": sha}})
			return
		}
		js(w, 404, map[string]string{"message": "Branch not found"})
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/keys", func(w http.ResponseWriter, r *http.Request) { js(w, 200, []any{}) })
	mux.HandleFunc("POST /repos/grimpeur/{n}/keys", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys++
		mu.Unlock()
		js(w, 201, map[string]any{})
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/actions/secrets/public-key", func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, map[string]string{"key_id": "1", "key": base64.StdEncoding.EncodeToString(pubKey[:])})
	})
	mux.HandleFunc("PUT /repos/grimpeur/{n}/actions/secrets/{s}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) })
	mux.HandleFunc("GET /repos/grimpeur/{n}/actions/workflows/{f}/runs", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		sha := r.URL.Query().Get("head_sha")
		if rev(r.PathValue("n"), "main") != sha && rev(r.PathValue("n"), "master") != sha {
			js(w, 200, map[string]any{"workflow_runs": []run{}})
			return
		}
		out := []run{}
		for _, x := range runs {
			if x.sha == sha {
				out = append(out, x)
			}
		}
		if len(out) == 0 { // un envoi lance la construction
			runs = append([]run{{int64(len(runs) + 1), "completed", conclusion, "https://github.com/run", sha}}, runs...)
			out = runs[:1]
		}
		js(w, 200, map[string]any{"workflow_runs": out})
	})
	mux.HandleFunc("POST /repos/grimpeur/{n}/actions/workflows/{f}/dispatches", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var in struct{ Ref string }
		_ = json.Unmarshal(b, &in)
		mu.Lock()
		dispatches++
		runs = append([]run{{int64(len(runs) + 1), "completed", conclusion, "https://github.com/run", rev(r.PathValue("n"), in.Ref)}}, runs...)
		mu.Unlock()
		w.WriteHeader(204)
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	s, _ := newTestServerOpts(t, Options{Remote: true})
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "cid", Store: store, Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()},
		Remote: func(o, n string) string { return bare(n) }}
	defer s.wg.Wait()
	if err := store.Save(github.Account{Login: "grimpeur", Token: "bon-jeton"}); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{"/api/pdf", "/api/print", "/api/export-site", "/api/preview", "/api/photo-widths", "/api/publish"} {
		if w := do(s, "POST", p, nil, `{}`); w.Code != http.StatusNotImplemented {
			t.Errorf("%s : %d %s", p, w.Code, w.Body)
		}
	}

	publish := func(state jobState) *pubJob {
		t.Helper()
		if w := do(s, "POST", "/api/publish/all", nil, `{"pdf":true}`); w.Code != 202 {
			t.Fatalf("publication : %d %s", w.Code, w.Body)
		}
		var st struct{ Job *pubJob }
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			st.Job = nil
			histJSON(t, s, "GET", "/api/publish", "", &st)
			if st.Job != nil && st.Job.State != jobRunning {
				break
			}
		}
		if st.Job == nil || st.Job.State != state {
			t.Fatalf("publication : %+v, attendu %s", st.Job, state)
		}
		return st.Job
	}
	j := publish("done")
	if !j.Live || j.RunURL == "" || j.SiteRepo != "grimpeur/t-2" || keys != 1 || dispatches != 0 {
		t.Fatalf("première publication : %+v, %d clés, %d demandes", j, keys, dispatches)
	}
	if out, _ := exec.Command("git", "--git-dir", bare("t-2"), "show", "gh-pages:index.html").Output(); !strings.Contains(string(out), "quelques minutes") {
		t.Errorf("page d'attente : %s", out)
	}
	wfs, _ := filepath.Glob(filepath.Join(s.dir, ".github/workflows/topo-site-*.yml"))
	if len(wfs) != 1 {
		t.Fatalf("workflow : %v", wfs)
	}
	if b, _ := os.ReadFile(wfs[0]); !strings.Contains(string(b), "-site-pdf") {
		t.Errorf("workflow sans PDF :\n%s", b)
	}
	// rien de neuf : la construction est demandée, la clé et la page en ligne ne changent pas
	site := rev("t-2", "gh-pages")
	publish("done")
	if keys != 1 || dispatches != 1 || rev("t-2", "gh-pages") != site {
		t.Fatalf("nouvelle publication : %d clés, %d demandes", keys, dispatches)
	}
	// échec : dit, avec le lien ; l'essai suivant refait la clé
	mu.Lock()
	conclusion = "failure"
	mu.Unlock()
	if j := publish("error"); j.Fix != fixBuild || j.RunURL == "" {
		t.Fatalf("échec : %+v", j)
	}
	mu.Lock()
	conclusion = "success"
	mu.Unlock()
	publish("done")
	if keys != 2 {
		t.Errorf("clé non refaite : %d", keys)
	}
	if ds, _ := filepath.Glob(filepath.Join(s.cacheDir, "publish-*")); len(ds) != 0 {
		t.Errorf("site construit ici : %v", ds)
	}
}

func TestNewerRef(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v0.28.0", "v0.27.0", true}, {"v0.27.0", "v0.28.0", false}, {"v0.10.0", "v0.9.9", true}, {"main", "v0.27.0", false}, {"v0.27.0", "main", false}, {"v0.27.0", "v0.27.0", false}} {
		if newerRef(c.a, c.b) != c.want {
			t.Errorf("%s > %s : attendu %v", c.a, c.b, c.want)
		}
	}
}
