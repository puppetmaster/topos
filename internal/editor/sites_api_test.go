package editor

import (
	"bytes"
	"encoding/json"
	"image"
	"image/gif"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

const apiSector = "name: %s\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"

func apiSec(name string) string { return strings.Replace(apiSector, "%s", name, 1) }

// sitesServer crée un topo avec les fichiers donnés (un nom en .jpg est une image valide).
func sitesServer(t *testing.T, files map[string]string) (*Server, string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte(c)
		if strings.HasSuffix(n, ".jpg") {
			data = jpegBytes(t, 60, 40)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.setAllowedHosts("127.0.0.1:8080")
	s.setPreviewHosts("127.0.0.1:8081")
	return s, dir
}

func twoSiteFiles() map[string]string {
	return map[string]string{
		"topo.yaml": "title: T\n", "images/p.jpg": "",
		"sites/a/site.yaml": "name: Alpha\n", "sites/a/sectors/01-x.yaml": apiSec("X"), "sites/a/sectors/02-y.yaml": apiSec("Y"),
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/sectors/01-x.yaml": apiSec("X bis"),
	}
}

func getJSON(t *testing.T, s *Server, url string, want int, v any) {
	t.Helper()
	w := do(s, "GET", url, nil, "")
	if w.Code != want {
		t.Fatalf("GET %s : %d (attendu %d) %s", url, w.Code, want, w.Body)
	}
	if v != nil {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("GET %s : %v", url, err)
		}
	}
}

func post(t *testing.T, s *Server, url, body string, want int) map[string]any {
	t.Helper()
	w := do(s, "POST", url, nil, body)
	if w.Code != want {
		t.Fatalf("POST %s %s : %d (attendu %d) %s", url, body, w.Code, want, w.Body)
	}
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return m
}

func mtStr(t *testing.T, p string) string {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return itoa(st.ModTime().UnixNano())
}

func TestTopoJSONListsSites(t *testing.T) {
	// topo hérité : un site implicite, anciennes routes inchangées
	s, _ := newTestServer(t)
	var tp struct {
		Sectors []struct{ Site, Slug string } `json:"sectors"`
		Sites   []struct {
			Slug     string
			Name     string
			Implicit bool
			Sectors  []struct{ Slug string }
		} `json:"sites"`
		Multi bool `json:"multi"`
	}
	getJSON(t, s, "/api/topo", 200, &tp)
	if len(tp.Sites) != 1 || !tp.Sites[0].Implicit || tp.Sites[0].Name != "T" || len(tp.Sites[0].Sectors) != 1 || tp.Sites[0].Sectors[0].Slug != "a" ||
		len(tp.Sectors) != 1 || tp.Sectors[0].Slug != "a" || tp.Multi {
		t.Errorf("/api/topo hérité : %+v", tp)
	}
	var meta struct {
		Sites []struct {
			Slug, Name string
			Implicit   bool
			Sectors    []struct{ Slug, Name string }
		} `json:"sites"`
		Sectors []struct{ Slug, Name, Site string } `json:"sectors"`
	}
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if len(meta.Sites) != 1 || len(meta.Sectors) != 1 || meta.Sectors[0].Name != "A" {
		t.Errorf("/api/topo/meta : %+v", meta)
	}
	var sec sectorJSON
	getJSON(t, s, "/api/sector/a", 200, &sec)
	if sec.Slug != "a" || sec.Site != meta.Sites[0].Slug {
		t.Errorf("secteur : %+v", sec)
	}

	// deux sites
	s, _ = sitesServer(t, twoSiteFiles())
	tp.Sectors, tp.Sites = nil, nil
	getJSON(t, s, "/api/topo", 200, &tp)
	if !tp.Multi || len(tp.Sites) != 2 || tp.Sites[0].Slug != "a" || len(tp.Sites[0].Sectors) != 2 || len(tp.Sectors) != 3 || tp.Sectors[2].Site != "b" {
		t.Errorf("/api/topo à deux sites : %+v", tp)
	}
}

func TestSectorRoutesWithAndWithoutSite(t *testing.T) {
	files := twoSiteFiles()
	files["sites/b/sectors/03-x.yaml"] = apiSec("Autre") // même slug « x » deux fois dans b ? non : slug de b = x et x → doublon
	delete(files, "sites/b/sectors/03-x.yaml")
	files["sites/b/sectors/05-y.yaml"] = apiSec("Y bis") // y existe aussi dans a
	s, dir := sitesServer(t, files)

	// slug unique dans le topo : l'ancienne route marche ; ambigu : 409 clair ; inconnu : 404
	var sec sectorJSON
	getJSON(t, s, "/api/sector/y", 409, nil)
	w := do(s, "GET", "/api/sector/x", nil, "")
	var em struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &em)
	if w.Code != 409 || !strings.Contains(em.Error, "/api/site/<site>/sector/x") {
		t.Errorf("slug ambigu : %d %s", w.Code, w.Body)
	}
	getJSON(t, s, "/api/sector/nope", 404, nil)
	getJSON(t, s, "/api/site/zzz/sector/x", 404, nil)
	getJSON(t, s, "/api/site/a/sector/nope", 404, nil)
	getJSON(t, s, "/api/site/b/sector/x", 200, &sec)
	if sec.Site != "b" || sec.Name != "X bis" || sec.File != "01-x.yaml" {
		t.Errorf("secteur de b : %+v", sec)
	}
	// un slug unique répond aussi sans site
	files2 := twoSiteFiles()
	s2, _ := sitesServer(t, files2)
	getJSON(t, s2, "/api/sector/y", 200, &sec)
	if sec.Site != "a" || sec.Slug != "y" {
		t.Errorf("route sans site : %+v", sec)
	}

	// enregistrement par la route de site : seul le fichier de ce secteur change
	before := snapshot(t, dir)
	body := `{"mtime":"` + itoa(sec2mtime(t, dir, "sites/b/sectors/01-x.yaml")) + `","name":"X renommé","description":"","routes":[{"orig":0,"num":"1","name":"V2","grade":"6a"}]}`
	post(t, s, "/api/site/b/sector/x", body, 200)
	after := snapshot(t, dir)
	changed := sameSnapshot(before, after)
	for _, l := range strings.Split(changed, "\n") {
		if !strings.Contains(l, "sites/b/sectors/01-x.yaml") && !strings.Contains(l, "sites/b/sectors") {
			t.Errorf("fichier touché hors du secteur : %s", l)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites/b/sectors/01-x.yaml"))
	if !strings.Contains(string(b), "X renommé") {
		t.Errorf("secteur non écrit :\n%s", b)
	}
	// une écriture par l'ancienne route ambiguë est refusée, sans rien écrire
	post(t, s, "/api/sector/y", `{"mtime":"1","name":"Z","routes":[]}`, 409)
}

func sec2mtime(t *testing.T, dir, rel string) int64 {
	t.Helper()
	st, err := os.Stat(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime().UnixNano()
}

func TestSectorManagementPerSite(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	// création dans un site précis ; l'ancienne route est ambiguë avec deux sites
	post(t, s, "/api/sectors", `{"name":"Nouveau"}`, 400)
	m := post(t, s, "/api/site/b/sectors", `{"name":"Nouveau"}`, 200)
	if m["site"] != "b" || m["slug"] != "nouveau" || m["file"] != "sites/b/sectors/02-nouveau.yaml" {
		t.Errorf("création : %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites/b/sectors/02-nouveau.yaml")); err != nil {
		t.Error(err)
	}
	// même slug que dans l'autre site : permis ; dans le même site : refusé
	post(t, s, "/api/site/a/sectors", `{"name":"Nouveau"}`, 200)
	post(t, s, "/api/site/a/sectors", `{"name":"Nouveau"}`, 400)
	// ordre : permutation des secteurs du site seulement
	ord := post(t, s, "/api/site/a/sectors/order", `{"slugs":["nouveau","y","x"],"site_mtime":"`+mtStr(t, filepath.Join(dir, "sites/a/site.yaml"))+`"}`, 200)
	if ord["siteMTime"] == nil {
		t.Errorf("réponse : %v", ord)
	}
	var meta struct {
		Sites []struct {
			Slug    string
			Sectors []struct{ Slug string }
		}
	}
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if got := meta.Sites[0].Sectors[0].Slug; got != "nouveau" {
		t.Errorf("ordre du site a : %v", meta.Sites[0].Sectors)
	}
	if got := meta.Sites[1].Sectors[0].Slug; got != "x" {
		t.Errorf("l'ordre du site b ne doit pas changer : %v", meta.Sites[1].Sectors)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); string(b) != "title: T\n" {
		t.Error("topo.yaml ne doit pas changer")
	}
	post(t, s, "/api/site/a/sectors/order", `{"slugs":["x"],"site_mtime":"1"}`, 400)
	post(t, s, "/api/site/a/sectors/order", `{"slugs":["nouveau","y","x"],"site_mtime":"1"}`, 409)
	// suppression : confirmation par le nom, corbeille, site qui garde un secteur
	post(t, s, "/api/site/b/sector/nouveau/delete", `{"name":"mauvais"}`, 400)
	m = post(t, s, "/api/site/b/sector/nouveau/delete", `{"name":"Nouveau"}`, 200)
	if tr, _ := m["trashed"].(string); !strings.HasPrefix(tr, model.TrashDir+"/") || !strings.Contains(tr, "-b-02-nouveau.yaml") {
		t.Errorf("corbeille : %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, m["trashed"].(string))); err != nil {
		t.Errorf("fichier absent de la corbeille : %v", err)
	}
	w := do(s, "POST", "/api/site/b/sector/x/delete", nil, `{"name":"X bis"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "au moins un secteur") {
		t.Errorf("dernier secteur du site : %d %s", w.Code, w.Body)
	}
}

func TestSiteCRUD(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	topoMT := func() string { return mtStr(t, filepath.Join(dir, "topo.yaml")) }
	var list struct {
		Sites []siteJSON
		Multi bool
	}
	getJSON(t, s, "/api/sites", 200, &list)
	if len(list.Sites) != 2 || list.Sites[1].Name != "Bêta" || list.Sites[1].File != "sites/b/site.yaml" || list.Sites[0].Routes != 2 {
		t.Errorf("/api/sites : %+v", list)
	}
	// création
	m := post(t, s, "/api/sites", `{"name":"Gamma Rocks","sector":"Bas"}`, 200)
	if m["site"] != "gamma-rocks" || m["file"] != "sites/gamma-rocks/sectors/01-bas.yaml" {
		t.Errorf("création : %v", m)
	}
	post(t, s, "/api/sites", `{"name":"Gamma  rocks"}`, 400)
	post(t, s, "/api/sites", `{"name":"Assets"}`, 400)
	post(t, s, "/api/sites", `{"name":""}`, 400)
	// ordre (écrit sites: dans topo.yaml)
	post(t, s, "/api/sites/order", `{"slugs":["b","a","gamma-rocks"]}`, 400) // topo_mtime manquant
	post(t, s, "/api/sites/order", `{"slugs":["b","a"],"topo_mtime":"`+topoMT()+`"}`, 400)
	post(t, s, "/api/sites/order", `{"slugs":["b","a","a"],"topo_mtime":"`+topoMT()+`"}`, 400)
	post(t, s, "/api/sites/order", `{"slugs":["b","a","gamma-rocks"],"topo_mtime":"1"}`, 409)
	post(t, s, "/api/sites/order", `{"slugs":["b","a","gamma-rocks"],"topo_mtime":"`+topoMT()+`"}`, 200)
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.Contains(string(b), "sites:") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	// un site créé alors que `sites:` existe y est ajouté
	post(t, s, "/api/sites", `{"name":"Delta","topo_mtime":"`+topoMT()+`"}`, 200)
	getJSON(t, s, "/api/sites", 200, &list)
	var slugs []string
	for _, st := range list.Sites {
		slugs = append(slugs, st.Slug)
	}
	if strings.Join(slugs, ",") != "b,a,gamma-rocks,delta" {
		t.Errorf("ordre des sites : %v", slugs)
	}
	// métadonnées
	var st siteJSON
	getJSON(t, s, "/api/site/b", 200, &st)
	save := func(body string, want int) map[string]any {
		return post(t, s, "/api/site/b", `{"mtime":"`+itoa(st.MTime)+`",`+body+`}`, want)
	}
	save(`"name":"Bêta 2","description":"Du **texte**","approach":"5 min","location":{"lat":45.5,"lon":6.5},"panorama":{"image":"images/p.jpg","caption":"Vue"}}`[:0]+`"name":"Bêta 2","description":"Du **texte**","approach":"5 min","location":{"lat":45.5,"lon":6.5},"panorama":{"image":"images/p.jpg","caption":"Vue"}`, 200)
	getJSON(t, s, "/api/site/b", 200, &st)
	if st.Name != "Bêta 2" || st.Location == nil || st.Location.Lat != 45.5 || st.Panorama == nil || st.Panorama.Image != "images/p.jpg" || st.Panorama.URL == "" || st.Approach != "5 min" {
		t.Errorf("site enregistré : %+v", st)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites/b/site.yaml"))
	if !strings.Contains(string(b), "image: ../../images/p.jpg") {
		t.Errorf("le chemin d'image se range relativement au site :\n%s", b)
	}
	// refus : conflit, validation, champ inconnu
	post(t, s, "/api/site/b", `{"mtime":"1","name":"X"}`, 409)
	getJSON(t, s, "/api/site/b", 200, &st)
	save(`"name":""`, 400)
	save(`"name":"X","panorama":{"image":"images/absente.jpg","caption":""}`, 400)
	save(`"name":"X","location":{"lat":200,"lon":0}`, 400)
	save(`"name":"X","inconnu":1`, 400)
	getJSON(t, s, "/api/site/nope", 404, nil)
	post(t, s, "/api/site/nope", `{"mtime":"1","name":"X"}`, 404)
	// suppression : confirmation, corbeille, retrait de sites:
	post(t, s, "/api/site/delta/delete", `{"name":"faux"}`, 400)
	m = post(t, s, "/api/site/delta/delete", `{"name":"Delta","topo_mtime":"`+topoMT()+`"}`, 200)
	if tr, _ := m["trashed"].(string); !strings.HasSuffix(tr, "-site-delta") {
		t.Errorf("corbeille : %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites/delta")); err == nil {
		t.Error("le dossier du site est encore là")
	}
	getJSON(t, s, "/api/sites", 200, &list)
	if len(list.Sites) != 3 {
		t.Errorf("%d sites", len(list.Sites))
	}
	// jamais le dernier site
	for _, sl := range []string{"b", "gamma-rocks"} {
		name := map[string]string{"b": "Bêta 2", "gamma-rocks": "Gamma Rocks"}[sl]
		post(t, s, "/api/site/"+sl+"/delete", `{"name":"`+name+`","topo_mtime":"`+topoMT()+`"}`, 200)
	}
	w := do(s, "POST", "/api/site/a/delete", nil, `{"name":"Alpha"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "au moins un site") {
		t.Errorf("dernier site : %d %s", w.Code, w.Body)
	}
}

func TestSiteRoutesAreGuarded(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	before := snapshot(t, dir)
	cases := []struct {
		name    string
		url     string
		headers map[string]string
		body    string
		want    int
	}{
		{"hôte inconnu", "/api/sites", map[string]string{"Host": "evil.example:8080"}, `{"name":"X"}`, 403},
		{"origine étrangère", "/api/sites", map[string]string{"Origin": "http://evil.example"}, `{"name":"X"}`, 403},
		{"sans origine", "/api/sites", map[string]string{"Origin": ""}, `{"name":"X"}`, 403},
		{"pas du JSON", "/api/sites", map[string]string{"Content-Type": "text/plain"}, `{"name":"X"}`, 415},
		{"site save pas du JSON", "/api/site/a", map[string]string{"Content-Type": "text/plain"}, `{}`, 415},
		{"suppression de site pas du JSON", "/api/site/a/delete", map[string]string{"Content-Type": "text/plain"}, `{}`, 415},
		{"migration pas du JSON", "/api/migrate", map[string]string{"Content-Type": "text/plain"}, `{}`, 415},
		{"secteur de site pas du JSON", "/api/site/a/sectors", map[string]string{"Content-Type": "text/plain"}, `{}`, 415},
		{"ordre des sites hôte inconnu", "/api/sites/order", map[string]string{"Host": "evil.example:8080"}, `{}`, 403},
		{"corps trop gros", "/api/sites", nil, `{"name":"` + strings.Repeat("x", 70<<10) + `"}`, 400},
		{"JSON invalide", "/api/site/a", nil, `{`, 400},
	}
	for _, c := range cases {
		if w := do(s, "POST", c.url, c.headers, c.body); w.Code != c.want {
			t.Errorf("%s : %d (attendu %d) %s", c.name, w.Code, c.want, w.Body)
		}
	}
	if d := sameSnapshot(before, snapshot(t, dir)); d != "" {
		t.Errorf("un refus ne doit rien écrire :\n%s", d)
	}
	// lectures : hôte contrôlé aussi
	if w := do(s, "GET", "/api/sites", map[string]string{"Host": "evil.example:8080"}, ""); w.Code != 403 {
		t.Errorf("GET hôte inconnu : %d", w.Code)
	}
}

func TestMigrateRoute(t *testing.T) {
	s, dir := newTestServer(t)
	post(t, s, "/api/sites", `{"name":"Autre"}`, 400) // topo hérité : migrer d'abord
	post(t, s, "/api/site/t", `{"mtime":"1","name":"X"}`, 400)
	before := snapshot(t, dir)
	m := post(t, s, "/api/migrate", `{"dry_run":true}`, 200)
	if m["dry_run"] != true || m["site"] != "t" || len(m["moves"].([]any)) != 1 {
		t.Errorf("plan : %v", m)
	}
	if d := sameSnapshot(before, snapshot(t, dir)); d != "" {
		t.Errorf("dry_run a écrit :\n%s", d)
	}
	post(t, s, "/api/migrate", `{}`, 200)
	var tp struct {
		Sites []struct {
			Slug     string
			Implicit bool
		}
	}
	getJSON(t, s, "/api/topo", 200, &tp)
	if len(tp.Sites) != 1 || tp.Sites[0].Implicit || tp.Sites[0].Slug != "t" {
		t.Errorf("après migration : %+v", tp)
	}
	var sec sectorJSON
	getJSON(t, s, "/api/sector/a", 200, &sec) // l'ancienne route marche toujours
	if sec.Site != "t" {
		t.Errorf("secteur : %+v", sec)
	}
	post(t, s, "/api/migrate", `{}`, 400) // déjà converti
	// on peut maintenant ajouter un site
	post(t, s, "/api/sites", `{"name":"Autre"}`, 200)
}

func TestSingleSiteTopoPageEditsSite(t *testing.T) {
	files := map[string]string{
		"topo.yaml": "title: T\n", "images/p.jpg": "",
		"sites/s/site.yaml": "name: S\ndescription: |\n  Deux\n  lignes\n", "sites/s/sectors/01-a.yaml": apiSec("A"),
	}
	s, dir := sitesServer(t, files)
	var meta map[string]any
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if meta["location"] != nil || meta["panorama"] != nil {
		t.Errorf("meta : %v", meta)
	}
	body := `{"topo_mtime":"` + mtStr(t, filepath.Join(dir, "topo.yaml")) + `","title":"T","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"},` +
		`"location":{"lat":45.25,"lon":6.5},"panorama":{"image":"images/p.jpg","caption":"Vue"}}`
	post(t, s, "/api/topo", body, 200)
	tb, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	sb, _ := os.ReadFile(filepath.Join(dir, "sites/s/site.yaml"))
	if strings.Contains(string(tb), "location") || strings.Contains(string(tb), "panorama") {
		t.Errorf("topo.yaml ne reçoit ni position ni panorama d'un site :\n%s", tb)
	}
	for _, want := range []string{"lat: 45.25", "image: ../../images/p.jpg", "caption: Vue", "Deux", "lignes"} {
		if !strings.Contains(string(sb), want) {
			t.Errorf("site.yaml sans %q :\n%s", want, sb)
		}
	}
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	loc, _ := meta["location"].(map[string]any)
	pano, _ := meta["panorama"].(map[string]any)
	if loc["lat"] != 45.25 || pano["image"] != "images/p.jpg" || pano["caption"] != "Vue" {
		t.Errorf("meta après enregistrement : %v", meta)
	}
	// un dessin du format 8 sur ce panorama : écrit dans site.yaml, il relève le format de topo.yaml
	body = `{"topo_mtime":"` + mtStr(t, filepath.Join(dir, "topo.yaml")) + `","title":"T","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"},` +
		`"panorama":{"image":"images/p.jpg","caption":"Vue","annotations":[{"kind":"picto","picto":"sapin","at":[0.5,0.5]}]}}`
	post(t, s, "/api/topo", body, 200)
	tb, _ = os.ReadFile(filepath.Join(dir, "topo.yaml"))
	sb, _ = os.ReadFile(filepath.Join(dir, "sites/s/site.yaml"))
	if !strings.Contains(string(tb), "format: 8") || !strings.Contains(string(sb), "sapin") {
		t.Errorf("format après un dessin du terrain sur le panorama :\n%s\n%s", tb, sb)
	}
	// plusieurs sites : la position se règle par site
	s2, dir2 := sitesServer(t, twoSiteFiles())
	body = `{"topo_mtime":"` + mtStr(t, filepath.Join(dir2, "topo.yaml")) + `","title":"T","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"},"location":{"lat":1,"lon":2}}`
	w := do(s2, "POST", "/api/topo", nil, body)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "location") {
		t.Errorf("location au niveau du topo avec plusieurs sites : %d %s", w.Code, w.Body)
	}
}

func TestPreviewScopeWithSites(t *testing.T) {
	s, _ := sitesServer(t, twoSiteFiles())
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	for _, c := range []struct {
		scope string
		want  int
	}{{"sector:b/x", 200}, {"sector:a/y", 200}, {"sector:y", 200}, {"sector:x", 409}, {"sector:c/x", 404}, {"sector:a/zz", 404}, {"front", 200}} {
		if w := do(s, "POST", "/api/preview", nil, `{"scope":"`+c.scope+`"}`); w.Code != c.want {
			t.Errorf("%s : %d (attendu %d) %s", c.scope, w.Code, c.want, w.Body)
		}
	}
	// brouillon de secteur d'un site précis
	draft := `{"name":"Brouillon","description":"","routes":[{"orig":0,"num":"1","name":"Nouveau","grade":"6a"}]}`
	rcs = nil
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"sector:b/x","sector":`+draft+`}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := rcs[0].Topo.Site("b").Sectors[0].Name; got != "Brouillon" {
		t.Errorf("brouillon appliqué au mauvais secteur : %q", got)
	}
	if got := rcs[0].Topo.Site("a").Sectors[0].Name; got != "X" {
		t.Errorf("l'autre site ne doit pas changer : %q", got)
	}
}

// Un enregistrement concurrent d'une conversion ne se perd jamais : chaque
// réponse 200 correspond à un contenu que le fichier final (déplacé) contient ou
// qu'un enregistrement ultérieur a remplacé ; rien n'est écrit à l'ancien
// emplacement, aucune réponse 5xx.
func TestMigrateVersusConcurrentSaves(t *testing.T) {
	for round := range 15 {
		s, dir := newTestServer(t)
		var wg sync.WaitGroup
		stop := make(chan struct{})
		var mu sync.Mutex
		// dernier enregistrement accepté, dans l'ordre réel des écritures (date renvoyée) et non des réponses
		last, lastM, bad := "", int64(0), []string{}
		// noms distincts par enregistreur : un enregistrement identique au fichier n'écrit rien et
		// ne change pas sa date, donc l'ordre des réponses ne dirait plus lequel est le dernier
		saver := func(who string) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				var sec sectorJSON
				w := do(s, "GET", "/api/sector/a", nil, "")
				if w.Code != 200 {
					mu.Lock()
					bad = append(bad, "GET "+itoa(int64(w.Code)))
					mu.Unlock()
					return
				}
				_ = json.Unmarshal(w.Body.Bytes(), &sec)
				name := "N" + who + itoa(int64(round)) + "-" + itoa(int64(i))
				body := `{"mtime":"` + itoa(sec.MTime) + `","name":"` + name + `","description":"","routes":[{"orig":0,"num":"1","name":"V"}]}`
				w = do(s, "POST", "/api/sector/a", nil, body)
				mu.Lock()
				switch w.Code {
				case 200:
					var res struct {
						MTime string `json:"mtime"`
					}
					_ = json.Unmarshal(w.Body.Bytes(), &res)
					m, err := strconv.ParseInt(res.MTime, 10, 64)
					if err != nil {
						bad = append(bad, "mtime "+w.Body.String())
					} else if m > lastM {
						last, lastM = name, m
					}
				case 409:
				default:
					bad = append(bad, "POST "+itoa(int64(w.Code))+" "+w.Body.String())
				}
				mu.Unlock()
			}
		}
		wg.Add(2)
		go saver("a")
		go saver("b")
		time.Sleep(time.Duration(round%5) * 3 * time.Millisecond)
		mig := do(s, "POST", "/api/migrate", nil, `{}`)
		time.Sleep(20 * time.Millisecond)
		close(stop)
		wg.Wait()
		if mig.Code != 200 {
			t.Fatalf("migration : %d %s", mig.Code, mig.Body)
		}
		if len(bad) > 0 {
			t.Fatalf("tour %d : réponses inattendues : %v", round, bad)
		}
		if _, err := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml")); err == nil {
			t.Fatalf("tour %d : fichier écrit à l'ancien emplacement", round)
		}
		got, err := os.ReadFile(filepath.Join(dir, "sites", "t", "sectors", "01-a.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if last != "" && !strings.Contains(string(got), "name: "+last+"\n") {
			t.Fatalf("tour %d : enregistrement perdu : dernier accepté %q, fichier :\n%s", round, last, got)
		}
	}
}

