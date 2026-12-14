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
	if !errors.Is(err, ErrNewerFormat) || !strings.Contains(err.Error(), "format 99") || !strings.Contains(err.Error(), "mettez topo à jour") {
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
		"format: 2\nname: B\n":     ErrNewerFormat,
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
