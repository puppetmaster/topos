package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Identifiant caché d'une voie : calculé tant que le fichier n'en a pas, écrit au premier enregistrement (format 9),
// gardé quand la voie est renommée et renumérotée ; un client qui l'ignore ne l'efface pas.
func TestRouteUID(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	files, _ := filepath.Glob(filepath.Join(dir, "sites/b/sectors/*.yaml"))
	if len(files) == 0 {
		t.Fatal("secteur absent")
	}
	slug := strings.TrimSuffix(filepath.Base(files[0]), ".yaml")
	if i := strings.IndexByte(slug, '-'); i >= 0 {
		slug = slug[i+1:]
	}
	url := "/api/site/b/sector/" + slug
	load := func() (map[string]any, []any) {
		var v map[string]any
		getJSON(t, s, url, 200, &v)
		return v, v["routes"].([]any)
	}
	save := func(v map[string]any, r map[string]any, want int) {
		t.Helper()
		b, err := json.Marshal(map[string]any{"mtime": v["mtime"], "name": v["name"], "routes": []any{r}})
		if err != nil {
			t.Fatal(err)
		}
		post(t, s, url, string(b), want)
	}
	v, rs := load()
	r := rs[0].(map[string]any)
	uid, _ := r["uid"].(string)
	if uid == "" {
		t.Fatal("pas d'identifiant calculé")
	}
	delete(r, "line")
	delete(r, "lines")
	r["name"], r["num"] = "Autre nom", "42"
	save(v, r, 200)
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	if y := read(files[0]); !strings.Contains(y, "id: "+uid) {
		t.Errorf("identifiant non écrit :\n%s", y)
	}
	if y := read(filepath.Join(dir, "topo.yaml")); !strings.Contains(y, "format: 9") {
		t.Errorf("format :\n%s", y)
	}
	v, rs = load()
	r = rs[0].(map[string]any)
	if r["uid"] != uid {
		t.Errorf("voie renommée : %v, attendu %s", r["uid"], uid)
	}
	delete(r, "uid")
	save(v, r, 200)
	if y := read(files[0]); !strings.Contains(y, "id: "+uid) {
		t.Errorf("identifiant effacé :\n%s", y)
	}
	v, rs = load()
	r = rs[0].(map[string]any)
	r["uid"] = "<b>"
	save(v, r, 400)
}
