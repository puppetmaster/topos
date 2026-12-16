package fonts

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// Noms de famille tels que Typst les lit (suffixes de style retirés).
func TestTypstFamily(t *testing.T) {
	for in, want := range map[string]string{
		"Kalam":                           "Kalam",
		"Open Sans Semibold":              "Open Sans",
		"Noto Sans Sora Sompeng SemiBold": "Noto Sans Sora Sompeng",
		"Linux Libertine O":               "Linux Libertine O",
		"Roboto Condensed Light Italic":   "Roboto",
		"Source Sans Pro ExtraLight":      "Source Sans Pro",
		"DejaVu Sans Mono Bold Oblique":   "DejaVu Sans Mono",
		"Abril Fatface":                   "Abril Fatface",
		".SF NS Display":                  "SF NS Display",
		"Semi":                            "Semi",
	} {
		if got := TypstFamily(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}

// Polices du thème par défaut : familles, graisses et styles lus dans les fichiers.
func TestFromFSThemeFonts(t *testing.T) {
	dir := filepath.Join("..", "..", "themes", "default", "fonts")
	files := fstest.MapFS{}
	for _, n := range []string{"Kalam-Bold.ttf", "Kalam-Regular.ttf", "OpenSans-Italic.ttf", "OpenSans-Semibold.ttf"} {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		files["fonts/"+n] = &fstest.MapFile{Data: b}
	}
	files["fonts/LISEZMOI.txt"] = &fstest.MapFile{Data: []byte("pas une police")}
	files["fonts/abime.ttf"] = &fstest.MapFile{Data: []byte("pas une police")}
	got := FromFS(files, "fonts")
	if len(got) != 2 || got[0].Name != "Kalam" || got[1].Name != "Open Sans" {
		t.Fatalf("familles : %+v", got)
	}
	if !got[0].Has(true, false) || !got[0].Has(false, false) || got[0].Has(false, true) {
		t.Errorf("Kalam : %+v", got[0].Faces)
	}
	if !got[1].Has(false, true) || !got[1].Has(true, false) {
		t.Errorf("Open Sans (italique, demi-gras compté gras) : %+v", got[1].Faces)
	}
	if f, ok := Find(got, "open sans"); !ok || f.Name != "Open Sans" {
		t.Error("Find : casse")
	}
	// dossiers de la machine : un dossier absent n'est pas une erreur
	if l := FromDirs([]string{t.TempDir(), filepath.Join(t.TempDir(), "absent")}); len(l) != 0 {
		t.Errorf("dossiers vides : %+v", l)
	}
	if len(SystemDirs()) == 0 {
		t.Error("aucun dossier de polices")
	}
}
