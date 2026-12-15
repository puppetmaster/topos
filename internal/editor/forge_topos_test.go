package editor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/forge"
)

// Projets topo d'un compte (faux Forgejo) : un topo et son site, une bibliothèque et les
// sites de ses topos ; le dépôt du site, un dépôt vide et un dépôt sans topo ne sont pas des
// projets ; un dépôt illisible est compté à part.
func TestScanTopoProjects(t *testing.T) {
	var base string
	type fileBody string // contenu, BASE remplacé par l'adresse du serveur à l'envoi
	file := func(s string) fileBody { return fileBody(s) }
	dir := func(es ...string) []map[string]string {
		out := []map[string]string{}
		for _, e := range es {
			n, typ, _ := strings.Cut(e, ":")
			out = append(out, map[string]string{"name": n, "type": typ})
		}
		return out
	}
	contents := map[string]any{
		"alice/falaise-donnees":             dir("topo.yaml:file", "sectors:dir"),
		"alice/falaise-donnees/topo.yaml":   file("title: Falaise d'Été\npublish:\n  git: " + "BASE/alice/falaise.git\n"),
		"alice/biblio":                      dir("library.yaml:file", "sites:dir", "topos:dir"),
		"alice/biblio/library.yaml":         file("name: Topos de Côte-d'Or\n"),
		"alice/biblio/topos":                dir("nord:dir", "sud:dir", "LISEZMOI.md:file"),
		"alice/biblio/topos/nord/topo.yaml": file("title: Nord\npublish:\n  git: BASE/alice/nord.git\n"),
		"alice/biblio/topos/sud/topo.yaml":  file("title: Sud\n"),
		"alice/falaise":                     dir("index.html:file", "assets:dir"),
		"alice/notes":                       dir("README.md:file"),
		"alice/mauvais-yaml":                dir("topo.yaml:file"),
		"alice/mauvais-yaml/topo.yaml":      file("title: [ouvert\n"),
		"alice/hors-hebergeur":              dir("topo.yaml:file"),
		"alice/hors-hebergeur/topo.yaml":    file("title: Ailleurs\npublish:\n  git: git@github.com:alice/ailleurs.git\n"),
		"alice/piege":                       dir("topo.yaml:file"),
		"alice/piege/topo.yaml":             file("title: Piège\npublish:\n  git: https://jeton:secret@exemple.org/x.git\n"),
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v1/repos/")
		p = strings.Replace(p, "/contents", "", 1)
		switch {
		case r.Header.Get("Authorization") != "token jeton":
			w.WriteHeader(401)
		case strings.HasPrefix(p, "alice/casse"):
			w.WriteHeader(500)
		case contents[p] != nil:
			v := contents[p]
			if fb, ok := v.(fileBody); ok {
				v = map[string]any{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(string(fb), "BASE", base)))}
			}
			b, _ := json.Marshal(v)
			_, _ = w.Write(b)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	base = srv.URL
	f := forge.NewForgejo(srv.URL, srv.Client())
	var repos []forge.Repo
	for _, n := range []string{"falaise-donnees", "biblio", "falaise", "vide", "notes", "casse", "mauvais-yaml", "hors-hebergeur", "piege"} {
		repos = append(repos, forge.Repo{Owner: "alice", Name: n, Private: n == "biblio", CanPush: true})
	}
	got, skipped := scanTopoProjects(context.Background(), f, "jeton", repos)
	if skipped != 1 {
		t.Errorf("illisibles : %d", skipped)
	}
	byRepo := map[string]topoProject{}
	var order []string
	for _, p := range got {
		byRepo[p.Repo] = p
		order = append(order, p.Repo)
	}
	if strings.Join(order, " ") != "alice/falaise-donnees alice/biblio alice/mauvais-yaml alice/hors-hebergeur alice/piege" {
		t.Fatalf("projets : %v", order)
	}
	if p := byRepo["alice/falaise-donnees"]; p.Kind != "topo" || p.Title != "Falaise d'Été" || len(p.Sites) != 1 || p.Sites[0].Repo != "alice/falaise" || p.Sites[0].Other {
		t.Errorf("topo : %+v", p)
	}
	if p := byRepo["alice/biblio"]; p.Kind != "library" || p.Title != "Topos de Côte-d'Or" || !p.Private || len(p.Sites) != 1 || p.Sites[0].Topo != "Nord" || p.Sites[0].Repo != "alice/nord" {
		t.Errorf("bibliothèque : %+v", p)
	}
	if p := byRepo["alice/mauvais-yaml"]; p.Title != "mauvais-yaml" || len(p.Sites) != 0 {
		t.Errorf("yaml illisible : %+v", p)
	}
	if p := byRepo["alice/hors-hebergeur"]; len(p.Sites) != 1 || !p.Sites[0].Other || p.Sites[0].URL != "" {
		t.Errorf("site ailleurs : %+v", p)
	}
	if p := byRepo["alice/piege"]; len(p.Sites) != 0 {
		t.Errorf("adresse avec jeton gardée : %+v", p)
	}
}
