package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Un PDF joint au site est copié à la racine, lié depuis l'accueil et jamais préchargé.
func TestSitePDFAttached(t *testing.T) {
	src := filepath.Join(t.TempDir(), "topo.pdf")
	if err := os.WriteFile(src, []byte(strings.Repeat("x", 2_400_000)), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	href, size, err := publishPDF(r, src, "mon-topo.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if href != "mon-topo.pdf" || size != 2_400_000 {
		t.Errorf("lien %q, taille %d", href, size)
	}
	if st, err := r.Stat("mon-topo.pdf"); err != nil || st.Size() != 2_400_000 {
		t.Errorf("PDF non copié : %v", err)
	}
	// un lien symbolique n'est jamais joint
	ln := filepath.Join(t.TempDir(), "lien.pdf")
	if err := os.Symlink(src, ln); err != nil {
		t.Skip(err)
	}
	if _, _, err := publishPDF(r, ln, "autre.pdf"); err == nil {
		t.Error("lien symbolique accepté")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{999: "999 o", 1_499: "1 Ko", 54_274_349: "54 Mo"} {
		if got := humanSize(n, "fr"); got != want {
			t.Errorf("humanSize(%d) = %q, attendu %q", n, got, want)
		}
	}
	if got := humanSize(54_274_349, "en"); got != "54 MB" {
		t.Errorf("humanSize en anglais = %q", got)
	}
}
