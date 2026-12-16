package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Polices des couvertures : celles du thème d'abord (servies au navigateur), puis celles de la machine.
func TestCoverFontsAPI(t *testing.T) {
	s, _ := newTestServer(t)
	var res struct {
		Fonts []struct {
			Name, Source string
			Faces        []struct {
				Weight int
				Italic bool
				URL    string
			}
		}
		Title  string
		System bool
	}
	getJSON(t, s, "/api/fonts", 200, &res)
	if len(res.Fonts) < 2 || res.Fonts[0].Source != "theme" || res.Title == "" || !res.System {
		t.Fatalf("liste : %+v", res)
	}
	var kalam string
	for _, f := range res.Fonts {
		if f.Name == "Kalam" && f.Source == "theme" {
			for _, fc := range f.Faces {
				if fc.Weight == 700 {
					kalam = fc.URL
				}
			}
		}
		if f.Source == "system" && f.Name == "Kalam" {
			t.Error("police du thème répétée parmi celles de la machine")
		}
	}
	if !strings.HasPrefix(kalam, "/api/font/") {
		t.Fatalf("Kalam gras : %q", kalam)
	}
	w := do(s, "GET", kalam, nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "font/ttf" || w.Body.Len() < 1000 {
		t.Fatalf("fichier : %d %v (%d octets)", w.Code, w.Header(), w.Body.Len())
	}
	if w := do(s, "GET", "/api/font/0123456789abcdef01234567", nil, ""); w.Code != 404 {
		t.Errorf("identifiant inconnu : %d", w.Code)
	}
}

// Page Topo : la couverture composée s'enregistre (cover_design), cover_title disparaît, l'aspect de la page est donné.
func TestTopoSaveCoverDesign(t *testing.T) {
	s, dir := sitesServer(t, map[string]string{"topo.yaml": "title: T\ncover_title: false\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": apiSec("A")})
	body := func(extra string) string {
		return `{"topo_mtime":"` + mtStr(t, filepath.Join(dir, "topo.yaml")) + `","title":"T","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"}` + extra + `}`
	}
	post(t, s, "/api/topo", body(`,"cover_design":{"color":"#224466","texts":[{"text":"Mon topo","x":0.5,"y":0.2,"size":9,"font":"Kalam","bold":true}]}`), 200)
	b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if !strings.Contains(string(b), "cover_design:") || !strings.Contains(string(b), "{text: Mon topo") || strings.Contains(string(b), "cover_title") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	var meta map[string]any
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if cd, _ := meta["cover_design"].(map[string]any); cd == nil || cd["color"] != "#224466" {
		t.Errorf("meta : %v", meta["cover_design"])
	}
	if a, _ := meta["cover_aspect"].(float64); a < 0.7 || a > 0.71 { // pdf.portrait du thème par défaut : couverture en portrait
		t.Errorf("aspect : %v", meta["cover_aspect"])
	}
	post(t, s, "/api/topo", body(`,"cover_design":{"texts":[{"text":"x","x":2,"y":0,"size":5}]}`), 400)
	post(t, s, "/api/topo", body(`,"cover_design":{}`), 200)
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); strings.Contains(string(b), "cover_design") {
		t.Errorf("objet vide : clé gardée\n%s", b)
	}
	// site : la couverture composée passe par la page du site
	var site map[string]any
	getJSON(t, s, "/api/site/s", 200, &site)
	st := `{"mtime":"` + site["mtime"].(string) + `","name":"S","description":"","approach":"","cover_design":{"texts":[{"text":"S","x":0.5,"y":0.5,"size":12}]}}`
	post(t, s, "/api/site/s", st, 200)
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/s/site.yaml")); !strings.Contains(string(b), "cover_design:") {
		t.Errorf("site.yaml :\n%s", b)
	}
	// le topo passe au format 2 (il l'était déjà par sa couverture : on repart d'un topo.yaml au format 1)
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.HasPrefix(string(b), "format: 2\n") {
		t.Errorf("topo.yaml après la couverture du topo :\n%s", b)
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	getJSON(t, s, "/api/site/s", 200, &site)
	post(t, s, "/api/site/s", `{"mtime":"`+site["mtime"].(string)+`","name":"S2","description":"","approach":"","cover_design":{"color":"#000000"}}`, 200)
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.HasPrefix(string(b), "format: 2\ntitle: T") {
		t.Errorf("topo.yaml après la couverture du site :\n%s", b)
	}
}

// Image posée sur la couverture d'un site : envoyée relative à la racine (comme /api/images), écrite relative au
// site, relue avec son adresse.
func TestSiteCoverImageShape(t *testing.T) {
	s, dir := sitesServer(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n",
		"sites/s/images/logo.jpg": string(jpegBytes(t, 8, 6)), "sites/s/sectors/01-a.yaml": apiSec("A")})
	var site map[string]any
	getJSON(t, s, "/api/site/s", 200, &site)
	body := `{"mtime":"` + site["mtime"].(string) + `","name":"S","description":"","approach":"","cover_design":{"shapes":[` +
		`{"kind":"image","file":"sites/s/images/logo.jpg","url":"/ignorée","x":0.1,"y":0.2,"w":0.3,"h":0.2}]}}`
	post(t, s, "/api/site/s", body, 200)
	b, _ := os.ReadFile(filepath.Join(dir, "sites/s/site.yaml"))
	if !strings.Contains(string(b), "file: images/logo.jpg") || strings.Contains(string(b), "url") {
		t.Errorf("site.yaml :\n%s", b)
	}
	getJSON(t, s, "/api/site/s", 200, &site)
	sh := site["cover_design"].(map[string]any)["shapes"].([]any)[0].(map[string]any)
	if sh["file"] != "sites/s/images/logo.jpg" || !strings.HasPrefix(sh["url"].(string), "/media/") {
		t.Errorf("relue : %v", sh)
	}
}
