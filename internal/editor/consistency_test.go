package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// Tests déterministes de la cohérence « contenu renvoyé / date renvoyée » : une date
// qui n'est pas celle du contenu laisserait un client écraser une version qu'il n'a
// jamais vue. Les points d'arrêt (model.TestHook) placent l'écriture concurrente à
// l'instant exact de la faille, sans compter sur le hasard. Pas de t.Parallel : le
// point d'arrêt est global.

func setHook(t *testing.T, f func(point string)) {
	t.Helper()
	model.TestHook = f
	t.Cleanup(func() { model.TestHook = nil })
}

// externalWrite remplace le fichier comme le ferait un autre programme (renommage), avec une date nette.
func externalWrite(t *testing.T, path, content string, after time.Time) {
	t.Helper()
	tmp := path + ".ext"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, after, after); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func sectorBody(mtime, name string) string {
	return `{"mtime":"` + mtime + `","name":"` + name + `","description":"","routes":[{"orig":0,"num":"1","name":"V"}]}`
}

func getSec(t *testing.T, s *Server) sectorJSON {
	t.Helper()
	var sec sectorJSON
	getJSON(t, s, "/api/sector/a", 200, &sec)
	return sec
}

// Fichier modifié à la main pendant que le serveur a le secteur en cache : la lecture
// renvoie la version du disque avec SA date, et l'enregistrement d'une ancienne date est refusé.
func TestHandEditedSectorIsNotOverwritten(t *testing.T) {
	s, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	old := getSec(t, s) // le secteur est maintenant en cache
	externalWrite(t, p, "name: Mains\nroutes:\n  - num: \"1\"\n    name: V\n", time.Now().Add(2*time.Second))
	cur := getSec(t, s)
	if cur.Name != "Mains" {
		t.Fatalf("lecture : %q, la version du disque attendue", cur.Name)
	}
	if cur.MTime != mustMTime(t, p) {
		t.Errorf("la date renvoyée (%d) n'est pas celle du contenu renvoyé (%d)", cur.MTime, mustMTime(t, p))
	}
	if w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(old.MTime), "Client périmé")); w.Code != 409 {
		t.Fatalf("enregistrement avec l'ancienne date : %d %s (409 attendu)", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "name: Mains") {
		t.Errorf("version à la main écrasée :\n%s", b)
	}
}

func mustMTime(t *testing.T, p string) int64 {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime().UnixNano()
}

// Écriture d'un autre entre la date et la lecture du secteur (chargement) : le client
// reçoit une date qui n'est pas plus récente que son contenu ; son enregistrement
// n'écrase jamais la version intermédiaire.
func TestLoadDuringWriteNeverPairsOldContentWithNewDate(t *testing.T) {
	s, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	fired := false
	setHook(t, func(point string) {
		if point == "read:after-stat" && !fired && strings.HasSuffix(dir, "") {
			fired = true
			externalWrite(t, p, "name: Intermediaire\nroutes:\n  - num: \"1\"\n    name: V\n", time.Now().Add(3*time.Second))
		}
	})
	sec := getSec(t, s)
	model.TestHook = nil
	disk, _ := os.ReadFile(p)
	if strings.Contains(string(disk), "Intermediaire") && sec.Name != "Intermediaire" && sec.MTime == mustMTime(t, p) {
		t.Fatalf("contenu %q renvoyé avec la date de la version « Intermediaire »", sec.Name)
	}
	// si le client a reçu l'ancien contenu, sa date ne doit plus être valide
	if sec.Name != "Intermediaire" {
		if w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(sec.MTime), "Ecrase")); w.Code != 409 {
			t.Fatalf("enregistrement sur un contenu périmé : %d (409 attendu)", w.Code)
		}
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "Intermediaire") {
		t.Errorf("version intermédiaire écrasée :\n%s", b)
	}
}

