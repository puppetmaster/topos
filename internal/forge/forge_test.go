package forge

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodeberg(t *testing.T) {
	f := NewForgejo("https://codeberg.org/", nil)
	if f.Name() != "Codeberg" || f.PagesBranch() != "pages" {
		t.Fatalf("Codeberg : %s %q", f.Name(), f.PagesBranch())
	}
	if u := f.PagesURL("Moi", "mon-topo"); u != "https://moi.codeberg.page/mon-topo/" {
		t.Errorf("adresse du site : %s", u)
	}
	if u := f.PagesURL("moi", "pages"); u != "https://moi.codeberg.page/" {
		t.Errorf("site du compte : %s", u)
	}
	if r := f.Remote("moi", "d"); r != "https://codeberg.org/moi/d.git" {
		t.Errorf("adresse git : %s", r)
	}
	for remote, ok := range map[string]bool{
		"https://codeberg.org/moi/d.git": true, "https://codeberg.org/moi/d": true,
		"https://github.com/moi/d.git": false, "https://x@codeberg.org/moi/d.git": false, "https://codeberg.org/a/b/c.git": false,
	} {
		if _, _, got := f.RepoOf(remote); got != ok {
			t.Errorf("RepoOf(%s) = %v", remote, got)
		}
	}
	env := f.GitEnv(Account{Login: "moi", Token: "jeton"})
	want := "AUTHORIZATION: basic " + base64.StdEncoding.EncodeToString([]byte("moi:jeton"))
	if len(env) != 3 || env[1] != "GIT_CONFIG_KEY_0=http.https://codeberg.org/.extraheader" || env[2] != "GIT_CONFIG_VALUE_0="+want {
		t.Errorf("accès de git : %v", env)
	}
	// une autre instance : pas de site
	o := NewForgejo("https://git.exemple.org/forge", nil)
	if o.Name() != "git.exemple.org" || o.PagesBranch() != "" || o.PagesURL("a", "b") != "" {
		t.Errorf("instance : %s %q", o.Name(), o.PagesBranch())
	}
	if _, _, ok := o.RepoOf("https://git.exemple.org/forge/a/b.git"); !ok {
		t.Error("instance sous un chemin : dépôt non reconnu")
	}
	if _, err := o.EnablePages(context.Background(), "", "a", "b", "pages"); err == nil {
		t.Error("site activé sur une instance sans site")
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{"codeberg.org": "https://codeberg.org", " https://git.x.org/f/ ": "https://git.x.org/f", "http://localhost:3000": "http://localhost:3000", "http://127.0.0.1:3000/f": "http://127.0.0.1:3000/f", "http://[::1]:3000": "http://[::1]:3000"} {
		if got, err := NormalizeURL(in); err != nil || got != want {
			t.Errorf("%q : %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://x.org", "https://u:p@x.org", "https://x.org/?a=1", "http://git.x.org", "http://192.168.1.2:3000", "http://localhost.evil.org"} {
		if _, err := NormalizeURL(in); err == nil {
			t.Errorf("%q accepté", in)
		}
	}
}

// API de Forgejo : instance reconnue, compte, dépôt lu et créé, jeton refusé.
func TestForgejoAPI(t *testing.T) {
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	auth := func(r *http.Request) bool { return r.Header.Get("Authorization") == "token bon" }
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		js(w, 200, map[string]string{"version": "11.0.0+gitea-1.22.0"})
	})
	mux.HandleFunc("GET /api/v1/user", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			js(w, 401, map[string]string{"message": "token is required"})
			return
		}
		js(w, 200, map[string]string{"login": "moi", "full_name": "Moi"})
	})
	mux.HandleFunc("GET /api/v1/repos/moi/{n}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("n") != "existe" {
			js(w, 404, map[string]string{"message": "not found"})
			return
		}
		js(w, 200, map[string]any{"name": "existe", "private": true, "owner": map[string]string{"login": "moi"}, "permissions": map[string]bool{"push": true}})
	})
	mux.HandleFunc("GET /api/v1/user/repos", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			js(w, 200, []any{})
			return
		}
		js(w, 200, []any{map[string]any{"name": "existe", "private": true, "owner": map[string]string{"login": "moi"}, "permissions": map[string]bool{"push": true}}})
	})
	var created struct {
		Name    string
		Private bool
	}
	mux.HandleFunc("POST /api/v1/user/repos", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "token lecture" { // jeton valable, user en lecture seule
			js(w, 403, map[string]string{"message": "token does not have at least one of required scope(s), required=[write:user], token scope=read:user,write:repository"})
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&created)
		js(w, 201, map[string]any{"name": created.Name, "private": created.Private, "owner": map[string]string{"login": "moi"}, "permissions": map[string]bool{"push": true}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := context.Background()
	f := NewForgejo(srv.URL, srv.Client())
	if err := Check(ctx, f); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, NewForgejo(srv.URL+"/rien", srv.Client())); err == nil || !strings.Contains(err.Error(), "Forgejo") {
		t.Errorf("instance inconnue : %v", err)
	}
	if _, err := f.User(ctx, "mauvais"); !errors.Is(err, ErrAuth) || strings.Contains(err.Error(), "GitHub") {
		t.Errorf("jeton refusé : %v", err)
	}
	var se *ScopeError
	if _, err := f.CreateRepo(ctx, "lecture", "", "neuf", "d", true); !errors.As(err, &se) || errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "write:user") {
		t.Errorf("jeton sans droit d'écriture : %v", err)
	}
	u, err := f.User(ctx, "bon")
	if err != nil || u.Login != "moi" || u.Name != "Moi" {
		t.Fatalf("compte : %+v %v", u, err)
	}
	if r, err := f.GetRepo(ctx, "bon", "moi", "existe"); err != nil || !r.Private || !r.CanPush || r.FullName() != "moi/existe" {
		t.Errorf("dépôt : %+v %v", r, err)
	}
	if rs, err := f.ListRepos(ctx, "bon"); err != nil || len(rs) != 1 || rs[0].FullName() != "moi/existe" || !rs[0].CanPush {
		t.Errorf("liste des dépôts : %+v %v", rs, err)
	}
	if _, err := f.GetRepo(ctx, "bon", "moi", "absent"); !errors.Is(err, ErrNotFound) {
		t.Errorf("dépôt absent : %v", err)
	}
	if r, err := f.CreateRepo(ctx, "bon", "", "neuf", "d", true); err != nil || r.Name != "neuf" || !created.Private {
		t.Errorf("création : %+v %v", r, err)
	}
}

