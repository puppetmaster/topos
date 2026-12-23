package imgproc

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"image"
	"image/color"
	"io"
	"os"
)

// Plafonds appliqués avant tout décodage d'image (bombes de décompression).
// Un seul endroit : le chargement du topo, la génération et les envois de
// l'éditeur s'y réfèrent.
const (
	MaxPixels = 80_000_000 // largeur × hauteur
	MaxSide   = 20_000     // plus grand côté, en pixels

	// MaxDecodeBytes borne la mémoire estimée du bitmap décodé (un PNG 16 bits
	// occupe 8 octets par pixel : 80 Mpx pèseraient plus de 600 Mo).
	MaxDecodeBytes = 512 << 20
)

// bytesPerPixel estime la taille d'un pixel décodé d'après le modèle de
// couleur annoncé par DecodeConfig (l'inconnu est compté au plus large).
func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.GrayModel:
		return 1
	case color.Gray16Model:
		return 2
	case color.YCbCrModel:
		return 3
	case color.RGBAModel, color.NRGBAModel, color.CMYKModel, color.AlphaModel:
		return 4
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 8
}

// EstimateDecodeBytes estime la mémoire du bitmap décodé de cfg.
func EstimateDecodeBytes(cfg image.Config) int64 {
	return int64(cfg.Width) * int64(cfg.Height) * bytesPerPixel(cfg.ColorModel)
}

// ErrTooLarge : les dimensions de l'image dépassent les plafonds.
var ErrTooLarge = i18n.New("image trop grande")

// CheckConfig refuse une image dont les dimensions dépassent les plafonds.
func CheckConfig(cfg image.Config) error {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return i18n.New("dimensions d'image invalides")
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return i18n.Errorf("%w : %d×%d px (maximum %d Mpx, %d px par côté)",
			ErrTooLarge, cfg.Width, cfg.Height, MaxPixels/1_000_000, MaxSide)
	}
	if est := EstimateDecodeBytes(cfg); est > MaxDecodeBytes {
		return i18n.Errorf("%w : %d×%d px décodés occuperaient environ %d Mo (maximum %d Mo) ; réduisez l'image ou enregistrez-la en 8 bits par canal",
			ErrTooLarge, cfg.Width, cfg.Height, est>>20, MaxDecodeBytes>>20)
	}
	return nil
}

// Probe lit les dimensions et le format d'une image sans la décoder, puis
// applique les plafonds.
func Probe(r io.Reader) (cfg image.Config, format string, err error) {
	err = protect(func() error {
		var e error
		cfg, format, e = image.DecodeConfig(r)
		return e
	})
	if err != nil {
		return cfg, format, err
	}
	return cfg, format, CheckConfig(cfg)
}

// ProbeFile est Probe sur un fichier.
func ProbeFile(path string) (image.Config, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return image.Config{}, "", err
	}
	defer func() { _ = f.Close() }() // lecture seule
	return Probe(f)
}
