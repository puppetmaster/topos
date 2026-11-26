package editor

import (
	"os/exec"
	"testing"
)

// TestPtsJS exécute testdata/pts_test.js avec node : la réindexation d'un tracé prolongé par le pied
// (web/pts.js : belays, nodes, name_at) et le choix du bout prolongé par un clic.
func TestPtsJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : prolongement par le pied non vérifié")
	}
	cmd := exec.Command(node, "testdata/pts_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
