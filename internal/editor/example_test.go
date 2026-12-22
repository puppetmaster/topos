package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/recent"
)

// « Explorer l'exemple » : le topo de démonstration est copié une fois dans le dossier des
// topos puis ouvert ; ensuite la copie (et ce qu'on y a changé) est rouverte telle quelle.
func TestLocalSwitcherExample(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Topos") // créé par la copie
	var switched []string
	sw := &LocalSwitcher{Recent: &recent.List{}, Current: func() string { return "" }, RootDir: root,
		Switch: func(d string) (string, error) { switched = append(switched, d); return "/edit", nil }}
	p, err := sw.Places(nil)
	if err != nil || !p.Example || len(p.Items) != 0 {
		t.Fatalf("places : %+v %v", p, err)
	}
	if u, err := sw.Example(t.Context()); err != nil || u != "/edit" {
		t.Fatalf("exemple : %q %v", u, err)
	}
	dir := filepath.Join(root, ExampleDir)
	if len(switched) != 1 || switched[0] != dir || !isWorkspaceDir(dir) {
		t.Fatalf("ouvert : %v", switched)
	}
	for _, f := range []string{"topo.yaml", "intro.md", "sites/demo/site.yaml", "sites/demo/images/pilier-vigie.jpg", "sites/demo/sectors/01-mur-echauffement.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("copie : %v", err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".exemple-*")); len(left) != 0 {
		t.Errorf("dossier temporaire resté : %v", left)
	}
	// la copie apparaît dans l'accueil
	if p, _ := sw.Places(nil); len(p.Items) != 1 || p.Items[0].Name != "Topo de démonstration" {
		t.Errorf("places après : %+v", p.Items)
	}
	// rouverte, jamais recopiée
	mine := filepath.Join(dir, "intro.md")
	if err := os.WriteFile(mine, []byte("à moi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.Example(t.Context()); err != nil || len(switched) != 2 || switched[1] != dir {
		t.Fatalf("rouverte : %v %v", switched, err)
	}
	if b, _ := os.ReadFile(mine); string(b) != "à moi\n" {
		t.Errorf("copie écrasée : %q", b)
	}
	// un dossier « exemple » qui n'est pas un topo : refusé, intact
	root2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root2, ExampleDir), 0o755); err != nil {
		t.Fatal(err)
	}
	sw.RootDir = root2
	if _, err := sw.Example(t.Context()); err == nil || !strings.Contains(err.Error(), "existe déjà") {
		t.Errorf("dossier occupé : %v", err)
	}
	// sans dossier des topos : pas d'exemple
	sw2 := &LocalSwitcher{Recent: &recent.List{}, Current: func() string { return "" }, NoRoot: true}
	if p, _ := sw2.Places(nil); p.Example {
		t.Error("exemple proposé sans dossier où le copier")
	}
	if _, err := sw2.Example(t.Context()); err == nil {
		t.Error("exemple copié sans dossier")
	}
}
