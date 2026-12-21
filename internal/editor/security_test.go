package editor

import (
	"context"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/testimg"
)

// F08 : écoute non-loopback sans jeton -> 403 ; avec ?token= -> cookie puis accès.
func TestNonLoopbackNeedsToken(t *testing.T) {
	s, _ := newTestServer(t)
	s.setAllowedHosts("192.168.1.5:8080")
	s.setPreviewHosts("192.168.1.5:8081")
	s.token = "tok123"
	h := map[string]string{"Host": "192.168.1.5:8080"}
	for _, u := range []string{"/api/topo", "/media/images/a.jpg", "/edit"} {
		if w := do(s, "GET", u, h, ""); w.Code != 403 {
			t.Errorf("%s sans jeton : %d", u, w.Code)
		}
	}
	for _, u := range []string{"/", "/_events", "/_reload.js", "/topo.pdf"} {
		if w := doPreview(s, "GET", u, map[string]string{"Host": "192.168.1.5:8081"}, ""); w.Code != 403 {
			t.Errorf("aperçu %s sans jeton : %d", u, w.Code)
		}
	}
	if w := do(s, "GET", "/api/topo?token=faux", h, ""); w.Code != 403 {
		t.Errorf("mauvais jeton : %d", w.Code)
	}
	// première visite : cookie, puis la page repart vers l'adresse sans jeton (pas de redirection HTTP :
	// le cookie SameSite=Strict ne suivrait pas une navigation venue d'une autre application)
	w := do(s, "GET", "/edit?token=tok123", h, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=/edit"`) || strings.Contains(w.Body.String(), "tok123") {
		t.Fatalf("première visite : %d %s", w.Code, w.Body)
	}
	ck := w.Result().Cookies()
	names := map[string]bool{}
	for _, c := range ck {
		names[c.Name] = true
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Value != "tok123" || c.Path != "/" {
			t.Fatalf("cookie : %+v", c)
		}
	}
	// N06 : le nom du cookie porte le port (un cookie par écouteur, pas de partage entre instances)
	if len(ck) != 2 || !names["topo_token_8080"] || !names["topo_token_8081"] {
		t.Fatalf("cookies : %+v", ck)
	}
	h["Cookie"] = "topo_token_8080=tok123"
	// un cookie d'une autre instance (autre port) ne donne aucun accès
	if w := do(s, "GET", "/api/topo", map[string]string{"Host": "192.168.1.5:8080", "Cookie": "topo_token_9999=tok123"}, ""); w.Code != 403 {
		t.Errorf("cookie d'un autre port : %d", w.Code)
	}
	if w := do(s, "GET", "/api/topo", map[string]string{"Host": "192.168.1.5:8080", "Cookie": "topo_token=tok123"}, ""); w.Code != 403 {
		t.Errorf("ancien cookie sans port : %d", w.Code)
	}
	if w := doPreview(s, "GET", "/", map[string]string{"Host": "192.168.1.5:8081", "Cookie": "topo_token_8081=tok123"}, ""); w.Code == 403 {
		t.Errorf("aperçu avec cookie : %d", w.Code)
	}
	if w := do(s, "GET", "/api/topo", h, ""); w.Code != 200 {
		t.Errorf("avec cookie : %d", w.Code)
	}
	// le jeton ne dispense pas du contrôle de Host
	h["Host"] = "evil.example:8080"
	if w := do(s, "GET", "/api/topo", h, ""); w.Code != 403 {
		t.Errorf("Host étranger avec jeton : %d", w.Code)
	}
	// le jeton n'est accepté en paramètre que sur GET
	if w := do(s, "POST", "/api/smooth?token=tok123", map[string]string{"Host": "192.168.1.5:8080", "Origin": "http://192.168.1.5:8080"}, `{}`); w.Code != 403 {
		t.Errorf("POST avec jeton en paramètre : %d", w.Code)
	}
}

