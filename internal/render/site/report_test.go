package site

import (
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Sans `report:`, aucun lien de signalement ; avec, un par voie (message rempli, dans la langue de la page) et un
// dans le pied de chaque page.
func TestSiteReport(t *testing.T) {
	out, _ := renderDir(t, demoTree(t, false))
	for name := range fileList(t, out) {
		if strings.HasSuffix(name, ".html") && strings.Contains(readOut(t, out, name), "mailto:") {
			t.Errorf("%s : lien de signalement sans destination", name)
		}
	}

	dir := demoTree(t, true)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	s := strings.Replace(string(b), "format: 5\n", "format: 9\n", 1) + "\nurl: https://topo.exemple.org/\nreport: topo@exemple.org\n"
	if err := os.WriteFile(yml, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	out, topo := renderDir(t, dir)
	linkRe := regexp.MustCompile(`<a class="route-report" href="([^"]+)"`)
	st := topo.Sites[0]
	sec := st.Sectors[0]
	for _, c := range []struct{ dir, subject, field string }{{"", "Signaler une erreur : ", "Voie : "}, {"en/", "Report an error: ", "Route: "}} {
		for name := range fileList(t, out) {
			if strings.HasSuffix(name, ".html") && !strings.Contains(readOut(t, out, name), `href="mailto:topo@exemple.org?`) {
				t.Errorf("%s : pas de lien de signalement en pied de page", name)
			}
		}
		page := c.dir + "secteurs/" + sec.Slug + ".html"
		if topo.MultiSite() {
			page = c.dir + st.Slug + "/" + sec.Slug + ".html"
		}
		links := linkRe.FindAllStringSubmatch(readOut(t, out, page), -1)
		if len(links) != len(sec.Routes) {
			t.Fatalf("%s : %d liens pour %d voies", page, len(links), len(sec.Routes))
		}
		u, err := url.Parse(html.UnescapeString(links[0][1]))
		if err != nil {
			t.Fatal(err)
		}
		r, q := sec.Routes[0], u.Query()
		if u.Opaque != "topo@exemple.org" || !strings.HasPrefix(q.Get("subject"), c.subject+r.Num+" "+r.Name) {
			t.Errorf("%s : objet %q", page, q.Get("subject"))
		}
		for _, want := range []string{c.field + r.Num + " " + r.Name, "https://topo.exemple.org/" + page + "#voie-"} {
			if !strings.Contains(q.Get("body"), want) {
				t.Errorf("%s : %q absent du message :\n%s", page, want, q.Get("body"))
			}
		}
	}
}
