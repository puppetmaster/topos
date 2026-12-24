package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func strp(s string) *string   { return &s }
func f64p(f float64) *float64 { return &f }
func boolp(b bool) *bool      { return &b }

// encode : l'arbre d'un theme.yaml en texte (indentation de 2).
func encodeTheme(t *testing.T, doc *yaml.Node) string {
	t.Helper()
	b, err := EncodeDoc(doc, func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func parseTheme(t *testing.T, src string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	return &doc
}

func TestThemeOverridesHasValues(t *testing.T) {
	if (ThemeOverrides{}).HasValues() {
		t.Error("vide : aucune valeur")
	}
	for _, ov := range []ThemeOverrides{
		{Colors: map[string]*string{"accent": strp("#00ff00")}},
		{Bands: map[string]*ThemeBand{"6": {BG: "#0055d4"}}},
		{Text: map[string]*float64{"badge": f64p(0.8)}},
		{Fonts: map[string]*string{"title": strp("Kalam")}},
		{Belay: map[string]*string{"default": strp("chaine")}},
		{Pitches: map[string]*bool{"labels": boolp(false)}},
		{PDF: map[string]any{"scale": 0.9}},
		{Base: strp("sobre")},
	} {
		if !ov.HasValues() {
			t.Errorf("%+v : valeurs attendues", ov)
		}
	}
	// une valeur nulle (retour au défaut) ne compte pas
	if (ThemeOverrides{Colors: map[string]*string{"accent": nil}}).HasValues() {
		t.Error("valeur nulle comptée")
	}
}

// Toutes les sections : écriture dans un document vide (en-tête gardé), puis retour au défaut (null) qui retire les
// clés et les sections vidées.
func TestApplyThemeOverridesAllSections(t *testing.T) {
	doc := NewThemeDoc("# thème local")
	ApplyThemeOverrides(doc.Content[0], ThemeOverrides{
		Colors:  map[string]*string{"accent": strp("#00ff00")},
		Bands:   map[string]*ThemeBand{"6": {BG: "#0055d4"}, "5": {BG: "#123456", Text: "#fefefe"}},
		Text:    map[string]*float64{"badge": f64p(0.8), "grade": f64p(1)},
		Fonts:   map[string]*string{"title": strp("Kalam")},
		Belay:   map[string]*string{"default": strp("chaine")},
		Routes:  map[string]*string{"layout": strp("grouped")},
		Pitches: map[string]*bool{"labels": boolp(false)},
		PDF:     map[string]any{"scale": 0.9, "titles": "band", "portrait": []string{"cover", "stats"}},
		Base:    strp("sobre"),
	})
	out := encodeTheme(t, doc)
	for _, want := range []string{"# thème local", "base: sobre", "title: Kalam", "default: chaine", "layout: grouped", "labels: false",
		"badge: 0.8", "grade: 1.0", "accent: \"#00ff00\"", "\"6\": \"#0055d4\"", "\"5\": {bg: \"#123456\", text: \"#fefefe\"}",
		"scale: 0.9", "titles: band", "portrait: [cover, stats]"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q :\n%s", want, out)
		}
	}
	// ordre des sections : celui du thème embarqué (base, fonts, text, belay, pitches, pdf, colors)
	keys := []string{"base:", "fonts:", "pdf:", "colors:"}
	for i := 1; i < len(keys); i++ {
		if strings.Index(out, keys[i-1]) > strings.Index(out, keys[i]) {
			t.Errorf("ordre des sections (%s avant %s) :\n%s", keys[i-1], keys[i], out)
		}
	}
	// retour au défaut : toutes les clés à null ; les sections vidées disparaissent
	ApplyThemeOverrides(doc.Content[0], ThemeOverrides{
		Colors: map[string]*string{"accent": nil}, Bands: map[string]*ThemeBand{"6": nil, "5": nil},
		Text: map[string]*float64{"badge": nil, "grade": nil}, Fonts: map[string]*string{"title": nil},
		Belay: map[string]*string{"default": nil}, Routes: map[string]*string{"layout": nil}, Pitches: map[string]*bool{"labels": nil},
		PDF: map[string]any{"scale": nil, "titles": nil, "portrait": nil}, Base: strp(""),
	})
	out = encodeTheme(t, doc)
	for _, gone := range []string{"base", "fonts", "text", "belay", "routes", "pitches", "pdf", "colors", "bands"} {
		if strings.Contains(out, gone+":") {
			t.Errorf("%s: devrait être retiré :\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "# thème local") {
		t.Errorf("en-tête perdu :\n%s", out)
	}
}

// Une valeur déjà équivalente laisse le nœud intact (écriture et commentaire gardés) ; une liste vide s'écrit [] ;
// une couleur de bande seule repasse en forme courte.
func TestApplyThemeOverridesKeepsEquivalent(t *testing.T) {
	doc := parseTheme(t, "text:\n  badge: 0.80 # discret\npdf:\n  scale: 1.0\ncolors:\n  bands:\n    \"6\": {bg: \"#0055d4\", text: \"#ffffff\"}\n")
	ApplyThemeOverrides(doc.Content[0], ThemeOverrides{
		Text:  map[string]*float64{"badge": f64p(0.8)},
		PDF:   map[string]any{"scale": 1.0, "portrait": []string{}},
		Bands: map[string]*ThemeBand{"6": {BG: "#0055d4"}},
	})
	out := encodeTheme(t, doc)
	for _, want := range []string{"badge: 0.80 # discret", "scale: 1.0", "portrait: []", "\"6\": \"#0055d4\""} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q :\n%s", want, out)
		}
	}
	if strings.Contains(out, "text: \"#ffffff\"") {
		t.Errorf("bande : forme courte attendue :\n%s", out)
	}
}

// EditYAMLFile : conflit (date périmée, fichier absent ou date nulle), lien symbolique refusé, contrôle avant écriture,
// résultat identique sans écriture, sinon écriture avec .bak.
func TestEditYAMLFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "theme.yaml")
	if err := os.WriteFile(p, []byte("# mon thème\nname: mien\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, mt, err := ReadFileStable(p)
	if err != nil {
		t.Fatal(err)
	}
	set := func(root *yaml.Node) { ApplyThemeOverrides(root, ThemeOverrides{Base: strp("sobre")}) }
	ok := func([]byte) error { return nil }
	if _, err := EditYAMLFile(p, mt+1, set, ok); !errors.Is(err, ErrConflict) {
		t.Errorf("date périmée : %v", err)
	}
	if _, err := EditYAMLFile(p, 0, set, ok); !errors.Is(err, ErrConflict) {
		t.Errorf("date nulle : %v", err)
	}
	if _, err := EditYAMLFile(filepath.Join(dir, "absent.yaml"), mt, set, ok); !errors.Is(err, ErrConflict) {
		t.Errorf("fichier absent : %v", err)
	}
	if _, err := EditYAMLFile(p, mt, set, func([]byte) error { return errors.New("refusé") }); err == nil {
		t.Error("contrôle ignoré")
	}
	if got := readFile(t, p); got != "# mon thème\nname: mien\n" {
		t.Errorf("écrit malgré le refus :\n%s", got)
	}
	// rien ne change : même date, pas d'écriture
	same, err := EditYAMLFile(p, mt, func(*yaml.Node) {}, ok)
	if err != nil || same != mt {
		t.Errorf("identique : %d (%v), attendu %d", same, err, mt)
	}
	mt2, err := EditYAMLFile(p, mt, set, ok)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, p); !strings.Contains(got, "# mon thème") || !strings.Contains(got, "base: sobre") || mt2 == mt {
		t.Errorf("écriture : %d\n%s", mt2, got)
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Errorf(".bak : %v", err)
	}
	// lien symbolique : refusé
	link := filepath.Join(dir, "lien.yaml")
	if err := os.Symlink(p, link); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	_, lmt, _ := ReadFileStable(link)
	if _, err := EditYAMLFile(link, lmt, set, ok); !errors.Is(err, ErrSymlinkTarget) {
		t.Errorf("lien symbolique : %v", err)
	}
}

