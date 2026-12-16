package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// libFiles : bibliothèque de deux sites et de deux topos (t1 : a ; t2 : b, a), plus un
// site libre (c) qu'aucun topo n'utilise.
func libFiles() map[string]string {
	return map[string]string{
		"library.yaml":                  "name: Ma bibliothèque\n",
		"sites/a/site.yaml":             "name: Site A\n",
		"sites/a/sectors/01-x.yaml":     "name: X\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
		"sites/a/images/p.jpg":          "",
		"sites/b/site.yaml":             "name: Site B\n",
		"sites/b/sectors/01-y.yaml":     "name: Y\nroutes:\n  - { num: \"1\", name: W, grade: 6b }\n",
		"sites/b/images/p.jpg":          "",
		"sites/c/site.yaml":             "name: Site C\n",
		"sites/c/sectors/01-z.yaml":     "name: Z\nroutes: []\n",
		"topos/t1/topo.yaml":            "title: Topo Un\nsubtitle: Premier\nsites: [a]\ncover: images/cover.jpg\n",
		"topos/t1/images/cover.jpg":     "",
		"topos/t1/images/secret-t1.jpg": "",
		"topos/t2/topo.yaml":            "title: Topo Deux\nsites: [b, a]\n",
	}
}

func libServer(t *testing.T, mod func(map[string]string)) (*Server, string) {
	t.Helper()
	files := libFiles()
	if mod != nil {
		mod(files)
	}
	s, dir := sitesServer(t, files)
	return s, dir
}

func jsonOf(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("JSON invalide (%d) : %v\n%s", w.Code, err, w.Body)
	}
}

func libPost(s *Server, url, body string) *httptest.ResponseRecorder {
	return do(s, "POST", url, nil, body)
}

// New ouvre une bibliothèque, un de ses topos ou un de ses sites (qui l'ouvrent sur lui).
func TestNewOpensLibrary(t *testing.T) {
	_, lib := libServer(t, nil)
	for rel, want := range map[string]string{".": "/edit", "topos/t1": "/edit/topo/t1", "sites/a": "/edit/site/a"} {
		d := filepath.Join(lib, rel)
		if got := EditPath(d); got != want {
			t.Errorf("EditPath(%s) = %q ; attendu %q", rel, got, want)
		}
		s, err := New(Options{Dir: d})
		if err != nil || s.standalone || s.dir != lib {
			t.Errorf("New(%s) = %v (standalone=%v)", rel, err, s != nil && s.standalone)
		}
	}
	if _, err := New(Options{Dir: t.TempDir()}); err == nil {
		t.Error("un dossier vide a été accepté")
	}
}

func TestWorkspaceAPI(t *testing.T) {
	s, _ := libServer(t, func(f map[string]string) {
		f["topos/casse/topo.yaml"] = "title: [oups\n"
	})
	w := do(s, "GET", "/api/workspace", nil, "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var ws struct {
		Name       string
		Standalone bool
		Topos      []topoCard
		Sites      []siteCard
	}
	jsonOf(t, w, &ws)
	if ws.Name != "Ma bibliothèque" || ws.Standalone || len(ws.Topos) != 3 || len(ws.Sites) != 3 {
		t.Fatalf("workspace = %+v", ws)
	}
	by := map[string]topoCard{}
	for _, c := range ws.Topos {
		by[c.Slug] = c
	}
	if c := by["t1"]; c.Title != "Topo Un" || c.Subtitle != "Premier" || len(c.Sites) != 1 || c.Sites[0].Name != "Site A" || c.Sectors != 1 || c.Routes != 1 || !strings.HasPrefix(c.Cover, "/media/topo/t1/images/cover.jpg") {
		t.Errorf("t1 = %+v", c)
	}
	if c := by["t2"]; len(c.Sites) != 2 || c.Sites[0].Slug != "b" || c.Sectors != 2 || c.Routes != 2 {
		t.Errorf("t2 = %+v", c)
	}
	if c := by["casse"]; c.Error == "" || c.ErrorFile != "topos/casse/topo.yaml" {
		t.Errorf("casse = %+v : l'erreur doit être lisible et nommer le fichier", c)
	}
	sites := map[string]siteCard{}
	for _, c := range ws.Sites {
		sites[c.Slug] = c
	}
	if c := sites["a"]; len(c.UsedBy) != 2 || c.UsedBy[0].Title != "Topo Deux" && c.UsedBy[0].Title != "Topo Un" || c.Routes != 1 {
		t.Errorf("site a = %+v", c)
	}
	if c := sites["c"]; len(c.UsedBy) != 0 {
		t.Errorf("site c = %+v : dans aucun topo", c)
	}
}