func TestAllowedHostsAlwaysOn(t *testing.T) {
	s, _ := newTestServer(t)
	s.setAllowedHosts("0.0.0.0:9000", "mabox.lan")
	for host, want := range map[string]int{
		"127.0.0.1:9000": 200, "localhost:9000": 200, "[::1]:9000": 200, "mabox.lan:9000": 200,
		"evil.example:9000": 403, "127.0.0.1:1": 403, "LOCALHOST:9000": 403, "": 403, "127.0.0.1.:9000": 403,
	} {
		if w := do(s, "GET", "/api/topo", map[string]string{"Host": host}, ""); w.Code != want {
			t.Errorf("Host %q : %d ; attendu %d", host, w.Code, want)
		}
	}
	s2, _ := newTestServer(t)
	s2.allowedHosts = nil // jamais « pas de contrôle »
	if w := do(s2, "GET", "/api/topo", nil, ""); w.Code != 403 {
		t.Errorf("liste vide : %d", w.Code)
	}
}

// F11 : Origin exacte exigée ; absente refusée sauf Sec-Fetch-Site same-origin.
func TestOriginStrict(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"w":10,"h":10,"lines":[]}`
	cases := []struct {
		name string
		h    map[string]string
		want int
	}{
		{"même origine", nil, 200},
		{"origine étrangère", map[string]string{"Origin": "http://evil.example"}, 403},
		{"suffixe", map[string]string{"Origin": "http://evil.127.0.0.1:8080"}, 403},
		{"préfixe de port", map[string]string{"Origin": "http://127.0.0.1:80801"}, 403},
		{"https", map[string]string{"Origin": "https://127.0.0.1:8080"}, 403},
		{"null", map[string]string{"Origin": "null"}, 403},
		{"absente", map[string]string{"Origin": ""}, 403},
		{"absente same-origin", map[string]string{"Origin": "", "Sec-Fetch-Site": "same-origin"}, 200},
		{"absente cross-site", map[string]string{"Origin": "", "Sec-Fetch-Site": "cross-site"}, 403},
		{"text/plain", map[string]string{"Content-Type": "text/plain"}, 415},
		{"formulaire", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, 415},
	}
	for _, c := range cases {
		if w := do(s, "POST", "/api/smooth", c.h, body); w.Code != c.want {
			t.Errorf("%s : %d ; attendu %d", c.name, w.Code, c.want)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	s, _ := newTestServer(t)
	for _, u := range []string{"/edit", "/api/topo", "/_edit/edit.js", "/", "/_reload.js"} {
		w := do(s, "GET", u, nil, "")
		if u == "/" || u == "/_reload.js" {
			w = doPreview(s, "GET", u, nil, "")
		}
		h := w.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" ||
			h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s : en-têtes %v", u, h)
		}
	}
	csp := do(s, "GET", "/edit", nil, "").Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP de l'éditeur : %s", csp)
	}
	w := doPreview(s, "GET", "/_reload.js", nil, "")
	if !strings.Contains(w.Body.String(), "EventSource") || !strings.Contains(w.Body.String(), ":8080'+e") {
		t.Errorf("/_reload.js : %s", w.Body)
	}
}

// F09 : enregistrements concurrents via l'API : un seul 200, les autres 409.
func TestConcurrentSaveAPI(t *testing.T) {
	s, dir := newTestServer(t)
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	mt := itoa(st.ModTime().UnixNano())
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := `{"mtime":"` + mt + `","name":"N` + itoa(int64(i)) + `","description":"","routes":[{"orig":0,"num":"1","name":"V"}]}`
			codes[i] = do(s, "POST", "/api/sector/a", nil, body).Code
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 409:
			conflict++
		}
	}
	if ok != 1 || conflict != len(codes)-1 {
		t.Errorf("codes %v : attendu 1×200 et le reste 409", codes)
	}
}

// F13 : envois concurrents du même nom : fichiers distincts, aucun écrasé.
func TestConcurrentUploadsDistinctNames(t *testing.T) {
	s, dir := newTestServer(t)
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	mt := itoa(st.ModTime().UnixNano())
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			upload(t, s, map[string]string{"kind": "reference", "mtime": mt}, "ref.jpg", jpegBytes(t, 20+i, 20))
		}()
	}
	wg.Wait()
	entries, _ := os.ReadDir(filepath.Join(dir, "images", "refs"))
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".jpg") {
			n++
		}
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("fichier temporaire oublié : %s", e.Name())
		}
	}
	if n != 5 {
		t.Errorf("%d fichiers ; attendu 5", n)
	}
}

// F07 : bombe de décompression refusée à l'envoi (photo et référence).
func TestUploadDecompressionBomb(t *testing.T) {
	s, dir := newTestServer(t)
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	mt := itoa(st.ModTime().UnixNano())
	for _, kind := range []string{"photo", "reference"} {
		w := upload(t, s, map[string]string{"kind": kind, "mtime": mt}, "bomb.png", testimg.BombPNG(20000, 20000))
		if w.Code != 413 || !strings.Contains(w.Body.String(), "trop grande") {
			t.Errorf("%s : %d %s", kind, w.Code, w.Body)
		}
	}
	for _, d := range []string{"images", "images/refs"} {
		entries, _ := os.ReadDir(filepath.Join(dir, d))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "bomb") {
				t.Errorf("%s/%s écrit", d, e.Name())
			}
		}
	}
}

// N02 : un PNG 16 bits dont la mémoire décodée dépasse le plafond est refusé à l'envoi (413, message français).
func TestUploadRefusesHugeMemoryImage(t *testing.T) {
	s, dir := newTestServer(t)
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	w := upload(t, s, map[string]string{"kind": "photo", "mtime": itoa(st.ModTime().UnixNano())}, "big16.png", testimg.BombPNG16(8900, 8000))
	if w.Code != 413 || !strings.Contains(w.Body.String(), "8 bits") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// F01/F06 : images/ ou images/refs en lien symbolique : l'envoi est refusé et rien n'est écrit dans la cible.
func TestUploadRefusesSymlinkedImagesDir(t *testing.T) {
	s, dir := newTestServer(t)
	victim := t.TempDir()
	_ = os.Remove(filepath.Join(dir, "images"))
	if err := os.Symlink(victim, filepath.Join(dir, "images")); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	w := upload(t, s, map[string]string{"kind": "photo", "mtime": itoa(st.ModTime().UnixNano())}, "p.jpg", jpegBytes(t, 20, 20))
	if w.Code == 200 {
		t.Errorf("envoi accepté : %s", w.Body)
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("écrit dans la cible du lien : %v", entries)
	}
}

// F01 : le .bak lien symbolique n'est pas suivi lors d'un enregistrement via l'API.
func TestSaveAPIDoesNotFollowBakSymlink(t *testing.T) {
	s, dir := newTestServer(t)
	victim := filepath.Join(t.TempDir(), "rc")
	_ = os.WriteFile(victim, []byte("intact"), 0o644)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.Symlink(victim, sector+".bak"); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(sector)
	body := `{"mtime":"` + itoa(st.ModTime().UnixNano()) + `","name":"A","description":"","routes":[{"orig":0,"num":"1","name":"V"}]}`
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("cible écrasée : %q", b)
	}
}

// F19/F08 : l'aperçu n'injecte aucun script en ligne.
func TestPreviewHasNoInlineScript(t *testing.T) {
	if !strings.HasPrefix(reloadSnippet, `<script src="`) || strings.Contains(reloadSnippet, "EventSource") {
		t.Errorf("snippet : %s", reloadSnippet)
	}
}

