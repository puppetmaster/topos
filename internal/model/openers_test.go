package model

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/grade"
)

func TestConsolidateNames(t *testing.T) {
	got := ConsolidateNames(map[string]int{
		"Jean-Yves Salin": 419, "Jean-Yves Salin (août 2022)": 3, "Jean-Yves Salin(mars 2024)": 1,
		"Gilles Deschamps": 94, "Gilles Déschamps": 8,
		"J.B.Cappicot": 12, "J.B. Cappicot": 8, "JB Capicot": 1,
		"René Hopf": 139, "Réné Hopf": 1, "René Hopf (la suite)": 1,
		"Patrick Courtois": 12, "P. Courtois": 1,
		"Youri Guiot": 2, "Youri": 2,
		"Philippe Caseiro": 1, "Philippe Martin": 6, "Phi": 3, // « Phi » : ambigu, gardé
		"Luc Pillet": 56, "Luc Martin": 1, "Max": 2, "Maxime Darbot": 1,
	})
	want := "Jean-Yves Salin|René Hopf|Gilles Deschamps|Luc Pillet|J.B.Cappicot|Patrick Courtois|Philippe Martin|Youri Guiot|Phi|Max|Luc Martin|Maxime Darbot|Philippe Caseiro"
	if strings.Join(got, "|") != want {
		t.Errorf("obtenu\n%s\nattendu\n%s", strings.Join(got, "|"), want)
	}
}

func TestOpenerStats(t *testing.T) {
	sys, err := grade.Get("")
	if err != nil {
		t.Fatal(err)
	}
	rt := func(g string, who ...string) *Route {
		p, _ := sys.Parse(g)
		return &Route{Grade: g, Parsed: p, Openers: who}
	}
	topo := &Topo{System: sys, Sites: []*Site{{Sectors: []*Sector{
		{Routes: []*Route{rt("7a+", "Jean Dupont"), rt("5b", "J. Dupont", "Jean Dupont (2022)"), rt("?", "Jean Dupont", "Anne Roux")}},
		{Routes: []*Route{rt("4c", "Jean Dupond")}},
		{Routes: []*Route{{Status: "project", Openers: []string{"Anne Roux", "Paul Seul"}, Parsed: rt("9a").Parsed}}}, // projets : non comptés
	}}}}
	got := topo.OpenerStats()
	if len(got) != 2 || got[0].Name != "Jean Dupont" || got[1].Name != "Anne Roux" {
		t.Fatalf("ouvreurs : %+v", got)
	}
	// une voie signée deux fois de la même personne ne compte qu'une fois
	if j := got[0]; j.Routes != 4 || j.Sectors != 2 || j.Easiest != "4c" || j.Hardest != "7a+" {
		t.Errorf("Jean Dupont : %+v", j)
	}
	if a := got[1]; a.Routes != 1 || a.Sectors != 1 || a.Easiest != "" || a.Hardest != "" {
		t.Errorf("Anne Roux : %+v", a)
	}
	n := 0
	for _, b := range got[0].Bands {
		n += b.Count
	}
	if n != 4 {
		t.Errorf("répartition : %+v", got[0].Bands)
	}
}
