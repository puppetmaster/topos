package hosting_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Publier depuis l'éditeur : la tâche passe par River, le site est servi sur
// base/<espace>/<topo>/ et sur un domaine propre.
func TestPublish(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := hosting.MigrateJobs(ctx, hosting.Config{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	slug := fmt.Sprintf("pub%d", time.Now().UnixNano()%1e9)
	if err := pgstore.CreateWorkspace(ctx, pool, slug, "Club"); err != nil {
		t.Fatal(err)
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	st, err := pgstore.Open(ctx, pool, slug, pgstore.NewBlobs(pool))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mirror.Seed(ctx, st, filepath.Join("..", "..", "examples", "demo")); err != nil {
		t.Fatal(err)
	}
	a := h.Auth()
	mail := slug + "-pub@exemple.org"
	u, _ := a.CreateUser(ctx, mail, "Paul", false)
	rt, _ := a.ResetToken(ctx, u.ID)
	tok, _, err := a.ResetPassword(ctx, rt, "mot-de-passe-de-paul")
	if err != nil {
		t.Fatal(err)
	}
	wsID, _, _ := a.WorkspaceID(ctx, slug)
	if err := a.Grant(ctx, wsID, u.ID, auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.StartJobs(ctx, 1); err != nil {
		t.Fatal(err)
	}
	ws := slug + "." + base
	api := func(method, body string) (int, map[string]any) {
		r := httptest.NewRequest(method, "https://"+ws+"/api/publish", strings.NewReader(body))
		r.Host = ws
		r.AddCookie(&http.Cookie{Name: hosting.SessionCookie, Value: tok})
		if method == "POST" {
			r.Header.Set("Origin", "https://"+ws)
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	code, m := api("POST", `{"pdf":false}`)
	if code != 200 {
		t.Fatalf("publier : %d %v", code, m)
	}
	hosted, _ := m["hosted"].(map[string]any)
	siteURL, _ := hosted["url"].(string)
	if !strings.HasPrefix(siteURL, "https://"+base+"/"+slug+"/") {
		t.Fatalf("adresse du site : %q", siteURL)
	}
	if code, _ := api("POST", `{"pdf":false}`); code != 409 && code != 200 {
		t.Errorf("deuxième demande : %d", code)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		_, m = api("GET", "")
		hosted, _ = m["hosted"].(map[string]any)
		if s := hosted["state"]; s == "done" || s == "error" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if hosted["state"] != "done" || hosted["files"].(float64) < 5 {
		t.Fatalf("publication : %v", hosted)
	}

	get := func(host, path string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+host+path, nil)
		r.Host = host
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	u2, _ := url.Parse(siteURL)
	w := get(base, u2.Path, nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Body.String(), `content="default-src 'self'`) {
		t.Fatalf("site publié : %d %v", w.Code, w.Header())
	}
	// hôte de base (même origine que les comptes) : bac à sable, polices lisibles depuis l'origine opaque
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Errorf("site sur l'hôte de base sans bac à sable : %q", csp)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("CORS des fichiers en bac à sable : %v", w.Header())
	}
	if w := get(base, strings.TrimSuffix(u2.Path, "/"), nil); w.Code != 301 {
		t.Errorf("sans barre finale : %d", w.Code)
	}
	if w2 := get(base, u2.Path, map[string]string{"If-None-Match": w.Header().Get("ETag")}); w2.Code != 304 {
		t.Errorf("ETag : %d", w2.Code)
	}
	if w := get(base, u2.Path+"absent.html", nil); w.Code != 404 {
		t.Errorf("fichier absent : %d", w.Code)
	}
	// domaine propre : à la racine, sans bac à sable
	topo := strings.Trim(strings.TrimPrefix(u2.Path, "/"+slug), "/")
	dom := slug + ".club.test"
	if err := h.AddDomain(ctx, dom, slug, topo); err != nil {
		t.Fatal(err)
	}
	if w := get(dom, "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "<html") || strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("domaine propre : %d %v", w.Code, w.Header())
	}
	// TLS à la demande (Caddy)
	// Caddy appelle par l'adresse interne du service (Host : 127.0.0.1:8080, host:8080)
	for _, via := range []string{base, "127.0.0.1:8080", "host:8080"} {
		for d, want := range map[string]int{dom: 200, ws: 200, slug + "--pages." + base: 200, base: 200, "evil.test": 404, "inconnu." + base: 404} {
			if w := get(via, "/tls/permis?domain="+d, nil); w.Code != want {
				t.Errorf("TLS %s par %s : %d (attendu %d)", d, via, w.Code, want)
			}
		}
	}
}