// N03 : l'aperçu est une autre origine que l'API d'écriture : une requête d'écriture portant l'Origin
// de l'aperçu est refusée, et l'aperçu n'expose ni l'API ni les médias de l'éditeur.
func TestPreviewOriginCannotWrite(t *testing.T) {
	s, dir := newTestServer(t)
	secPath := filepath.Join(dir, "sectors", "01-a.yaml")
	before, _ := os.ReadFile(secPath)
	st, _ := os.Stat(secPath)
	body := `{"mtime":` + itoa(st.ModTime().UnixNano()) + `,"name":"PIRATE"}`
	// comme le ferait le JavaScript d'un thème servi sur http://127.0.0.1:8081
	for _, u := range []string{"/api/sector/a", "/api/smooth", "/api/simplify"} {
		w := do(s, "POST", u, map[string]string{"Origin": "http://127.0.0.1:8081", "Sec-Fetch-Site": "same-site"}, body)
		if w.Code != 403 {
			t.Errorf("POST %s depuis l'origine de l'aperçu : %d", u, w.Code)
		}
	}
	if after, _ := os.ReadFile(secPath); string(after) != string(before) {
		t.Error("secteur modifié")
	}
	// l'aperçu n'a pas l'API : ni lecture, ni écriture, même avec une Origin identique
	for _, c := range []struct{ m, u string }{{"GET", "/api/topo"}, {"GET", "/api/sector/a"}, {"GET", "/media/images/a.jpg"}, {"GET", "/edit"}} {
		if w := doPreview(s, c.m, c.u, nil, ""); w.Code == 200 {
			t.Errorf("l'aperçu sert %s %s", c.m, c.u)
		}
	}
	for _, u := range []string{"/api/sector/a", "/api/smooth", "/api/simplify"} {
		w := doPreview(s, "POST", u, map[string]string{"Origin": "http://127.0.0.1:8081", "Content-Type": "application/json"}, body)
		if w.Code == 200 {
			t.Errorf("POST %s accepté sur l'aperçu", u)
		}
	}
	if after, _ := os.ReadFile(secPath); string(after) != string(before) {
		t.Error("secteur modifié via l'aperçu")
	}
	// l'éditeur ne sert pas le site
	if w := do(s, "GET", "/index.html", nil, ""); w.Code == 200 {
		t.Error("l'éditeur sert le site")
	}
	// l'éditeur n'accepte pas l'Host de l'aperçu, et inversement
	if w := do(s, "GET", "/api/topo", map[string]string{"Host": "127.0.0.1:8081"}, ""); w.Code != 403 {
		t.Errorf("éditeur avec Host de l'aperçu : %d", w.Code)
	}
	if w := doPreview(s, "GET", "/", map[string]string{"Host": "127.0.0.1:8080"}, ""); w.Code != 403 {
		t.Errorf("aperçu avec Host de l'éditeur : %d", w.Code)
	}
}

