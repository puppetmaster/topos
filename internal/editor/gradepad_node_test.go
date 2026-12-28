package editor

import (
	"encoding/json"
	"os/exec"
	"slices"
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
		for _, s := range map[string][]string{"french": {"6a", "6a+", "6a/b", "6b+/c", "6c/7a", "7a/+"}, "font": {"7A/B", "6C+/7A"}, "uiaa": {"6+/7-"}, "yds": {"5.10a/b", "5.10d/5.11a"}}[name] {
			if !slices.Contains(pads[name], s) {
				t.Errorf("%s : le pavé ne sait pas composer %q", name, s)
			}
		}
		for _, s := range pads[name] {
			if g, ok := sys.Parse(s); !ok || g.IsUnknown() {
				t.Errorf("%s : le pavé compose %q, refusée", name, s)
			}
		}
	}
}
