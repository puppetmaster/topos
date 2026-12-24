package hosting_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

const base = "topos.test"

type client struct {
	t      *testing.T
	h      http.Handler
	cookie string
}

func (c *client) do(method, host, path string, form url.Values) *httptest.ResponseRecorder {
	c.t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, "https://"+host+path, body)
	r.Host = host
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if method == "POST" {
		r.Header.Set("Origin", "https://"+host)
	}
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: hosting.SessionCookie, Value: c.cookie})
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == hosting.SessionCookie {
			if ck.Domain != base {
				c.t.Errorf("cookie de session : domaine %q (attendu %q)", ck.Domain, base)
			}
			if !ck.HttpOnly || !ck.Secure {
				c.t.Error("cookie de session sans HttpOnly ou Secure")
			}
			c.cookie = ck.Value
			if ck.MaxAge < 0 {
				c.cookie = ""
			}
		}
	}
	return w
}

func TestService(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	slug := fmt.Sprintf("club%d", time.Now().UnixNano()%1e9)
	if err := pgstore.CreateWorkspace(ctx, pool, slug, "Club d'essai"); err != nil {
		t.Fatal(err)
	}
	st, err := pgstore.Open(ctx, pool, slug, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mirror.Seed(ctx, st, filepath.Join("..", "..", "examples", "demo")); err != nil {
		t.Fatal(err)
	}
	a := auth.New(pool)
	ownerMail := slug + "-anne@exemple.org"
	owner, err := a.CreateUser(ctx, ownerMail, "Anne", false)
	if err != nil {
		t.Fatal(err)
	}
	rt, _ := a.ResetToken(ctx, owner.ID)
	if _, _, err := a.ResetPassword(ctx, rt, "mot-de-passe-d-anne"); err != nil {
		t.Fatal(err)
	}
	if err := a.Grant(ctx, mustWS(t, a, slug), owner.ID, auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}, ""); err != nil {
		t.Fatal(err)
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ws, pages := slug+"."+base, slug+"--pages."+base

	anon := &client{t: t, h: h}
	// sans session : vers la connexion, avec retour
	w := anon.do("GET", ws, "/edit", nil)
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "https://"+base+"/connexion?suite=") {
		t.Fatalf("sans session : %d %s", w.Code, w.Header().Get("Location"))
	}
	if w := anon.do("GET", ws, "/api/workspace", nil); w.Code != 401 {
		t.Errorf("API sans session : %d", w.Code)
	}
	if w := anon.do("GET", pages, "/", nil); w.Code != 303 {
		t.Errorf("aperçu sans session : %d", w.Code)
	}
	if w := anon.do("GET", "ailleurs.example", "/", nil); w.Code != 404 {
		t.Errorf("hôte inconnu : %d", w.Code)
	}
	for _, lo := range []string{"localhost:8080", "127.0.0.1:8080", "[::1]:8080"} {
		if w := anon.do("GET", lo, "/edit?x=1", nil); w.Code != 302 || w.Header().Get("Location") != "https://"+base+"/edit?x=1" {
			t.Errorf("%s : %d %s", lo, w.Code, w.Header().Get("Location"))
		}
	}
	if w := anon.do("POST", "localhost:8080", "/", url.Values{}); w.Code != 404 {
		t.Errorf("POST localhost : %d", w.Code)
	}
	if w := anon.do("GET", "x."+slug+"."+base, "/", nil); w.Code != 404 {
		t.Errorf("sous-sous-domaine : %d", w.Code)
	}

	// connexion
	if w := anon.do("POST", base, "/connexion", url.Values{"email": {ownerMail}, "password": {"mauvais-mot-de-passe"}}); w.Code != 401 || anon.cookie != "" {
		t.Errorf("mauvais mot de passe : %d", w.Code)
	}
	ann := &client{t: t, h: h}
	w = ann.do("POST", base, "/connexion", url.Values{"email": {ownerMail}, "password": {"mot-de-passe-d-anne"}, "suite": {"https://" + ws + "/edit"}})
	if w.Code != 303 || w.Header().Get("Location") != "https://"+ws+"/edit" || ann.cookie == "" {
		t.Fatalf("connexion : %d %s", w.Code, w.Header().Get("Location"))
	}
	// retour hors du service refusé
	w = (&client{t: t, h: h}).do("POST", base, "/connexion", url.Values{"email": {ownerMail}, "password": {"mot-de-passe-d-anne"}, "suite": {"https://evil.example/"}})
	if loc := w.Header().Get("Location"); loc != "https://"+base+"/" {
		t.Errorf("retour hors du service : %s", loc)
	}
	// connexion d'une autre origine refusée
	r := httptest.NewRequest("POST", "https://"+base+"/connexion", strings.NewReader("email=x&password=y"))
	r.Host = base
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != 403 {
		t.Errorf("POST d'une autre origine : %d", rw.Code)
	}

	// éditeur de l'espace
	if w := ann.do("GET", ws, "/edit", nil); w.Code != 200 {
		t.Fatalf("éditeur : %d %s", w.Code, w.Body)
	}
	if w := ann.do("GET", ws, "/api/workspace", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"previewOrigin":"https://`+pages+`"`) {
		t.Errorf("espace : %d %s", w.Code, w.Body)
	}
	if w := ann.do("GET", base, "/", nil); w.Code != 200 ||
		!strings.Contains(w.Body.String(), `class="workspace-grid"`) ||
		!strings.Contains(w.Body.String(), "Votre accès") ||
		!strings.Contains(w.Body.String(), "propriétaire") ||
		!strings.Contains(w.Body.String(), "Gérer les membres") {
		t.Errorf("accueil et accès à l'espace : %d %s", w.Code, w.Body)
	}

	// membres : invitation d'un lecteur (sans e-mail : lien affiché)
	if w := ann.do("GET", ws, "/_membres", nil); w.Code != 200 || !strings.Contains(w.Body.String(), ownerMail) {
		t.Fatalf("membres : %d", w.Code)
	}
	guestMail := slug + "-bruno@exemple.org"
	w = ann.do("POST", ws, "/_membres/inviter", url.Values{"email": {guestMail}, "role": {"viewer"}, "kind": {"workspace"}})
	m := regexp.MustCompile(`/invitation\?t=([A-Za-z0-9_-]+)`).FindStringSubmatch(w.Body.String())
	if w.Code != 200 || m == nil {
		t.Fatalf("invitation : %d %s", w.Code, w.Body)
	}
	bruno := &client{t: t, h: h}
	if w := bruno.do("GET", base, "/invitation?t="+m[1], nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Créer mon compte") {
		t.Fatalf("page d'invitation : %d", w.Code)
	}
	w = bruno.do("POST", base, "/invitation", url.Values{"t": {m[1]}, "name": {"Bruno"}, "password": {"mot-de-passe-de-bruno"}})
	if w.Code != 303 || bruno.cookie == "" {
		t.Fatalf("acceptation : %d %s", w.Code, w.Body)
	}

	// lecteur : lit, n'écrit pas, ne gère pas les membres
	if w := bruno.do("GET", ws, "/api/workspace", nil); w.Code != 200 {
		t.Errorf("lecteur, lecture : %d", w.Code)
	}
	jr := httptest.NewRequest("POST", "https://"+ws+"/api/site/demo/sectors", strings.NewReader(`{"name":"Interdit"}`))
	jr.Host = ws
	jr.Header.Set("Origin", "https://"+ws)
	jr.Header.Set("Content-Type", "application/json")
	jr.AddCookie(&http.Cookie{Name: hosting.SessionCookie, Value: bruno.cookie})
	jw := httptest.NewRecorder()
	h.ServeHTTP(jw, jr)
	if jw.Code != 403 {
		t.Errorf("lecteur, écriture : %d %s", jw.Code, jw.Body)
	}
	if w := bruno.do("POST", ws, "/_membres/inviter", url.Values{"email": {"x@exemple.org"}, "role": {"viewer"}, "kind": {"workspace"}}); w.Code != 403 {
		t.Errorf("lecteur, invitation : %d", w.Code)
	}
	// aperçu : servi (page web, ou « construction en cours » à la première visite)
	if w := bruno.do("GET", pages, "/", nil); w.Code != 200 && (w.Code != 503 || !strings.Contains(w.Body.String(), "Construction")) {
		t.Errorf("lecteur, aperçu : %d %s", w.Code, w.Body)
	}
	// propriétaire : écrit
	jr = httptest.NewRequest("POST", "https://"+ws+"/api/site/demo/sectors", strings.NewReader(`{"name":"Permis"}`))
	jr.Host = ws
	jr.Header.Set("Origin", "https://"+ws)
	jr.Header.Set("Content-Type", "application/json")
	jr.AddCookie(&http.Cookie{Name: hosting.SessionCookie, Value: ann.cookie})
	jw = httptest.NewRecorder()
	h.ServeHTTP(jw, jr)
	if jw.Code != 200 {
		t.Errorf("propriétaire, écriture : %d %s", jw.Code, jw.Body)
	}
	if _, _, err := st.Read(ctx, "sites/demo/sectors/03-permis.yaml"); err != nil {
		t.Errorf("secteur absent de la base : %v", err)
	}

	// compte sans rôle dans l'espace
	other, _ := a.CreateUser(ctx, slug+"-chloe@exemple.org", "Chloé", false)
	rt, _ = a.ResetToken(ctx, other.ID)
	tok, _, _ := a.ResetPassword(ctx, rt, "mot-de-passe-de-chloe")
	if w := (&client{t: t, h: h, cookie: tok}).do("GET", base, "/", nil); w.Code != 200 ||
		!strings.Contains(w.Body.String(), "Aucun espace pour le moment") ||
		!strings.Contains(w.Body.String(), "Demandez à un membre") {
		t.Errorf("accueil sans espace : %d %s", w.Code, w.Body)
	}
	if w := (&client{t: t, h: h, cookie: tok}).do("GET", ws, "/edit", nil); w.Code != 403 {
		t.Errorf("non-membre : %d", w.Code)
	}

	// déconnexion
	if w := bruno.do("POST", base, "/deconnexion", url.Values{}); w.Code != 303 || bruno.cookie != "" {
		t.Errorf("déconnexion : %d", w.Code)
	}
}

func mustWS(t *testing.T, a *auth.Service, slug string) string {
	t.Helper()
	id, _, err := a.WorkspaceID(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Connexion : échecs bornés par compte puis par adresse IP (fenêtre glissante) ; une fois
// bloqué, même le bon mot de passe attend (aucun calcul argon2id).
func TestLoginLimit(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	a := auth.New(pool)
	mail := fmt.Sprintf("limite%d@exemple.org", time.Now().UnixNano()%1e9)
	u, err := a.CreateUser(ctx, mail, "Lim", false)
	if err != nil {
		t.Fatal(err)
	}
	rt, _ := a.ResetToken(ctx, u.ID)
	if _, _, err := a.ResetPassword(ctx, rt, "mot-de-passe-solide"); err != nil {
		t.Fatal(err)
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	login := func(ip, email, pw string) int {
		r := httptest.NewRequest("POST", "https://"+base+"/connexion", strings.NewReader(url.Values{"email": {email}, "password": {pw}}.Encode()))
		r.Host = base
		r.RemoteAddr = "10.0.0.2:4000" // le frontal, sur le réseau privé
		r.Header.Set("X-Forwarded-For", ip)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://"+base)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	// par compte : 10 échecs depuis 10 adresses, puis bloqué même avec le bon mot de passe
	for i := range 10 {
		if c := login(fmt.Sprintf("203.0.113.%d", i+1), mail, "mauvais-mot-de-passe"); c != 401 {
			t.Fatalf("échec %d : %d", i, c)
		}
	}
	if c := login("198.51.100.7", strings.ToUpper(mail), "mot-de-passe-solide"); c != http.StatusTooManyRequests {
		t.Errorf("compte bloqué : %d", c)
	}
	// par adresse IP : 30 échecs sur des comptes différents, puis la 31e tentative attend
	for i := range 30 {
		if c := login("198.51.100.9", fmt.Sprintf("x%d-%s", i, mail), "mauvais-mot-de-passe"); c != 401 {
			t.Fatalf("échec IP %d : %d", i, c)
		}
	}
	if c := login("198.51.100.9", "autre-"+mail, "mauvais-mot-de-passe"); c != http.StatusTooManyRequests {
		t.Errorf("adresse bloquée : %d", c)
	}
	if c := login("198.51.100.10", "autre-"+mail, "mauvais-mot-de-passe"); c != 401 {
		t.Errorf("autre adresse : %d", c)
	}
}

type fakeMailer struct{ n atomic.Int64 }

func (m *fakeMailer) Send(context.Context, string, string, string) error { m.n.Add(1); return nil }

func TestForgotRateLimited(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	mm := &fakeMailer{}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir(), Mailer: mm})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	email := fmt.Sprintf("oubli%d@exemple.org", time.Now().UnixNano()%1e9)
	if _, err := auth.New(pool).CreateUser(ctx, email, "Oubli", false); err != nil {
		t.Fatal(err)
	}
	post := func(ip, addr string) int {
		r := httptest.NewRequest("POST", "https://"+base+"/mot-de-passe-oublie", strings.NewReader(url.Values{"email": {addr}}.Encode()))
		r.Host = base
		r.RemoteAddr = ip + ":4000"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://"+base)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	// par adresse e-mail : réponse identique, mais au plus 3 envois
	for i := 0; i < 6; i++ {
		if c := post(fmt.Sprintf("203.0.113.%d", i+1), email); c != 200 {
			t.Fatalf("demande %d : %d", i, c)
		}
	}
	time.Sleep(200 * time.Millisecond) // envoi en arrière-plan
	if n := mm.n.Load(); n != 3 {
		t.Fatalf("%d e-mails envoyés (attendu 3)", n)
	}
	// par adresse IP : 429 après 10 demandes
	got429 := false
	for i := 0; i < 15; i++ {
		if post("198.51.100.9", fmt.Sprintf("x%d@exemple.org", i)) == http.StatusTooManyRequests {
			got429 = true
		}
	}
	if !got429 {
		t.Fatal("aucun 429 après une rafale depuis la même adresse")
	}
}
