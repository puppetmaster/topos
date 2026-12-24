package editor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/testimg"
)

func topoUpload(t *testing.T, s *Server, fields map[string]string, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	return do(s, "POST", "/api/topo/upload", map[string]string{"Content-Type": mw.FormDataContentType()}, body.String())
}

func getMeta(t *testing.T, s *Server) map[string]any {
	t.Helper()
	w := do(s, "GET", "/api/topo/meta", nil, "")
	if w.Code != 200 {
		t.Fatalf("meta : %d %s", w.Code, w.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func saveTopoReq(m map[string]any, extra string) string {
	return `{"topo_mtime":"` + m["topo_mtime"].(string) + `","title":"T","pdf":{}` + extra + `}`
}

func TestTopoMetaAndSaveAPI(t *testing.T) {
	s, dir := newTestServer(t)
	if err := os.WriteFile(filepath.Join(dir, "images", "c.jpg"), jpegBytes(t, 40, 30), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("# topo\ntitle: T   # titre\ntheme: default\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := getMeta(t, s)
	if m["title"] != "T" || m["lang"] != "fr" || m["grading"] != "french" {
		t.Fatalf("meta : %v", m)
	}
	body := saveTopoReq(m, `,"subtitle":"Sub","date":"2026-01","lang":"en","license":"CC BY 4.0","cover":"images/c.jpg","cover_title":false,`+
		`"panorama":{"image":"images/c.jpg","caption":"P"},"location":{"lat":47.1,"lon":4.7},`+
		`"authors":[{"orig":-1,"role":"Auteur","names":["Jean","Anne"]}],"intro":{"text":"Salut **toi**","mtime":"0"}`)
	body = strings.Replace(body, `"pdf":{}`, `"pdf":{"paper":"a5","orientation":"portrait"}`, 1)
	w := do(s, "POST", "/api/topo", nil, body)
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	for _, want := range []string{"# topo", "subtitle: Sub", "lang: en", "cover_title: false", "paper: a5", "orientation: portrait", "intro: intro.md", "role: Auteur", "lat: 47.1"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manque %q :\n%s", want, b)
		}
	}
	if ib, _ := os.ReadFile(filepath.Join(dir, "intro.md")); string(ib) != "Salut **toi**\n" {
		t.Errorf("intro : %q", ib)
	}
	m2 := getMeta(t, s)
	if m2["license_url"] != "https://creativecommons.org/licenses/by/4.0/" || m2["cover_title"] != false || m2["cover_url"] == "" {
		t.Errorf("relecture : %v", m2)
	}
	if intro := m2["intro"].(map[string]any); intro["text"] != "Salut **toi**\n" || intro["mtime"] == "0" {
		t.Errorf("intro relue : %v", intro)
	}
}

func TestTopoSaveErrors(t *testing.T) {
	s, dir := newTestServer(t)
	before, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	m := getMeta(t, s)
	for name, extra := range map[string]string{
		"date":    `,"date":"2025-13"`,
		"lat":     `,"location":{"lat":95,"lon":0}`,
		"grading": `,"grading":"nope"`,
		"lang":    `,"lang":"de"`,
		"paper":   `,"pdf":{"paper":"a3"}`,
		"cover":   `,"cover":"../outside.jpg"`,
		"inconnu": `,"foo":1`,
	} {
		body := saveTopoReq(m, extra)
		if name == "paper" {
			body = strings.Replace(body, `"pdf":{}`, "", 1)
		}
		w := do(s, "POST", "/api/topo", nil, body)
		if w.Code != 400 {
			t.Errorf("%s : %d %s", name, w.Code, w.Body)
		} else if name != "inconnu" && !strings.Contains(w.Body.String(), "error") {
			t.Errorf("%s : pas de message", name)
		}
	}
	// message français
	w := do(s, "POST", "/api/topo", nil, saveTopoReq(m, `,"date":"hier"`))
	if !strings.Contains(w.Body.String(), "invalide") {
		t.Errorf("message : %s", w.Body)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !bytes.Equal(before, after) {
		t.Error("topo.yaml modifié par une requête refusée")
	}
	// sans topo_mtime
	if w := do(s, "POST", "/api/topo", nil, `{"title":"T"}`); w.Code != 400 {
		t.Errorf("sans mtime : %d", w.Code)
	}
	// conflit
	if w := do(s, "POST", "/api/topo", nil, `{"topo_mtime":"1","title":"T"}`); w.Code != 409 {
		t.Errorf("conflit : %d %s", w.Code, w.Body)
	}
	// conflit sur l'introduction
	_ = os.WriteFile(filepath.Join(dir, "intro.md"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\nintro: intro.md\n"), 0o644)
	m = getMeta(t, s)
	if w := do(s, "POST", "/api/topo", nil, saveTopoReq(m, `,"intro":{"text":"b","mtime":"5"}`)); w.Code != 409 {
		t.Errorf("conflit intro : %d %s", w.Code, w.Body)
	}
}

func TestTopoSaveSecurity(t *testing.T) {
	s, dir := newTestServer(t)
	m := getMeta(t, s)
	body := saveTopoReq(m, `,"subtitle":"x"`)
	// origine étrangère, ni Origin ni Sec-Fetch-Site, corps non JSON : refusés
	if w := do(s, "POST", "/api/topo", map[string]string{"Origin": "http://evil.example"}, body); w.Code != 403 {
		t.Errorf("origine étrangère : %d", w.Code)
	}
	if w := do(s, "POST", "/api/topo", map[string]string{"Origin": ""}, body); w.Code != 403 {
		t.Errorf("sans origine : %d", w.Code)
	}
	if w := do(s, "POST", "/api/topo", map[string]string{"Content-Type": "text/plain"}, body); w.Code != 415 {
		t.Errorf("text/plain : %d", w.Code)
	}
	if w := do(s, "POST", "/api/markdown", map[string]string{"Origin": "http://evil.example"}, `{"text":"x"}`); w.Code != 403 {
		t.Errorf("markdown inter-origine : %d", w.Code)
	}
	if w := topoUploadCross(t, s); w.Code != 403 {
		t.Errorf("upload inter-origine : %d", w.Code)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); strings.Contains(string(b), "subtitle") {
		t.Error("topo.yaml modifié")
	}
}

func topoUploadCross(t *testing.T, s *Server) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", "cover")
	fw, _ := mw.CreateFormFile("file", "x.jpg")
	_, _ = fw.Write(jpegBytes(t, 10, 10))
	_ = mw.Close()
	return do(s, "POST", "/api/topo/upload", map[string]string{"Content-Type": mw.FormDataContentType(), "Origin": "http://evil.example"}, body.String())
}

func TestTopoIntroSymlinkAPI(t *testing.T) {
	s, dir := newTestServer(t)
	victim := filepath.Join(t.TempDir(), "victim.md")
	_ = os.WriteFile(victim, []byte("intact"), 0o644)
	if err := os.Symlink(victim, filepath.Join(dir, "intro.md")); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\nintro: intro.md\n"), 0o644)
	m := map[string]any{"topo_mtime": itoa(mtimeOf(t, filepath.Join(dir, "topo.yaml")))}
	w := do(s, "POST", "/api/topo", nil, saveTopoReq(m, `,"intro":{"text":"pwned","mtime":"0"}`))
	if w.Code == 200 {
		t.Errorf("accepté : %s", w.Body)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("lien suivi : %q", b)
	}
}

func mtimeOf(t *testing.T, p string) int64 {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime().UnixNano()
}

func TestSectorSaveValidationIs400(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	body := saveBody(v, `,"routes":[{"orig":99,"num":"1","name":"V1","grade":"6a"}]`)
	w := do(s, "POST", "/api/sector/a", nil, body)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "référence d'origine") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	_ = sector
}

func TestImagesListingConfined(t *testing.T) {
	s, dir := newTestServer(t)
	img := jpegBytes(t, 40, 30)
	for _, f := range []string{"b.jpg", "a.png.jpg", "notes.txt", ".hidden.jpg"} {
		_ = os.WriteFile(filepath.Join(dir, "images", f), img, 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "images", "broken.jpg"), []byte("pas une image"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "images", "refs"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "images", "refs", "r.jpg"), img, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "top.jpg"), img, 0o644) // hors de images/
	outside := filepath.Join(t.TempDir(), "out.jpg")
	_ = os.WriteFile(outside, img, 0o644)
	_ = os.Symlink(outside, filepath.Join(dir, "images", "link.jpg"))
	_ = os.Symlink(filepath.Join(dir, "top.jpg"), filepath.Join(dir, "images", "inlink.jpg"))
	list := func() []imageEntry {
		w := do(s, "GET", "/api/images", nil, "")
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		var r struct {
			Images []imageEntry `json:"images"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r.Images
	}
	got := list()
	var names []string
	for _, e := range got {
		names = append(names, e.Path)
		if e.W != 40 || e.H != 30 || !strings.HasPrefix(e.URL, "/media/images/") || !strings.HasSuffix(e.Thumb, "?w=240") {
			t.Errorf("entrée : %+v", e)
		}
	}
	if strings.Join(names, ",") != "images/a.png.jpg,images/b.jpg" {
		t.Errorf("liste : %v", names)
	}
	// images/ remplacé par un lien : aucune liste
	victim := t.TempDir()
	_ = os.WriteFile(filepath.Join(victim, "v.jpg"), img, 0o644)
	_ = os.RemoveAll(filepath.Join(dir, "images"))
	if err := os.Symlink(victim, filepath.Join(dir, "images")); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 0 {
		t.Errorf("liste via un lien : %v", got)
	}
}

// TestMediaWidthTiers : /media/…?w=N sert la plus petite largeur de palier qui couvre N : un lecteur ne peut
// pas remplir le cache d'images de variantes à largeur libre.
func TestMediaWidthTiers(t *testing.T) {
	cases := map[int]int{32: 240, 64: 240, 240: 240, 241: 320, 700: 1024, 1025: 1600, 3000: 4096, 4096: 4096}
	for n, want := range cases {
		if got := mediaWidth(n); got != want {
			t.Errorf("mediaWidth(%d) = %d, attendu %d", n, got, want)
		}
	}
	s, dir := newTestServer(t)
	_ = os.WriteFile(filepath.Join(dir, "images", "big.jpg"), jpegBytes(t, 4000, 100), 0o644)
	// deux largeurs voisines tombent sur le même palier : la même variante
	var first []byte
	for _, n := range []int{250, 300, 320} {
		w := do(s, "GET", fmt.Sprintf("/media/images/big.jpg?w=%d", n), nil, "")
		if w.Code != 200 {
			t.Fatalf("w=%d : %d", n, w.Code)
		}
		if first == nil {
			first = w.Body.Bytes()
		} else if !bytes.Equal(first, w.Body.Bytes()) {
			t.Errorf("w=%d : variante différente de celle du palier 320", n)
		}
	}
	for _, q := range []string{"w=0", "w=31", "w=4097", "w=abc"} {
		if w := do(s, "GET", "/media/images/big.jpg?"+q, nil, ""); w.Code != 400 {
			t.Errorf("%s : %d", q, w.Code)
		}
	}
}

func TestMediaThumbnail(t *testing.T) {
	s, dir := newTestServer(t)
	_ = os.WriteFile(filepath.Join(dir, "images", "big.jpg"), jpegBytes(t, 400, 300), 0o644)
	w := do(s, "GET", "/media/images/big.jpg?w=64", nil, "")
	if w.Code != 200 || w.Body.Len() == 0 || w.Body.Len() >= len(jpegBytes(t, 400, 300)) {
		t.Errorf("vignette : %d %d", w.Code, w.Body.Len())
	}
	for _, q := range []string{"w=0", "w=99999", "w=abc", "w=4097"} {
		if w := do(s, "GET", "/media/images/big.jpg?"+q, nil, ""); w.Code != 400 {
			t.Errorf("%s : %d", q, w.Code)
		}
	}
	// dernier palier de l'éditeur (MEDIA_TIERS) : jamais agrandi au-delà de l'original
	if w := do(s, "GET", "/media/images/big.jpg?w=4096", nil, ""); w.Code != 200 {
		t.Errorf("w=4096 : %d", w.Code)
	}
}

func TestCoverUpload(t *testing.T) {
	s, dir := newTestServer(t)
	w := topoUpload(t, s, map[string]string{"kind": "cover"}, "Ma Couverture.JPG", jpegBytes(t, 50, 40))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var e imageEntry
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if e.Path != "images/ma-couverture.jpg" || e.W != 50 || e.Thumb == "" {
		t.Errorf("réponse : %+v", e)
	}
	// même nom : réservé unique, jamais écrasé
	w = topoUpload(t, s, map[string]string{"kind": "panorama"}, "Ma Couverture.jpg", jpegBytes(t, 20, 20))
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if w.Code != 200 || e.Path != "images/ma-couverture-2.jpg" {
		t.Errorf("second envoi : %d %+v", w.Code, e)
	}
	// nom vide : nom par défaut selon le type
	w = topoUpload(t, s, map[string]string{"kind": "panorama"}, "***.jpg", jpegBytes(t, 20, 20))
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if e.Path != "images/panorama.jpg" {
		t.Errorf("nom par défaut : %+v", e)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); strings.Contains(string(b), "cover") {
		t.Error("topo.yaml touché par l'envoi")
	}
	// refus
	if w := topoUpload(t, s, map[string]string{"kind": "autre"}, "x.jpg", jpegBytes(t, 20, 20)); w.Code != 400 {
		t.Errorf("type inconnu : %d", w.Code)
	}
	if w := topoUpload(t, s, map[string]string{"kind": "cover"}, "x.jpg", []byte("<script>")); w.Code != 400 {
		t.Errorf("pas une image : %d", w.Code)
	}
	if w := topoUpload(t, s, map[string]string{"kind": "cover"}, "bomb.png", testimg.BombPNG(20000, 20000)); w.Code != 413 {
		t.Errorf("bombe : %d", w.Code)
	}
	if w := topoUpload(t, s, map[string]string{"kind": "cover"}, "big16.png", testimg.BombPNG16(8900, 8000)); w.Code != 413 {
		t.Errorf("mémoire : %d", w.Code)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "images")); len(entries) != 3 {
		t.Errorf("fichiers inattendus : %v", entries)
	}
}

func TestCoverUploadRefusesSymlinkedImagesDir(t *testing.T) {
	s, dir := newTestServer(t)
	victim := t.TempDir()
	_ = os.Remove(filepath.Join(dir, "images"))
	if err := os.Symlink(victim, filepath.Join(dir, "images")); err != nil {
		t.Fatal(err)
	}
	if w := topoUpload(t, s, map[string]string{"kind": "cover"}, "c.jpg", jpegBytes(t, 20, 20)); w.Code == 200 {
		t.Errorf("accepté : %s", w.Body)
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("écrit dans la cible : %v", entries)
	}
}

func TestMarkdownEndpointSanitizes(t *testing.T) {
	s, _ := newTestServer(t)
	md := func(text string) string {
		b, _ := json.Marshal(map[string]string{"text": text})
		w := do(s, "POST", "/api/markdown", nil, string(b))
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	out := md("Salut **toi** et [ok](https://exemple.org/x) [mail](mailto:a@b.fr) [rel](secteurs/x.html)\n\n- un\n- deux\n\n# Titre")
	for _, want := range []string{`"t":"strong"`, `"href":"https://exemple.org/x"`, `"href":"mailto:a@b.fr"`, `"to":"secteurs/x.html"`, `"t":"ul"`, `"t":"h"`} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %s :\n%s", want, out)
		}
	}
	for _, text := range []string{
		"[x](javascript:alert(1))", "[x](JaVaScRiPt:alert(1))", "[x](&#106;avascript:alert(1))", "[x](java&Tab;script:alert(1))",
		"[x](data:text/html;base64,AAAA)", "[x](file:///etc/passwd)", "[x](//evil.example/x)", "<javascript:alert(1)>",
	} {
		out := md(text)
		if strings.Contains(strings.ToLower(out), "javascript") && strings.Contains(out, `"href"`) || strings.Contains(out, `"href":"data:`) ||
			strings.Contains(out, `"href":"file:`) || strings.Contains(out, `"href":"//`) {
			t.Errorf("%q : lien dangereux conservé : %s", text, out)
		}
	}
	for _, text := range []string{"<script>alert(1)</script>", "<img src=x onerror=alert(1)>", "<div onclick=x>a</div>", "<iframe src=x></iframe>"} {
		out := md(text)
		if strings.Contains(out, "<") || strings.Contains(strings.ToLower(out), "onerror") || strings.Contains(strings.ToLower(out), "onclick") {
			t.Errorf("%q : HTML brut conservé : %s", text, out)
		}
	}
	// image : seulement son texte alternatif
	if out := md("![alt](http://x/y.png)"); strings.Contains(out, "http://x") || !strings.Contains(out, "alt") {
		t.Errorf("image : %s", out)
	}
	// imbrication profonde : bornée
	deep := strings.Repeat("> ", 200) + "x"
	if out := md(deep); !strings.Contains(out, `"x"`) {
		t.Errorf("imbrication : %s", out)
	}
	// trop long / non JSON
	if w := do(s, "POST", "/api/markdown", nil, `{"text":"`+strings.Repeat("x", 300<<10)+`"}`); w.Code == 200 {
		t.Error("texte trop long accepté")
	}
	if w := do(s, "POST", "/api/markdown", map[string]string{"Content-Type": "text/plain"}, `{"text":"x"}`); w.Code != 415 {
		t.Errorf("text/plain : %d", w.Code)
	}
}

func TestGradingImpactAndLicenseAPI(t *testing.T) {
	s, _, _ := stage1Server(t)
	w := do(s, "GET", "/api/topo/grading-impact?grading=yds", nil, "")
	var r struct {
		Total, Unreadable int
		Examples          []string
	}
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &r)
	if r.Total != 3 || r.Unreadable != 3 || len(r.Examples) == 0 {
		t.Errorf("impact : %+v", r)
	}
	if w := do(s, "GET", "/api/topo/grading-impact?grading=nope", nil, ""); w.Code != 400 {
		t.Errorf("système inconnu : %d", w.Code)
	}
	w = do(s, "GET", "/api/license?l=CC+BY-SA+4.0", nil, "")
	if !strings.Contains(w.Body.String(), "by-sa/4.0") {
		t.Errorf("licence : %s", w.Body)
	}
}

// first_untraced : numéro de la première voie sans tracé complet (bouton « Tracer » de la page du site)
func TestTopoAPIFirstUntraced(t *testing.T) {
	s, dir := newTestServer(t)
	y := "name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes:\n" +
		"  - num: \"1\"\n    name: Tracée\n    line: { photo: main, points: [[0.1, 0.9], [0.2, 0.1]] }\n" +
		"  - num: \"2\"\n    name: Un point\n    line: { photo: main, points: [[0.3, 0.9]] }\n" +
		"  - num: \"3\"\n    name: Sans tracé\n"
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func() (int, string) {
		w := do(s, "GET", "/api/topo", nil, "")
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		var tp struct {
			Sectors []struct {
				Drawn         int
				FirstUntraced string `json:"first_untraced"`
			}
		}
		jsonOf(t, w, &tp)
		if len(tp.Sectors) != 1 {
			t.Fatalf("secteurs = %+v", tp.Sectors)
		}
		return tp.Sectors[0].Drawn, tp.Sectors[0].FirstUntraced
	}
	if d, f := get(); d != 1 || f != "2" {
		t.Fatalf("drawn = %d, first_untraced = %q ; attendu 1 et \"2\"", d, f)
	}
	y = "name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes:\n" +
		"  - num: \"1\"\n    name: Tracée\n    line: { photo: main, points: [[0.1, 0.9], [0.2, 0.1]] }\n"
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, f := get(); f != "" {
		t.Errorf("tout est tracé : first_untraced = %q ; attendu vide", f)
	}
}
