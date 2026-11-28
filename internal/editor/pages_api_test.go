package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pages d'un site par l'API : création, lecture, texte et titre (date de site.yaml
// renvoyée), conflit, ordre, suppression.
func TestSitePagesAPI(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	for name, body := range map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n",
		"sites/a/sectors/01-s.yaml": "name: S\nroutes:\n  - { num: \"1\", name: V }\n",
	} {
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

	var c struct {
		Slug      string
		SiteMTime string `json:"site_mtime"`
	}
	histJSON(t, s, "POST", "/api/site/a/pages", `{"title":"Histoire du site"}`, &c)
	if c.Slug != "histoire-du-site" || c.SiteMTime == "" {
		t.Fatalf("création : %+v", c)
	}
	var pg struct{ Title, Text, MTime, File string }
	histJSON(t, s, "GET", "/api/site/a/page/histoire-du-site", "", &pg)
	if pg.Title != "Histoire du site" || pg.File != "pages/histoire-du-site.md" || pg.MTime == "" {
		t.Fatalf("lecture : %+v", pg)
	}
	var sv struct {
		MTime     string
		SiteMTime string `json:"site_mtime"`
	}
	histJSON(t, s, "POST", "/api/site/a/page/histoire-du-site", `{"title":"Notre histoire","text":"Il était une fois.","mtime":"`+pg.MTime+`"}`, &sv)
	if sv.SiteMTime == "" {
		t.Error("titre changé sans date de site.yaml")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/a/pages/histoire-du-site.md")); string(b) != "Il était une fois.\n" {
		t.Errorf("texte : %q", b)
	}
	if w := do(s, "POST", "/api/site/a/page/histoire-du-site", nil, `{"title":"X","text":"autre","mtime":"1"}`); w.Code != 409 {
		t.Errorf("conflit : %d %s", w.Code, w.Body)
	}
	histJSON(t, s, "POST", "/api/site/a/pages", `{"title":"Conseils"}`, nil)
	histJSON(t, s, "POST", "/api/site/a/pages/order", `{"slugs":["conseils","histoire-du-site"]}`, nil)
	var list struct {
		Pages []struct{ Slug, Title string }
	}
	histJSON(t, s, "GET", "/api/site/a/pages", "", &list)
	if len(list.Pages) != 2 || list.Pages[0].Slug != "conseils" || list.Pages[1].Title != "Notre histoire" {
		t.Fatalf("liste : %+v", list.Pages)
	}
	histJSON(t, s, "POST", "/api/site/a/page/conseils/delete", `{}`, nil)
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/a/site.yaml")); strings.Contains(string(b), "conseils") {
		t.Errorf("page supprimée encore listée :\n%s", b)
	}
	if w := do(s, "GET", "/api/site/a/page/../../topo", nil, ""); w.Code == 200 {
		t.Error("chemin de page détourné accepté")
	}
}
