package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Un gabarit local ancien ne doit pas faire disparaître une interdiction en silence.
func TestCheckWarningTemplates(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "th", "typst"), 0o755); err != nil {
		t.Fatal(err)
	}
	for f, c := range map[string]string{"theme.yaml": "name: th\n", "typst/topo.typ": "ancien gabarit"} {
		if err := os.WriteFile(filepath.Join(dir, "th", f), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, err := theme.Load(dir, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	def, err := theme.Load(dir, "default", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = def.Close() }()
	for _, c := range []struct {
		name, warning string
		th            *theme.Theme
		want          int
	}{
		{"ancien gabarit, interdiction", "Interdit.", old, 1},
		{"ancien gabarit, rien à afficher", "", old, 0},
		{"thème par défaut", "Interdit.", def, 0},
	} {
		var log []string
		rc := &Context{Theme: c.th, Topo: &model.Topo{Sites: []*model.Site{{Warning: c.warning}}},
			Logf: func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }}
		CheckWarningTemplates(rc, "typst/topo.typ", "web/sector.html.tmpl")
		if len(log) != c.want || (c.want > 0 && !strings.Contains(log[0], "typst/topo.typ")) {
			t.Errorf("%s : %q", c.name, log)
		}
	}
}
