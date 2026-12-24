package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
)

const warnAPISector = `name: Ultime atome
warning: Secteur interdit du 15/02 au 15/06 pour cause de nidification.
routes:
  - num: "1"
    name: Un
    grade: 6a
    warning: Escalade interdite du 15/02 au 15/06.
  - num: "2"
    name: Deux
    grade: 6b
`

func warnServer(t *testing.T) (*Server, string) {
	files := twoSiteFiles()
	files["sites/a/site.yaml"] = "name: Alpha # le site\nwarning: Falaise fermée.\n"
	files["sites/a/sectors/01-x.yaml"] = warnAPISector
	return sitesServer(t, files)
}

func routePost(num, name, extra string) string {
	return `{"orig":0,"num":"` + num + `","name":"` + name + `","grade":"6a"` + extra + `}`
}

func TestAPISectorWarningRead(t *testing.T) {
	s, _ := warnServer(t)
	var sec sectorJSON
	getJSON(t, s, "/api/site/a/sector/x", 200, &sec)
	if sec.Warning != "Secteur interdit du 15/02 au 15/06 pour cause de nidification." || sec.SiteWarning != "Falaise fermée." {
		t.Errorf("secteur : %q / %q", sec.Warning, sec.SiteWarning)
	}
	if sec.Routes[0].Warning == nil || *sec.Routes[0].Warning != "Escalade interdite du 15/02 au 15/06." {
		t.Errorf("voie 1 : %v", sec.Routes[0].Warning)
	}
	// une voie sans warning renvoie "" (jamais null) ; celle du secteur ne la marque pas (bandeau)
	if sec.Routes[1].Warning == nil || *sec.Routes[1].Warning != "" || sec.Routes[1].Warned {
		t.Errorf("voie 2 : %v %v", sec.Routes[1].Warning, sec.Routes[1].Warned)
	}
	var other sectorJSON
	getJSON(t, s, "/api/site/b/sector/x", 200, &other)
	if other.Warning != "" || other.SiteWarning != "" || *other.Routes[0].Warning != "" || other.Routes[0].Warned {
		t.Errorf("autre site : %+v", other)
	}
	// accueil : les cartes concernées sont marquées
	var tp struct {
		Sites []struct {
			Slug    string
			Warn    bool
			Sectors []struct {
				Slug string
				Warn bool
			}
		}
	}
	getJSON(t, s, "/api/topo", 200, &tp)
	if !tp.Sites[0].Warn || !tp.Sites[0].Sectors[0].Warn || !tp.Sites[0].Sectors[1].Warn || tp.Sites[1].Warn || tp.Sites[1].Sectors[0].Warn {
		t.Errorf("cartes de l'accueil : %+v", tp.Sites)
	}
}

func TestAPISectorWarningAbsentIsKept(t *testing.T) {
	s, dir := warnServer(t)
	p := filepath.Join(dir, "sites/a/sectors/01-x.yaml")
	mt := mtStr(t, p)
	// un client ancien n'envoie aucun champ warning : rien n'est effacé
	body := `{"mtime":"` + mt + `","name":"Ultime atome","description":"","routes":[` + routePost("1", "Un", "") + `,` + routePost("2", "Deux", "")[:0] + `{"orig":1,"num":"2","name":"Deux","grade":"6b"}]}`
	post(t, s, "/api/site/a/sector/x", body, 200)
	b, _ := os.ReadFile(p)
	if string(b) != warnAPISector {
		t.Fatalf("un client sans champ a modifié le fichier :\n%s", b)
	}
	// null = absent
	body = `{"mtime":"` + mtStr(t, p) + `","name":"Ultime atome","description":"","warning":null,"routes":[` + routePost("1", "Un", `,"warning":null`) + `]}`
	post(t, s, "/api/site/a/sector/x", body, 200)
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "Escalade interdite du 15/02 au 15/06.") || !strings.Contains(string(b), "Secteur interdit") {
		t.Fatalf("null a effacé un avertissement :\n%s", b)
	}
}

func TestAPISectorWarningWriteAndRemove(t *testing.T) {
	s, dir := warnServer(t)
	p := filepath.Join(dir, "sites/a/sectors/01-x.yaml")
	body := `{"mtime":"` + mtStr(t, p) + `","name":"Ultime atome","description":"","warning":" Nouveau **texte**. ","routes":[` +
		routePost("1", "Un", `,"warning":""`) + `,{"orig":1,"num":"2","name":"Deux","grade":"6b","warning":"Voie deux."}]}`
	res := post(t, s, "/api/site/a/sector/x", body, 200)
	b, _ := os.ReadFile(p)
	out := string(b)
	if !strings.Contains(out, "warning: Nouveau **texte**.\n") || !strings.Contains(out, "warning: Voie deux.") || strings.Contains(out, "Escalade interdite") {
		t.Fatalf("fichier :\n%s", out)
	}
	if res["warning"] != "Nouveau **texte**." {
		t.Errorf("réponse : %v", res["warning"])
	}
	// vide : retiré
	body = `{"mtime":"` + mtStr(t, p) + `","name":"Ultime atome","description":"","warning":"","routes":[]}`
	post(t, s, "/api/site/a/sector/x", body, 200)
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "warning") {
		t.Fatalf("clé non retirée :\n%s", b)
	}
}