// SetTopoTheme : écrit theme:, conflit sur une date périmée, et annule la préparation si l'écriture échoue.
func TestSetTopoTheme(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "topo.yaml")
	if err := os.WriteFile(p, []byte("title: T # titre\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, mt, err := ReadFileStable(p)
	if err != nil {
		t.Fatal(err)
	}
	prepared := 0
	prep := func() (func(), error) { prepared++; return func() { prepared-- }, nil }
	if _, err := SetTopoTheme(dir, "theme", mt+1, prep); !errors.Is(err, ErrConflict) || prepared != 0 {
		t.Errorf("date périmée : %v (préparé %d)", err, prepared)
	}
	if _, err := SetTopoTheme(dir, "theme", 0, prep); !errors.Is(err, ErrConflict) {
		t.Errorf("date nulle : %v", err)
	}
	if _, err := SetTopoTheme(dir, "theme", mt, func() (func(), error) { return nil, errors.New("dossier impossible") }); err == nil {
		t.Error("échec de la préparation ignoré")
	}
	if got := readFile(t, p); strings.Contains(got, "theme:") {
		t.Errorf("écrit malgré l'échec de la préparation :\n%s", got)
	}
	if _, err := SetTopoTheme(dir, "theme", mt, prep); err != nil || prepared != 1 {
		t.Fatalf("écriture : %v (préparé %d)", err, prepared)
	}
	if got := readFile(t, p); !strings.Contains(got, "title: T # titre") || !strings.Contains(got, "theme: theme") {
		t.Errorf("topo.yaml :\n%s", got)
	}
}
