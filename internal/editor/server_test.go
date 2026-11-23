package editor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "sectors"), 0o755))
	must(os.MkdirAll(filepath.Join(dir, "images"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte("name: A\nroutes:\n  - num: \"1\"\n    name: V\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "secret.jpg.txt"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.jpg"), []byte("x"), 0o644))
	s, err := New(Options{Dir: dir})
	must(err)
	s.setAllowedHosts("127.0.0.1:8080")
	return s, dir
}

func do(s *Server, method, url string, headers map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	for k, v := range headers {
		if k == "Host" {
			r.Host = v
			continue
		}
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestMediaRejectsEscape(t *testing.T) {
	s, _ := newTestServer(t)
	for _, u := range []string{
		"/media/..%2foutside.jpg", "/media/images/..%2f..%2foutside.jpg", "/media/%2e%2e/outside.jpg",
		"/media/topo.yaml", "/media/secret.jpg.txt", "/media//etc/passwd", "/media/images%5c..%5coutside.jpg",
	} {
		if w := do(s, "GET", u, nil, ""); w.Code == 200 {
			t.Errorf("%s : servi (%d)", u, w.Code)
		}
	}
}

func TestHostAndOriginGuard(t *testing.T) {
	s, _ := newTestServer(t)
	if w := do(s, "GET", "/api/topo", map[string]string{"Host": "evil.example:8080"}, ""); w.Code != 403 {
		t.Errorf("Host étranger : %d", w.Code)
	}
	if w := do(s, "POST", "/api/smooth", map[string]string{"Origin": "http://evil.example"}, `{}`); w.Code != 403 {
		t.Errorf("Origin étrangère : %d", w.Code)
	}
	if w := do(s, "GET", "/api/topo", nil, ""); w.Code != http.StatusOK {
		t.Errorf("requête légitime : %d", w.Code)
	}
}

func TestSaveOnlyTouchesSectorFile(t *testing.T) {
	s, dir := newTestServer(t)
	w := do(s, "GET", "/api/sector/a", nil, "")
	if w.Code != 200 {
		t.Fatalf("GET : %d %s", w.Code, w.Body)
	}
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	body := `{"mtime":"` + itoa(st.ModTime().UnixNano()) + `","name":"A2","description":"","routes":[{"orig":0,"num":"1","name":"V","line":{"photo":"","points":[[0.1,0.9],[2,-1]],"belays":[],"label":null}}]}`
	if w := do(s, "POST", "/api/sector/a", map[string]string{"Origin": "http://127.0.0.1:8080"}, body); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sectors", "01-a.yaml"))
	if !strings.Contains(string(b), "name: A2") || !strings.Contains(string(b), "points: [[0.1, 0.9], [1.0, 0.0]]") {
		t.Errorf("fichier inattendu (points bornés à [0,1]) :\n%s", b)
	}
	// secteur inconnu / identifiant hors dossier
	if w := do(s, "GET", "/api/sector/..%2ftopo", nil, ""); w.Code != 404 {
		t.Errorf("secteur inconnu : %d", w.Code)
	}
	// date périmée -> 409
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 409 {
		t.Errorf("conflit attendu, obtenu %d", w.Code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
