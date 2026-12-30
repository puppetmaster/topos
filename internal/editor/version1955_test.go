package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Case « Proposer aussi la version 1955 » (Apparence) : écrite dans topo.yaml, seule ou avec un réglage du thème, que
// celui-ci soit embarqué ou local ; le PDF 1955 se construit alors à la demande, dans ce style, sans changer le topo.
func TestVersion1955Setting(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	for name, body := range map[string]string{
		"topo.yaml":         "title: T\nlangs: [en]\n",
		"sectors/01-x.yaml": "name: X\nphotos:\n  - {id: main, file: ../images/p.jpg, schema: [{kind: corner, points: [[0.5, 0.1], [0.5, 0.6]]}]}\nroutes:\n  - {num: \"1\", name: A, grade: 6a}\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 80, 60), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.setAllowedHosts("127.0.0.1:8080")
	s.setPreviewHosts("127.0.0.1:8081")
	var styles []string
	s.renderPDF = func(_ context.Context, rc *render.Context) error {
		styles = append(styles, rc.Topo.Lang+" "+rc.Theme.RouteLayout())
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, rc.Topo.FileBase()+".pdf", []byte("%PDF-1.7 1955"), 0o644)
	}
	save := func(overrides, extra string, code int) {
		t.Helper()
		body := strings.TrimSuffix(themeBody(getTheme(t, s), overrides), "}") + extra + "}"
		if w := do(s, "POST", "/api/theme", nil, body); w.Code != code {
			t.Fatalf("%s %s : %d %s", overrides, extra, w.Code, w.Body)
		}
	}
	topoYAML := func() string { return readFile(t, filepath.Join(dir, "topo.yaml")) }

	if m := getTheme(t, s); m["version_1955"] != false || m["drawings"] != true || m["mode"] != "embedded" {
		t.Fatalf("départ : %v %v %v", m["version_1955"], m["drawings"], m["mode"])
	}
	post(t, s, "/api/pdf", `{"v1955":true}`, 400) // pas encore proposée
	// thème embarqué, la case seule : aucun thème local créé
	save(`{}`, `,"version_1955":true`, 200)
	if y := topoYAML(); !strings.Contains(y, "version_1955: true") || !strings.Contains(y, "format: 13") || strings.Contains(y, "theme:") {
		t.Errorf("topo.yaml :\n%s", y)
	}
	// un autre réglage ne la touche pas ; la case et un réglage ensemble, thème embarqué puis local
	save(`{"text":{"grade":1.2}}`, ``, 200)
	if m := getTheme(t, s); m["version_1955"] != true || m["mode"] != "local" {
		t.Errorf("après un réglage : %v %v", m["version_1955"], m["mode"])
	}
	save(`{"text":{"grade":1.3}}`, `,"version_1955":false`, 200)
	if y := topoYAML(); strings.Contains(y, "version_1955") || !strings.Contains(y, "theme: theme") {
		t.Errorf("topo.yaml :\n%s", y)
	}
	save(`{}`, `,"version_1955":true`, 200)
	// topo.yaml changé ailleurs : refusé
	m := getTheme(t, s)
	m["topo_mtime"] = "5"
	if w := do(s, "POST", "/api/theme", nil, strings.TrimSuffix(themeBody(m, `{}`), "}")+`,"version_1955":false}`); w.Code != 409 {
		t.Errorf("conflit : %d %s", w.Code, w.Body)
	}

	var tj map[string]any
	if err := json.Unmarshal(do(s, "GET", "/api/topo", nil, "").Body.Bytes(), &tj); err != nil || tj["version1955"] != true {
		t.Errorf("/api/topo : %v (%v)", tj["version1955"], err)
	}
	if w := do(s, "GET", "/api/pdf-1955", nil, ""); w.Code != 404 {
		t.Errorf("avant construction : %d", w.Code)
	}
	for _, lang := range []string{"", "en"} {
		u, _ := post(t, s, "/api/pdf", `{"v1955":true,"lang":"`+lang+`"}`, 200)["url"].(string)
		if w := do(s, "GET", u, nil, ""); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "-1955.pdf") {
			t.Errorf("%s : %d %q", u, w.Code, w.Header().Get("Content-Disposition"))
		}
	}
	if got := strings.Join(styles, ","); got != "fr typed,en typed" {
		t.Errorf("constructions : %s", got)
	}
	post(t, s, "/api/pdf", `{"v1955":true,"lang":"de"}`, 400)
}
