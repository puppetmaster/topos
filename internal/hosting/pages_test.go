package hosting

import (
	"bytes"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/i18n"
)

func renderHome(t *testing.T, user auth.User, spaces any) string {
	t.Helper()
	return render(t, "home", map[string]any{"Title": "Vos espaces", "Base": "https://croquis.test", "User": user, "Spaces": spaces})
}

func render(t *testing.T, body string, data map[string]any) string {
	t.Helper()
	return renderLang(t, i18n.Default, body, data)
}

// renderLang : la page dans une langue (comme page(), qui la tire de la requête).
func renderLang(t *testing.T, lang, body string, data map[string]any) string {
	t.Helper()
	tpl, err := tpls.Clone()
	if err != nil {
		t.Fatal(err)
	}
	tpl.Funcs(funcs(lang))
	data["Lang"] = lang
	if _, err := tpl.New("body").Parse(`{{template "` + body + `" .}}`); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "layout", data); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Membres : pas de « Retirer » sur le seul propriétaire ; le retrait passe par une confirmation ; la portée d'une
// invitation se choisit dans la liste des topos et des sites.
func TestMembersPage(t *testing.T) {
	owner := auth.Member{User: auth.User{ID: "u1", Name: "Camille"}, Grant: auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}}
	ed := auth.Member{User: auth.User{ID: "u2", Name: "Dominique"}, Grant: auth.Grant{Role: auth.Editor, ScopeKind: auth.ScopeSite, ScopeSlug: "falaise"}}
	data := map[string]any{"Title": "Membres", "Base": "https://croquis.test", "User": owner.User, "Space": "https://club.croquis.test",
		"Manage": true, "Roles": auth.Roles, "Members": []auth.Member{owner, ed}, "Owners": 1,
		"Topos": []scopeTarget{{"guide", "Le guide"}}, "Sites": []scopeTarget{{"falaise", "La falaise"}}}
	page := render(t, "members", data)
	if n := strings.Count(page, "Retirer…"); n != 1 {
		t.Errorf("« Retirer… » %d fois, attendu 1 (pas sur le seul propriétaire)", n)
	}
	for _, want := range []string{"seul propriétaire", `value="topo:guide">Le guide`, `value="site:falaise">La falaise`, `value="workspace:"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page des membres sans %q", want)
		}
	}
	if strings.Contains(page, "Retirer Dominique") {
		t.Error("confirmation affichée sans demande")
	}
	data["Confirm"] = ed
	page = render(t, "members", data)
	for _, want := range []string{"Retirer Dominique de l", `name="confirm" value="1"`, "site « falaise »"} {
		if !strings.Contains(page, want) {
			t.Errorf("confirmation sans %q", want)
		}
	}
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

// En anglais : textes, rôle et portée traduits, langue de la page déclarée.
func TestHomeEnglish(t *testing.T) {
	spaces := []struct {
		Name, URL string
		Grants    []auth.Grant
		Manage    bool
	}{{
		Name: "Club des grimpeurs", URL: "https://club.croquis.test",
		Grants: []auth.Grant{{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}}, Manage: true,
	}}
	page := renderLang(t, "en", "home", map[string]any{"Title": "Your spaces", "Base": "https://croquis.test", "User": auth.User{Name: "Camille"}, "Spaces": spaces})
	for _, want := range []string{`<html lang="en">`, "Open the space", "Manage members", "owner", "the whole space", "Sign out"} {
		if !strings.Contains(page, want) {
			t.Errorf("accueil en anglais sans %q", want)
		}
	}
	for _, fr := range []string{"Ouvrir l’espace", "Gérer les membres", "propriétaire", "Se déconnecter"} {
		if strings.Contains(page, fr) {
			t.Errorf("accueil en anglais avec %q", fr)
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
