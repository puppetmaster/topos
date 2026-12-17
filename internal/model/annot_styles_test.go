package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveTopoAnnotStyles(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "topo.yaml")
	if err := os.WriteFile(p, []byte("# mon topo\ntitle: T   # titre\ndate: 2025-01\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	list := []AnnotStyle{
		{Name: " Sentier d'accès ", Kind: AnnotPath, Style: StyleBoth, Size: 1.6, Color: "#2E7D32"},
		{Name: "Avertissement", Kind: AnnotText, Color: "#d40000", Font: "Kalam", Weight: "regular", Italic: true, Bg: BgOutline, Align: "left"},
		{Name: "Éboulis", Kind: AnnotZone, Fill: FillTint, Color: "#ef6c00"},
		{Name: "Rappel", Kind: AnnotBelay, Belay: "rappel", Size: 1.4},
	}
	if _, err := SaveTopoAnnotStyles(dir, list, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "# mon topo\ntitle: T # titre\n") ||
		!strings.Contains(string(b), "- {name: Sentier d'accès, kind: path, style: double, size: 1.6, color: '#2e7d32'}") ||
		!strings.Contains(string(b), "- {name: Avertissement, kind: text, color: '#d40000', font: Kalam, weight: regular, italic: true, bg: contour, align: left}") {
		t.Fatalf("écrit :\n%s", b)
	}
	var tp Topo
	if err := strictUnmarshal(b, &tp); err != nil || len(tp.AnnotStyles) != 4 || tp.AnnotStyles[2].Fill != FillTint {
		t.Fatalf("relu : %+v %v", tp.AnnotStyles, err)
	}
	for name, bad := range map[string][]AnnotStyle{
		"nom vide":        {{Name: " ", Kind: AnnotPath}},
		"nom long":        {{Name: strings.Repeat("x", MaxAnnotStyleName+1), Kind: AnnotPath}},
		"en double":       {{Name: "A", Kind: AnnotPath}, {Name: "a", Kind: AnnotText}},
		"type inconnu":    {{Name: "A", Kind: "cercle"}},
		"police au trait": {{Name: "A", Kind: AnnotPath, Font: "Kalam"}},
		"couleur":         {{Name: "A", Kind: AnnotPath, Color: "rouge"}},
		"police":          {{Name: "A", Kind: AnnotText, Font: `x"}`}},
	} {
		if _, err := SaveTopoAnnotStyles(dir, bad, 0); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if _, err := SaveTopoAnnotStyles(dir, nil, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "annot_styles") {
		t.Errorf("clé restée :\n%s", b)
	}
}
