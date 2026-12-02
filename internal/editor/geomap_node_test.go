package editor

import (
	"os/exec"
	"testing"
)

// TestGeoMapJS exécute testdata/geomap_test.js avec node : la projection des tuiles OpenStreetMap de la carte
// « Choisir sur la carte… » (web/geomap.js).
func TestGeoMapJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : carte non vérifiée")
	}
	cmd := exec.Command(node, "testdata/geomap_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
