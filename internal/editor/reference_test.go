package editor

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func upload(t *testing.T, s *Server, fields map[string]string, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	return do(s, "POST", "/api/sector/a/photo", map[string]string{"Content-Type": mw.FormDataContentType(), "Origin": "http://127.0.0.1:8080"}, body.String())
}

func TestReferenceUploadSaveAndReload(t *testing.T) {
	s, dir := newTestServer(t)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sector, []byte("name: A\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mtime := func() string {
		st, _ := os.Stat(sector)
		return itoa(st.ModTime().UnixNano())
	}
	before, _ := os.ReadFile(sector)

	// envoi : le fichier va dans images/refs/, le YAML n'est pas touché
	w := upload(t, s, map[string]string{"kind": "reference", "mtime": mtime()}, "Tracé René.JPG", jpegBytes(t, 60, 40))
	if w.Code != 200 {
		t.Fatalf("upload : %d %s", w.Code, w.Body)
	}
	var ref refJSON
	if err := json.Unmarshal(w.Body.Bytes(), &ref); err != nil {
		t.Fatal(err)
	}
	if ref.File != "../images/refs/trace-rene.jpg" || ref.W != 60 || ref.H != 40 || ref.Opacity != 0.5 || ref.Transform != [4]float64{0, 0, 1, 0} {
		t.Errorf("réponse : %+v", ref)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "refs", "trace-rene.jpg")); err != nil {
		t.Error(err)
	}
	if after, _ := os.ReadFile(sector); !bytes.Equal(before, after) {
		t.Error("le YAML a été modifié par l'envoi")
	}
	// date périmée : refusé, rien d'écrit
	if w := upload(t, s, map[string]string{"kind": "reference", "mtime": "1"}, "x.jpg", jpegBytes(t, 8, 8)); w.Code != 409 {
		t.Errorf("conflit : %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "refs", "x.jpg")); err == nil {
		t.Error("fichier écrit malgré le conflit")
	}
	// type inconnu, format invalide
	if w := upload(t, s, map[string]string{"kind": "zzz", "mtime": mtime()}, "x.jpg", jpegBytes(t, 8, 8)); w.Code != 400 {
		t.Errorf("kind inconnu : %d", w.Code)
	}
	if w := upload(t, s, map[string]string{"kind": "reference", "mtime": mtime()}, "x.jpg", []byte("pas une image")); w.Code != 400 {
		t.Errorf("image invalide : %d", w.Code)
	}

	save := func(refs string) *httptest.ResponseRecorder {
		body := `{"mtime":"` + mtime() + `","name":"A","description":"","routes":[],"photos":[{"id":"main","references":` + refs + `}]}`
		return do(s, "POST", "/api/sector/a", map[string]string{"Origin": "http://127.0.0.1:8080"}, body)
	}
	good := `[{"orig":-1,"file":"../images/refs/trace-rene.jpg","label":"Tracé de René","opacity":0.4,"transform":[0.0123456,-0.02,1.2,3.5]}]`
	if w := save(good); w.Code != 200 {
		t.Fatalf("save : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	for _, want := range []string{"references:", "file: ../images/refs/trace-rene.jpg", "label: Tracé de René", "opacity: 0.4", "transform: [0.0123, -0.02, 1.2, 3.5]"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manque %q :\n%s", want, b)
		}
	}
	// relecture par l'API
	w = do(s, "GET", "/api/sector/a", nil, "")
	var sec sectorJSON
	if err := json.Unmarshal(w.Body.Bytes(), &sec); err != nil {
		t.Fatal(err)
	}
	got := sec.Photos[0].References
	if len(got) != 1 || got[0].Label != "Tracé de René" || got[0].Opacity != 0.4 || got[0].W != 60 || got[0].URL != "/media/images/refs/trace-rene.jpg" || got[0].Transform != [4]float64{0.0123, -0.02, 1.2, 3.5} {
		t.Errorf("références relues : %+v", got)
	}
	if w := do(s, "GET", got[0].URL, nil, ""); w.Code != 200 {
		t.Errorf("média de référence : %d", w.Code)
	}

	// refus : hors du dossier, opacité, échelle, photo inconnue, extension
	for name, refs := range map[string]string{
		"évasion":   `[{"orig":-1,"file":"../../outside.jpg","opacity":0.5,"transform":[0,0,1,0]}]`,
		"opacité":   `[{"orig":-1,"file":"../images/p.jpg","opacity":1.5,"transform":[0,0,1,0]}]`,
		"échelle":   `[{"orig":-1,"file":"../images/p.jpg","opacity":0.5,"transform":[0,0,0,0]}]`,
		"calage":    `[{"orig":-1,"file":"../images/p.jpg","opacity":0.5,"transform":[0,0,1]}]`,
		"extension": `[{"orig":-1,"file":"../topo.yaml","opacity":0.5,"transform":[0,0,1,0]}]`,
	} {
		if w := save(refs); w.Code != 400 {
			t.Errorf("%s : %d attendu 400", name, w.Code)
		}
	}
	body := `{"mtime":"` + mtime() + `","name":"A","routes":[],"photos":[{"id":"nope","references":[]}]}`
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 400 {
		t.Errorf("photo inconnue : %d", w.Code)
	}

	// retrait : le YAML perd la référence, jamais le fichier image
	if w := save(`[]`); w.Code != 200 {
		t.Fatalf("retrait : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(sector); strings.Contains(string(b), "references") {
		t.Errorf("références conservées :\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "refs", "trace-rene.jpg")); err != nil {
		t.Error("le fichier image a été supprimé")
	}
}
