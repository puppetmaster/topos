package model

import (
	"errors"
	"strings"
	"testing"
)

// version_1955: s'écrit avec son format, garde le reste du fichier, et disparaît une fois retirée ; un fichier changé
// entre-temps n'est pas écrasé.
func TestSaveTopoVersion1955(t *testing.T) {
	dir := topoFixture(t, "# en-tête\ntitle: T\nweather: true # gardé\n")
	mt, err := SaveTopoVersion1955(dir, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := readTopo(t, dir)
	for _, want := range []string{"# en-tête", "format: 13", "weather: true # gardé", "version_1955: true"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q absent :\n%s", want, s)
		}
	}
	if _, err := SaveTopoVersion1955(dir, false, mt-1); !errors.Is(err, ErrConflict) {
		t.Errorf("fichier changé : %v", err)
	}
	if _, err := SaveTopoVersion1955(dir, false, mt); err != nil {
		t.Fatal(err)
	}
	if s := readTopo(t, dir); strings.Contains(s, "version_1955") || !strings.Contains(s, "weather: true # gardé") {
		t.Errorf("clé retirée :\n%s", s)
	}
}
