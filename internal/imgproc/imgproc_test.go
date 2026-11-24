package imgproc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/testimg"
)

func jpegFile(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// F07 : un PNG minuscule qui déclare 20000×20000 px (ou plus de 80 Mpx) est refusé avant décodage.
func TestDecompressionBombRejected(t *testing.T) {
	dir := t.TempDir()
	for name, wh := range map[string][2]uint32{"carre": {20000, 20000}, "large": {25000, 10}, "mpx": {10000, 9000}} {
		p := filepath.Join(dir, name+".png")
		data := testimg.BombPNG(wh[0], wh[1])
		if len(data) > 200 {
			t.Fatalf("le PNG de test n'est pas minuscule : %d octets", len(data))
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ProbeFile(p); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s : ProbeFile = %v ; attendu ErrTooLarge", name, err)
		}
		c := &Cache{Dir: filepath.Join(dir, "cache")}
		if _, err := c.Resize(p, 800, 80); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s : Resize = %v ; attendu ErrTooLarge", name, err)
		}
		_ = c.Close()
	}
	// une image raisonnable passe
	ok := filepath.Join(dir, "ok.png")
	if err := os.WriteFile(ok, testimg.BombPNG(8000, 9999), 0o644); err != nil { // 79,99 Mpx
		t.Fatal(err)
	}
	if _, _, err := ProbeFile(ok); err != nil {
		t.Errorf("image à la limite refusée : %v", err)
	}
}

// N02 : le plafond porte aussi sur la mémoire décodée : un PNG 16 bits de 71 Mpx
// (sous le plafond de pixels) dépasse 512 Mo une fois décodé.
func TestDecodeMemoryCap(t *testing.T) {
	dir := t.TempDir()
	big16 := filepath.Join(dir, "big16.png")
	if err := os.WriteFile(big16, testimg.BombPNG16(8900, 8000), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ProbeFile(big16); !errors.Is(err, ErrTooLarge) || !strings.Contains(err.Error(), "Mo") {
		t.Errorf("PNG 16 bits de 71 Mpx : %v ; attendu ErrTooLarge (mémoire)", err)
	}
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	if _, err := c.Resize(big16, 800, 80); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Resize = %v ; attendu ErrTooLarge", err)
	}
	_ = c.Close()
	// même nombre de pixels en 8 bits : accepté
	ok8 := filepath.Join(dir, "ok8.png")
	if err := os.WriteFile(ok8, testimg.BombPNG(8900, 8000), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ProbeFile(ok8); err != nil {
		t.Errorf("PNG 8 bits de 71 Mpx refusé : %v", err)
	}
	// estimation par modèle de couleur
	for m, want := range map[color.Model]int64{color.GrayModel: 1, color.Gray16Model: 2, color.RGBAModel: 4, color.NRGBA64Model: 8, color.YCbCrModel: 3} {
		if got := EstimateDecodeBytes(image.Config{ColorModel: m, Width: 10, Height: 10}); got != 100*want {
			t.Errorf("estimation %v = %d ; attendu %d", m, got, 100*want)
		}
	}
}

// F17 : la clé du cache dépend du contenu, pas seulement de chemin + date + taille.
func TestCacheKeyFollowsContent(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	jpegFile(t, src, 40, 20, color.RGBA{200, 0, 0, 255})
	st, _ := os.Stat(src)
	c1 := &Cache{Dir: filepath.Join(dir, "cache")}
	v1, err := c1.Resize(src, 20, 80)
	if err != nil {
		t.Fatal(err)
	}
	_ = c1.Close()
	// contenu différent, même taille et même date de modification
	jpegFile(t, src, 40, 20, color.RGBA{0, 0, 200, 255})
	st2, _ := os.Stat(src)
	if st2.Size() != st.Size() {
		t.Skip("tailles différentes : le scénario ne s'applique pas")
	}
	if err := os.Chtimes(src, time.Now(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	c2 := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c2.Close() }()
	v2, err := c2.Resize(src, 20, 80)
	if err != nil {
		t.Fatal(err)
	}
	if v1.Path == v2.Path {
		t.Error("une image remplacée à date et taille identiques a réutilisé la variante périmée")
	}
}

// F01/F17 : un lien posé dans le cache n'est ni suivi en écriture ni lu.
func TestCacheDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	jpegFile(t, src, 40, 20, color.RGBA{1, 2, 3, 255})
	cacheDir := filepath.Join(dir, "cache")
	c := &Cache{Dir: cacheDir}
	v, err := c.Resize(src, 20, 80)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("intact"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(v.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, v.Path); err != nil {
		t.Fatal(err)
	}
	c = &Cache{Dir: cacheDir}
	defer func() { _ = c.Close() }()
	if _, err := c.Resize(src, 20, 80); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("la cible du lien a été écrasée : %q", b)
	}
	if st, _ := os.Lstat(v.Path); st.Mode()&os.ModeSymlink != 0 {
		t.Error("le lien du cache a été conservé")
	}
}

func TestCacheDirNotSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	_ = os.Mkdir(real, 0o755)
	link := filepath.Join(dir, "cache")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "a.jpg")
	jpegFile(t, src, 10, 10, color.RGBA{})
	c := &Cache{Dir: link}
	if _, err := c.Resize(src, 5, 80); err == nil {
		t.Error("un dossier de cache en lien symbolique doit être refusé")
	}
}
