package hosting

import (
	"bytes"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/auth"
)

func renderHome(t *testing.T, user auth.User, spaces any) string {
	t.Helper()
	tpl, err := tpls.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tpl.New("body").Parse(`{{template "home" .}}`); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = tpl.ExecuteTemplate(&out, "layout", map[string]any{
		"Title": "Vos espaces", "Base": "https://croquis.test", "User": user, "Spaces": spaces,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestHomeWorkspaceCards(t *testing.T) {
	spaces := []struct {
		Name, URL string
		Grants    []auth.Grant
		Manage    bool
	}{{
		Name: "Club des grimpeurs", URL: "https://club.croquis.test",
		Grants: []auth.Grant{{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}}, Manage: true,
	}}
	page := renderHome(t, auth.User{Name: "Camille"}, spaces)
	for _, want := range []string{
		`class="workspace-grid"`, "Club des grimpeurs", "propriétaire", "tout l&#39;espace",
		"Ouvrir l’espace", "Gérer les membres",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("accueil des espaces sans %q", want)
		}
	}
}

func TestHomeWithoutWorkspace(t *testing.T) {
	page := renderHome(t, auth.User{Name: "Admin", ServiceAdmin: true}, []struct {
		Name, URL string
		Grants    []auth.Grant
		Manage    bool
	}{})
	for _, want := range []string{
		"Aucun espace pour le moment", "Demandez à un membre",
		"Créer un espace", `href="https://croquis.test/admin"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("état sans espace sans %q", want)
		}
	}
}

// Site publié sur l'hôte de base (même origine que les comptes) : bac à sable sans
// allow-same-origin ; sur l'hôte des sites ou un domaine propre : pas de bac à sable.
func TestSiteCSPSandbox(t *testing.T) {
	h := &Host{base: &url.URL{Scheme: "https", Host: "topos.test"}}
	r := httptest.NewRequest("GET", "https://topos.test/club/topo/", nil)
	csp := h.siteCSP(r)
	if !strings.Contains(csp, "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox") || strings.Contains(csp, "allow-same-origin") {
		t.Errorf("hôte de base : %q", csp)
	}
	for _, host := range []string{"sites.topos.test", "escalade.example"} {
		r.Host = host
		if csp := h.siteCSP(r); strings.Contains(csp, "sandbox") || h.sandboxed(r) {
			t.Errorf("%s : %q", host, csp)
		}
	}
}
