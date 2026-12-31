package editor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Affiche d'un site : préparée depuis ses informations (le topo passe au format 14), construite à la demande, retirée ; un
// client qui n'en parle pas n'y touche pas.
func TestPosterAPI(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	for name, body := range map[string]string{"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n",
		"sites/a/sectors/01-x.yaml": "name: X\nroutes:\n  - { num: \"1\", name: Belle, grade: 6a }\n"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.setAllowedHosts("127.0.0.1:8080")
	s.setPreviewHosts("127.0.0.1:8081")
	scope := ""
	s.renderPDF = func(_ context.Context, rc *render.Context) error {
		scope = rc.PDFScope
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, rc.Topo.FileBase()+".pdf", []byte("%PDF-1.7 affiche"), 0o644)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	save := func(extra string, code int) {
		t.Helper()
		var m map[string]any
		getJSON(t, s, "/api/site/a", 200, &m)
		post(t, s, "/api/site/a", `{"mtime":"`+m["mtime"].(string)+`","name":"Alpha"`+extra+`}`, code)
	}
	post(t, s, "/api/pdf", `{"poster":"a"}`, 400) // pas encore demandée
	save(`,"poster":{"credit":"Marie","sectors":{"x":[0.5,2]}}`, 400)
	save(`,"poster":{"credit":"Marie","sectors":{"x":[0.5,0.25]}}`, 200)
	if y := read("sites/a/site.yaml"); !strings.Contains(y, "x: [0.5, 0.25]") || !strings.Contains(read("topo.yaml"), "format: 14") {
		t.Fatalf("écrit : %s", y)
	}
	if w := do(s, "GET", "/api/poster/a", nil, ""); w.Code != 404 {
		t.Fatalf("avant la construction : %d", w.Code)
	}
	m := post(t, s, "/api/pdf", `{"poster":"a"}`, 200)
	if u, _ := m["url"].(string); !strings.HasPrefix(u, "/api/poster/a?v=") || scope != "poster" {
		t.Fatalf("réponse %v, périmètre %q", m, scope)
	}
	if w := do(s, "GET", "/api/poster/a", nil, ""); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "-affiche.pdf") {
		t.Fatalf("service : %d %v", w.Code, w.Header())
	}
	save("", 200)
	if !strings.Contains(read("sites/a/site.yaml"), "poster:") {
		t.Error("affiche perdue par un client qui n'en parle pas")
	}
	save(`,"poster":null`, 200)
	if strings.Contains(read("sites/a/site.yaml"), "poster") {
		t.Error("affiche non retirée")
	}
}
