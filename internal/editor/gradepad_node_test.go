package editor

import (
	"encoding/json"
	"os/exec"
	"testing"

	"github.com/puppetmaster/topos/internal/grade"
)

// TestGradePads : toute cotation que compose le pavé tactile (GRADE_PADS, web/sector-list.js) est lue par le serveur.
func TestGradePads(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : pavé de cotation non vérifié")
	}
	out, err := exec.Command(node, "testdata/gradepads.js").Output()
	if err != nil {
		t.Fatal(err)
	}
	var pads map[string][]string
	if err := json.Unmarshal(out, &pads); err != nil {
		t.Fatal(err)
	}
	for _, name := range grade.Names() {
		sys, _ := grade.Get(name)
		if len(pads[name]) < 20 {
			t.Errorf("%s : pavé absent ou trop court (%v)", name, pads[name])
		}
		for _, s := range pads[name] {
			if g, ok := sys.Parse(s); !ok || g.IsUnknown() {
				t.Errorf("%s : le pavé compose %q, refusée", name, s)
			}
		}
	}
}