// N03 : Serve ouvre bien deux ports distincts et l'aperçu ne répond pas sur celui de l'éditeur.
func TestServeUsesTwoOrigins(t *testing.T) {
	_, dir := newTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type addrs struct{ ed, pv string }
	ready := make(chan addrs, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{Dir: dir, Addr: "127.0.0.1:0", Ready: func(e, p, _ string) { ready <- addrs{e, p} }})
	}()
	var a addrs
	select {
	case a = <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("serveur non prêt")
	}
	if a.ed == a.pv {
		t.Fatalf("même adresse : %s", a.ed)
	}
	get := func(addr, path string) int {
		resp, err := http.Get("http://" + addr + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode
	}
	if c := get(a.ed, "/api/topo"); c != 200 {
		t.Errorf("éditeur /api/topo : %d", c)
	}
	if c := get(a.pv, "/api/topo"); c == 200 {
		t.Errorf("aperçu /api/topo : %d", c)
	}
	if c := get(a.pv, "/_reload.js"); c != 200 {
		t.Errorf("aperçu /_reload.js : %d", c)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve : %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("arrêt trop long")
	}
}

// N06 : après dépôt du jeton, la page repart vers le même site (adresse de la balise refresh).
func TestTokenRedirectIsSameOrigin(t *testing.T) {
	s, _ := newTestServer(t)
	s.setAllowedHosts("192.168.1.5:8080")
	s.token = "tok123"
	h := map[string]string{"Host": "192.168.1.5:8080"}
	cases := map[string]string{
		"/edit?token=tok123":           "/edit",
		"//evil.com/x?token=tok123":    "/",
		"//evil.com?token=tok123":      "/",
		"/%5Cevil.com?token=tok123":    "/",
		"/\\evil.com?token=tok123":     "/",
		"///evil.com?token=tok123":     "/",
		"/%2F%2Fevil.com?token=tok123": "/",
		"/a/../../evil?token=tok123":   "/evil",
		"/secteurs/?token=tok123&x=1":  "/secteurs/?x=1",
		"/?token=tok123":               "/",
	}
	for in, want := range cases {
		w := do(s, "GET", in, h, "")
		m := regexp.MustCompile(`content="0;url=([^"]*)"`).FindStringSubmatch(w.Body.String())
		if w.Code != 200 || m == nil {
			t.Errorf("%s : %d %s", in, w.Code, w.Body)
			continue
		}
		loc := html.UnescapeString(m[1])
		if strings.HasPrefix(loc, "//") || strings.Contains(loc, "\\") || strings.Contains(loc, "://") {
			t.Errorf("%s : redirection non locale %q", in, loc)
		}
		if loc != want {
			t.Errorf("%s : Location %q ; attendu %q", in, loc, want)
		}
	}
}

