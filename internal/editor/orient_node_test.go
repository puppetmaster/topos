package editor

import (
	"os/exec"
	"testing"
)

// TestOrientJS exécute testdata/orient_test.js avec node : la lecture des orientations de l'éditeur
// (web/orient.js), sur les mêmes cas que celle du site (render/site/testdata/orient_cases.json).
func TestOrientJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : orientation non vérifiée")
	}
	cmd := exec.Command(node, "testdata/orient_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
