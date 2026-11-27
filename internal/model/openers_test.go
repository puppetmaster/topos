package model

import (
	"strings"
	"testing"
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
