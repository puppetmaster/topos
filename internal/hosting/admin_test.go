package hosting_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Administration du service : création d'un espace (avec invitation de son
// propriétaire), quota, désactivation d'un compte ; santé et métriques.
func TestAdmin(t *testing.T) {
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
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir(), MetricsToken: "jeton-metriques"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a := h.Auth()
	n := time.Now().UnixNano() % 1e9
	admin, _ := a.CreateUser(ctx, fmt.Sprintf("adm%d@exemple.org", n), "Ada", true)
	rt, _ := a.ResetToken(ctx, admin.ID)
	tok, _, _ := a.ResetPassword(ctx, rt, "mot-de-passe-d-ada")
	plain, _ := a.CreateUser(ctx, fmt.Sprintf("usr%d@exemple.org", n), "Ugo", false)
	rt, _ = a.ResetToken(ctx, plain.ID)
	utok, _, _ := a.ResetPassword(ctx, rt, "mot-de-passe-d-ugo")

	ada := &client{t: t, h: h, cookie: tok}
	ugo := &client{t: t, h: h, cookie: utok}
	if w := ugo.do("GET", base, "/admin", nil); w.Code != 403 {
		t.Errorf("non-administrateur : %d", w.Code)
	}
	if w := ada.do("GET", base, "/admin", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Créer un espace") {
		t.Fatalf("administration : %d", w.Code)
	}
	// nouvel espace, propriétaire sans compte : invitation affichée
	slug := fmt.Sprintf("adm%d", n)
	w := ada.do("POST", base, "/admin/espace", url.Values{"name": {"Club « test »"}, "slug": {slug}, "owner": {fmt.Sprintf("prop%d@exemple.org", n)}})
	if w.Code != 200 || !regexp.MustCompile(`/invitation\?t=`).MatchString(w.Body.String()) {
		t.Fatalf("création d'espace : %d %s", w.Code, w.Body)
	}
	// propriétaire avec compte existant : invitation aussi, aucun rôle avant acceptation
	// (le compte a pu être créé par un tiers qui tenait un lien d'invitation)
	slug2 := fmt.Sprintf("adb%d", n)
	w = ada.do("POST", base, "/admin/espace", url.Values{"name": {"Club 2"}, "slug": {slug2}, "owner": {plain.Email}})
	m := regexp.MustCompile(`/invitation\?t=([A-Za-z0-9_-]+)`).FindStringSubmatch(w.Body.String())
	if w.Code != 200 || m == nil {
		t.Fatalf("espace pour un compte existant : %d %s", w.Code, w.Body)
	}
	if w := ugo.do("GET", slug2+"."+base, "/api/workspace", nil); w.Code != 403 {
		t.Errorf("rôle donné sans acceptation : %d", w.Code)
	}
	if _, _, err := a.Accept(ctx, m[1], nil, "Intrus", "mot-de-passe-intrus"); !errors.Is(err, auth.ErrWrongAccount) {
		t.Errorf("acceptation sans le compte : %v", err)
	}
	if _, _, err := a.Accept(ctx, m[1], &plain, "", ""); err != nil {
		t.Fatalf("acceptation : %v", err)
	}
	if w := ugo.do("GET", slug2+"."+base, "/api/workspace", nil); w.Code != 200 {
		t.Errorf("après acceptation : %d", w.Code)
	}
	if w := ada.do("POST", base, "/admin/espace", url.Values{"name": {"X"}, "slug": {"bad--slug"}, "owner": {"x@exemple.org"}}); w.Code != 400 {
		t.Errorf("nom réservé : %d", w.Code)
	}
	// l'espace s'ouvre (topo vide) pour l'administrateur du service
	if w := ada.do("GET", slug+"."+base, "/api/workspace", nil); w.Code != 200 {
		t.Errorf("espace créé : %d %s", w.Code, w.Body)
	}
	// quota
	if w := ada.do("POST", base, "/admin/quota", url.Values{"slug": {slug}, "quota": {"50"}}); w.Code != 200 {
		t.Errorf("quota : %d", w.Code)
	}
	id, _, _ := a.WorkspaceID(ctx, slug)
	if _, q, _ := pgstore.Usage(ctx, pool, id); q != 50<<20 {
		t.Errorf("quota enregistré : %d", q)
	}
	if w := ada.do("POST", base, "/admin/quota", url.Values{"slug": {slug}, "quota": {"0"}}); w.Code != 400 {
		t.Errorf("quota nul : %d", w.Code)
	}
	// désactivation : la session d'Ugo est fermée
	if w := ada.do("POST", base, "/admin/compte", url.Values{"user": {plain.ID}, "disable": {"1"}}); w.Code != 200 {
		t.Fatalf("désactivation : %d", w.Code)
	}
	if w := ugo.do("GET", base, "/", nil); w.Code != 303 {
		t.Errorf("compte désactivé encore connecté : %d", w.Code)
	}
	if w := ada.do("POST", base, "/admin/compte", url.Values{"user": {admin.ID}, "disable": {"1"}}); w.Code != 400 {
		t.Errorf("se désactiver soi-même : %d", w.Code)
	}

	// santé, métriques
	for _, host := range []string{base, "localhost:8080"} { // le contrôle du conteneur passe par localhost
		if w := (&client{t: t, h: h}).do("GET", host, "/sante", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Errorf("santé (%s) : %d %s", host, w.Code, w.Body)
		}
	}
	get := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+base+"/metrics", nil)
		r.Host = base
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := get(""); w.Code != 404 {
		t.Errorf("métriques sans jeton : %d", w.Code)
	}
	if w := get("Bearer mauvais"); w.Code != 404 {
		t.Errorf("métriques, mauvais jeton : %d", w.Code)
	}
	w = get("Bearer jeton-metriques")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "topo_workspaces ") || !strings.Contains(w.Body.String(), `topo_publications{state="done"}`) {
		t.Errorf("métriques : %d %s", w.Code, w.Body)
	}
	_ = http.StatusOK
}