func TestAPIWarningValidation(t *testing.T) {
	s, dir := warnServer(t)
	p := filepath.Join(dir, "sites/a/sectors/01-x.yaml")
	before, _ := os.ReadFile(p)
	long := strings.Repeat("é", 201)
	for name, c := range map[string]struct{ extra, route, want string }{
		"secteur trop long":  {`"warning":"` + long + `",`, ``, "200 caractères au plus"},
		"secteur multiligne": {`"warning":"a\nb",`, ``, "une seule ligne"},
		"secteur contrôle":   {`"warning":"a\u0007b",`, ``, "contrôle"},
		"voie trop longue":   {``, `,"warning":"` + long + `"`, "avertissement"},
		"voie multiligne":    {``, `,"warning":"a\r\nb"`, "une seule ligne"},
		"voie tabulation":    {``, `,"warning":"a\tb"`, "contrôle"},
	} {
		body := `{"mtime":"` + mtStr(t, p) + `","name":"X","description":"",` + c.extra + `"routes":[` + routePost("1", "Un", c.route) + `]}`
		m := post(t, s, "/api/site/a/sector/x", body, 400)
		if e, _ := m["error"].(string); !strings.Contains(e, c.want) {
			t.Errorf("%s : erreur %q, attendu %q", name, e, c.want)
		}
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié malgré les refus")
	}
	// exactement la limite : accepté
	ok := strings.Repeat("é", 200)
	body := `{"mtime":"` + mtStr(t, p) + `","name":"Ultime atome","description":"","warning":"` + ok + `","routes":[]}`
	post(t, s, "/api/site/a/sector/x", body, 200)
}

func TestAPISiteWarning(t *testing.T) {
	s, dir := warnServer(t)
	p := filepath.Join(dir, "sites/a/site.yaml")
	var site siteJSON
	getJSON(t, s, "/api/site/a", 200, &site)
	if site.Warning != "Falaise fermée." || site.Limits["warning"] != 200 {
		t.Fatalf("lecture : %q %v", site.Warning, site.Limits)
	}
	// client ancien : pas de champ, avertissement conservé
	post(t, s, "/api/site/a", `{"mtime":"`+mtStr(t, p)+`","name":"Alpha","description":"","approach":""}`, 200)
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "warning: Falaise fermée.") || !strings.Contains(string(b), "# le site") {
		t.Fatalf("site.yaml :\n%s", b)
	}
	post(t, s, "/api/site/a", `{"mtime":"`+mtStr(t, p)+`","name":"Alpha","description":"","approach":"","warning":null}`, 200)
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "warning: Falaise fermée.") {
		t.Fatalf("null a effacé l'avertissement :\n%s", b)
	}
	// remplacement puis retrait
	post(t, s, "/api/site/a", `{"mtime":"`+mtStr(t, p)+`","name":"Alpha","description":"","approach":"","warning":"Travaux jusqu'au 30/06."}`, 200)
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "name: Alpha # le site\nwarning: Travaux jusqu'au 30/06.\n") {
		t.Fatalf("site.yaml :\n%s", b)
	}
	post(t, s, "/api/site/a", `{"mtime":"`+mtStr(t, p)+`","name":"Alpha","description":"","approach":"","warning":""}`, 200)
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "warning") {
		t.Fatalf("clé non retirée :\n%s", b)
	}
	// refus : trop long, deux lignes, contrôle ; conflit de date
	before, _ := os.ReadFile(p)
	for _, w := range []string{strings.Repeat("a", 201), `a\nb`, `a\u0001b`} {
		m := post(t, s, "/api/site/a", `{"mtime":"`+mtStr(t, p)+`","name":"Alpha","description":"","approach":"","warning":"`+w+`"}`, 400)
		if e, _ := m["error"].(string); !strings.Contains(e, "avertissement du site") {
			t.Errorf("erreur peu claire : %q", e)
		}
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("site.yaml modifié malgré les refus")
	}
	post(t, s, "/api/site/a", `{"mtime":"1","name":"Alpha","description":"","approach":"","warning":"x"}`, 409)
	// un topo hérité n'a pas de warning de site
	s2, _ := newTestServer(t)
	var legacy siteJSON
	getJSON(t, s2, "/api/site/t", 200, &legacy)
	if legacy.Warning != "" {
		t.Errorf("site implicite : %q", legacy.Warning)
	}
}

// L'aperçu PDF d'un brouillon reçoit les avertissements saisis sans rien écrire.
func TestPreviewDraftWarnings(t *testing.T) {
	s, dir := warnServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	p := filepath.Join(dir, "sites/a/sectors/01-x.yaml")
	before, _ := os.ReadFile(p)
	sec := `{"mtime":"` + mtStr(t, p) + `","name":"Ultime atome","description":"","warning":"Brouillon secteur.","routes":[` + routePost("1", "Un", `,"warning":"Brouillon voie."`) + `]}`
	body := `{"scope":"sector:a/x","sector":` + sec + `}`
	w := do(s, "POST", "/api/preview", nil, body)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got := rcs[len(rcs)-1].Topo.Site("a").Sector("x")
	if got.Warning != "Brouillon secteur." || got.Routes[0].Warning != "Brouillon voie." {
		t.Errorf("brouillon : %q %q", got.Warning, got.Routes[0].Warning)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("l'aperçu a écrit le secteur")
	}
	rs := `{"scope":"front","site":{"slug":"a","name":"Alpha","warning":"Brouillon site."}}`
	if w := do(s, "POST", "/api/preview", nil, rs); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := rcs[len(rcs)-1].Topo.Site("a").Warning; got != "Brouillon site." {
		t.Errorf("brouillon de site : %q", got)
	}
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"front","site":{"slug":"a","name":"Alpha","warning":"a\nb"}}`); w.Code != 400 {
		t.Errorf("brouillon invalide : %d", w.Code)
	}
	_ = json.Marshal
}
