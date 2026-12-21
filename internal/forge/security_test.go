package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Redirection de git-pages vers un autre hôte : le jeton (Forge-Authorization) n'y part
// pas ; sur le même hôte, il reste.
func TestUploadPagesRedirectDropsToken(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var other, same string
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other = "vu:" + r.Header.Get("Forge-Authorization")
	}))
	defer otherSrv.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		switch r.URL.Path {
		case "/ailleurs/":
			http.Redirect(w, r, otherSrv.URL+"/vol", http.StatusFound)
		case "/ici/":
			http.Redirect(w, r, "/fin", http.StatusFound)
		case "/fin":
			same = r.Header.Get("Forge-Authorization")
		}
	}))
	defer srv.Close()
	f := NewForgejo("https://codeberg.org", srv.Client()).(forgejo)
	f.pagesURL = func(o, n string) string { return srv.URL + "/" + n + "/" }
	ctx := context.Background()
	if err := f.UploadPages(ctx, "jeton", "moi", "ailleurs", dir, nil); err != nil {
		t.Fatal(err)
	}
	if other != "vu:" {
		t.Errorf("jeton envoyé à l'autre hôte : %q", other)
	}
	if err := f.UploadPages(ctx, "jeton", "moi", "ici", dir, nil); err != nil {
		t.Fatal(err)
	}
	if same != "token jeton" {
		t.Errorf("même hôte : %q", same)
	}
}

// Instance en http (hors machine locale) : aucun jeton envoyé, ni à l'API ni à git.
func TestCleartextInstanceNoToken(t *testing.T) {
	f := NewForgejo("http://git.exemple.org", nil)
	if env := f.GitEnv(Account{Token: "jeton", Login: "moi"}); env != nil {
		t.Errorf("GitEnv : %v", env)
	}
	if _, err := f.User(context.Background(), "jeton"); !errors.Is(err, errCleartext) {
		t.Errorf("User : %v", err)
	}
	if _, err := f.(forgejo).RefreshToken(context.Background(), "cid", "r"); !errors.Is(err, errCleartext) {
		t.Errorf("RefreshToken : %v", err)
	}
	if env := NewForgejo("http://127.0.0.1:3000", nil).GitEnv(Account{Token: "jeton"}); env == nil {
		t.Error("instance locale : accès git attendu")
	}
}