func TestEditorPagesAndReloadLink(t *testing.T) {
	s, _ := sitesServer(t, twoSiteFiles())
	for _, u := range []string{"/edit", "/edit/sites", "/edit/topo/t", "/edit/topo/t/_infos", "/edit/site/a/x", "/edit/_topo", "/edit/_site/a", "/edit/a/x", "/edit/x"} {
		if w := do(s, "GET", u, nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "edit.js") {
			t.Errorf("GET %s : %d", u, w.Code)
		}
	}
	// le lien « Éditer » de l'aperçu ouvre ce que la page montre
	js := s.reloadScript()
	for _, want := range []string{`/^\/secteurs\/([^\/]+)\.html$/`, `/^\/([^\/]+)\/index\.html$/`, `e='/edit/site/'+m[1]+u`, `e='/edit/site/'+m[1]+'/'+m[2]+u`} {
		if !strings.Contains(js, want) {
			t.Errorf("reloadScript sans %s :\n%s", want, js)
		}
	}
}

func TestTopoJSONSiteMTimeAndTotals(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	var tp struct {
		Sites []struct {
			Slug, MTime    string
			Routes, Photos int
		}
	}
	getJSON(t, s, "/api/topo", 200, &tp)
	if len(tp.Sites) != 2 || tp.Sites[0].MTime != mtStr(t, filepath.Join(dir, "sites/a/site.yaml")) || tp.Sites[0].Routes != 2 || tp.Sites[1].Routes != 1 {
		t.Errorf("sites : %+v", tp.Sites)
	}
	var meta struct {
		Sites []struct{ MTime string }
	}
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if len(meta.Sites) != 2 || meta.Sites[1].MTime != mtStr(t, filepath.Join(dir, "sites/b/site.yaml")) {
		t.Errorf("meta : %+v", meta.Sites)
	}
}

