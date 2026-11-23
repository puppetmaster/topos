// Package imgproc redimensionne les images (PDF : ≤ 3000 px ; web : srcset) avec
// un cache indexé sur le chemin, la date de modification et la taille de la source.
package imgproc

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

// Variant est une version redimensionnée d'une image.
type Variant struct {
	Path          string // fichier dans le cache
	Width, Height int
}

// Cache de redimensionnements.
type Cache struct{ Dir string }

func (c *Cache) key(src string, fi os.FileInfo, w, q int) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%d|%d", src, fi.ModTime().UnixNano(), fi.Size(), w, q)))
	return filepath.Join(c.Dir, hex.EncodeToString(h[:8])+fmt.Sprintf("-%d.jpg", w))
}

// Resize produit une version de src large d'au plus maxW pixels (jamais agrandie).
func (c *Cache) Resize(src string, maxW, quality int) (Variant, error) {
	vs, err := c.Variants(src, []int{maxW}, quality)
	if err != nil {
		return Variant{}, err
	}
	return vs[0], nil
}

// Variants produit une version par largeur demandée, dans l'ordre. Les largeurs
// supérieures à celle de la source sont ramenées à la largeur de la source (et
// dédoublonnées).
func (c *Cache) Variants(src string, widths []int, quality int) ([]Variant, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return nil, err
	}
	var (
		img  image.Image
		out  []Variant
		seen = map[int]bool{}
		srcW int
	)
	for _, w := range widths {
		// Largeur effective connue seulement après décodage ; on tente le cache sur w demandé.
		path := c.key(src, fi, w, quality)
		if v, ok := cached(path); ok && !seen[v.Width] {
			seen[v.Width] = true
			out = append(out, v)
			continue
		}
		if img == nil {
			f, err := os.Open(src)
			if err != nil {
				return nil, err
			}
			img, _, err = image.Decode(f)
			_ = f.Close() // lecture seule
			if err != nil {
				return nil, fmt.Errorf("%s : %w", src, err)
			}
			srcW = img.Bounds().Dx()
		}
		tw := min(w, srcW)
		if seen[tw] {
			continue
		}
		seen[tw] = true
		th := img.Bounds().Dy() * tw / srcW
		dst := image.Image(img)
		if tw != srcW {
			rgba := image.NewRGBA(image.Rect(0, 0, tw, th))
			xdraw.CatmullRom.Scale(rgba, rgba.Bounds(), img, img.Bounds(), xdraw.Over, nil)
			dst = rgba
		}
		if err := writeJPEG(path, dst, quality); err != nil {
			return nil, err
		}
		out = append(out, Variant{Path: path, Width: tw, Height: th})
	}
	return out, nil
}

func cached(path string) (Variant, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Variant{}, false
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return Variant{}, false
	}
	return Variant{Path: path, Width: cfg.Width, Height: cfg.Height}, true
}

func writeJPEG(path string, img image.Image, q int) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: q}); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Copy copie un fichier (création des dossiers parents, écrasement).
func Copy(dst, src string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // lecture seule
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close() // l'erreur de copie prime
		return err
	}
	return out.Close()
}
