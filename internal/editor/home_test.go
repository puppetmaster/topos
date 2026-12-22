package editor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/recent"
)

// Accueil : premier lancement (trois choix, « Vos topos en ligne » prévu) ; POST /action/example copie le topo
// d'exemple et l'ouvre, seulement avec l'en-tête de l'accueil.
func TestHomeExample(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Topos")
	var opened string
	sw := &LocalSwitcher{Recent: &recent.List{}, Current: func() string { return "" }, RootDir: root,
		Switch: func(d string) (string, error) { opened = d; return "", nil }}
	h := HomeHandler(HomeOptions{Switcher: sw, Version: "test"})
	call := func(method, path string, hdr bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		if hdr {
			r.Header.Set(HomeHeader, "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	page := call("GET", "/", false).Body.String()
	for _, want := range []string{"Créer mon premier topo", "Explorer l'exemple", "J'ai déjà un topo en ligne", "Vos topos en ligne"} {
		if !strings.Contains(page, want) {
			t.Errorf("accueil sans « %s »", want)
		}
	}
	var p Places
	if w := call("GET", "/action/places", false); json.Unmarshal(w.Body.Bytes(), &p) != nil || !p.Example {
		t.Errorf("places : %s", w.Body)
	}
	if w := call("POST", "/action/example", false); w.Code != http.StatusForbidden || opened != "" {
		t.Errorf("sans en-tête : %d %q", w.Code, opened)
	}
	if w := call("POST", "/action/example", true); w.Code != 200 || opened != filepath.Join(root, ExampleDir) || !isWorkspaceDir(opened) {
		t.Errorf("exemple : %d %s %q", w.Code, w.Body, opened)
	}
}