func TestLibraryScopedAPI(t *testing.T) {
	s, _ := libServer(t, nil)
	var tp struct {
		Key, Title string
		InLibrary  bool
		Sites      []struct{ Slug string }
	}
	w := do(s, "GET", "/api/t/t2/topo", nil, "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	jsonOf(t, w, &tp)
	if tp.Key != "t2" || tp.Title != "Topo Deux" || !tp.InLibrary || len(tp.Sites) != 2 || tp.Sites[0].Slug != "b" {
		t.Errorf("topo = %+v", tp)
	}
	for url, want := range map[string]int{
		"/api/topo":                    400, // bibliothèque : le topo doit être précisé
		"/api/t/zz/topo":               404,
		"/api/t/..%2f..%2fx/topo":      404,
		"/api/t/t1/site/b":             404, // t1 n'utilise pas le site b : pas de lecture croisée
		"/api/t/t1/site/a":             200,
		"/api/t/t1/site/a/sector/x":    200,
		"/api/t/t1/site/a/sector/y":    404,
		"/api/t/_c/site/c/sector/z":    200, // aperçu provisoire d'un site sans topo
		"/api/t/_c/site/a":             404,
		"/api/t/_zz/topo":              404,
		"/api/t/t1/topo/meta":          200,
		"/api/t/t1/theme":              200,
		"/api/t/t1/images":             200,
		"/api/t/t1/images?site=a":      200,
		"/api/t/t1/images?site=b":      404,
		"/api/t/_c/topo":               200,
		"/api/t/_c/sector/z":           200, // site unique : la route sans site marche
		"/api/t/t2/sector/x":           200,
		"/api/t/t2/site/a/sector/x":    200,
		"/api/t/t1/site/a/sector/x/zz": 404,
	} {
		if w := do(s, "GET", url, nil, ""); w.Code != want {
			t.Errorf("GET %s = %d ; attendu %d (%s)", url, w.Code, want, strings.TrimSpace(w.Body.String()))
		}
	}
	// topo provisoire : titre du site, aucune écriture de topo
	w = do(s, "GET", "/api/t/_c/topo", nil, "")
	jsonOf(t, w, &tp)
	if tp.Title != "Site C" || len(tp.Sites) != 1 {
		t.Errorf("provisoire = %+v", tp)
	}
	if w := libPost(s, "/api/t/_c/theme", `{"mode":"default"}`); w.Code != 400 {
		t.Errorf("thème d'un topo provisoire : %d %s", w.Code, w.Body)
	}
	if w := libPost(s, "/api/t/_c/topo", `{"topo_mtime":"1","title":"X"}`); w.Code != 400 {
		t.Errorf("topo provisoire écrit : %d %s", w.Code, w.Body)
	}
	// les routes de liste de sites d'un topo de bibliothèque sont réservées à /api/library
	for _, u := range []string{"/api/t/t1/sites", "/api/t/t1/sites/order", "/api/t/t1/site/a/delete", "/api/t/t1/migrate"} {
		if w := libPost(s, u, `{"name":"x","slugs":["a"],"topo_mtime":"1"}`); w.Code != 400 {
			t.Errorf("POST %s = %d ; attendu 400 (%s)", u, w.Code, w.Body)
		}
	}
}

// Un secteur d'un site partagé : une seule copie, visible dans les deux topos ;
// conflit de date si l'autre topo a écrit entre-temps.
func TestSharedSectorEdit(t *testing.T) {
	s, lib := libServer(t, nil)
	get := func(url string) (string, string) {
		var sec struct {
			Name  string
			MTime string
		}
		w := do(s, "GET", url, nil, "")
		if w.Code != 200 {
			t.Fatalf("GET %s : %d %s", url, w.Code, w.Body)
		}
		jsonOf(t, w, &sec)
		return sec.Name, sec.MTime
	}
	_, mt := get("/api/t/t1/site/a/sector/x")
	body := func(name, mtime string) string {
		return fmt.Sprintf(`{"mtime":%q,"name":%q,"description":"","routes":[{"orig":0,"num":"1","name":"V","grade":"6a"}]}`, mtime, name)
	}
	if w := libPost(s, "/api/t/t1/site/a/sector/x", body("X renommé", mt)); w.Code != 200 {
		t.Fatalf("enregistrement : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(lib, "sites", "a", "sectors", "01-x.yaml"))
	if !strings.Contains(string(b), "X renommé") {
		t.Fatalf("YAML non écrit :\n%s", b)
	}
	if name, _ := get("/api/t/t2/site/a/sector/x"); name != "X renommé" {
		t.Errorf("t2 voit %q", name)
	}
	// t2 écrit avec la date lue avant : refusé (409), rien n'est perdu
	if w := libPost(s, "/api/t/t2/site/a/sector/x", body("Écrasé", mt)); w.Code != 409 {
		t.Errorf("écriture sur une date périmée = %d ; attendu 409", w.Code)
	}
	b, _ = os.ReadFile(filepath.Join(lib, "sites", "a", "sectors", "01-x.yaml"))
	if strings.Contains(string(b), "Écrasé") || !strings.Contains(string(b), "X renommé") {
		t.Errorf("modification perdue :\n%s", b)
	}
}

// Deux topos qui partagent un site l'enregistrent en même temps : chaque
// enregistrement accepté est dans le fichier (le dernier), les autres sont refusés (409).
func TestSharedSectorConcurrentSaves(t *testing.T) {
	s, lib := libServer(t, nil)
	var sec struct{ MTime string }
	jsonOf(t, do(s, "GET", "/api/t/t1/site/a/sector/x", nil, ""), &sec)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			topo := []string{"t1", "t2"}[i%2]
			b := fmt.Sprintf(`{"mtime":%q,"name":"N%d","description":"","routes":[{"orig":0,"num":"1","name":"V","grade":"6a"}]}`, sec.MTime, i)
			codes[i] = libPost(s, "/api/t/"+topo+"/site/a/sector/x", b).Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 409:
		default:
			t.Errorf("code inattendu %d", c)
		}
	}
	if ok != 1 {
		t.Errorf("%d enregistrements acceptés avec la même date de départ ; attendu 1 (%v)", ok, codes)
	}
	b, _ := os.ReadFile(filepath.Join(lib, "sites", "a", "sectors", "01-x.yaml"))
	if !strings.Contains(string(b), "name: N") {
		t.Errorf("fichier :\n%s", b)
	}
}

// Les médias sont confinés au dossier de leur site ou de leur topo : aucun chemin ne
// mène d'un site à un autre, ni d'un topo à un site.
func TestLibraryMediaConfinement(t *testing.T) {
	s, _ := libServer(t, nil)
	for url, want := range map[string]int{
		"/media/site/a/images/p.jpg":                                      200,
		"/media/site/b/images/p.jpg":                                      200,
		"/media/site/a/..%2fb/images/p.jpg":                               403,
		"/media/site/a/../b/images/p.jpg":                                 403,
		"/media/site/a/images/%2e%2e/%2e%2e/b/images/p.jpg":               403,
		"/media/site/zz/images/p.jpg":                                     404,
		"/media/site/a/site.yaml":                                         404,
		"/media/topo/t1/images/cover.jpg":                                 200,
		"/media/topo/t1/images/cover.jpg?w=64":                            200,
		"/media/topo/t1/../../sites/a/images/p.jpg":                       403,
		"/media/topo/t1/images/%2e%2e/%2e%2e/%2e%2e/sites/a/images/p.jpg": 403,
		"/media/topo/t2/images/secret-t1.jpg":                             404,
		"/media/images/p.jpg":                                             404, // bibliothèque : pas de /media/<chemin>
		"/media/sites/a/images/p.jpg":                                     404,
		"/media/topo/zz/images/cover.jpg":                                 404,
	} {
		w := do(s, "GET", url, nil, "")
		if w.Code != want && (want != 403 || (w.Code != 404 && w.Code != 307)) { // « .. » : refusé, ou nettoyé par le routeur (redirection)
			t.Errorf("GET %s = %d ; attendu %d", url, w.Code, want)
		}
	}
}

func TestLibraryStructure(t *testing.T) {
	s, lib := libServer(t, nil)
	var res map[string]any
	// créer un topo
	w := libPost(s, "/api/library/topos", `{"title":"Nouveau topo","sites":["b","a"]}`)
	if w.Code != 200 {
		t.Fatalf("création : %d %s", w.Code, w.Body)
	}
	jsonOf(t, w, &res)
	if res["slug"] != "nouveau-topo" {
		t.Fatalf("slug = %v", res["slug"])
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "topos", "nouveau-topo", "topo.yaml")); !strings.Contains(string(b), "sites: [b, a]") && !strings.Contains(string(b), "- b") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	if w := libPost(s, "/api/library/topos", `{"title":"Nouveau topo","sites":["a"]}`); w.Code != 400 {
		t.Errorf("doublon : %d", w.Code)
	}
	if w := libPost(s, "/api/library/topos", `{"title":"Vide","sites":[]}`); w.Code != 400 {
		t.Errorf("topo sans site : %d", w.Code)
	}
	if w := libPost(s, "/api/library/topos", `{"title":"Inconnu","sites":["zz"]}`); w.Code != 400 {
		t.Errorf("site inconnu : %d", w.Code)
	}
	// renommer, dupliquer
	if w := libPost(s, "/api/library/topos/t1/rename", `{"title":"Topo Un bis"}`); w.Code != 200 {
		t.Fatalf("renommer : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "topos", "t1", "topo.yaml")); !strings.Contains(string(b), "Topo Un bis") {
		t.Errorf("titre non écrit :\n%s", b)
	}
	if w := libPost(s, "/api/library/topos/t1/duplicate", `{"title":"Copie de un"}`); w.Code != 200 {
		t.Fatalf("dupliquer : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(lib, "topos", "copie-de-un", "topo.yaml")); err != nil {
		t.Error(err)
	}
	// sites d'un topo : retirer, ajouter, ordre ; jamais vide
	if w := libPost(s, "/api/library/topos/t2/sites", `{"sites":[]}`); w.Code != 400 || !strings.Contains(w.Body.String(), "au moins un site") {
		t.Errorf("liste vide : %d %s", w.Code, w.Body)
	}
	if w := libPost(s, "/api/library/topos/t2/sites", `{"sites":["a","a"]}`); w.Code != 400 {
		t.Errorf("doublon : %d", w.Code)
	}
	if w := libPost(s, "/api/library/topos/t2/sites", `{"sites":["a","c"]}`); w.Code != 200 {
		t.Fatalf("sites : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "topos", "t2", "topo.yaml")); !strings.Contains(string(b), "c") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	// suppression d'un topo : le titre est retapé ; ses sites restent
	if w := libPost(s, "/api/library/topos/copie-de-un/delete", `{"title":"autre"}`); w.Code != 400 {
		t.Errorf("titre faux : %d", w.Code)
	}
	if w := libPost(s, "/api/library/topos/copie-de-un/delete", `{"title":"Copie de un"}`); w.Code != 200 {
		t.Fatalf("suppression : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(lib, "topos", "copie-de-un")); err == nil {
		t.Error("topo non supprimé")
	}
	// sites : création (et ajout à un topo), suppression refusée tant qu'utilisé
	w = libPost(s, "/api/library/sites", `{"name":"Site D","sector":"Premier","add_to":"t1"}`)
	if w.Code != 200 {
		t.Fatalf("site : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "topos", "t1", "topo.yaml")); !strings.Contains(string(b), "site-d") {
		t.Errorf("site non ajouté au topo :\n%s", b)
	}
	w = libPost(s, "/api/library/sites/a/delete", `{"name":"Site A"}`)
	var refused struct {
		Error  string
		UsedBy []refJ `json:"used_by"`
	}
	jsonOf(t, w, &refused)
	if w.Code != 400 || len(refused.UsedBy) != 3 || !strings.Contains(refused.Error, "Topo Un bis") || !strings.Contains(refused.Error, "Topo Deux") || !strings.Contains(refused.Error, "Nouveau topo") {
		t.Errorf("suppression d'un site utilisé : %d %s", w.Code, w.Body)
	}
	if w := libPost(s, "/api/library/sites/c/delete", `{"name":"faux"}`); w.Code != 400 {
		t.Errorf("nom faux : %d", w.Code)
	}
	if w := libPost(s, "/api/library/sites/zz/delete", `{"name":"x"}`); w.Code != 404 {
		t.Errorf("inconnu : %d", w.Code)
	}
	if w := libPost(s, "/api/library/sites", `{"name":"Site E","sector":"E"}`); w.Code != 200 {
		t.Fatalf("site libre : %d %s", w.Code, w.Body)
	}
	if w := libPost(s, "/api/library/sites/c/delete", `{"name":"Site C"}`); w.Code != 400 {
		t.Errorf("site c (utilisé par t2) : %d", w.Code)
	}
	if w := libPost(s, "/api/library/sites/site-e/delete", `{"name":"Site E"}`); w.Code != 200 {
		t.Errorf("site libre : %d %s", w.Code, w.Body)
	}
}

// Un topo.yaml illisible bloque la suppression d'un site, avec un message clair.
func TestLibrarySiteDeleteBlockedByBrokenTopo(t *testing.T) {
	s, lib := libServer(t, func(f map[string]string) { f["topos/casse/topo.yaml"] = "title: [oups\n" })
	w := libPost(s, "/api/library/sites/c/delete", `{"name":"Site C"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "topos/casse/topo.yaml") {
		t.Errorf("= %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(lib, "sites", "c", "site.yaml")); err != nil {
		t.Error("site supprimé")
	}
}

// Un topo cassé n'empêche pas d'ouvrir le reste.
func TestBrokenTopoDoesNotBlockLibrary(t *testing.T) {
	s, _ := libServer(t, func(f map[string]string) {
		f["topos/casse/topo.yaml"] = "title: Casse\nsites: [zz]\n"
		f["sites/oups/site.yaml"] = "name: [oups\n"
	})
	if w := do(s, "GET", "/api/workspace", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "zz") {
		t.Errorf("workspace : %d %s", w.Code, w.Body)
	}
	if w := do(s, "GET", "/api/t/t1/topo", nil, ""); w.Code != 200 {
		t.Errorf("t1 : %d %s", w.Code, w.Body)
	}
	if w := do(s, "GET", "/api/t/casse/topo", nil, ""); w.Code != 422 || !strings.Contains(w.Body.String(), "zz") {
		t.Errorf("casse : %d %s (le message doit dire pourquoi)", w.Code, w.Body)
	}
}

// Topo autonome : même interface (un seul topo), mais pas de création de topo.
func TestStandaloneWorkspace(t *testing.T) {
	s, _ := sitesServer(t, twoSiteFiles())
	var ws struct {
		Standalone bool
		Topos      []topoCard
		Sites      []siteCard
	}
	jsonOf(t, do(s, "GET", "/api/workspace", nil, ""), &ws)
	if !ws.Standalone || len(ws.Topos) != 1 || ws.Topos[0].Slug != s.soleKey || len(ws.Topos[0].Sites) != 2 || len(ws.Sites) != 2 {
		t.Fatalf("workspace = %+v", ws)
	}
	// l'identifiant du topo ne suit pas son titre
	key := ws.Topos[0].Slug
	if w := do(s, "GET", "/api/t/"+key+"/topo", nil, ""); w.Code != 200 {
		t.Errorf("/api/t/%s/topo : %d", key, w.Code)
	}
	if w := do(s, "GET", "/api/t/autre/topo", nil, ""); w.Code != 404 {
		t.Errorf("topo inconnu : %d", w.Code)
	}
	for _, u := range []string{"/api/library/topos", "/api/library/topos/" + key + "/duplicate", "/api/library/topos/" + key + "/delete"} {
		w := libPost(s, u, `{"title":"Nouveau","sites":["a"]}`)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "autonome") {
			t.Errorf("POST %s = %d %s", u, w.Code, w.Body)
		}
	}
	if w := libPost(s, "/api/library/sites", `{"name":"Z"}`); w.Code != 400 {
		t.Errorf("site de bibliothèque dans un topo autonome : %d", w.Code)
	}
}

// Conversion d'un topo autonome en bibliothèque : copie vers un dossier frère, plan
// d'abord, sources intactes.
func TestConvertToLibraryAPI(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	before := dirSnap(t, dir)
	for _, bad := range []string{"", "../evil", "a/b", ".caché", "x..y", "-x", strings.Repeat("a", 80), filepath.Base(dir)} {
		if w := libPost(s, "/api/library/convert", fmt.Sprintf(`{"name":%q,"dry_run":true}`, bad)); w.Code != 400 {
			t.Errorf("nom %q accepté : %d %s", bad, w.Code, w.Body)
		}
	}
	target := filepath.Join(filepath.Dir(dir), "ma-biblio")
	var plan struct {
		DryRun  bool `json:"dry_run"`
		Name    string
		Target  string
		Command string
		Topos   []struct{ Slug, Title string }
		Sites   []struct{ Slug string }
	}
	w := libPost(s, "/api/library/convert", `{"name":"ma-biblio","dry_run":true}`)
	if w.Code != 200 {
		t.Fatalf("plan : %d %s", w.Code, w.Body)
	}
	jsonOf(t, w, &plan)
	if !plan.DryRun || plan.Target != target || len(plan.Topos) != 1 || len(plan.Sites) != 2 || !strings.HasPrefix(plan.Command, "croquis serve ") {
		t.Errorf("plan = %+v", plan)
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("le plan a créé le dossier")
	}
	if w := libPost(s, "/api/library/convert", `{"name":"ma-biblio"}`); w.Code != 200 {
		t.Fatalf("conversion : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(target, "library.yaml")); err != nil {
		t.Error(err)
	}
	if w := libPost(s, "/api/library/convert", `{"name":"ma-biblio"}`); w.Code != 400 {
		t.Errorf("dossier existant : %d", w.Code)
	}
	after := dirSnap(t, dir)
	if len(before) != len(after) {
		t.Errorf("sources modifiées : %d fichiers avant, %d après", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("source modifiée : %s", k)
		}
	}
	// la copie s'ouvre comme bibliothèque
	s2, err := New(Options{Dir: target})
	if err != nil || s2.standalone {
		t.Errorf("la copie ne s'ouvre pas : %v", err)
	}
}

func dirSnap(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

// Un bibliothèque : une page web par topo, générée à la demande, sous /<topo>/.
func TestLibraryPreviewOnDemand(t *testing.T) {
	s, _ := libServer(t, nil)
	// racine : liste des topos (noms échappés)
	if w := doPreview(s, "GET", "/", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `href="/t1/"`) || !strings.Contains(w.Body.String(), "Topo Deux") {
		t.Errorf("racine : %d %s", w.Code, w.Body)
	}
	if w := doPreview(s, "GET", "/zz/", nil, ""); w.Code != 404 {
		t.Errorf("topo inconnu : %d", w.Code)
	}
	if w := doPreview(s, "GET", "/t1", nil, ""); w.Code != 301 {
		t.Errorf("sans barre : %d", w.Code)
	}
	// première demande : construction en cours (503), la vue est « voulue »
	if w := doPreview(s, "GET", "/t1/", nil, ""); w.Code != 503 || !strings.Contains(w.Body.String(), "Construction") {
		t.Errorf("première demande : %d %s", w.Code, w.Body)
	}
	if k := s.takeDirty(); len(k) != 1 || k[0] != "t1" {
		t.Fatalf("à reconstruire : %v ; attendu seulement t1", k)
	}
	if err := s.rebuild(context.Background(), s.view("t1")); err != nil {
		t.Fatal(err)
	}
	w := doPreview(s, "GET", "/t1/", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Topo Un") || !strings.Contains(w.Body.String(), `src="/t1/_reload.js"`) {
		t.Errorf("page : %d %.300s", w.Code, w.Body)
	}
	// t2 n'a jamais été demandé : il n'est pas construit
	if v := s.view("t2"); v.siteDir != "" || v.wanted {
		t.Error("t2 construit sans demande")
	}
	// le script de rechargement ouvre l'éditeur sur ce qu'affiche la page
	w = doPreview(s, "GET", "/t2/_reload.js", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `'/edit/topo/t2'`) || !strings.Contains(w.Body.String(), `?topo=t2`) || !strings.Contains(w.Body.String(), `'/t2'`) {
		t.Errorf("_reload.js : %d %s", w.Code, w.Body)
	}
	// topo à un seul site : le site est celui de /secteurs/<secteur>.html
	w = doPreview(s, "GET", "/t1/_reload.js", nil, "")
	if !strings.Contains(w.Body.String(), `S='a'`) {
		t.Errorf("site unique non désigné : %s", w.Body)
	}
	if w := doPreview(s, "GET", "/zz/_reload.js", nil, ""); w.Code != 404 {
		t.Errorf("zz/_reload.js : %d", w.Code)
	}
	if w := doPreview(s, "GET", "/t1/topo.pdf", nil, ""); w.Code != 404 {
		t.Errorf("pdf : %d", w.Code)
	}
	if w := doPreview(s, "GET", "/t1/../../etc/passwd", nil, ""); w.Code == 200 {
		t.Errorf("évasion : %d", w.Code)
	}
}

// Modifier un site partagé ne désigne à reconstruire que les topos qui l'utilisent.
func TestChangedKeys(t *testing.T) {
	s, lib := libServer(t, func(f map[string]string) { f["topos/t3/topo.yaml"] = "title: T3\nsites: [b]\n" })
	for _, k := range []string{"t1", "t2", "t3", "_c"} {
		v := s.view(k)
		if _, _, err := s.loadView(v); err != nil {
			t.Fatal(err)
		}
	}
	p := func(rel string) string { return filepath.Join(lib, filepath.FromSlash(rel)) }
	cases := []struct {
		changed string
		want    string
	}{
		{"sites/a/sectors/01-x.yaml", "t1 t2"},
		{"sites/b/images/p.jpg", "t2 t3"},
		{"sites/c/site.yaml", "_c"},
		{"topos/t3/intro.md", "t3"},
		{"topos/t1/topo.yaml", "t1"},
		{"library.yaml", "_c t1 t2 t3"},
	}
	for _, c := range cases {
		keys := s.changedKeys(map[string]string{}, map[string]string{p(c.changed): "1"})
		sortStrings(keys)
		if got := strings.Join(keys, " "); got != c.want {
			t.Errorf("%s : %q ; attendu %q", c.changed, got, c.want)
		}
	}
}

func sortStrings(a []string) {
	for i := range a {
		for j := i + 1; j < len(a); j++ {
			if a[j] < a[i] {
				a[i], a[j] = a[j], a[i]
			}
		}
	}
}

// Les nouvelles routes ont les mêmes protections que les autres : Host, Origin, JSON.
func TestLibraryRoutesProtected(t *testing.T) {
	s, _ := libServer(t, nil)
	body := `{"title":"X","sites":["a"]}`
	if w := do(s, "POST", "/api/library/topos", map[string]string{"Host": "evil.example:8080"}, body); w.Code != 403 {
		t.Errorf("Host : %d", w.Code)
	}
	if w := do(s, "POST", "/api/library/topos", map[string]string{"Origin": "http://evil.example"}, body); w.Code != 403 {
		t.Errorf("Origin : %d", w.Code)
	}
	if w := do(s, "POST", "/api/library/topos", map[string]string{"Content-Type": "text/plain"}, body); w.Code != 415 {
		t.Errorf("type de contenu : %d", w.Code)
	}
	if w := do(s, "POST", "/api/t/t1/site/a/sector/x", map[string]string{"Origin": "http://evil.example"}, "{}"); w.Code != 403 {
		t.Errorf("Origin (secteur) : %d", w.Code)
	}
	s.token = "tok"
	if w := do(s, "GET", "/api/workspace", nil, ""); w.Code != http.StatusForbidden {
		t.Errorf("jeton : %d", w.Code)
	}
}
