package theme

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContrast(t *testing.T) {
	if c := Contrast("#ffffff", "#000000"); math.Abs(c-21) > 0.01 {
		t.Errorf("blanc/noir = %v", c)
	}
	if c := Contrast("#ffffff", "#ffffff"); math.Abs(c-1) > 1e-9 {
		t.Errorf("blanc/blanc = %v", c)
	}
	if a, b := Contrast("#ffffff", "#b3001b"), Contrast("#b3001b", "#ffffff"); a != b || a < 7 {
		t.Errorf("rouge par défaut : %v %v", a, b)
	}
}

func TestDefaultWarningColor(t *testing.T) {
	th, err := Load(t.TempDir(), "default", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	if th.WarningColor() != DefaultWarning || th.Colors.Warning != DefaultWarning {
		t.Errorf("couleur par défaut : %q / %q", th.WarningColor(), th.Colors.Warning)
	}
	if Contrast("#ffffff", th.WarningColor()) < WarningMinContrast {
		t.Error("le rouge par défaut ne passe pas WCAG AA")
	}
}

func loadLocal(t *testing.T, themeYAML string) (*Theme, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "th"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "th", "theme.yaml"), []byte(themeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(dir, "th", false)
}

func TestLocalThemeWarning(t *testing.T) {
	// thème local ancien (sans colors.warning) : repli sur la couleur par défaut, sans erreur
	th, err := loadLocal(t, "belay:\n  default: chaine\n")
	if err != nil {
		t.Fatal(err)
	}
	if th.WarningColor() != DefaultWarning {
		t.Errorf("repli : %q", th.WarningColor())
	}
	_ = th.Close()
	// couleur personnalisée contrastée : acceptée (et normalisée)
	th, err = loadLocal(t, "colors:\n  warning: \"#8B0000\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if th.WarningColor() != "#8b0000" {
		t.Errorf("couleur : %q", th.WarningColor())
	}
	_ = th.Close()
	// trop claire pour du texte blanc, invalide ou transparente : refusée
	for _, bad := range []string{"#ffcc00", "#ff6600", "rouge", "#b3001b80"} {
		if th, err := loadLocal(t, "colors:\n  warning: \""+bad+"\"\n"); err == nil {
			_ = th.Close()
			t.Errorf("%s accepté", bad)
		} else if !strings.Contains(err.Error(), "warning") {
			t.Errorf("%s : erreur peu claire : %v", bad, err)
		}
	}
}