// Envoi du site à git-pages : PUT d'une archive tar.gz (fichiers du site, sous-dossiers, fichiers
// extra à la racine, aucun lien) avec le jeton en Forge-Authorization ; un refus est une erreur.
func TestUploadPages(t *testing.T) {
	dir := t.TempDir()
	for n, b := range map[string]string{"index.html": "accueil", "secteurs/a.html": "a", "topo-publication.txt": "ancien"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "lien")); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var auth, ctype, path string
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, ctype, path = r.Header.Get("Forge-Authorization"), r.Header.Get("Content-Type"), r.URL.Path
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			if h.Typeflag == tar.TypeReg {
				b, _ := io.ReadAll(tr)
				got[h.Name] = string(b)
			}
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "unauthorized\n- détail")
	}))
	defer srv.Close()
	f := NewForgejo("https://codeberg.org", srv.Client()).(forgejo)
	f.pagesURL = func(o, n string) string { return srv.URL + "/" + n + "/" }
	ctx := context.Background()
	if err := f.UploadPages(ctx, "jeton", "moi", "site", dir, map[string][]byte{"topo-publication.txt": []byte("nouveau")}); err != nil {
		t.Fatal(err)
	}
	if auth != "token jeton" || ctype != "application/x-tar+gzip" || path != "/site/" {
		t.Errorf("requête : %q %q %q", auth, ctype, path)
	}
	want := map[string]string{"index.html": "accueil", "secteurs/a.html": "a", "topo-publication.txt": "nouveau"}
	if len(got) != len(want) {
		t.Errorf("archive : %v", got)
	}
	for n, b := range want {
		if got[n] != b {
			t.Errorf("%s = %q, attendu %q", n, got[n], b)
		}
	}
	status = 401
	if err := f.UploadPages(ctx, "jeton", "moi", "site", dir, nil); !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "unauthorized") {
		t.Errorf("refus : %v", err)
	}
}
