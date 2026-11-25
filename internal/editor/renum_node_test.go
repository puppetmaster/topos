package editor

import (
	"os/exec"
	"testing"
)

// TestRenumJS exécute testdata/renum_test.js avec node : les fonctions pures de renumérotation
// des voies (web/renum.js) sur des cas réels (secteurs « Dernier cri », « Les enfants rois », « Trou du Duc »).
func TestRenumJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : renumérotation des voies non vérifiée")
	}
	cmd := exec.Command(node, "testdata/renum_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
