package site

import (
	"os/exec"
	"testing"
)

// TestMeteoJS exécute testdata/meteo_test.js avec node : soleil, séchage du rocher et note des conditions
// (themes/default/web/assets/meteo.js).
func TestMeteoJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : météo non vérifiée")
	}
	if out, err := exec.Command(node, "testdata/meteo_test.js").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
