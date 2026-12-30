package theme

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Disposition de la liste des voies et traits du style : classic et pastilles carrées par défaut, ceux de
// chaque variante embarquée ; valeur inconnue refusée (thème et surcharge de l'éditeur).
func TestRouteLayout(t *testing.T) {
	for name, want := range map[string][3]string{"default": {"classic", "square", "plain"}, "sobre": {"classic", "square", ""},
		"compact": {"classic", "square", ""}, "balisage": {"trail", "blaze", "trail"}, "relief": {"legend", "ring", "map"},
		"affiche": {"poster", "disc", "poster"}, "schema": {"typed", "ring", "frame"}} {
		th, err := Load(t.TempDir(), name, false)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if th.RouteLayout() != want[0] || th.BadgeShape() != want[1] || (want[2] != "" && th.PDF.Titles != want[2]) {
			t.Errorf("%s : %s %s %s, attendu %v", name, th.RouteLayout(), th.BadgeShape(), th.PDF.Titles, want)
		}
		_ = th.Close()
	}
	th, err := Load(t.TempDir(), "affiche", false)
	if err != nil || len(th.Look.Duotone) != 2 {
		t.Fatalf("affiche : deux tons %v (%v)", th.Look.Duotone, err)
	}
	for _, bad := range []string{"routes:\n  layout: zigzag\n", "look:\n  badge: star\n", "look:\n  pattern: zebra\n",
		"look:\n  duotone: [\"#000000\"]\n", "look:\n  duotone: [\"#000000\", noir]\n"} {
		if _, err := FromYAML([]byte(bad)); err == nil {
			t.Errorf("accepté : %q", bad)
		}
	}
	if _, err := FromYAML([]byte("routes:\n  layout: zigzag\n")); err == nil || !strings.Contains(err.Error(), "routes.layout") {
		t.Errorf("message : %v", err)
	}
	if th, err := FromYAML([]byte("look:\n  duotone: [\"#1B2F4A\", \"#fff\"]\n")); err != nil || th.Look.Duotone[0] != "#1b2f4a" {
		t.Errorf("deux tons normalisés : %v %v", th, err)
	}
	dir := t.TempDir()
	bad := "zigzag"
	if _, err := Draft(dir, "default", false, model.ThemeOverrides{Routes: map[string]*string{"layout": &bad}}); err == nil {
		t.Error("surcharge inconnue acceptée")
	}
	good := "legend"
	th, err = Draft(dir, "default", false, model.ThemeOverrides{Routes: map[string]*string{"layout": &good}})
	if err != nil || th.RouteLayout() != "legend" {
		t.Fatalf("surcharge : %v", err)
	}
	_ = th.Close()
}

// Variantes pour l'éditeur : styles sobres d'abord, puis les nouveaux ; de quoi dessiner leur vignette.
func TestVariantsOrderAndLook(t *testing.T) {
	var names []string
	for _, v := range Variants() {
		names = append(names, v.Name)
		if len(v.Look.Bands) != 6 || v.Look.Accent == "" || v.Look.Background == "" || v.Look.Layout == "" || v.Look.BadgeShape == "" {
			t.Errorf("%s : vignette incomplète %+v", v.Name, v.Look)
		}
	}
	if got := strings.Join(names, " "); got != "default sobre compact balisage relief affiche schema" {
		t.Errorf("ordre : %q", got)
	}
	for _, v := range Variants() {
		if v.Name == "affiche" && (!v.Look.Duotone || v.Look.Layout != "poster" || v.Look.Titles != "poster") {
			t.Errorf("affiche : %+v", v.Look)
		}
		if v.Name == "relief" && v.Look.Pattern != "contours" {
			t.Errorf("relief : %+v", v.Look)
		}
	}
}
