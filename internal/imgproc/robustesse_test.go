package imgproc

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Formats factices dont le décodeur panique (comme un décodeur réel sur un fichier corrompu) : l'un au
// décodage complet, l'autre dès la lecture des dimensions.
func init() {
	image.RegisterFormat("panique", "PANIQ", func(io.Reader) (image.Image, error) { panic("décodeur en panne") },
		func(io.Reader) (image.Config, error) {
			return image.Config{Width: 10, Height: 10, ColorModel: color.RGBAModel}, nil
		})
	image.RegisterFormat("paniqcfg", "PANCFG", func(io.Reader) (image.Image, error) { panic("décodeur en panne") },
		func(io.Reader) (image.Config, error) { panic("dimensions en panne") })
}

// Une panique d'un décodeur devient une erreur (ErrPanic) : Variants, Cutout, Warm et Probe ne font plus
// tomber le processus.
func TestPaniqueDecodeur(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "corrompue.img")
	if err := os.WriteFile(src, []byte("PANIQ et la suite"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Cache{Dir: filepath.Join(d, "cache")}
	defer func() { _ = c.Close() }()
	if _, err := c.Variants(src, []int{4}, 80); !errors.Is(err, ErrPanic) {
		t.Errorf("Variants : %v, ErrPanic attendue", err)
	}
	if _, _, err := c.Cutout(src, []int{4}); !errors.Is(err, ErrPanic) {
		t.Errorf("Cutout : %v, ErrPanic attendue", err)
	}
	if err := c.Warm(context.Background(), []Job{{Src: src, Widths: []int{3}, Quality: 80}, {Src: src, Widths: []int{2}, Quality: 80}}, 2); !errors.Is(err, ErrPanic) {
		t.Errorf("Warm : %v, ErrPanic attendue", err)
	}
	cfg := filepath.Join(d, "cfg.img")
	if err := os.WriteFile(cfg, []byte("PANCFG"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ProbeFile(cfg); !errors.Is(err, ErrPanic) {
		t.Errorf("ProbeFile : %v, ErrPanic attendue", err)
	}
}

// Les appels groupés sur un calcul qui panique reçoivent eux aussi l'erreur (et non nil).
func TestFlightsPanique(t *testing.T) {
	var f flights
	if err := f.do("k", func() error { panic("x") }); !errors.Is(err, ErrPanic) {
		t.Errorf("do : %v", err)
	}
	if err := f.do("k", func() error { return nil }); err != nil {
		t.Errorf("après une panique, la clé doit être libérée : %v", err)
	}
}

// Une image très large (20000×2) donnait des variantes de 0 px de haut (JPEG invalide) : au moins 1 px.
func TestVarianteTresLarge(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "fine.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 20000, 2))); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	c := &Cache{Dir: filepath.Join(d, "cache")}
	defer func() { _ = c.Close() }()
	vs, err := c.Variants(src, []int{800, 1600}, 80)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Height < 1 {
			t.Errorf("variante %d px : hauteur %d", v.Width, v.Height)
		}
		g, err := os.Open(v.Path)
		if err != nil {
			t.Fatal(err)
		}
		cfg, _, err := image.DecodeConfig(g)
		_ = g.Close()
		if err != nil || cfg.Height != v.Height || cfg.Width != v.Width {
			t.Errorf("variante %d px illisible : %v %+v", v.Width, err, cfg)
		}
	}
}
