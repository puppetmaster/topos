package editor

import (
	"os/exec"
	"testing"
)

// TestChoiceZoomJS exécute testdata/choice_zoom_test.js avec node : le calcul de la zone imprimée du gros plan
// (web/choice-zoom.js), même formules que le gabarit du PDF.
func TestChoiceZoomJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : zone imprimée non vérifiée")
	}
	cmd := exec.Command(node, "testdata/choice_zoom_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
