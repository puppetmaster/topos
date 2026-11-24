// Package imgproc redimensionne les images (PDF : ≤ 3000 px ; web : srcset) avec
// un cache indexé sur le contenu de la source (sha256), la largeur et la qualité.
//
// Avant tout décodage, les dimensions sont lues (image.DecodeConfig) et
// comparées aux plafonds de limits.go. Le cache n'est écrit que par
// safefs (fichier temporaire + renommage, aucun lien suivi).
package imgproc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"sync"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Variant est une version redimensionnée d'une image.
type Variant struct {
	Path          string // fichier dans le cache
	Width, Height int
}

// Cache de redimensionnements. La valeur zéro (avec Dir) est utilisable ; le
// dossier est créé à la première utilisation. Close libère la racine ouverte.
type Cache struct {
	Dir string

	mu     sync.Mutex
	root   *os.Root
	hashes map[string]srcHash
}

type srcHash struct {
	mtime, size int64
	sum         string
}

// Close libère le descripteur du dossier de cache.
func (c *Cache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.root == nil {
		return nil
	}
	err := c.root.Close()
	c.root = nil
	return err
}

func (c *Cache) open() (*os.Root, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.root != nil {
		return c.root, nil
	}
	r, err := safefs.OpenDir(c.Dir)
	if err != nil {
		return nil, err
	}
	c.root = r
	return r, nil
}

// contentHash renvoie le sha256 de la source ; il n'est recalculé que si la
// date de modification ou la taille ont changé.
func (c *Cache) contentHash(src string, fi os.FileInfo) (string, error) {
	c.mu.Lock()
	if h, ok := c.hashes[src]; ok && h.mtime == fi.ModTime().UnixNano() && h.size == fi.Size() {
		c.mu.Unlock()
		return h.sum, nil
	}
	c.mu.Unlock()
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // lecture seule
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	c.mu.Lock()
	if c.hashes == nil {
		c.hashes = map[string]srcHash{}
	}
	c.hashes[src] = srcHash{fi.ModTime().UnixNano(), fi.Size(), sum}
	c.mu.Unlock()
	return sum, nil
}

func key(sum string, w, q int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", sum, w, q)))
	return hex.EncodeToString(h[:12]) + fmt.Sprintf("-%d.jpg", w)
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
	if _, _, err := ProbeFile(src); err != nil {
		return nil, fmt.Errorf("%s : %w", src, err)
	}
	root, err := c.open()
	if err != nil {
		return nil, err
	}
	sum, err := c.contentHash(src, fi)
	if err != nil {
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
		name := key(sum, w, quality)
		if v, ok := cached(root, c.Dir, name); ok && !seen[v.Width] {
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
		if err := writeJPEG(root, name, dst, quality); err != nil {
			return nil, err
		}
		out = append(out, Variant{Path: filepath.Join(c.Dir, name), Width: tw, Height: th})
	}
	return out, nil
}

func cached(root *os.Root, dir, name string) (Variant, bool) {
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() { // un lien dans le cache n'est jamais lu
		return Variant{}, false
	}
	f, err := root.Open(name)
	if err != nil {
		return Variant{}, false
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return Variant{}, false
	}
	return Variant{Path: filepath.Join(dir, name), Width: cfg.Width, Height: cfg.Height}, true
}

func writeJPEG(root *os.Root, name string, img image.Image, q int) error {
	w, err := safefs.Create(root, name, 0o644)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(w, img, &jpeg.Options{Quality: q}); err != nil {
		w.Abort()
		return err
	}
	return w.Commit()
}

// CopyTo copie la variante v (lue dans le cache, sans suivre de lien sortant)
// vers dstName sous dst, atomiquement.
func (c *Cache) CopyTo(dst *os.Root, dstName string, v Variant) error {
	root, err := c.open()
	if err != nil {
		return err
	}
	name := filepath.Base(v.Path)
	st, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%w : %s", safefs.ErrSymlink, v.Path)
	}
	in, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // lecture seule
	return safefs.CopyFrom(dst, dstName, in, 0o644)
}