// La réponse d'un enregistrement porte la date de CETTE écriture : si un autre écrit juste
// après, l'enregistrement suivant du client est un conflit, pas un écrasement.
func TestSaveResponseDateIsOurOwnWrite(t *testing.T) {
	s, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	sec := getSec(t, s)
	var newer int64
	setHook(t, func(point string) {
		if point == "write:after-commit" && newer == 0 {
			externalWrite(t, p, "name: Autre\nroutes:\n  - num: \"1\"\n    name: V\n", time.Now().Add(5*time.Second))
			newer = mustMTime(t, p)
		}
	})
	w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(sec.MTime), "Moi"))
	model.TestHook = nil
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var res struct {
		MTime string `json:"mtime"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if res.MTime == itoa(newer) || res.MTime == "" {
		t.Fatalf("la réponse porte la date de la version d'un autre (%s)", res.MTime)
	}
	if w := do(s, "POST", "/api/sector/a", nil, sectorBody(res.MTime, "Deuxieme")); w.Code != 409 {
		t.Fatalf("enregistrement suivant : %d (409 attendu, la version « Autre » existe)", w.Code)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "name: Autre") {
		t.Errorf("version « Autre » écrasée :\n%s", b)
	}
}

// Écriture d'un autre entre la lecture et le renommage : refusée (409), rien n'est écrasé.
func TestWriteRefusedWhenFileChangesBeforeCommit(t *testing.T) {
	s, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	sec := getSec(t, s)
	fired := false
	setHook(t, func(point string) {
		if point == "write:before-commit" && !fired {
			fired = true
			externalWrite(t, p, "name: Pendant\nroutes:\n  - num: \"1\"\n    name: V\n", time.Now().Add(4*time.Second))
		}
	})
	w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(sec.MTime), "Moi"))
	model.TestHook = nil
	if w.Code != 409 {
		t.Fatalf("%d %s (409 attendu)", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "name: Pendant") {
		t.Errorf("version « Pendant » écrasée :\n%s", b)
	}
}

// « Écriture inchangée » : un second client qui enregistre le même contenu sur une date
// périmée est refusé ; sur la date à jour, la date renvoyée est celle du fichier.
func TestUnchangedSaveTwoClients(t *testing.T) {
	s, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	a := getSec(t, s)
	b := getSec(t, s)
	w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(a.MTime), "Nouveau"))
	if w.Code != 200 {
		t.Fatalf("client A : %d %s", w.Code, w.Body)
	}
	// B enregistre le contenu d'origine (identique à ce qu'il a lu) mais sur l'ancienne date
	if w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(b.MTime), "A")); w.Code != 409 {
		t.Fatalf("client B (date périmée) : %d (409 attendu)", w.Code)
	}
	cur := getSec(t, s)
	w = do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(cur.MTime), "Nouveau"))
	var res struct {
		MTime string `json:"mtime"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if w.Code != 200 || res.MTime != itoa(mustMTime(t, p)) {
		t.Fatalf("enregistrement inchangé : %d, date %s, fichier %d", w.Code, res.MTime, mustMTime(t, p))
	}
}

// Horloge grossière ou date du fichier dans le futur : la date change à chaque écriture et
// le nouveau contenu n'a jamais l'ancienne date, même juste après le renommage.
func TestWriteDateStrictlyAfterOldEvenInTheFuture(t *testing.T) {
	_, dir := newTestServer(t)
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	old := mustMTime(t, p)
	sawAfterCommit := false
	setHook(t, func(point string) {
		if point == "write:after-commit" {
			sawAfterCommit = true
			if m := mustMTime(t, p); m <= old {
				t.Errorf("après le renommage, le nouveau contenu a la date %d (ancienne : %d)", m, old)
			}
		}
	})
	mt, err := model.SaveSector(p, model.SectorEdit{Name: "B", Routes: []model.RouteEdit{{Orig: 0, Route: model.Route{Num: "1", Name: "V"}}}}, old)
	model.TestHook = nil
	if err != nil {
		t.Fatal(err)
	}
	if !sawAfterCommit || mt <= old || mt != mustMTime(t, p) {
		t.Errorf("date renvoyée %d, fichier %d, ancienne %d", mt, mustMTime(t, p), old)
	}
}

