package editor

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/recent"
)

const (
	here   = "127.0.0.1:50000"
	remote = "192.168.1.20:50000"
)

// Accueil : sur la machine, le thème va dans recent.json (l'éditeur change de port à chaque ouverture) ; depuis un
// autre appareil, il vient du cookie et ne touche pas à celui de la machine. Un thème inconnu vaut celui du système.
func TestUITheme(t *testing.T) {
	rec := &recent.List{Path: filepath.Join(t.TempDir(), "recent.json")}
	rec.Add("/un-topo")
	h := HomeHandler(HomeOptions{Switcher: &LocalSwitcher{Recent: rec, NoRoot: true}, Version: "test"})
	call := func(method, path, from, cookie, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = from
		r.Header.Set(HomeHeader, "1")
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.Header.Set("Cookie", uiCookie+"="+cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	html := func(from, cookie string) string {
		_, s, _ := strings.Cut(call("GET", "/", from, cookie, "").Body.String(), "<html")
		s, _, _ = strings.Cut(s, ">")
		return s
	}
	if s := html(here, ""); strings.Contains(s, "data-ui=") || !strings.Contains(s, `data-ui-store="/action/ui"`) {
		t.Errorf("sans choix : <html%s>", s)
	}
	if w := call("POST", "/action/ui", here, "", `{"theme":"topo"}`); w.Code != 204 {
		t.Fatalf("enregistrement : %d %s", w.Code, w.Body)
	}
	if s := html(here, "dark"); !strings.Contains(s, `data-ui="topo"`) {
		t.Errorf("sur la machine : <html%s>", s)
	}
	if again := (&recent.List{Path: rec.Path}); again.UITheme() != "topo" || len(again.Paths()) != 1 {
		t.Errorf("recent.json : %q %v", again.UITheme(), again.Paths())
	}
	if w := call("POST", "/action/ui", remote, "", `{"theme":"dark"}`); w.Code != 403 || rec.UITheme() != "topo" {
		t.Errorf("autre appareil : %d, thème de la machine %q", w.Code, rec.UITheme())
	}
	if s := html(remote, "dark"); !strings.Contains(s, `data-ui="dark"`) || strings.Contains(s, "data-ui-store") {
		t.Errorf("autre appareil, cookie : <html%s>", s)
	}
	if s := html(remote, `x"onload=`); strings.Contains(s, "data-ui") {
		t.Errorf("cookie inconnu repris : <html%s>", s)
	}
	call("POST", "/action/ui", here, "", `{"theme":"autre"}`)
	if rec.UITheme() != "" {
		t.Errorf("thème inconnu gardé : %q", rec.UITheme())
	}
	// fichiers du thème servis par l'accueil aussi (ui-topo.css les nomme par une adresse relative)
	for u, typ := range map[string]string{"ui-theme.js": "text/javascript", "ui-topo.css": "text/css", "falaise-1955.svg": "image/svg+xml", "fonts-ui/Besley.woff2": "font/woff2"} {
		w := call("GET", "/action/"+u, here, "", "")
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), typ) {
			t.Errorf("%s : %d %s", u, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// Éditeur : même choix que l'accueil, posé sur la page ; sans Switcher (service hébergé), le cookie.
func TestUIThemeEditor(t *testing.T) {
	rec := &recent.List{}
	s, _ := newTestServerOpts(t, Options{Switcher: &LocalSwitcher{Recent: rec, Current: func() string { return "" }, NoRoot: true}})
	r := httptest.NewRequest("POST", "/api/switch/ui", strings.NewReader(`{"theme":"dark"}`))
	r.RemoteAddr, r.Host = here, "127.0.0.1:8080"
	r.Header.Set("Origin", "http://127.0.0.1:8080")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 204 || rec.UITheme() != "dark" {
		t.Fatalf("enregistrement : %d %s, %q", w.Code, w.Body, rec.UITheme())
	}
	page := func(s *Server, cookie string) string {
		r := httptest.NewRequest("GET", "/edit", nil)
		r.RemoteAddr, r.Host = here, "127.0.0.1:8080"
		r.Header.Set("Cookie", uiCookie+"="+cookie)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Body.String()
	}
	if b := page(s, ""); !strings.Contains(b, `data-ui-store="/api/switch/ui" data-ui="dark"`) {
		t.Error("page sans le thème de la machine")
	}
	alone, _ := newTestServerOpts(t, Options{})
	if b := page(alone, "topo"); !strings.Contains(b, `<html data-ui="topo" `) {
		t.Error("page sans le thème du cookie")
	}
}

// Écran de chargement de l'application de bureau : le thème choisi, avec sa police quand c'est Topo 1955.
func TestLoadingTheme(t *testing.T) {
	sw := &LocalSwitcher{Recent: &recent.List{}}
	get := func() string {
		w := httptest.NewRecorder()
		sw.LoadingHandler(w, httptest.NewRequest("GET", "/loading", nil))
		return w.Body.String()
	}
	const besley = `@font-face { font-family: "Besley"`
	if b := get(); strings.Contains(b, "<html lang=\"fr\" data-ui") || strings.Contains(b, besley) {
		t.Error("thème du système : rien à poser")
	}
	sw.SetUITheme("topo")
	if b := get(); !strings.Contains(b, `data-ui="topo"`) || !strings.Contains(b, besley) {
		t.Error("Topo 1955 absent de l'écran de chargement")
	}
}
