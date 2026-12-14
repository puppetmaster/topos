package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/nacl/box"
)

// fake : faux github.com et api.github.com (connexion par code, compte, dépôts, Pages).
type fake struct {
	mu    sync.Mutex
	polls int
	repos map[string]Repo
	pages map[string]string
}

func newFake(t *testing.T) (*fake, *Client) {
	f := &fake{repos: map[string]Repo{}, pages: map[string]string{}}
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("client_id") != "cid" || r.Form.Get("scope") != Scope {
			js(w, 200, map[string]string{"error": "bad"})
			return
		}
		js(w, 200, map[string]any{"device_code": "dev", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 1})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		switch {
		case r.Form.Get("device_code") == "refus":
			js(w, 200, map[string]string{"error": "access_denied"})
		case n == 1:
			js(w, 200, map[string]string{"error": "authorization_pending"})
		case n == 2:
			js(w, 200, map[string]string{"error": "slow_down"})
		default:
			js(w, 200, map[string]string{"access_token": "gho_secret"})
		}
	})
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer gho_secret" {
				js(w, 401, map[string]string{"message": "Bad credentials"})
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /user", auth(func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, User{Login: "Moi", Name: "Moi Même"})
	}))
	mux.HandleFunc("GET /repos/{o}/{n}", auth(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if rp, ok := f.repos[r.PathValue("o")+"/"+r.PathValue("n")]; ok {
			js(w, 200, rp)
			return
		}
		js(w, 404, map[string]string{"message": "Not Found"})
	}))
	mux.HandleFunc("POST /user/repos", auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name    string
			Private bool
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		defer f.mu.Unlock()
		if _, ok := f.repos["Moi/"+in.Name]; ok {
			js(w, 422, map[string]any{"message": "Repository creation failed.", "errors": []map[string]string{{"message": "name already exists on this account"}}})
			return
		}
		rp := Repo{Name: in.Name, FullName: "Moi/" + in.Name, Private: in.Private}
		rp.Owner.Login = "Moi"
		rp.Permissions.Push = true
		f.repos[rp.FullName] = rp
		js(w, 201, rp)
	}))
	mux.HandleFunc("GET /repos/{o}/{n}/pages", auth(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if u, ok := f.pages[r.PathValue("n")]; ok {
			js(w, 200, map[string]string{"html_url": u})
			return
		}
		js(w, 404, map[string]string{"message": "Not Found"})
	}))
	mux.HandleFunc("POST /repos/{o}/{n}/pages", auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Source struct{ Branch, Path string } }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Source.Branch != "gh-pages" || in.Source.Path != "/" {
			js(w, 422, map[string]string{"message": "bad source"})
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		u := "https://moi.github.io/" + r.PathValue("n") + "/"
		f.pages[r.PathValue("n")] = u
		js(w, 201, map[string]string{"html_url": u})
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, &Client{Web: srv.URL, API: srv.URL, HTTP: srv.Client()}
}

func TestDeviceFlow(t *testing.T) {
	_, c := newFake(t)
	ctx := context.Background()
	d, err := c.StartDevice(ctx, "cid")
	if err != nil || d.UserCode != "ABCD-1234" || d.Interval != 1 {
		t.Fatalf("StartDevice = %+v, %v", d, err)
	}
	if _, err := c.PollDevice(ctx, "cid", d.DeviceCode); !errors.Is(err, ErrPending) {
		t.Fatalf("1re attente : %v", err)
	}
	if _, err := c.PollDevice(ctx, "cid", d.DeviceCode); !errors.Is(err, ErrSlowDown) {
		t.Fatalf("2e attente : %v", err)
	}
	tok, err := c.PollDevice(ctx, "cid", d.DeviceCode)
	if err != nil || tok != "gho_secret" {
		t.Fatalf("jeton = %q, %v", tok, err)
	}
	if _, err := c.PollDevice(ctx, "cid", "refus"); !errors.Is(err, ErrDenied) {
		t.Fatalf("refus : %v", err)
	}
	if _, err := c.StartDevice(ctx, "autre"); err == nil {
		t.Fatal("application inconnue acceptée")
	}
	if u, err := c.User(ctx, tok); err != nil || u.Login != "Moi" {
		t.Fatalf("User = %+v, %v", u, err)
	}
	if _, err := c.User(ctx, "faux"); !errors.Is(err, ErrAuth) {
		t.Fatalf("mauvais jeton : %v", err)
	}
}

func TestReposAndPages(t *testing.T) {
	_, c := newFake(t)
	ctx := context.Background()
	if _, err := c.GetRepo(ctx, "gho_secret", "Moi", "site"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dépôt absent : %v", err)
	}
	if _, err := c.GetRepo(ctx, "gho_secret", "Moi", "../x"); err == nil {
		t.Fatal("nom de dépôt avec ../ accepté")
	}
	r, err := c.CreateRepo(ctx, "gho_secret", "", "site", "d", false)
	if err != nil || r.FullName != "Moi/site" || !r.Permissions.Push {
		t.Fatalf("CreateRepo = %+v, %v", r, err)
	}
	if _, err := c.CreateRepo(ctx, "gho_secret", "", "site", "d", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("doublon : %v", err)
	}
	if r, err := c.GetRepo(ctx, "gho_secret", "Moi", "site"); err != nil || r.Name != "site" {
		t.Fatalf("GetRepo = %+v, %v", r, err)
	}
	for range 2 { // active, puis déjà actif
		u, err := c.EnablePages(ctx, "gho_secret", "Moi", "site", "gh-pages")
		if err != nil || u != "https://moi.github.io/site/" {
			t.Fatalf("EnablePages = %q, %v", u, err)
		}
	}
}

