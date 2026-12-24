package editor

import (
	"context"
	"encoding/json"
	"github.com/puppetmaster/topos/internal/model"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	return newTestServerOpts(t, Options{})
}

// newTestServerOpts : newTestServer avec des options (Dir est imposé).
func newTestServerOpts(t *testing.T, o Options) (*Server, string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // compte GitHub : jamais celui de la machine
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
	o.Dir = dir
	s, err := New(o)
	must(err)
	s.setAllowedHosts("127.0.0.1:8080")
	s.setPreviewHosts("127.0.0.1:8081")
	return s, dir
}

func do(s *Server, method, url string, headers map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	if method != "GET" && method != "HEAD" {
		// comme un navigateur : Origin du serveur et corps JSON (sauf indication contraire ;
		// une valeur vide supprime l'en-tête)
		r.Header.Set("Origin", "http://127.0.0.1:8080")
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		switch {
		case k == "Host":
			r.Host = v
		case v == "":
			r.Header.Del(k)
		default:
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

// doPreview envoie une requête à l'écouteur de l'aperçu (127.0.0.1:8081).
func doPreview(s *Server, method, url string, headers map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "127.0.0.1:8081"
	for k, v := range headers {
		switch {
		case k == "Host":
			r.Host = v
		case v == "":
			r.Header.Del(k)
		default:
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	s.PreviewHandler().ServeHTTP(w, r)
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

func TestSmoothReturnsGradePositions(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"w":1000,"h":1000,"lines":[` +
		`{"key":"a","points":[[0.3,0.9],[0.3,0.1]],"label":null,"grade":"6a","grade_pos":null},` +
		`{"key":"b","points":[[0.6,0.9],[0.6,0.1]],"label":null,"grade":"7a","grade_pos":[0.7,0.4]},` +
		`{"key":"c","points":[[0.5,0.5]],"grade":"5a"}]}`
	w := do(s, "POST", "/api/smooth", nil, body)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var res map[string]smoothResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res["a"].D == "" || res["a"].GradePos[0] < 0.29 || res["a"].GradePos[0] > 0.31 {
		t.Errorf("tracé automatique : %+v", res)
	}
	if res["b"].GradePos != [2]float64{0.7, 0.4} {
		t.Errorf("position imposée non conservée : %+v", res["b"])
	}
}

func TestOverlayAPIRoundTrip(t *testing.T) {
	s, dir := newTestServer(t)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sector, []byte("name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func() (photoJSON, string) {
		w := do(s, "GET", "/api/sector/a", nil, "")
		if w.Code != 200 {
			t.Fatalf("GET : %d %s", w.Code, w.Body)
		}
		var v sectorJSON
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v.Photos[0], itoa(v.MTime)
	}
	post := func(mtime, overlay string) int {
		body := `{"mtime":"` + mtime + `","name":"A","description":"","routes":[],"photos":[{"id":"main","overlay":` + overlay + `,"references":[]}]}`
		w := do(s, "POST", "/api/sector/a", nil, body)
		if w.Code != 200 {
			t.Log(w.Body.String())
		}
		return w.Code
	}
	p, mt := get()
	if p.Overlay != "" { // automatique
		t.Fatalf("défaut : %q", p.Overlay)
	}
	if c := post(mt, `"hidden"`); c != 400 {
		t.Errorf("overlay invalide : %d", c)
	}
	if b, _ := os.ReadFile(sector); strings.Contains(string(b), "overlay") {
		t.Error("fichier modifié par une requête refusée")
	}
	if c := post(mt, `"none"`); c != 200 {
		t.Fatalf("POST none : %d", c)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "overlay: none") {
		t.Errorf("non écrit :\n%s", b)
	}
	p, mt = get()
	if p.Overlay != "none" {
		t.Fatalf("relecture : %q", p.Overlay)
	}
	if c := post(mt, `"full"`); c != 200 {
		t.Fatalf("POST full : %d", c)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "overlay: full") {
		t.Errorf("full choisi non écrit :\n%s", b)
	}
	p, mt = get()
	if p.Overlay != "full" {
		t.Errorf("relecture full : %q", p.Overlay)
	}
	// vide : automatique, clé retirée
	if c := post(mt, `""`); c != 200 {
		t.Fatalf("POST vide : %d", c)
	}
	if b, _ := os.ReadFile(sector); strings.Contains(string(b), "overlay") {
		t.Errorf("clé conservée pour vide :\n%s", b)
	}
	if p, _ = get(); p.Overlay != "" {
		t.Errorf("relecture vide : %q", p.Overlay)
	}
}

func TestSmoothReturnsNamePath(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"w":1000,"h":500,"lines":[` +
		`{"key":"a","points":[[0.3,0.9],[0.3,0.1]],"grade":"6a","name":"La TD-","name_at":0.6,"name_side":"left"},` +
		`{"key":"b","points":[[0.6,0.9],[0.6,0.1]],"grade":"7a"}]}`
	w := do(s, "POST", "/api/smooth", nil, body)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var res map[string]smoothResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res["a"].NamePath, "M") || !strings.Contains(res["a"].NamePath, " L") || res["a"].NameScale <= 0 {
		t.Errorf("nom absent : %+v", res["a"])
	}
	if res["b"].NamePath != "" {
		t.Errorf("voie sans nom : %+v", res["b"])
	}
	if w := do(s, "POST", "/api/smooth", nil, `{"w":1,"h":1,"lines":[{"key":"a","points":[[0,0],[1,1]],"name":"x","name_side":"top"}]}`); w.Code != 400 {
		t.Errorf("côté invalide : %d", w.Code)
	}
}

func TestSaveNameOnLineValidation(t *testing.T) {
	s, dir := newTestServer(t)
	st, _ := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	post := func(extra string) (int, string) {
		st, _ = os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
		body := `{"mtime":"` + itoa(st.ModTime().UnixNano()) + `","name":"A","description":"","routes":[{"orig":0,"num":"1","name":"V","line":{"photo":"","points":[[0.1,0.9],[0.2,0.1]],"belays":[],"label":null,` + extra + `}}]}`
		w := do(s, "POST", "/api/sector/a", nil, body)
		b, _ := os.ReadFile(filepath.Join(dir, "sectors", "01-a.yaml"))
		return w.Code, string(b)
	}
	if c, _ := post(`"name":true,"name_at":1.5`); c != 400 {
		t.Errorf("name_at invalide : %d", c)
	}
	if c, _ := post(`"name":true,"name_side":"haut"`); c != 400 {
		t.Errorf("name_side invalide : %d", c)
	}
	c, b := post(`"name":true,"name_at":0.4,"name_side":"right"`)
	if c != 200 || !strings.Contains(b, "name: true") || !strings.Contains(b, "name_at: 0.4") || !strings.Contains(b, "name_side: right") {
		t.Errorf("écriture : %d\n%s", c, b)
	}
}

func TestSmoothAcceptsTextScale(t *testing.T) {
	s, _ := newTestServer(t)
	line := func(extra string) string {
		return `{"key":"a","points":[[0.5,0.9],[0.5,0.1]],"grade":"6a","name":"Le nom","name_at":0.5,"name_side":"left"` + extra + `}`
	}
	smooth := func(scale, extra string) (map[string]smoothResult, int) {
		body := `{"w":1000,"h":1000,` + scale + `"lines":[` + line(extra) + `]}`
		w := do(s, "POST", "/api/smooth", nil, body)
		var res map[string]smoothResult
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		return res, w.Code
	}
	base, c := smooth("", "")
	if c != 200 {
		t.Fatalf("%d", c)
	}
	if r := base["a"]; r.GradeScale != 1 || r.BadgeScale != 1 || r.NameScale != 1 {
		t.Errorf("défauts : %+v", r)
	}
	big, _ := smooth(`"text_scale":{"grade":2,"name":1.5,"badge":0.5},`, `,"name_size":2`)
	r := big["a"]
	if r.GradeScale != 2 || r.BadgeScale != 0.5 || r.NameScale != 3 {
		t.Errorf("facteurs : %+v", r)
	}
	if r.NamePath == base["a"].NamePath {
		t.Error("le chemin du nom n'a pas changé")
	}
	for _, bad := range []struct{ scale, extra string }{
		{`"text_scale":{"grade":0.1,"name":1,"badge":1},`, ""},
		{`"text_scale":{"grade":1,"name":4,"badge":1},`, ""},
		{`"text_scale":{"grade":1,"name":1,"badge":0},`, ""},
		{"", `,"name_size":3.5`},
		{"", `,"name_size":-1`},
	} {
		if _, c := smooth(bad.scale, bad.extra); c != 400 {
			t.Errorf("%s %s : code %d", bad.scale, bad.extra, c)
		}
	}
}

func TestTextScaleAPIRoundTrip(t *testing.T) {
	s, dir := newTestServer(t)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sector, []byte("name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes:\n  - num: \"1\"\n    name: V\n    grade: 6a\n    line: { photo: main, points: [[0.1, 0.9], [0.2, 0.1]], name: true }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func() (sectorJSON, string) {
		w := do(s, "GET", "/api/sector/a", nil, "")
		var v sectorJSON
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
			t.Fatalf("GET : %d %v %s", w.Code, err, w.Body)
		}
		return v, itoa(v.MTime)
	}
	post := func(mtime, ts, size string) int {
		body := `{"mtime":"` + mtime + `","name":"A","description":"","routes":[{"orig":0,"num":"1","name":"V","grade":"6a","line":{"photo":"main","points":[[0.1,0.9],[0.2,0.1]],"belays":[],"label":null,"name":true,"name_size":` + size + `}}],` +
			`"photos":[{"id":"main","text_scale":` + ts + `,"references":[]}]}`
		w := do(s, "POST", "/api/sector/a", nil, body)
		if w.Code != 200 {
			t.Log(w.Body.String())
		}
		return w.Code
	}
	v, mt := get()
	if v.Photos[0].TextScale != (model.TextScale{Grade: 1, Name: 1, Badge: 1}) || v.Routes[0].Line.NameSize != nil {
		t.Fatalf("défauts : %+v %v", v.Photos[0].TextScale, v.Routes[0].Line.NameSize)
	}
	before, _ := os.ReadFile(sector)
	if c := post(mt, `{"grade":5,"name":1,"badge":1}`, "null"); c != 400 {
		t.Errorf("text_scale invalide : %d", c)
	}
	if c := post(mt, `{"grade":1,"name":1,"badge":1}`, "0.1"); c != 400 {
		t.Errorf("name_size invalide : %d", c)
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	if c := post(mt, `{"grade":1.5,"name":1.2,"badge":0.8}`, "1.3"); c != 200 {
		t.Fatalf("POST : %d", c)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), "grade: 1.5") || !strings.Contains(string(b), "badge: 0.8") || !strings.Contains(string(b), "name_size: 1.3") {
		t.Errorf("non écrit :\n%s", b)
	}
	v, mt = get()
	if v.Photos[0].TextScale != (model.TextScale{Grade: 1.5, Name: 1.2, Badge: 0.8}) || v.Routes[0].Line.NameSize == nil || *v.Routes[0].Line.NameSize != 1.3 {
		t.Fatalf("relecture : %+v %v", v.Photos[0].TextScale, v.Routes[0].Line.NameSize)
	}
	// retour à 1 : clés retirées
	if c := post(mt, `{"grade":1,"name":1,"badge":1}`, "null"); c != 200 {
		t.Fatalf("POST 1 : %d", c)
	}
	if b, _ = os.ReadFile(sector); strings.Contains(string(b), "text_scale") || strings.Contains(string(b), "name_size") {
		t.Errorf("clés conservées :\n%s", b)
	}
	// /api/topo expose les défauts du thème
	w := do(s, "GET", "/api/topo", nil, "")
	var tp struct {
		Text struct{ Grade, Name, Badge float64 } `json:"text"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tp); err != nil || tp.Text.Grade != 1 || tp.Text.Name != 1 || tp.Text.Badge != 1 {
		t.Errorf("/api/topo text : %v %+v", err, tp.Text)
	}
}

// Une donnée refusée par la validation du modèle est une 400, pas une 500.
func TestInvalidEditIs400(t *testing.T) {
	s, dir := newTestServer(t)
	st, err := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"mtime":"` + itoa(st.ModTime().UnixNano()) + `","name":"A","description":"","routes":[{"orig":5,"num":"1","name":"V"}]}`
	w := do(s, "POST", "/api/sector/a", nil, body)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "référence d'origine") {
		t.Errorf("message : %s", w.Body)
	}
}

func TestLoopbackAndHostnameHosts(t *testing.T) {
	for _, a := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		if !isLoopback(a) {
			t.Errorf("isLoopback(%q) = false", a)
		}
	}
	if isLoopback("192.0.2.1:8080") {
		t.Error("adresse publique vue comme locale")
	}
	allowed, port := hostsFor("mabox.lan:9000")
	if port != "9000" || !allowed["mabox.lan:9000"] {
		t.Errorf("hostname d'écoute absent : %v", allowed)
	}
}

func TestEventsSubscriberCap(t *testing.T) {
	s, _ := newTestServer(t)
	for i := 0; i < maxSubscribers; i++ {
		s.subs[make(chan string)] = ""
	}
	w := doPreview(s, "GET", "/_events", nil, "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d", w.Code)
	}
}

// Flux d'événements de l'aperçu : un compte n'occupe pas toutes les places (A-21 de l'audit) ;
// un autre compte passe encore, et une requête sans compte n'est pas plafonnée par compte.
func TestPreviewEventsPerAccountCap(t *testing.T) {
	s, _ := newTestServerOpts(t, Options{Identify: func(r *http.Request) (string, string, bool) {
		id := r.Header.Get("X-User")
		return id, id, id != ""
	}})
	for range maxSubscribersPerAccount {
		s.subs[make(chan string)] = "u1"
	}
	if w := doPreview(s, "GET", "/_events", map[string]string{"X-User": "u1"}, ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("compte au plafond : %d", w.Code)
	}
	stream := func(user string) int {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		r := httptest.NewRequest("GET", "/_events", nil).WithContext(ctx)
		r.Host = "127.0.0.1:8081"
		if user != "" {
			r.Header.Set("X-User", user)
		}
		w := httptest.NewRecorder()
		s.PreviewHandler().ServeHTTP(w, r) // le flux dure jusqu'à l'annulation
		return w.Code
	}
	if code := stream("u2"); code != 200 {
		t.Errorf("autre compte : %d", code)
	}
	if code := stream(""); code != 200 {
		t.Errorf("sans compte : %d", code)
	}
}

// Voies voisines : enregistrées (sans tracé : ignorées), relues avec le numéro préfixé de leur
// secteur ; l'abréviation du secteur s'écrit et se borne.
func TestSaveBordersAndAbbr(t *testing.T) {
	s, dir := newTestServer(t)
	if err := os.WriteFile(filepath.Join(dir, "sectors", "02-b.yaml"), []byte("name: Le Bout\nroutes:\n  - num: \"3\"\n    name: Fissure\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte("name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes:\n  - num: \"1\"\n    name: V\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func() sectorJSON {
		t.Helper()
		w := do(s, "GET", "/api/sector/a", nil, "")
		if w.Code != 200 {
			t.Fatalf("GET : %d %s", w.Code, w.Body)
		}
		var v sectorJSON
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := get()
	if len(v.Neighbors) != 1 || v.Neighbors[0].Short != "B" || len(v.Neighbors[0].Routes) != 1 || v.Short != "A" {
		t.Fatalf("secteurs voisins : %+v (short %q)", v.Neighbors, v.Short)
	}
	post := func(extra string) int {
		t.Helper()
		body := `{"mtime":"` + itoa(get().MTime) + `","name":"A","description":"","routes":[{"orig":0,"num":"1","name":"V"}]` + extra + `}`
		w := do(s, "POST", "/api/sector/a", nil, body)
		if w.Code != 200 {
			t.Log(w.Body.String())
		}
		return w.Code
	}
	if c := post(`,"abbr":"Abcde"`); c != 400 {
		t.Errorf("abréviation trop longue : %d", c)
	}
	if c := post(`,"abbr":"AA","borders":[{"sector":"b","route":"3","line":{"photo":"main","points":[[0.1,0.9],[0.1,0.1]],"belays":[],"label":null,"labels":[0.5]}},{"sector":"b","route":"3","line":null}]`); c != 200 {
		t.Fatalf("POST : %d", c)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sectors", "01-a.yaml"))
	if !strings.Contains(string(b), "abbr: AA") || strings.Count(string(b), "sector: b") != 1 || !strings.Contains(string(b), "labels: [0.5]") {
		t.Errorf("fichier inattendu :\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.HasPrefix(string(b), "format: 3\n") {
		t.Errorf("topo.yaml non passé au format 3 :\n%s", b)
	}
	v = get()
	if len(v.Borders) != 1 || v.Borders[0].Num != "B3" || v.Borders[0].Name != "Fissure" || v.Borders[0].SectorName != "Le Bout" || v.Borders[0].Line == nil {
		t.Errorf("relecture : %+v", v.Borders)
	}
	if c := post(`,"borders":[]`); c != 200 {
		t.Fatalf("retrait : %d", c)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sectors", "01-a.yaml")); strings.Contains(string(b), "borders") {
		t.Errorf("voies voisines non retirées :\n%s", b)
	}
}
