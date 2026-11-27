package pdf

import (
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// Le plus grand côté est borné : une image en hauteur a une largeur cible réduite d'autant.
func TestPDFWidth(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, w, h int) string {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if err := jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		w, h, side, want int
	}{{300, 200, 2000, 2000}, {200, 400, 2000, 1000}, {100, 100, 1800, 1800}} {
		if got := pdfWidth(write("i.jpg", c.w, c.h), c.side); got != c.want {
			t.Errorf("%d×%d, côté %d : %d, attendu %d", c.w, c.h, c.side, got, c.want)
		}
	}
	if got := pdfWidth(filepath.Join(dir, "absente.jpg"), 2000); got != 2000 {
		t.Errorf("image illisible : %d", got)
	}
}
