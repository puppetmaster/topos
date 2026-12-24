package theme

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Disposition de la liste des voies : classic par défaut, celle de chaque variante embarquée, valeur
// inconnue refusée (thème et surcharge de l'éditeur).
func TestRouteLayout(t *testing.T) {
	for name, want := range map[string]string{"default": "classic", "sobre": "classic", "compact": "table",
		"contraste": "bands", "montagne": "grouped", "vintage": "guide"} {
		th, err := Load(t.TempDir(), name, false)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if got := th.RouteLayout(); got != want {
			t.Errorf("%s : %q, attendu %q", name, got, want)
		}
		_ = th.Close()
	}
	if _, err := FromYAML([]byte("routes:\n  layout: zigzag\n")); err == nil || !strings.Contains(err.Error(), "routes.layout") {
		t.Errorf("disposition inconnue acceptée : %v", err)
	}
	if th, err := FromYAML([]byte("routes:\n  layout: guide\n")); err != nil || th.RouteLayout() != "guide" {
		t.Errorf("guide : %v", err)
	}
	dir := t.TempDir()
	bad := "zigzag"
	if _, err := Draft(dir, "default", false, model.ThemeOverrides{Routes: map[string]*string{"layout": &bad}}); err == nil {
		t.Error("surcharge inconnue acceptée")
	}
	good := "infographic"
	th, err := Draft(dir, "default", false, model.ThemeOverrides{Routes: map[string]*string{"layout": &good}})
	if err != nil || th.RouteLayout() != "infographic" {
		t.Fatalf("surcharge : %v", err)
	}
	_ = th.Close()
}
