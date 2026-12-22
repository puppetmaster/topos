package editor

import (
	"strings"
	"testing"
)

// Application de bureau : les liens « nouvel onglet » partent vers le navigateur du
// système ; l'éditeur et l'aperçu y reçoivent le jeton, les autres adresses non ;
// seuls http et https passent ; sans OpenURL, la route n'existe pas.
func TestDesktopOpen(t *testing.T) {
	s, _ := newTestServer(t)
	if w := do(s, "POST", "/api/desktop/open", nil, `{"url":"https://example.org/"}`); w.Code != 404 && w.Code != 405 {
		t.Fatalf("route sans OpenURL : %d", w.Code)
	}
	if strings.Contains(do(s, "GET", "/api/workspace", nil, "").Body.String(), `"desktop":true`) {
		t.Error("desktop annoncé sans OpenURL")
	}

	var opened []string
	s.opts.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	s.token = "secret"
	for _, c := range []struct {
		url  string
		code int
		want string
	}{
		{"https://www.openstreetmap.org/?mlat=1", 200, "https://www.openstreetmap.org/?mlat=1"},
		{"http://127.0.0.1:8081/topo.pdf", 200, "http://127.0.0.1:8081/topo.pdf?token=secret"},
		{"http://localhost:8080/edit", 200, "http://localhost:8080/edit?token=secret"},
		{"http://127.0.0.1:9999/x", 200, "http://127.0.0.1:9999/x"},
		{"mailto:club@example.org", 200, "mailto:club@example.org"},
		{"mailto:", 400, ""},
		{"file:///etc/passwd", 400, ""},
		{"javascript:alert(1)", 400, ""},
		{"https://user:pw@example.org/", 400, ""},
		{"/relative", 400, ""},
	} {
		opened = nil
		w := do(s, "POST", "/api/desktop/open", map[string]string{"Cookie": "topo_token_8080=secret"}, `{"url":"`+c.url+`"}`)
		if w.Code != c.code {
			t.Errorf("%s : %d %s", c.url, w.Code, w.Body)
			continue
		}
		if c.want != "" && (len(opened) != 1 || opened[0] != c.want) {
			t.Errorf("%s : ouvert %v, attendu %s", c.url, opened, c.want)
		}
		if c.want == "" && len(opened) != 0 {
			t.Errorf("%s : ouvert %v", c.url, opened)
		}
	}
	if !strings.Contains(do(s, "GET", "/api/workspace", map[string]string{"Cookie": "topo_token_8080=secret"}, "").Body.String(), `"desktop":true`) {
		t.Error("desktop non annoncé")
	}
	if w := do(s, "POST", "/api/desktop/open", map[string]string{"Origin": "http://evil.example", "Cookie": "topo_token_8080=secret"}, `{"url":"https://example.org/"}`); w.Code == 200 {
		t.Error("ouverture depuis une autre origine acceptée")
	}
}

// Barre de menu de la fenêtre : route absente sans Options.MenuBar ; sinon état, bascule,
// choix explicite ; annoncée dans l'espace de travail.
func TestDesktopMenuBar(t *testing.T) {
	s, _ := newTestServer(t)
	if w := do(s, "POST", "/api/desktop/menubar", nil, `{"toggle":true}`); w.Code != 404 {
		t.Fatalf("route sans MenuBar : %d", w.Code)
	}
	shown := true
	s2, _ := newTestServer(t)
	s2.opts.MenuBar = func(v *bool) bool {
		if v != nil {
			shown = *v
		}
		return shown
	}
	var r struct{ Shown bool }
	histJSON(t, s2, "POST", "/api/desktop/menubar", `{"toggle":true}`, &r)
	if r.Shown || shown {
		t.Fatalf("bascule : %+v", r)
	}
	histJSON(t, s2, "POST", "/api/desktop/menubar", `{"show":true}`, &r)
	if !r.Shown || !shown {
		t.Fatalf("affichage : %+v", r)
	}
	var ws struct{ Menubar bool }
	histJSON(t, s2, "GET", "/api/workspace", "", &ws)
	if !ws.Menubar {
		t.Error("barre de menu non annoncée")
	}
}

// Enregistrements vidés (changement de dossier dans l'application de bureau) : route absente
// sans Options.Flushed ; sinon le résultat de la page est transmis.
func TestDesktopFlushed(t *testing.T) {
	s, _ := newTestServer(t)
	if w := do(s, "POST", "/api/desktop/flushed", nil, `{"ok":true}`); w.Code != 404 {
		t.Fatalf("route sans Flushed : %d", w.Code)
	}
	var got []bool
	s.opts.Flushed = func(ok bool) { got = append(got, ok) }
	s2, _ := newTestServer(t)
	s2.opts.Flushed = s.opts.Flushed
	var r struct{}
	histJSON(t, s2, "POST", "/api/desktop/flushed", `{"ok":true}`, &r)
	histJSON(t, s2, "POST", "/api/desktop/flushed", `{"ok":false}`, &r)
	if len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("résultats transmis : %v", got)
	}
	if w := do(s2, "POST", "/api/desktop/flushed", nil, `pas du json`); w.Code != 400 {
		t.Errorf("corps invalide : %d", w.Code)
	}
}
