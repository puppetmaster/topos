package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Version du format : absente = 1, plus récente = refus clair (avant la lecture stricte,
// qui buterait sur les clés inconnues), valeur impossible = erreur.
func TestFormatVersion(t *testing.T) {
	sector := "name: S\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"
	load := func(topoYAML string) error {
		dir := t.TempDir()
		for p, c := range map[string]string{"topo.yaml": topoYAML, "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-s.yaml": sector} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, err := Load(dir)
		return err
	}
	for _, ok := range []string{"title: T\n", FormatLine() + "title: T\n"} {
		if err := load(ok); err != nil {
			t.Errorf("%q : %v", ok, err)
		}
	}
	// format futur avec une clé que ce topo ne connaît pas : le format est signalé, pas la clé
	err := load("format: 99\ntitle: T\ncle_future: oui\n")
	if !errors.Is(err, ErrNewerFormat) || !strings.Contains(err.Error(), "format 99") || !strings.Contains(err.Error(), "mettez croquis à jour") {
		t.Errorf("format plus récent : %v", err)
	}
	for _, bad := range []string{"format: 0\ntitle: T\n", "format: deux\ntitle: T\n", "format: [1]\ntitle: T\n"} {
		if err := load(bad); err == nil || errors.Is(err, ErrNewerFormat) {
			t.Errorf("%q : %v", bad, err)
		}
	}
}

func TestFormatLibrary(t *testing.T) {
	for data, want := range map[string]error{
		"name: B\n":                nil,
		FormatLine() + "name: B\n": nil,
		"format: 1\nname: B\n":     nil,
		"format: 3\nname: B\n":     nil,
		"format: 4\nname: B\n":     nil,
		"format: 5\nname: B\n":     nil,
		"format: 6\nname: B\n":     nil,
		"format: 7\nname: B\n":     nil,
		"format: 8\nname: B\n":     nil,
		"format: 9\nname: B\n":     nil,
		"format: 10\nname: B\n":    nil,
		"format: 11\nname: B\n":    nil,
		"format: 13\nname: B\n":    nil,
		"format: 14\nname: B\n":    nil,
		"format: 15\nname: B\n":    ErrNewerFormat,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, LibraryFile), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := OpenLibrary(dir)
		if want == nil && err != nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%q : %v", data, err)
		}
	}
	// une bibliothèque créée par topo porte le format
	if !strings.HasPrefix(TopoTemplate("T", []string{"a"}), FormatLine()) {
		t.Error("gabarit de topo sans format")
	}
}

// Une couverture composée fait passer le fichier racine au format 2 (en tête, sans jamais l'abaisser) ;
// une couverture retirée ne le fait pas redescendre.
func TestCoverDesignRaisesFormat(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "# mon topo\ntitle: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	d := &CoverDesign{Texts: []CoverText{{Text: "T", X: 0.5, Y: 0.5, Size: 10}}}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true}, 0); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(dir, "topo.yaml")); strings.Contains(b, "format") {
		t.Errorf("sans couverture composée : format écrit\n%s", b)
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: d}, 0); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(dir, "topo.yaml")); !strings.HasPrefix(b, "# mon topo\nformat: 2\ntitle: T\n") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: &CoverDesign{}}, 0); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(dir, "topo.yaml")); !strings.Contains(b, "format: 2") {
		t.Errorf("format abaissé :\n%s", b)
	}
	// fichier racine à part (site d'une bibliothèque : library.yaml)
	lib := filepath.Join(t.TempDir(), LibraryFile)
	if err := os.WriteFile(lib, []byte("format: 1 # version\nname: B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if mt, err := RaiseFormatFile(lib, FormatCoverDesign); err != nil || mt == 0 {
		t.Fatalf("library.yaml : %d %v", mt, err)
	}
	if b := read(t, lib); b != "format: 2 # version\nname: B\n" {
		t.Errorf("library.yaml :\n%s", b)
	}
	if mt, err := RaiseFormatFile(lib, FormatCoverDesign); err != nil || mt != 0 {
		t.Errorf("déjà au format : %d %v", mt, err)
	}
	if err := os.WriteFile(lib, []byte("format: 9\nname: B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RaiseFormatFile(lib, FormatCoverDesign); err != nil || read(t, lib) != "format: 9\nname: B\n" {
		t.Errorf("format plus récent touché : %v", err)
	}
}
