package model

import "testing"

func TestRouteIDs(t *testing.T) {
	topo := func(a, b []*Route) *Topo {
		return &Topo{Sites: []*Site{{Slug: "x", Sectors: []*Sector{{Slug: "mur", Routes: a}}}, {Slug: "y", Sectors: []*Sector{{Slug: "mur", Routes: b}}}}}
	}
	a := []*Route{{Num: "1", Name: "Dalle"}, {Num: "2", Name: "Projet"}, {Num: "3", Name: "Projet"}, {Num: "4", ID: "vabcd"}}
	b := []*Route{{Num: "1", Name: "Dalle"}, {Num: "2", Name: "Copie", ID: "vabcd"}, {Num: "3", Name: "Faux", ID: "X <b>"}, {Num: "4"}, {Num: "5"}}
	ids := topo(a, b).RouteIDs()
	seen := map[string]bool{}
	for _, r := range append(append([]*Route{}, a...), b...) {
		if id := ids[r]; !ValidRouteID(id) || seen[id] {
			t.Errorf("voie %s %q : identifiant %q invalide ou en double", r.Num, r.Name, id)
		}
		seen[ids[r]] = true
	}
	if ids[a[3]] != "vabcd" {
		t.Errorf("identifiant du fichier non gardé : %q", ids[a[3]])
	}
	// numéro changé, voie ajoutée avant : même identifiant calculé
	a2 := []*Route{{Num: "1", Name: "Neuve"}, {Num: "2", Name: "Dalle"}}
	if got := topo(a2, nil).RouteIDs()[a2[1]]; got != ids[a[0]] {
		t.Errorf("voie renumérotée : %q, attendu %q", got, ids[a[0]])
	}
	// figé dans le fichier, il survit au changement de nom
	a2[1].ID, a2[1].Name = ids[a[0]], "Autre nom"
	if got := topo(a2, nil).RouteIDs()[a2[1]]; got != ids[a[0]] {
		t.Errorf("voie renommée : %q, attendu %q", got, ids[a[0]])
	}
}
