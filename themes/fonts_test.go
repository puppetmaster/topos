package themes

import (
	"io/fs"
	"strings"
	"testing"
)

// Sans local() : la WebView d'Android demande ces polices aux services Google Play, et
// Android arrête l'application quand ces services s'arrêtent.
func TestCSSSansPoliceLocale(t *testing.T) {
	err := fs.WalkDir(FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".css") {
			return err
		}
		b, err := fs.ReadFile(FS, p)
		if err == nil && strings.Contains(string(b), "local(") {
			t.Errorf("%s : police cherchée par local()", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
