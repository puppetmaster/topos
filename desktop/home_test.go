package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Accueil : le bouton « Ouvrir depuis GitHub ou Codeberg » ; la liste des dépôts sans
// compte connecté est vide (l'accueil propose alors une adresse) ; une action sans
// l'en-tête de l'application est refusée.
func TestHomeForge(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // aucun compte, aucun dossier récent
	t.Setenv("HOME", t.TempDir())
	d := &desk{cfg: loadConfig()}
	h := d.home()
	get := func(u string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", u, nil))
		return w
	}
	if w := get("/"); w.Code != 200 || !strings.Contains(w.Body.String(), "Ouvrir depuis GitHub ou Codeberg") {
		t.Fatalf("accueil : %d", w.Code)
	}
	w := get("/action/repos")
	var j struct {
		Account *struct{ Login string }
		Repos   []any
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &j) != nil || j.Account != nil || j.Repos == nil || len(j.Repos) != 0 {
		t.Errorf("dépôts sans compte : %d %s", w.Code, w.Body)
	}
	r := httptest.NewRequest("POST", "/action/clone", strings.NewReader(`{"repo":"moi/t"}`))
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != http.StatusForbidden {
		t.Errorf("action sans en-tête : %d", rw.Code)
	}
}
