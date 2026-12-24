package editor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeAuthz : rôles d'essai lus dans l'en-tête X-Role (viewer, editor, editor-site:<s>, admin).
type fakeAuthz struct {
	mu  sync.Mutex
	got []Access
}

func (f *fakeAuthz) Allow(r *http.Request, a Access) bool {
	f.mu.Lock()
	f.got = append(f.got, a)
	f.mu.Unlock()
	role := r.Header.Get("X-Role")
	switch {
	case role == "admin":
		return true
	case role == "editor":
		return a.Action <= ActEdit
	case strings.HasPrefix(role, "editor-topo:"): // comme auth.Allow : un site partagé exige un droit sur le site
		return a.Action == ActRead || (a.Action == ActEdit && a.Topo == strings.TrimPrefix(role, "editor-topo:") && !a.Shared)
	case strings.HasPrefix(role, "editor-site:"):
		return a.Action == ActRead || (a.Action == ActEdit && a.Site == strings.TrimPrefix(role, "editor-site:"))
	case role == "viewer":
		return a.Action == ActRead
	}
	return false
}

func hostedServer(t *testing.T, files map[string]string) (*Server, *fakeAuthz) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fa := &fakeAuthz{}
	s, err := Start(context.Background(), Options{Dir: dir, Authorizer: fa, AutoVersion: -1,
		Hosted: &Hosted{EditorOrigin: "https://club.topos.test", PreviewOrigin: "https://club--pages.topos.test"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, fa
}

func hreq(s *Server, role, method, url, body string, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "club.topos.test"
	if role != "" {
		r.Header.Set("X-Role", role)
	}
	if method != "GET" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestHostedAuthorization(t *testing.T) {
	s, fa := hostedServer(t, libFiles())
	const o = "https://club.topos.test"
	sector := `{"mtime":"0","name":"X","description":"","routes":[]}`
	// lecture : tout membre ; aucun rôle : refus
	if w := hreq(s, "viewer", "GET", "/api/workspace", "", ""); w.Code != 200 {
		t.Errorf("lecteur, lecture : %d %s", w.Code, w.Body)
	}
	if w := hreq(s, "", "GET", "/api/workspace", "", ""); w.Code != 403 {
		t.Errorf("sans rôle : %d", w.Code)
	}
	// écriture de contenu
	if w := hreq(s, "viewer", "POST", "/api/t/t1/site/a/sector/x", sector, o); w.Code != 403 {
		t.Errorf("lecteur, écriture : %d", w.Code)
	}
	if w := hreq(s, "editor-site:b", "POST", "/api/t/t1/site/a/sector/x", sector, o); w.Code != 403 {
		t.Errorf("éditeur d'un autre site : %d", w.Code)
	}
	if w := hreq(s, "editor-site:a", "POST", "/api/t/t1/site/a/sector/x", sector, o); w.Code == 403 {
		t.Errorf("éditeur du site refusé : %s", w.Body)
	}
	// structure : administrateur seulement
	if w := hreq(s, "editor", "POST", "/api/library/topos", `{"title":"N","sites":["a"]}`, o); w.Code != 403 {
		t.Errorf("éditeur, création de topo : %d", w.Code)
	}
	if w := hreq(s, "admin", "POST", "/api/library/topos", `{"title":"N","sites":["a"]}`, o); w.Code != 200 {
		t.Errorf("admin, création de topo : %d %s", w.Code, w.Body)
	}
	// calcul en POST : lecture
	if w := hreq(s, "viewer", "POST", "/api/t/t1/smooth", `{"w":10,"h":10,"lines":[]}`, o); w.Code != 200 {
		t.Errorf("lecteur, calcul : %d %s", w.Code, w.Body)
	}
	// origine : celle de l'éditeur hébergé (https), jamais l'aperçu ni http
	for _, bad := range []string{"http://club.topos.test", "https://club--pages.topos.test", "https://autre.topos.test"} {
		if w := hreq(s, "admin", "POST", "/api/t/t1/smooth", `{"w":10,"h":10,"lines":[]}`, bad); w.Code != 403 {
			t.Errorf("origine %s acceptée : %d", bad, w.Code)
		}
	}
	// hôte : seul celui de l'espace
	r := httptest.NewRequest("GET", "/api/workspace", nil)
	r.Host = "autre.topos.test"
	r.Header.Set("X-Role", "admin")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("autre hôte : %d", w.Code)
	}
	// la ressource transmise : topo et site de la route
	found := false
	for _, a := range fa.got {
		if a.Action == ActEdit && a.Topo == "t1" && a.Site == "a" {
			found = true
		}
	}
	if !found {
		t.Errorf("accès transmis : %+v", fa.got)
	}
	// sans objet en hébergé : historique Git, conversion
	for _, u := range []string{"/api/history/status"} {
		if w := hreq(s, "admin", "GET", u, "", ""); w.Code != 404 {
			t.Errorf("%s en hébergé : %d", u, w.Code)
		}
	}
	if w := hreq(s, "admin", "POST", "/api/library/convert", `{}`, o); w.Code != 404 {
		t.Errorf("conversion en hébergé : %d", w.Code)
	}
	// l'aperçu connaît son origine publique
	if w := hreq(s, "viewer", "GET", "/api/workspace", "", ""); !strings.Contains(w.Body.String(), `"previewOrigin":"https://club--pages.topos.test"`) {
		t.Errorf("previewOrigin absent : %s", w.Body)
	}
}

// Chaque route est classée : une écriture n'est jamais prise pour une lecture.
func TestRouteClassification(t *testing.T) {
	cases := map[string]Action{
		"GET /api/t/{topo}/topo":                              ActRead,
		"POST /api/t/{topo}/smooth":                           ActRead,
		"POST /api/t/{topo}/preview":                          ActRead,
		"POST /api/t/{topo}/site/{site}/sector/{slug}":        ActEdit,
		"POST /api/t/{topo}/site/{site}/sectors":              ActEdit,
		"POST /api/t/{topo}/site/{site}/page/{page}":          ActEdit,
		"POST /api/t/{topo}/topo":                             ActEdit,
		"POST /api/t/{topo}/topo/upload":                      ActEdit,
		"POST /api/t/{topo}/site/{site}":                      ActEdit,
		"POST /api/t/{topo}/sites":                            ActManage,
		"POST /api/t/{topo}/site/{site}/delete":               ActManage,
		"POST /api/t/{topo}/theme":                            ActManage,
		"POST /api/t/{topo}/publish":                          ActManage,
		"POST /api/library/topos":                             ActManage,
		"POST /api/history/restore":                           ActManage,
		"POST /api/t/{topo}/site/{site}/sector/{slug}/delete": ActEdit,
	}
	for p, want := range cases {
		if got := classify(p); got != want {
			t.Errorf("%s : %d (attendu %d)", p, got, want)
		}
	}
	// toutes les routes en POST classées « lecture » sont des calculs connus
	s, _ := hostedServer(t, libFiles())
	_ = s.Handler()
	for _, p := range s.patterns {
		if strings.HasPrefix(p, "POST ") && classify(p) == ActRead {
			ok := false
			for _, r := range readOnlyPOST {
				ok = ok || strings.HasSuffix(p, r)
			}
			if !ok {
				t.Errorf("écriture classée lecture : %s", p)
			}
		}
	}
	if len(s.patterns) < 50 {
		t.Errorf("routes enregistrées : %d", len(s.patterns))
	}
}

// Service hébergé : un thème de topo (du code) est refusé à la publication.
func TestBuildSiteEmbeddedThemeOnly(t *testing.T) {
	dir := t.TempDir()
	for n, c := range map[string]string{"topo.yaml": "title: T\ntheme: montheme\n", "sectors/01-a.yaml": "name: A\nroutes: []\n"} {
		p := filepath.Join(dir, n)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err := BuildSite(context.Background(), BuildOptions{Dir: dir, TmpDir: t.TempDir(), EmbeddedThemeOnly: true})
	if err == nil || !strings.Contains(err.Error(), "thème intégré") {
		t.Errorf("thème de topo accepté : %v", err)
	}
}

// Service hébergé : les variantes intégrées (sobre, compact) et un thème local réduit à des
// réglages sont acceptés à la publication, comme à l'aperçu ; un thème local avec des
// gabarits ou des scripts reste refusé.
func TestBuildSiteEmbeddedAcceptsVariants(t *testing.T) {
	build := func(files map[string]string) error {
		dir := t.TempDir()
		for n, c := range files {
			p := filepath.Join(dir, filepath.FromSlash(n))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, cleanup, err := BuildSite(context.Background(), BuildOptions{Dir: dir, TmpDir: t.TempDir(), EmbeddedThemeOnly: true})
		if err == nil {
			cleanup()
		}
		return err
	}
	sec := "name: A\nroutes:\n  - num: \"1\"\n    name: V\n"
	for _, name := range []string{"sobre", "compact"} {
		if err := build(map[string]string{"topo.yaml": "title: T\ntheme: " + name + "\n", "sectors/01-a.yaml": sec}); err != nil {
			t.Errorf("variante %s refusée : %v", name, err)
		}
	}
	if err := build(map[string]string{"topo.yaml": "title: T\ntheme: theme\n", "theme/theme.yaml": "colors:\n  accent: \"#112233\"\n", "sectors/01-a.yaml": sec}); err != nil {
		t.Errorf("thème local réduit à theme.yaml refusé : %v", err)
	}
	if err := build(map[string]string{"topo.yaml": "title: T\ntheme: theme\n", "theme/theme.yaml": "name: x\n", "theme/web/assets/evil.js": "alert(1)\n", "sectors/01-a.yaml": sec}); err == nil {
		t.Error("thème local avec du code accepté")
	}
}

// Service hébergé : un thème du topo (du code) n'est jamais chargé, ni pour l'éditeur ni
// pour l'aperçu (sous-domaine du service) ; le thème intégré le remplace.
func TestHostedIgnoresTopoTheme(t *testing.T) {
	s, _ := hostedServer(t, map[string]string{
		"topo.yaml":                   "title: T\ntheme: montheme\n",
		"montheme/theme.yaml":         "name: montheme\n",
		"montheme/web/assets/evil.js": "alert(1)\n",
		"sectors/01-a.yaml":           "name: A\nroutes:\n  - num: \"1\"\n    name: V\n",
	})
	tp, th, err := s.loadView(s.soleView())
	if err != nil {
		t.Fatal(err)
	}
	if tp.Theme != "montheme" || s.themeName(tp) != "" {
		t.Fatalf("thème : %q -> %q", tp.Theme, s.themeName(tp))
	}
	if _, err := th.ReadFile("web/assets/evil.js"); err == nil {
		t.Error("le thème du topo a été chargé")
	}
	// variante du thème intégré : gardée
	tp.Theme = "default"
	if s.themeName(tp) != "default" {
		t.Error("thème intégré refusé")
	}
}

// Un éditeur de portée « topo » ne modifie pas un site partagé avec un autre topo : ni par
// les routes du site, ni par les routes de secteur qui ne le nomment pas, ni par l'envoi
// d'image. Il garde ses sites propres ; un droit sur le site suffit partout (A-03, A-19).
func TestScopedEditorSharedSite(t *testing.T) {
	s, _ := hostedServer(t, libFiles()) // site a : topos t1 et t2 ; site b : t2 seul
	const o = "https://club.topos.test"
	sector := `{"mtime":"0","name":"X","description":"","routes":[]}`
	for _, c := range []struct {
		role, url string
		forbid    bool
	}{
		{"editor-topo:t1", "/api/t/t1/site/a/sector/x", true},
		{"editor-topo:t1", "/api/t/t1/sector/x", true},
		{"editor-topo:t1", "/api/t/t1/site/a/upload", true},
		{"editor-topo:t2", "/api/t/t2/site/a/sector/x", true},
		{"editor-topo:t2", "/api/t/t2/site/b/sector/y", false},
		{"editor-topo:t2", "/api/t/t2/sector/y", false},
		{"editor-topo:t2", "/api/t/t2/site/b/upload", false},
		{"editor-site:a", "/api/t/t1/site/a/sector/x", false},
		{"editor-site:a", "/api/t/t1/sector/x", false},
		{"editor-site:a", "/api/t/t1/site/a/upload", false},
		{"editor-site:b", "/api/t/t2/site/a/upload", true},
		{"editor-site:b", "/api/t/t2/sector/x", true},
		{"admin", "/api/t/t1/sector/x", false},
	} {
		w := hreq(s, c.role, "POST", c.url, sector, o)
		if got := w.Code == 403; got != c.forbid {
			t.Errorf("%s sur %s : %d (refus attendu : %v) %s", c.role, c.url, w.Code, c.forbid, w.Body)
		}
	}
}
