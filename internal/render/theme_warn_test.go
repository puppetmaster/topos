package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/theme"
)

// Un thème local (du code : gabarits, JavaScript, Typst) est signalé à la génération, une fois par dossier ;
// le thème embarqué ne l'est pas.
func TestWarnUserTheme(t *testing.T) {
	var logs []string
	logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }

	def, err := theme.Load(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	WarnUserTheme(&Context{Theme: def, Logf: logf})
	if len(logs) != 0 {
		t.Errorf("thème embarqué signalé : %v", logs)
	}

	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "montheme"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "montheme", "theme.yaml"), []byte("name: Mon thème\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(base, "montheme", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	if th.Dir() == "" {
		t.Fatal("Dir vide pour un thème local")
	}
	rc := &Context{Theme: th, Logf: logf}
	// theme.yaml seul (couleurs, polices) : pas de code, rien à signaler
	WarnUserTheme(rc)
	if len(logs) != 0 {
		t.Errorf("thème sans code signalé : %v", logs)
	}
	if err := os.MkdirAll(filepath.Join(base, "montheme", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "montheme", "web", "sector.html.tmpl"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	WarnUserTheme(rc)
	WarnUserTheme(rc) // une seule fois
	if len(logs) != 1 || !strings.Contains(logs[0], "montheme") || !strings.Contains(logs[0], "confiance") {
		t.Errorf("avertissement attendu une fois : %v", logs)
	}
}
