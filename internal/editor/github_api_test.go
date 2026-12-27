package editor

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/github"
)

// Connexion GitHub de bout en bout avec un faux GitHub : code affiché, validation
// attendue en arrière-plan, compte rangé (jeton jamais renvoyé au navigateur) ; puis
// « Publier sur GitHub » crée le dépôt, règle topo.yaml, pousse le site (dépôt nu local
// à la place de github.com) et active GitHub Pages ; enfin déconnexion.
func TestGitHubConnectAndPublish(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	var mu sync.Mutex
	polls, created, pagesOn := 0, map[string]bool{}, map[string]bool{}
	secretKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, map[string]any{"device_code": "dev", "user_code": "WXYZ-0001", "verification_uri": "https://github.com/login/device", "expires_in": 600, "interval": 1})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		polls++
		n := polls
		mu.Unlock()
		if n < 2 {
			js(w, 200, map[string]string{"error": "authorization_pending"})
			return
		}
		js(w, 200, map[string]string{"access_token": "gho_tres_secret"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-OAuth-Scopes", "repo, workflow")
		js(w, 200, map[string]string{"login": "grimpeur"})
	})
	deployKeys, secrets := map[string]string{}, map[string]bool{} // dépôt -> titre ; dépôt/secret
	mux.HandleFunc("GET /repos/grimpeur/{n}/keys", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		out := []map[string]any{}
		if t, ok := deployKeys[r.PathValue("n")]; ok {
			out = append(out, map[string]any{"id": 7, "title": t})
		}
		js(w, 200, out)
	})
	mux.HandleFunc("POST /repos/grimpeur/{n}/keys", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Title string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		deployKeys[r.PathValue("n")] = in.Title
		mu.Unlock()
		js(w, 201, map[string]any{})
	})
	mux.HandleFunc("DELETE /repos/grimpeur/{n}/keys/7", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		delete(deployKeys, r.PathValue("n"))
		mu.Unlock()
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/actions/secrets/public-key", func(w http.ResponseWriter, r *http.Request) {
		// vraie clé X25519 : une clé nulle (point d'ordre faible) est refusée au chiffrement
		js(w, 200, map[string]string{"key_id": "k", "key": base64.StdEncoding.EncodeToString(secretKey.PublicKey().Bytes())})
	})
	mux.HandleFunc("PUT /repos/grimpeur/{n}/actions/secrets/{s}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		secrets[r.PathValue("n")+"/"+r.PathValue("s")] = true
		mu.Unlock()
		w.WriteHeader(201)
	})
	mux.HandleFunc("DELETE /repos/grimpeur/{n}/actions/secrets/{s}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		delete(secrets, r.PathValue("n")+"/"+r.PathValue("s"))
		mu.Unlock()
		w.WriteHeader(204)
	})
	repo := func(name string, private bool) map[string]any {
		return map[string]any{"name": name, "full_name": "grimpeur/" + name, "private": private, "owner": map[string]string{"login": "grimpeur"}, "permissions": map[string]bool{"push": true}}
	}
	mux.HandleFunc("GET /repos/grimpeur/{n}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch n := r.PathValue("n"); {
		case n == "prive":
			js(w, 200, repo(n, true))
		case created[n]:
			js(w, 200, repo(n, false))
		default:
			js(w, 404, map[string]string{"message": "Not Found"})
		}
	})
	mux.HandleFunc("POST /user/repos", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		created[in.Name] = true
		mu.Unlock()
		js(w, 201, repo(in.Name, false))
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}/pages", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if pagesOn[r.PathValue("n")] {
			js(w, 200, map[string]string{"html_url": "https://grimpeur.github.io/" + r.PathValue("n") + "/"})
			return
		}
		js(w, 404, map[string]string{"message": "Not Found"})
	})
	mux.HandleFunc("POST /repos/grimpeur/{n}/pages", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pagesOn[r.PathValue("n")] = true
		mu.Unlock()
		js(w, 201, map[string]string{"html_url": "https://grimpeur.github.io/" + r.PathValue("n") + "/"})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	s, dir := newTestServer(t)
	remotes := t.TempDir()
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "cid", Store: store, Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()},
		Remote: func(o, n string) string { return filepath.Join(remotes, o, n+".git") }}
	defer s.wg.Wait()

	type state struct {
		Available bool
		Account   *struct{ Login string }
		Login     *struct {
			UserCode string `json:"user_code"`
			State    string
		}
	}
	var st state
	// sans compte : publication refusée
	if w := do(s, "POST", "/api/publish/github", nil, `{"repo":"site"}`); w.Code != 400 {
		t.Fatalf("publication sans compte : %d %s", w.Code, w.Body)
	}
	histJSON(t, s, "POST", "/api/github/login", `{}`, &st)
	if !st.Available || st.Login == nil || st.Login.UserCode != "WXYZ-0001" || st.Login.State != "pending" {
		t.Fatalf("connexion commencée : %+v", st)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline) && st.Account == nil; time.Sleep(100 * time.Millisecond) {
		st = state{}
		histJSON(t, s, "GET", "/api/github", "", &st)
	}
	if st.Account == nil || st.Account.Login != "grimpeur" || st.Login != nil {
		t.Fatalf("compte : %+v", st)
	}
	if w := do(s, "GET", "/api/github", nil, ""); strings.Contains(w.Body.String(), "gho_") {
		t.Fatal("jeton renvoyé au navigateur")
	}
	if w := do(s, "GET", "/api/publish", nil, ""); strings.Contains(w.Body.String(), "gho_") {
		t.Fatal("jeton renvoyé au navigateur (publish)")
	}

	if w := do(s, "POST", "/api/publish/github", nil, `{"repo":"prive"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "privé") {
		t.Fatalf("dépôt privé : %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/publish/github", nil, `{"repo":"../x"}`); w.Code != 400 {
		t.Fatalf("nom invalide : %d", w.Code)
	}
	// le faux dépôt « grimpeur/mon-site » : un dépôt nu local
	bare := filepath.Join(remotes, "grimpeur", "mon-site.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	w := do(s, "POST", "/api/publish/github", nil, `{"repo":"mon-site"}`)
	if w.Code != 202 || !strings.Contains(w.Body.String(), "topo_mtime") {
		t.Fatalf("publication : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.Contains(string(b), "git: "+bare) {
		t.Errorf("topo.yaml : %s", b)
	}
	var pub struct {
		Job struct {
			State, Error string
			PagesURL     string `json:"pages_url"`
			Result       struct{ Warnings []string }
		}
	}
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		histJSON(t, s, "GET", "/api/publish", "", &pub)
		if pub.Job.State != "running" {
			break
		}
	}
	if pub.Job.State != "done" || pub.Job.PagesURL != "https://grimpeur.github.io/mon-site/" || len(pub.Job.Result.Warnings) != 0 {
		t.Fatalf("publication : %+v", pub.Job)
	}
	mu.Lock()
	if !created["mon-site"] || !pagesOn["mon-site"] {
		t.Errorf("dépôt créé %v, Pages activé %v", created, pagesOn)
	}
	mu.Unlock()
	if out, err := exec.Command("git", "-C", bare, "ls-tree", "--name-only", "gh-pages").CombinedOutput(); err != nil || !strings.Contains(string(out), "index.html") {
		t.Errorf("branche publiée : %v %s", err, out)
	}

	// données : dépôt « donnees » créé, réglé comme origin, puis envoi
	dataBare := filepath.Join(remotes, "grimpeur", "donnees.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", dataBare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if w := do(s, "POST", "/api/github/data/sync", nil, `{}`); w.Code != 400 {
		t.Fatalf("envoi sans dépôt : %d %s", w.Code, w.Body)
	}
	var data struct {
		Versioned bool
		Repo      string
		Ahead     int
		Job       *struct {
			State, Error string
			Result       *struct{ Pushed int }
		}
	}
	histJSON(t, s, "POST", "/api/github/data/connect", `{"repo":"donnees"}`, &data)
	mu.Lock()
	madeData := created["donnees"]
	mu.Unlock()
	if !data.Versioned || data.Repo != "grimpeur/donnees" || !madeData {
		t.Fatalf("dépôt des données : %+v", data)
	}
	if w := do(s, "POST", "/api/github/data/sync", nil, `{}`); w.Code != 202 {
		t.Fatalf("envoi : %d %s", w.Code, w.Body)
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		histJSON(t, s, "GET", "/api/github/data", "", &data)
		if data.Job != nil && data.Job.State != "running" {
			break
		}
	}
	if data.Job == nil || data.Job.State != "done" || data.Job.Result == nil || data.Job.Result.Pushed < 1 || data.Ahead != 0 {
		t.Fatalf("envoi des données : %+v %+v", data, data.Job)
	}
	if out, err := exec.Command("git", "-C", dataBare, "ls-tree", "-r", "--name-only", "main").CombinedOutput(); err != nil || !strings.Contains(string(out), "topo.yaml") {
		t.Errorf("données envoyées : %v %s", err, out)
	}

	// publication automatique : clé de déploiement sur le dépôt du site, secret dans celui
	// des données, workflow écrit et versionné ; puis arrêt
	var auto struct{ Auto bool }
	histJSON(t, s, "POST", "/api/publish/auto", `{"enabled":true}`, &auto)
	wfs, _ := filepath.Glob(filepath.Join(dir, ".github", "workflows", "topo-site-*.yml"))
	mu.Lock()
	keyOK, secOK := strings.Contains(deployKeys["mon-site"], "grimpeur/donnees"), len(secrets) == 1
	mu.Unlock()
	if !auto.Auto || len(wfs) != 1 || !keyOK || !secOK {
		t.Fatalf("activation : %+v, workflow %v, clé %v, secret %v", auto, wfs, keyOK, secOK)
	}
	if b, _ := os.ReadFile(wfs[0]); !strings.Contains(string(b), bare) && !strings.Contains(string(b), "git@github.com:grimpeur/mon-site.git") {
		t.Errorf("workflow : %s", b)
	}
	if out, _ := exec.Command("git", "-C", dir, "log", "-1", "--format=%s").Output(); !strings.Contains(string(out), "Publication automatique") {
		t.Errorf("workflow non versionné : %s", out)
	}
	var pinfo struct{ Auto bool }
	histJSON(t, s, "GET", "/api/publish", "", &pinfo)
	if !pinfo.Auto {
		t.Error("publication automatique non signalée")
	}
	// envoi par une version plus récente que celle du jour de l'activation (ici un second topo du même dépôt aussi) :
	// GitHub doit construire avec elle, sans quoi il refuserait un format plus récent ; jamais avec une plus ancienne
	cur, _ := os.ReadFile(wfs[0])
	other := filepath.Join(filepath.Dir(wfs[0]), "topo-site-autre.yml")
	setRef := func(f, v string) {
		b := strings.ReplaceAll(strings.ReplaceAll(string(cur), "ref: main", "ref: "+v), "topo (main)", "topo ("+v+")")
		if err := os.WriteFile(f, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setRef(wfs[0], "v0.26.2")
	setRef(other, "v0.99.0")
	s.opts.Version = "v0.27.1"
	if _, err := s.syncData(context.Background(), func(string) {}); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[string]string{filepath.Base(wfs[0]): "v0.27.1", "topo-site-autre.yml": "v0.99.0"} {
		out, err := exec.Command("git", "-C", dataBare, "show", "main:.github/workflows/"+f).CombinedOutput()
		if err != nil || !strings.Contains(string(out), " ref: "+want+"\n") || !strings.Contains(string(out), "topo ("+want+")") {
			t.Errorf("%s : version %s attendue dans les données envoyées (%v)\n%s", f, want, err, out)
		}
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	histJSON(t, s, "POST", "/api/publish/auto", `{"enabled":false}`, &auto)
	mu.Lock()
	left := len(deployKeys) + len(secrets)
	mu.Unlock()
	if _, err := os.Stat(wfs[0]); auto.Auto || !os.IsNotExist(err) || left != 0 {
		t.Fatalf("arrêt : %+v, workflow %v, restes %d", auto, err, left)
	}

	st = state{}
	histJSON(t, s, "POST", "/api/github/logout", `{}`, &st)
	if st.Account != nil {
		t.Fatalf("déconnexion : %+v", st)
	}
	if _, err := os.Stat(store.Path); !os.IsNotExist(err) {
		t.Error("compte encore rangé")
	}
}

// Sans identifiant d'application, pas de routes GitHub ; avec celui de topo (défaut), routes présentes.
func TestGitHubDefault(t *testing.T) {
	t.Setenv("TOPO_GITHUB_CLIENT_ID", "")
	s, _ := newTestServer(t)
	var st struct{ Available bool }
	histJSON(t, s, "GET", "/api/github", "", &st)
	if !st.Available || GitHubClientID == "" {
		t.Fatal("connexion GitHub indisponible par défaut")
	}
}

// Sans identifiant d'application (ni en mode hébergé), pas de routes GitHub.
func TestGitHubUnavailable(t *testing.T) {
	t.Setenv("TOPO_GITHUB_CLIENT_ID", "")
	defer func(id string) { GitHubClientID = id }(GitHubClientID)
	GitHubClientID = ""
	s, _ := newTestServer(t)
	if w := do(s, "GET", "/api/github", nil, ""); w.Code != 404 {
		t.Fatalf("route GitHub sans application : %d", w.Code)
	}
	var info struct{ GitHub struct{ Available bool } }
	histJSON(t, s, "GET", "/api/publish", "", &info)
	if info.GitHub.Available {
		t.Error("GitHub annoncé disponible")
	}
}
