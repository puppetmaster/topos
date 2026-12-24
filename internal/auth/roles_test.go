package auth

import (
	"strings"
	"testing"
)

func TestAllow(t *testing.T) {
	ws := func(r Role) Grant { return Grant{Role: r, ScopeKind: ScopeWorkspace} }
	topo := func(r Role, s string) Grant { return Grant{Role: r, ScopeKind: ScopeTopo, ScopeSlug: s} }
	site := func(r Role, s string) Grant { return Grant{Role: r, ScopeKind: ScopeSite, ScopeSlug: s} }
	cases := []struct {
		name   string
		grants []Grant
		a      Access
		want   bool
	}{
		{"aucun rôle : rien", nil, Access{Action: Read}, false},
		{"lecteur lit", []Grant{ws(Viewer)}, Access{Action: Read}, true},
		{"lecteur n'écrit pas", []Grant{ws(Viewer)}, Access{Action: Edit, Site: "a"}, false},
		{"éditeur écrit partout", []Grant{ws(Editor)}, Access{Action: Edit, Site: "a"}, true},
		{"éditeur ne gère pas la structure", []Grant{ws(Editor)}, Access{Action: Manage}, false},
		{"admin gère", []Grant{ws(Admin)}, Access{Action: Manage}, true},
		{"admin gère les membres", []Grant{ws(Admin)}, Access{Action: Members}, true},
		{"éditeur d'un site : ce site", []Grant{site(Editor, "vigie")}, Access{Action: Edit, Site: "vigie"}, true},
		{"éditeur d'un site : pas un autre", []Grant{site(Editor, "vigie")}, Access{Action: Edit, Site: "mur"}, false},
		{"éditeur d'un site : lit tout", []Grant{site(Editor, "vigie")}, Access{Action: Read}, true},
		{"éditeur d'un site : pas le topo", []Grant{site(Editor, "vigie")}, Access{Action: Edit, Topo: "t1"}, false},
		{"éditeur d'un topo : ce topo", []Grant{topo(Editor, "t1")}, Access{Action: Edit, Topo: "t1", Site: "x"}, true},
		{"éditeur d'un topo : pas un autre", []Grant{topo(Editor, "t1")}, Access{Action: Edit, Topo: "t2"}, false},
		{"lecteur d'un site n'écrit pas ce site", []Grant{site(Viewer, "vigie")}, Access{Action: Edit, Site: "vigie"}, false},
		{"éditeur d'un topo : pas un site partagé", []Grant{topo(Editor, "t1")}, Access{Action: Edit, Topo: "t1", Site: "x", Shared: true}, false},
		{"éditeur d'un site : un site partagé", []Grant{site(Editor, "x")}, Access{Action: Edit, Topo: "t1", Site: "x", Shared: true}, true},
		{"éditeur de l'espace : un site partagé", []Grant{ws(Editor)}, Access{Action: Edit, Topo: "t1", Site: "x", Shared: true}, true},
		{"portée restreinte ne gère pas", []Grant{topo(Editor, "t1")}, Access{Action: Manage, Topo: "t1"}, false},
	}
	for _, c := range cases {
		if got := Allow(false, c.grants, c.a); got != c.want {
			t.Errorf("%s : %v", c.name, got)
		}
	}
	if !Allow(true, nil, Access{Action: Members}) {
		t.Error("administrateur du service refusé")
	}
	if CanGrant(false, []Grant{ws(Admin)}, Owner) || !CanGrant(false, []Grant{ws(Admin)}, Admin) || !CanGrant(false, []Grant{ws(Owner)}, Owner) {
		t.Error("CanGrant")
	}
	if CanGrant(false, []Grant{topo(Editor, "t1")}, Viewer) {
		t.Error("un rôle restreint ne nomme personne")
	}
}

func TestPassword(t *testing.T) {
	if _, err := HashPassword("court"); err == nil {
		t.Error("mot de passe court accepté")
	}
	if _, err := HashPassword(strings.Repeat("x", MaxPassword+1)); err == nil {
		t.Error("mot de passe trop long accepté")
	}
	h, err := HashPassword("cheval-correct-agrafe")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := CheckPassword(h, "cheval-correct-agrafe"); !ok || err != nil {
		t.Errorf("bon mot de passe refusé : %v", err)
	}
	if ok, _ := CheckPassword(h, "cheval-correct-agrafE"); ok {
		t.Error("mauvais mot de passe accepté")
	}
	h2, _ := HashPassword("cheval-correct-agrafe")
	if h == h2 {
		t.Error("même empreinte deux fois (sel absent)")
	}
	for _, bad := range []string{"", "$argon2id$v=19$m=1,t=1$x$y", "$bcrypt$x", "$argon2id$v=19$m=99999999,t=1,p=1$AAAA$AAAA"} {
		if _, err := CheckPassword(bad, "x"); err == nil {
			t.Errorf("empreinte %q acceptée", bad)
		}
	}
}