func TestSafeRedirectPath(t *testing.T) {
	for in, want := range map[string]string{
		"": "/", "/": "/", "/edit": "/edit", "//x": "/", "/\\x": "/", "x": "/", "http://x": "/", "/a\nb": "/",
		"/a/../b": "/b", "/a//b": "/a/b", "/d/": "/d/", "/..": "/", "/%": "/%",
	} {
		if got := safeRedirectPath(in); got != want {
			t.Errorf("safeRedirectPath(%q) = %q ; attendu %q", in, got, want)
		}
	}
}

// Sur 127.0.0.1 sans jeton, un site tiers ne déclenche rien par une image, un script ou
// un fetch (constructions, réductions d'images) ; un lien suivi (navigation) reste permis.
func TestCrossSiteReadRefused(t *testing.T) {
	s, _ := newTestServer(t)
	sub := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Dest": "image"}
	for _, u := range []string{"/media/images/a.jpg?w=240", "/api/topo", "/edit"} {
		if w := do(s, "GET", u, sub, ""); w.Code != 403 {
			t.Errorf("%s depuis un autre site : %d", u, w.Code)
		}
	}
	if w := doPreview(s, "GET", "/topo.pdf", map[string]string{"Host": "127.0.0.1:8081", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors"}, ""); w.Code != 403 {
		t.Errorf("aperçu depuis un autre site : %d", w.Code)
	}
	nav := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	if w := do(s, "GET", "/edit", nav, ""); w.Code != 200 {
		t.Errorf("lien vers l'éditeur : %d", w.Code)
	}
	if w := do(s, "GET", "/api/topo", nav, ""); w.Code != 403 {
		t.Errorf("navigation vers l'API depuis un autre site : %d", w.Code)
	}
	// même site (l'aperçu sur l'autre port), même origine ou sans en-tête : inchangé
	for _, site := range []string{"same-site", "same-origin", "none", ""} {
		if w := do(s, "GET", "/api/topo", map[string]string{"Sec-Fetch-Site": site, "Sec-Fetch-Mode": "cors"}, ""); w.Code != 200 {
			t.Errorf("Sec-Fetch-Site %q : %d", site, w.Code)
		}
	}
}
