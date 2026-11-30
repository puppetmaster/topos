package editor

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render/pdf"
)

type pdfPreviewReply struct {
	Pages    []pdfPreviewURL `json:"pages"`
	Elements []pdf.Element   `json:"elements"`
	PageW    float64         `json:"page_w_mm"`
	PageH    float64         `json:"page_h_mm"`
	Cached   bool            `json:"cached"`
}

// Avec typst : pages PNG du seul secteur, éléments en mm, cache par empreinte, aucun
// chemin du disque dans la réponse, dossier du topo intact.
func TestPDFPreviewRealTypst(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	s, dir := newTestServer(t)
	topo, _, err := s.loadTopo()
	if err != nil {
		t.Fatal(err)
	}
	site := topo.Sites[0].Slug
	before := snapshot(t, dir)
	url := "/api/pdf-preview/" + site + "/a?ppi=50"

	w := do(s, "GET", url, nil, "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), dir) || strings.Contains(w.Body.String(), s.cacheDir) {
		t.Errorf("chemin du disque dans la réponse : %s", w.Body)
	}
	var got pdfPreviewReply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 1 || got.Cached || got.PageW != 297 || got.PageH != 210 || got.Pages[0].W <= 0 || got.Pages[0].H <= 0 {
		t.Fatalf("réponse : %+v", got)
	}
	kinds := map[string]bool{}
	for _, e := range got.Elements {
		kinds[e.Kind] = true
		if e.Site != site || e.Sector != "a" || e.Page != 1 || e.W <= 0 || e.H <= 0 {
			t.Errorf("élément : %+v", e)
		}
	}
	if !kinds["title"] || !kinds["list"] {
		t.Errorf("éléments : %+v", got.Elements)
	}
	img := do(s, "GET", got.Pages[0].URL, nil, "")
	if img.Code != 200 || !strings.HasPrefix(img.Body.String(), string(pngMagic)) {
		t.Errorf("image : %d", img.Code)
	}

	// secteur inchangé : servi du cache, mêmes pages et mêmes éléments
	var again pdfPreviewReply
	w2 := do(s, "GET", url, nil, "")
	_ = json.Unmarshal(w2.Body.Bytes(), &again)
	if w2.Code != 200 || !again.Cached || len(again.Elements) != len(got.Elements) || again.Pages[0].URL != got.Pages[0].URL {
		t.Errorf("cache : %d %+v", w2.Code, again)
	}
	if d := sameSnapshot(before, snapshot(t, dir)); d != "" {
		t.Errorf("le dossier du topo a changé :\n%s", d)
	}
}

func TestPDFPreviewErrors(t *testing.T) {
	s, _ := newTestServer(t)
	topo, _, err := s.loadTopo()
	if err != nil {
		t.Fatal(err)
	}
	site := topo.Sites[0].Slug
	if _, err := exec.LookPath("typst"); err == nil {
		// secteur introuvable, identifiant invalide, résolution hors bornes
		for url, want := range map[string]int{
			"/api/pdf-preview/" + site + "/zz":              404,
			"/api/pdf-preview/zz/a":                         404,
			"/api/pdf-preview/" + site + "/..%2Fa":          400,
			"/api/pdf-preview/" + site + "/a?ppi=1":         400,
			"/api/pdf-preview/" + site + "/a?ppi=zzz":       400,
			"/api/pdf-preview-img/0123456789abcdef/p-1.png": 404,
			"/api/pdf-preview-img/..%2F/p-1.png":            404,
		} {
			if w := do(s, "GET", url, nil, ""); w.Code != want {
				t.Errorf("%s : %d (attendu %d) %s", url, w.Code, want, w.Body)
			}
		}
	}
	// typst absent : erreur claire, pas de rendu
	t.Setenv("TOPO_TYPST", "/introuvable/typst")
	w := do(s, "GET", "/api/pdf-preview/"+site+"/a", nil, "")
	if w.Code != 501 || !strings.Contains(w.Body.String(), "typst") {
		t.Errorf("typst absent : %d %s", w.Code, w.Body)
	}
}
