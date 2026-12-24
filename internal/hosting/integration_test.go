package hosting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

// hostedFixture : un service hébergé réel (PostgreSQL, miroir, éditeur embarqué, tâches River)
// avec un espace neuf, et de quoi créer des comptes et appeler l'éditeur.
type hostedFixture struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	h    *hosting.Host
	slug string
	ws   string
	st   *pgstore.Store
}

func newFixture(t *testing.T, prefix string, seed func(dir string)) *hostedFixture {
	t.Helper()
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := hosting.MigrateJobs(ctx, hosting.Config{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	slug := fmt.Sprintf("%s%d", prefix, time.Now().UnixNano()%1e9)
	if err := pgstore.CreateWorkspace(ctx, pool, slug, "Club"); err != nil {
		t.Fatal(err)
	}
	st, err := pgstore.Open(ctx, pool, slug, pgstore.NewBlobs(pool))
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	seed(src)
	if _, err := mirror.Seed(ctx, st, src); err != nil {
		t.Fatal(err)
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir(), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	if err := h.StartJobs(ctx, 1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel) // en dernier enregistré : arrête tout avant la fermeture du service
	return &hostedFixture{t: t, ctx: ctx, pool: pool, h: h, slug: slug, ws: slug + "." + base, st: st}
}

// user crée un compte avec ce rôle et renvoie son jeton de session.
func (f *hostedFixture) user(name string, g auth.Grant) string {
	f.t.Helper()
	a := f.h.Auth()
	u, err := a.CreateUser(f.ctx, f.slug+"-"+name+"@exemple.org", name, false)
	if err != nil {
		f.t.Fatal(err)
	}
	rt, _ := a.ResetToken(f.ctx, u.ID)
	tok, _, err := a.ResetPassword(f.ctx, rt, "mot-de-passe-de-"+name)
	if err != nil {
		f.t.Fatal(err)
	}
	wsID, _, _ := a.WorkspaceID(f.ctx, f.slug)
	if err := a.Grant(f.ctx, wsID, u.ID, g, ""); err != nil {
		f.t.Fatal(err)
	}
	return tok
}

func (f *hostedFixture) do(tok, method, path, ctype string, body []byte) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest(method, "https://"+f.ws+path, bytes.NewReader(body))
	r.Host = f.ws
	r.AddCookie(&http.Cookie{Name: hosting.SessionCookie, Value: tok})
	if method != "GET" {
		r.Header.Set("Origin", "https://"+f.ws)
		if ctype == "" {
			ctype = "application/json"
		}
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f *hostedFixture) json(tok, method, path, body string) (int, map[string]any) {
	f.t.Helper()
	w := f.do(tok, method, path, "", []byte(body))
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// publish publie le topo et attend la fin ; renvoie l'adresse du site publié.
func (f *hostedFixture) publish(tok string) string {
	f.t.Helper()
	code, m := f.json(tok, "POST", "/api/publish", `{"pdf":false}`)
	if code != 200 {
		f.t.Fatalf("publier : %d %v", code, m)
	}
	var hosted map[string]any
	deadline := time.Now().Add(90 * time.Second)
	for {
		_, m = f.json(tok, "GET", "/api/publish", "")
		hosted, _ = m["hosted"].(map[string]any)
		if s := hosted["state"]; s == "done" || s == "error" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if hosted["state"] != "done" {
		f.t.Fatalf("publication : %v", hosted)
	}
	return hosted["url"].(string)
}

// siteFiles : texte de toutes les pages et feuilles de style du site publié, par chemin.
func (f *hostedFixture) fetchSite(siteURL string, paths ...string) string {
	f.t.Helper()
	var out strings.Builder
	for _, p := range paths {
		u := strings.TrimPrefix(siteURL, "https://"+base) + strings.TrimPrefix(p, "/")
		r := httptest.NewRequest("GET", "https://"+base+u, nil)
		r.Host = base
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		if w.Code != 200 {
			f.t.Fatalf("site publié %s : %d", u, w.Code)
		}
		out.Write(w.Body.Bytes())
	}
	return out.String()
}

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func upload(t *testing.T, kind, name string, data []byte) (string, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", kind)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	return mw.FormDataContentType(), body.Bytes()
}

// Apparence → publication sur le service réel : choisir une variante et une couleur, enregistrer,
// laisser une écriture d'ailleurs resynchroniser le miroir (Follow), enregistrer de nouveau, publier :
// le site publié porte le thème choisi (A-02 de l'audit : la synchro effaçait le thème).
func TestHostedAppearanceToPublish(t *testing.T) {
	f := newFixture(t, "app", func(dir string) {
		writeFiles(t, dir, map[string]string{
			"topo.yaml":         "title: Topo thème\n",
			"sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
		})
	})
	go f.h.Follow(f.ctx)
	tok := f.user("paul", auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace})

	state := func() map[string]any {
		t.Helper()
		code, m := f.json(tok, "GET", "/api/theme", "")
		if code != 200 {
			t.Fatalf("GET /api/theme : %d", code)
		}
		return m
	}
	save := func(m map[string]any, mode, overrides string) map[string]any {
		t.Helper()
		body := fmt.Sprintf(`{"mode":%q,"topo_mtime":%q,"theme_mtime":%q,"overrides":%s}`, mode, m["topo_mtime"], fmt.Sprint(m["theme_mtime"]), overrides)
		code, r := f.json(tok, "POST", "/api/theme", body)
		if code != 200 {
			t.Fatalf("enregistrer l'apparence (%s) : %d %v", mode, code, r)
		}
		return r
	}
	m := state()
	if m["mode"] != "embedded" {
		t.Fatalf("état initial : %v", m["mode"])
	}
	m = save(m, "embedded", `{"base":"compact","colors":{"accent":"#112233"}}`)

	// une écriture venue d'ailleurs (autre instance) : NOTIFY, puis synchronisation du miroir
	other, err := pgstore.Open(f.ctx, f.pool, f.slug, pgstore.NewBlobs(f.pool))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Write(f.ctx, "sectors/02-ailleurs.yaml", []byte("name: Ailleurs\nroutes: []\n"), ""); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		code, sec := f.json(tok, "GET", "/api/sector/ailleurs", "")
		if code == 200 && strings.Contains(fmt.Sprint(sec), "Ailleurs") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Follow n'a pas amené l'écriture d'ailleurs : %d %v", code, sec)
		}
		time.Sleep(200 * time.Millisecond)
	}
	// le thème a survécu à la synchronisation
	m2 := state()
	if m2["mode"] != "local" || m2["base"] != "compact" {
		t.Fatalf("thème perdu après la synchro : mode %v base %v", m2["mode"], m2["base"])
	}
	// second enregistrement : on change de variante et de couleur
	m2 = save(m2, "local", `{"base":"sobre","colors":{"accent":"#445566"}}`)
	if m2["base"] != "sobre" {
		t.Fatalf("variante après le second enregistrement : %v", m2["base"])
	}
	if b, _, err := f.st.Read(f.ctx, "theme/theme.yaml"); err != nil || !strings.Contains(string(b), "base: sobre") || !strings.Contains(string(b), "#445566") {
		t.Fatalf("theme/theme.yaml en base : %v\n%s", err, b)
	}

	siteURL := f.publish(tok)
	css := f.fetchSite(siteURL, "/", "/assets/style.css")
	if !strings.Contains(strings.ToLower(css), "#445566") {
		t.Errorf("site publié sans la couleur choisie (#445566)")
	}
	if strings.Contains(strings.ToLower(css), "#112233") {
		t.Errorf("site publié avec la couleur du premier enregistrement")
	}
}

// Bibliothèque partagée sur le service réel : un éditeur de portée topo ou site ne modifie que ce
// que sa portée couvre ; un site utilisé par plusieurs topos exige un droit sur le site (#163).
func TestHostedScopedEditors(t *testing.T) {
	f := newFixture(t, "lib", func(dir string) {
		writeFiles(t, dir, map[string]string{
			"library.yaml":              "name: Bibliothèque\n",
			"sites/a/site.yaml":         "name: Site A\n",
			"sites/a/sectors/01-x.yaml": "name: X\nroutes: []\n",
			"sites/b/site.yaml":         "name: Site B\n",
			"sites/b/sectors/01-y.yaml": "name: Y\nroutes: []\n",
			"topos/t1/topo.yaml":        "title: Topo Un\nsites: [a]\n",
			"topos/t2/topo.yaml":        "title: Topo Deux\nsites: [b, a]\n",
		})
	})
	f.user("proprio", auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}) // l'espace garde un propriétaire
	grant := func(kind, slug string) string {
		return f.user(kind+slug, auth.Grant{Role: auth.Editor, ScopeKind: kind, ScopeSlug: slug})
	}
	topoT1, topoT2, siteA, siteB := grant(auth.ScopeTopo, "t1"), grant(auth.ScopeTopo, "t2"), grant(auth.ScopeSite, "a"), grant(auth.ScopeSite, "b")
	viewer := f.user("lecteur", auth.Grant{Role: auth.Viewer, ScopeKind: auth.ScopeWorkspace})

	n := 0
	newSector := func(tok, topo, site string) int {
		n++
		code, _ := f.json(tok, "POST", fmt.Sprintf("/api/t/%s/site/%s/sectors", topo, site), fmt.Sprintf(`{"name":"Nouveau %d"}`, n))
		return code
	}
	editSector := func(tok, topo, site, slug string) int {
		path := fmt.Sprintf("/api/t/%s/site/%s/sector/%s", topo, site, slug)
		_, cur := f.json(tok, "GET", path, "")
		cur["name"] = fmt.Sprintf("Renommé %d", n)
		b, _ := json.Marshal(cur)
		code, _ := f.json(tok, "POST", path, string(b))
		return code
	}
	up := func(tok, path, kind string) int {
		ct, body := upload(t, kind, "img.jpg", jpegBytes(t))
		return f.do(tok, "POST", path, ct, body).Code
	}
	want := func(what string, got, ok int) {
		t.Helper()
		if ok == 200 && got != 200 {
			t.Errorf("%s : %d (200 attendu)", what, got)
		}
		if ok == 403 && got != 403 {
			t.Errorf("%s : %d (403 attendu)", what, got)
		}
	}

	// lecture : tout membre, partout
	for name, tok := range map[string]string{"topo t1": topoT1, "site a": siteA, "lecteur": viewer} {
		code, _ := f.json(tok, "GET", "/api/t/t2/topo", "")
		want("lecture de t2 par "+name, code, 200)
	}
	// site a, partagé entre t1 et t2 : seul un droit sur le site le modifie
	want("topo t1 -> site partagé a (par t1)", newSector(topoT1, "t1", "a"), 403)
	want("topo t2 -> site partagé a (par t2)", newSector(topoT2, "t2", "a"), 403)
	want("topo t1 -> édition du secteur x du site partagé", editSector(topoT1, "t1", "a", "x"), 403)
	want("site a -> site a par t1", newSector(siteA, "t1", "a"), 200)
	want("site a -> site a par t2", newSector(siteA, "t2", "a"), 200)
	want("site a -> édition du secteur x", editSector(siteA, "t1", "a", "x"), 200)
	// site b, propre à t2
	want("topo t2 -> site b (propre à t2)", newSector(topoT2, "t2", "b"), 200)
	if c := newSector(topoT1, "t1", "b"); c != 403 && c != 404 { // site b n'est pas dans t1
		t.Errorf("topo t1 -> site b : %d", c)
	}
	want("site a -> site b", newSector(siteA, "t2", "b"), 403)
	want("site b -> site b", newSector(siteB, "t2", "b"), 200)
	want("site b -> site a", newSector(siteB, "t1", "a"), 403)
	want("lecteur -> site a", newSector(viewer, "t1", "a"), 403)

	// envoi d'images : /site/{site}/upload (page, couverture) et /topo/upload
	want("site a -> image de page du site a", up(siteA, "/api/t/t1/site/a/upload", "page"), 200)
	want("site a -> couverture dans le site a", up(siteA, "/api/t/t2/site/a/upload", "cover"), 200)
	want("site a -> image dans le site b", up(siteA, "/api/t/t2/site/b/upload", "page"), 403)
	want("topo t1 -> image dans le site partagé a", up(topoT1, "/api/t/t1/site/a/upload", "page"), 403)
	want("topo t2 -> image dans le site b", up(topoT2, "/api/t/t2/site/b/upload", "page"), 200)
	want("topo t2 -> image dans le site partagé a", up(topoT2, "/api/t/t2/site/a/upload", "page"), 403)
	want("lecteur -> image dans le site a", up(viewer, "/api/t/t1/site/a/upload", "page"), 403)
	// couverture du topo lui-même : réservée à son éditeur
	want("topo t1 -> couverture de t1", up(topoT1, "/api/t/t1/topo/upload", "cover"), 200)
	want("topo t1 -> couverture de t2", up(topoT1, "/api/t/t2/topo/upload", "cover"), 403)
	want("site a -> couverture de t1", up(siteA, "/api/t/t1/topo/upload", "cover"), 403)
	// le site n'est plus lu dans le formulaire (ancien contournement du contrôle de droit)
	{
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("kind", "page")
		_ = mw.WriteField("site", "a")
		fw, _ := mw.CreateFormFile("file", "img.jpg")
		_, _ = fw.Write(jpegBytes(t))
		_ = mw.Close()
		if w := f.do(topoT1, "POST", "/api/t/t1/topo/upload", mw.FormDataContentType(), body.Bytes()); w.Code == 200 {
			t.Errorf("envoi dans un site par le formulaire accepté : %d", w.Code)
		}
	}
	// structure et thème : jamais pour un éditeur restreint
	want("site a -> thème", func() int { c, _ := f.json(siteA, "POST", "/api/t/t1/theme", `{}`); return c }(), 403)
	want("topo t1 -> nouveau topo", func() int {
		c, _ := f.json(topoT1, "POST", "/api/library/topos", `{"title":"N","sites":["a"]}`)
		return c
	}(), 403)
}