// Site, topo, thème, introduction : même garantie (date du contenu renvoyé, 409 sur fichier changé à la main).
func TestHandEditedTopoSiteAreNotOverwritten(t *testing.T) {
	s, dir := sitesServer(t, twoSiteFiles())
	var tp struct {
		TopoMTime string `json:"topo_mtime"`
		Title     string
	}
	getJSON(t, s, "/api/topo/meta", 200, &tp)
	var site siteJSON
	getJSON(t, s, "/api/site/a", 200, &site)
	topoP, siteP := filepath.Join(dir, "topo.yaml"), filepath.Join(dir, "sites", "a", "site.yaml")
	tb, _ := os.ReadFile(topoP)
	sb, _ := os.ReadFile(siteP)
	externalWrite(t, topoP, strings.Replace(string(tb), "title:", "subtitle: A la main\ntitle:", 1), time.Now().Add(2*time.Second))
	externalWrite(t, siteP, strings.Replace(string(sb), "name:", "description: A la main\nname:", 1), time.Now().Add(2*time.Second))
	// lectures : la version du disque, avec sa date
	var tp2 struct {
		TopoMTime string `json:"topo_mtime"`
		Subtitle  string
	}
	getJSON(t, s, "/api/topo/meta", 200, &tp2)
	if tp2.Subtitle != "A la main" || tp2.TopoMTime != mtStr(t, topoP) {
		t.Errorf("topo : %+v (date du fichier %s)", tp2, mtStr(t, topoP))
	}
	var site2 siteJSON
	getJSON(t, s, "/api/site/a", 200, &site2)
	if site2.Description != "A la main" || itoa(site2.MTime) != mtStr(t, siteP) {
		t.Errorf("site : %q %d (date du fichier %s)", site2.Description, site2.MTime, mtStr(t, siteP))
	}
	// enregistrements sur les anciennes dates : 409
	if w := do(s, "POST", "/api/site/a", nil, `{"mtime":"`+itoa(site.MTime)+`","name":"Alpha","description":"Périmé","approach":""}`); w.Code != 409 {
		t.Errorf("site : %d (409 attendu)", w.Code)
	}
	if w := do(s, "POST", "/api/sites/order", nil, `{"slugs":["b","a"],"topo_mtime":"`+tp.TopoMTime+`"}`); w.Code != 409 {
		t.Errorf("ordre des sites : %d (409 attendu)", w.Code)
	}
	if w := do(s, "POST", "/api/theme", nil, `{"mode":"embedded","topo_mtime":"`+tp.TopoMTime+`","theme_mtime":"0","overrides":{"colors":{"accent":"#112233"}}}`); w.Code != 409 {
		t.Errorf("thème : %d %s (409 attendu)", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(siteP); !strings.Contains(string(b), "A la main") {
		t.Errorf("site à la main écrasé :\n%s", b)
	}
	if b, _ := os.ReadFile(topoP); !strings.Contains(string(b), "A la main") {
		t.Errorf("topo à la main écrasé :\n%s", b)
	}
}

// Aperçu PDF d'un secteur dont le site n'est dans aucun topo (topo provisoire, en mémoire) :
// il marche, avec ou sans brouillon, et aucune erreur ne montre un chemin absolu.
func TestPreviewOfSiteWithoutTopo(t *testing.T) {
	s, dir := libServer(t, nil)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	for _, body := range []string{
		`{"scope":"sector:z"}`,
		`{"scope":"front"}`,
		`{"scope":"sector:z","sector":{"mtime":"1","name":"Brouillon","description":"","routes":[{"orig":-1,"num":"1","name":"Nouvelle"}]}}`,
	} {
		if w := do(s, "POST", "/api/t/_c/preview", nil, body); w.Code != 200 {
			t.Errorf("%s : %d %s", body, w.Code, w.Body)
		}
	}
	// une erreur n'expose jamais le dossier de la machine
	w := do(s, "POST", "/api/t/_c/preview", nil, `{"scope":"sector:z","topo":{"topo_mtime":"1","title":"X"}}`)
	if strings.Contains(w.Body.String(), dir) || strings.Contains(w.Body.String(), "/tmp/") || strings.Contains(w.Body.String(), "/home/") {
		t.Errorf("chemin absolu dans l'erreur : %s", w.Body)
	}
}

func TestScrubPaths(t *testing.T) {
	addScrubRoot("/home/pc/code/topos")
	for in, want := range map[string]string{
		"topo.yaml : lstat /home/pc/code/topos/topos/sans-topo: no such file or directory": "topo.yaml : lstat topos/sans-topo: no such file or directory",
		"open /var/lib/x/y.png: permission denied":                                         "open y.png: permission denied",
		"C:\\Users\\a\\topo\\x.yaml introuvable":                                           "x.yaml introuvable",
		"POST /api/migrate puis /edit/topo/t":                                              "POST /api/migrate puis /edit/topo/t",
		"le dossier /home/pc/code/topos":                                                   "le dossier le dossier",
	} {
		if got := scrubPaths(in); got != want {
			t.Errorf("scrubPaths(%q) = %q ; attendu %q", in, got, want)
		}
	}
}
