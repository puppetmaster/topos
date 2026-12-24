package model

import (
	"bytes"
	"image/jpeg"
	"path/filepath"
	"strings"
	"testing"
)

// Le topo d'exemple (init) et le secteur d'exemple (new-sector) passent check tel quel :
// la photo qu'ils citent est écrite avec eux.
func TestExampleTopoPassesCheck(t *testing.T) {
	if _, err := jpeg.DecodeConfig(bytes.NewReader(PlaceholderPhoto())); err != nil {
		t.Fatalf("photo d'attente illisible : %v", err)
	}
	dir := filepath.Join(t.TempDir(), "mon-topo")
	slug, err := CreateTopo(dir, "Mon topo", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateSectorIn(filepath.Join(dir, SitesDir, slug), "Deuxième", true); err != nil {
		t.Fatal(err)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := issues(tp); strings.Contains(got, "erreur") || strings.Contains(got, "error") {
		t.Errorf("check :\n%s", got)
	}
}
