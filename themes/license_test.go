package themes

import (
	"io/fs"
	"testing"
)

// Un thème est recopié dans les topos publiés : chacun porte la licence MIT, celle du thème par défaut.
func TestThemesCarryMITLicense(t *testing.T) {
	want, err := fs.ReadFile(FS, "default/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		got, err := fs.ReadFile(FS, d.Name()+"/LICENSE")
		if err != nil || string(got) != string(want) {
			t.Errorf("%s : LICENSE absente ou différente de celle du thème par défaut (%v)", d.Name(), err)
		}
	}
}
