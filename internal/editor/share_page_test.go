package editor

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Image à partager : la page d'un seul secteur, servie par l'aperçu même quand l'éditeur ne construit pas le site
// (application Android), remise à jour après un enregistrement ; le reste du site n'y est pas.
func TestSharePage(t *testing.T) {
	s, dir := newTestServerOpts(t, Options{Remote: true})
	defer s.wg.Wait()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 80, 60)), nil); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sector := func(route string) string {
		return "name: B\nphotos:\n  - { id: p, file: ../images/p.jpg }\nroutes:\n  - { num: \"1\", name: " + route + ", grade: 6a, line: { photo: p, points: [[0.5, 0.9], [0.5, 0.1]] } }\n"
	}
	write("images/p.jpg", b.String())
	write("sectors/02-b.yaml", sector("Premier nom"))
	s.invalidateAll()
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "127.0.0.1:8081"
		w := httptest.NewRecorder()
		s.PreviewHandler().ServeHTTP(w, r)
		return w
	}
	topo, _, err := s.loadView(s.soleView())
	if err != nil {
		t.Fatal(err)
	}
	base := "/_partage/" + topo.Sites[0].Slug + "/b/"
	w := get(base + "secteurs/b.html")
	if body := w.Body.String(); w.Code != 200 || !strings.Contains(body, "Premier nom") || !strings.Contains(body, `data-photo="p"`) || !strings.Contains(body, "data-share-image") {
		t.Fatalf("page du secteur : %d %.300s", w.Code, body)
	}
	// thème de l'interface : la page du site est cachée, la fenêtre habillée ; un thème inconnu ne change rien
	if body := get(base + "secteurs/b.html?ui=topo").Body.String(); !strings.Contains(body, `<html data-partage="topo" `) || !strings.Contains(body, `href="../_ui/partage.css"></head>`) {
		t.Errorf("thème de l'interface absent : %.300s", body)
	}
	if body := get(base + "secteurs/b.html?ui=x%22").Body.String(); strings.Contains(body, "data-partage=") {
		t.Error("thème inconnu accepté")
	}
	for p, want := range map[string]int{"_ui/partage.css": 200, "_ui/Besley.woff2": 200, "_ui/edit.js": 404} {
		if w := get(base + p); w.Code != want {
			t.Errorf("%s : %d, attendu %d", p, w.Code, want)
		}
	}
	if w := get(base + "assets/partage.js"); w.Code != 200 {
		t.Errorf("script : %d", w.Code)
	}
	for _, p := range []string{base + "secteurs/a.html", "/_partage/" + topo.Sites[0].Slug + "/inconnu/secteurs/inconnu.html", base + "../../../topo.yaml", base + "assets"} {
		if w := get(p); w.Code == 200 {
			t.Errorf("%s : servi", p)
		}
	}
	write("sectors/02-b.yaml", sector("Nouveau nom de la voie"))
	s.invalidateAll()
	if w := get(base + "secteurs/b.html"); !strings.Contains(w.Body.String(), "Nouveau nom de la voie") {
		t.Errorf("page périmée après un enregistrement : %d", w.Code)
	}
}