// Brouillon de la page Site (aperçu PDF) : appliqué en mémoire au bon site seulement.
func TestPreviewSiteDraft(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	before, _ := os.ReadFile(filepath.Join(dir, "sites/b/site.yaml"))
	body := `{"scope":"front","site":{"slug":"b","name":"Bêta <i>brouillon</i>","description":"Texte","approach":"5 min","location":{"lat":45.5,"lon":6.2}}}`
	if w := do(s, "POST", "/api/preview", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b, a := rcs[0].Topo.Site("b"), rcs[0].Topo.Site("a")
	if b.Name != "Bêta <i>brouillon</i>" || b.Approach != "5 min" || b.Location == nil || a.Name != "Alpha" {
		t.Errorf("brouillon : %+v / %+v", b, a)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "sites/b/site.yaml")); string(after) != string(before) {
		t.Errorf("l'aperçu a écrit site.yaml : %s", after)
	}
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"scope":"front","site":{"slug":"zz","name":"X"}}`, 404},
		{`{"scope":"front","site":{"slug":"b","name":""}}`, 400},
		{`{"scope":"front","site":{"slug":"b","name":"X","location":{"lat":99,"lon":0}}}`, 400},
	} {
		if w := do(s, "POST", "/api/preview", nil, c.body); w.Code != c.want {
			t.Errorf("%s : %d (attendu %d) %s", c.body, w.Code, c.want, w.Body)
		}
	}
	// site implicite : pas de brouillon de site (c'est celui de la page Topo)
	s2, _ := newTestServer(t)
	s2.prev.render = fakeRender(&rcs, &mu)
	if w := do(s2, "POST", "/api/preview", nil, `{"scope":"front","site":{"slug":"t","name":"X"}}`); w.Code != 400 {
		t.Errorf("site implicite : %d %s", w.Code, w.Body)
	}
}

// Images d'un site : listées (?site=) avec celles du topo ; l'envoi (site=) les range dans le dossier du site.
func TestImagesAndUploadPerSite(t *testing.T) {
	files := twoSiteFiles()
	files["sites/a/images/s.jpg"] = ""
	s, dir := sitesServer(t, files)
	var l struct{ Images []struct{ Path string } }
	getJSON(t, s, "/api/images?site=a", 200, &l)
	if len(l.Images) != 2 || l.Images[0].Path != "sites/a/images/s.jpg" || l.Images[1].Path != "images/p.jpg" {
		t.Errorf("site a : %+v", l.Images)
	}
	getJSON(t, s, "/api/images?site=b", 200, &l)
	if len(l.Images) != 1 || l.Images[0].Path != "images/p.jpg" {
		t.Errorf("site b : %+v", l.Images)
	}
	getJSON(t, s, "/api/images?site=../..", 200, &l)
	if len(l.Images) != 1 {
		t.Errorf("identifiant hostile : %+v", l.Images)
	}
	up := func(site string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("kind", "panorama")
		url := "/api/topo/upload"
		if site != "" {
			url = "/api/site/" + site + "/upload"
		}
		fw, _ := mw.CreateFormFile("file", "pano.jpg")
		_, _ = fw.Write(jpegBytes(t, 40, 30))
		_ = mw.Close()
		return do(s, "POST", url, map[string]string{"Content-Type": mw.FormDataContentType(), "Origin": "http://127.0.0.1:8080"}, body.String())
	}
	if w := up("b"); w.Code != 200 || !strings.Contains(w.Body.String(), `"path":"sites/b/images/pano.jpg"`) {
		t.Errorf("envoi dans le site : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites/b/images/pano.jpg")); err != nil {
		t.Error(err)
	}
	if w := up("zz"); w.Code != 400 {
		t.Errorf("site inconnu : %d", w.Code)
	}
	if w := up(""); w.Code != 200 || !strings.Contains(w.Body.String(), `"path":"images/pano.jpg"`) {
		t.Errorf("envoi à la racine : %d %s", w.Code, w.Body)
	}
	// image d'une page libre (éditeur de pages) : JPEG, PNG, GIF dans le dossier du site ; sans site : refusée
	upPage := func(site, name string, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("kind", "page")
		url := "/api/topo/upload"
		if site != "" {
			url = "/api/site/" + site + "/upload"
		}
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(data)
		_ = mw.Close()
		return do(s, "POST", url, map[string]string{"Content-Type": mw.FormDataContentType(), "Origin": "http://127.0.0.1:8080"}, body.String())
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	var pngB, gifB bytes.Buffer
	_ = png.Encode(&pngB, img)
	_ = gif.Encode(&gifB, img, nil)
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{{"Vieux mur.JPG", jpegBytes(t, 40, 30), "sites/b/images/vieux-mur.jpg"}, {"plan.png", pngB.Bytes(), "sites/b/images/plan.png"}, {"anim.gif", gifB.Bytes(), "sites/b/images/anim.gif"}} {
		if w := upPage("b", c.name, c.data); w.Code != 200 || !strings.Contains(w.Body.String(), `"path":"`+c.want+`"`) {
			t.Errorf("image de page %s : %d %s", c.name, w.Code, w.Body)
		}
	}
	if w := upPage("", "x.jpg", jpegBytes(t, 4, 4)); w.Code != 400 {
		t.Errorf("image de page sans site : %d", w.Code)
	}
	if w := upPage("b", "texte.jpg", []byte("pas une image")); w.Code != 400 || !strings.Contains(w.Body.String(), "JPEG, PNG, WebP ou GIF") {
		t.Errorf("fichier qui n'est pas une image : %d %s", w.Code, w.Body)
	}
}

// parking et foot d'un site : absents de la requête = inchangés, null = retirés,
// valeur = écrite ; hors limites = refusé.
func TestSiteParkingAndFoot(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	read := func() string { b, _ := os.ReadFile(filepath.Join(dir, "sites/b/site.yaml")); return string(b) }
	var st siteJSON
	save := func(body string, want int) {
		t.Helper()
		getJSON(t, s, "/api/site/b", 200, &st)
		post(t, s, "/api/site/b", `{"mtime":"`+itoa(st.MTime)+`","name":"Bêta",`+body+`}`, want)
	}
	save(`"parking":{"lat":47.0987,"lon":4.7763},"foot":{"lat":47.1,"lon":4.78}`, 200)
	getJSON(t, s, "/api/site/b", 200, &st)
	if st.Parking == nil || st.Parking.Lat != 47.0987 || st.Foot == nil || st.Foot.Lon != 4.78 {
		t.Errorf("site : %+v %+v", st.Parking, st.Foot)
	}
	save(`"description":"x"`, 200) // clés absentes : inchangées
	if y := read(); !strings.Contains(y, "parking:") || !strings.Contains(y, "foot:") {
		t.Errorf("parking ou pied perdus :\n%s", y)
	}
	save(`"parking":null`, 200) // seul le parking est retiré
	if y := read(); strings.Contains(y, "parking") || !strings.Contains(y, "foot:") {
		t.Errorf("parking null :\n%s", y)
	}
	save(`"foot":{"lat":91,"lon":4}`, 400)
	save(`"parking":{"lat":1,"lon":181}`, 400)
}

// page Topo d'un topo à un seul site : parking et pied vont dans le site ; topo hérité : dans topo.yaml.
func TestTopoPageParkingAndFoot(t *testing.T) {
	topoBody := func(dir, extra string) string {
		return `{"topo_mtime":"` + mtStr(t, filepath.Join(dir, "topo.yaml")) + `","title":"T","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"}` + extra + `}`
	}
	s, dir := sitesServer(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": apiSec("A")})
	post(t, s, "/api/topo", topoBody(dir, `,"parking":{"lat":47.5,"lon":4.5},"foot":null`), 200)
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/s/site.yaml")); !strings.Contains(string(b), "parking:") {
		t.Errorf("site.yaml sans parking :\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); strings.Contains(string(b), "parking") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	var meta map[string]any
	getJSON(t, s, "/api/topo/meta", 200, &meta)
	if p, _ := meta["parking"].(map[string]any); p["lat"] != 47.5 || meta["foot"] != nil {
		t.Errorf("meta : %v", meta)
	}
	// hérité : clés de topo.yaml
	l, ldir := sitesServer(t, map[string]string{"topo.yaml": "title: T\nfoot: {lat: 1, lon: 2}\n", "sectors/01-a.yaml": apiSec("A")})
	post(t, l, "/api/topo", topoBody(ldir, `,"parking":{"lat":3,"lon":4}`), 200) // foot absent : conservé
	b, _ := os.ReadFile(filepath.Join(ldir, "topo.yaml"))
	if !strings.Contains(string(b), "parking:") || !strings.Contains(string(b), "foot:") {
		t.Errorf("topo hérité :\n%s", b)
	}
	post(t, l, "/api/topo", topoBody(ldir, `,"foot":null`), 200)
	if b, _ = os.ReadFile(filepath.Join(ldir, "topo.yaml")); strings.Contains(string(b), "foot") || !strings.Contains(string(b), "parking:") {
		t.Errorf("topo hérité, foot null :\n%s", b)
	}
	// plusieurs sites : refusé
	m, mdir := sitesServer(t, twoSiteFiles())
	post(t, m, "/api/topo", topoBody(mdir, `,"parking":{"lat":1,"lon":2}`), 400)
	post(t, m, "/api/topo", topoBody(mdir, `,"parking":null`), 200)
}

func TestSiteTrailAndSectorFoot(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	read := func(f string) string { b, _ := os.ReadFile(filepath.Join(dir, f)); return string(b) }
	var st siteJSON
	save := func(body string, want int) {
		t.Helper()
		getJSON(t, s, "/api/site/b", 200, &st)
		post(t, s, "/api/site/b", `{"mtime":"`+itoa(st.MTime)+`","name":"Bêta"`+body+`}`, want)
	}
	save(`,"trail":[[47.1,4.78],[47.2,4.79]]`, 200)
	save(``, 200) // absent : inchangé
	if y := read("sites/b/site.yaml"); !strings.Contains(y, "trail: [[47.10000, 4.78000], [47.20000, 4.79000]]") {
		t.Errorf("site.yaml :\n%s", y)
	}
	if y := read("topo.yaml"); !strings.Contains(y, "format: 9") {
		t.Errorf("format non relevé :\n%s", y)
	}
	save(`,"trail":[[47.1,4.78]]`, 400)
	save(`,"trail":[]`, 200)
	if y := read("sites/b/site.yaml"); strings.Contains(y, "trail") {
		t.Errorf("sentier non retiré :\n%s", y)
	}
}