func TestHelpers(t *testing.T) {
	for in, ok := range map[string]bool{
		"https://github.com/moi/site.git": true, "https://github.com/moi/site": true, "https://GitHub.com/moi/site/": true,
		"https://u:p@github.com/moi/site.git": false, "git@github.com:moi/site.git": false, "https://gitlab.com/moi/site.git": false,
		"https://github.com/moi/a/b": false, "http://github.com/moi/site": false,
	} {
		if o, n, got := RepoOf(in); got != ok || (ok && (o != "moi" || n != "site")) {
			t.Errorf("RepoOf(%q) = %q %q %v", in, o, n, got)
		}
	}
	env := GitEnv("tok")
	if len(env) != 3 || !strings.HasSuffix(env[2], base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))) || GitEnv("") != nil {
		t.Errorf("GitEnv = %v", env)
	}
}

func TestStore(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "topo", "github.json")}
	if a, err := s.Load(); a != nil || err != nil {
		t.Fatalf("sans compte : %v %v", a, err)
	}
	if err := s.Save(Account{Login: "moi", Token: "gho_x"}); err != nil {
		t.Fatal(err)
	}
	a, err := s.Load()
	if err != nil || a.Login != "moi" || a.Token != "gho_x" {
		t.Fatalf("Load = %+v, %v", a, err)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(s.Path)
		if st.Mode().Perm() != 0o600 {
			t.Errorf("droits du fichier : %v", st.Mode().Perm())
		}
		_ = os.Chmod(s.Path, 0o644)
		if _, err := s.Load(); err == nil {
			t.Error("fichier lisible par tous accepté")
		}
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Load(); a != nil {
		t.Error("compte non oublié")
	}
}

// Clés de déploiement (remplacées par titre) et secret d'Actions chiffré pour la clé
// publique du dépôt (relu ici avec la clé privée).
func TestDeployKeysAndSecrets(t *testing.T) {
	pub, priv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	keys := map[int64]string{}
	next := int64(1)
	secrets := map[string][]byte{}
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-OAuth-Scopes", "repo, workflow")
		js(w, 200, User{Login: "moi"})
	})
	mux.HandleFunc("GET /repos/moi/site/keys", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var out []map[string]any
		for id, title := range keys {
			out = append(out, map[string]any{"id": id, "title": title})
		}
		js(w, 200, out)
	})
	mux.HandleFunc("POST /repos/moi/site/keys", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title, Key string
			ReadOnly   bool `json:"read_only"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if !strings.HasPrefix(in.Key, "ssh-ed25519 ") || in.ReadOnly {
			js(w, 422, map[string]string{"message": "bad key"})
			return
		}
		mu.Lock()
		keys[next] = in.Title
		next++
		mu.Unlock()
		js(w, 201, map[string]any{})
	})
	mux.HandleFunc("DELETE /repos/moi/site/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		for id := range keys {
			if r.PathValue("id") == strconv.FormatInt(id, 10) {
				delete(keys, id)
			}
		}
		js(w, 204, nil)
	})
	mux.HandleFunc("GET /repos/moi/data/actions/secrets/public-key", func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, map[string]string{"key_id": "k1", "key": base64.StdEncoding.EncodeToString(pub[:])})
	})
	mux.HandleFunc("PUT /repos/moi/data/actions/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Value string `json:"encrypted_value"`
			KeyID string `json:"key_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		sealed, _ := base64.StdEncoding.DecodeString(in.Value)
		plain, ok := box.OpenAnonymous(nil, sealed, pub, priv)
		if !ok || in.KeyID != "k1" {
			js(w, 422, map[string]string{"message": "bad secret"})
			return
		}
		mu.Lock()
		secrets[r.PathValue("name")] = plain
		mu.Unlock()
		js(w, 201, nil)
	})
	mux.HandleFunc("DELETE /repos/moi/data/actions/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if _, ok := secrets[r.PathValue("name")]; !ok {
			js(w, 404, map[string]string{"message": "Not Found"})
			return
		}
		delete(secrets, r.PathValue("name"))
		js(w, 204, nil)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := &Client{Web: srv.URL, API: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()

	if sc, err := c.Scopes(ctx, "t"); err != nil || !HasScope(sc, "workflow") || !HasScope(sc, "repo") {
		t.Fatalf("Scopes = %v, %v", sc, err)
	}
	for range 2 { // la seconde remplace la première
		if err := c.AddDeployKey(ctx, "t", "moi", "site", "topo : x", "ssh-ed25519 AAAA topo", false); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 1 {
		t.Errorf("clés : %v", keys)
	}
	if err := c.DeleteDeployKey(ctx, "t", "moi", "site", "topo : x"); err != nil || len(keys) != 0 {
		t.Errorf("retrait de la clé : %v %v", err, keys)
	}
	if err := c.SetSecret(ctx, "t", "moi", "data", "TOPO_SITE_KEY_X", []byte("privé")); err != nil {
		t.Fatal(err)
	}
	if string(secrets["TOPO_SITE_KEY_X"]) != "privé" {
		t.Errorf("secret déchiffré : %q", secrets["TOPO_SITE_KEY_X"])
	}
	if err := c.SetSecret(ctx, "t", "moi", "data", "bad-name", nil); err == nil {
		t.Error("nom de secret invalide accepté")
	}
	for range 2 { // absent la seconde fois : sans erreur
		if err := c.DeleteSecret(ctx, "t", "moi", "data", "TOPO_SITE_KEY_X"); err != nil {
			t.Fatal(err)
		}
	}
}
