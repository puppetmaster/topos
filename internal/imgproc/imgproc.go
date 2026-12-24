// Package imgproc redimensionne les images (PDF : ≤ 2000 px, imprimerie : 3600 px ; web : srcset) avec
// un cache durable indexé sur le contenu de la source (sha256), la largeur, la
// qualité et la version de l'algorithme.
//
// Avant tout décodage, les dimensions sont lues (image.DecodeConfig) et
// comparées aux plafonds de limits.go. Le cache n'est écrit que par
// safefs (fichier temporaire + renommage, aucun lien suivi) : deux processus
// peuvent le partager (build, serve), au pire une variante est calculée deux fois.
//
// Les largeurs d'une même image sont produites en cascade (la plus grande depuis
// la source, chacune des autres depuis la précédente) ; Warm calcule beaucoup
// d'images en parallèle avec une mémoire bornée.
package imgproc

import (
	"github.com/puppetmaster/topos/internal/i18n"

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
	"slices"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/puppetmaster/topos/internal/safefs"
)

// algoVersion entre dans la clé des variantes : à incrémenter dès que le calcul
// des pixels change (noyau, cascade, encodeur), pour ne jamais resservir d'anciens fichiers.
const algoVersion = 2

// Variant est une version redimensionnée d'une image.
type Variant struct {
	Path          string // fichier dans le cache
	Width, Height int
}

// Cache de redimensionnements. La valeur zéro (avec Dir) est utilisable ; le
// dossier est créé à la première utilisation. Close libère la racine ouverte
// .
type Cache struct {
	Dir string

	mu   sync.Mutex
	root *os.Root

	flights flights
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

func key(sum string, w, q int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "v%d|%s|%d|%d", algoVersion, sum, w, q))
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

// step : une largeur à produire pour une source.
type step struct {
	name   string
	tw, th int
	v      Variant
	have   bool // déjà dans le cache
}

// Variants produit une version par largeur demandée, dans l'ordre. Les largeurs
// supérieures à celle de la source sont ramenées à la largeur de la source (et
// dédoublonnées).
func (c *Cache) Variants(src string, widths []int, quality int) ([]Variant, error) {
	root, err := c.open()
	if err != nil {
		return nil, err
	}
	info, err := c.source(src)
	if err != nil {
		return nil, err
	}
	var (
		steps []*step
		seen  = map[int]bool{}
	)
	for _, w := range widths {
		tw := min(w, info.W)
		if seen[tw] {
			continue
		}
		seen[tw] = true
		name := key(info.Sum, w, quality)
		s := &step{name: name, tw: tw, th: max(1, info.H*tw/info.W)} // au moins 1 px : une image très large (20000×2) donnait 0
		s.v = Variant{Path: filepath.Join(c.Dir, name), Width: s.tw, Height: s.th}
		s.have = hasVariant(root, name)
		steps = append(steps, s)
	}
	var missing []string
	for _, s := range steps {
		if !s.have {
			missing = append(missing, s.name)
		}
	}
	if len(missing) > 0 {
		// Un seul calcul à la fois par jeu de variantes (build et serve, site et PDF…).
		err := c.flights.do(strings.Join(missing, "|"), func() error {
			return c.compute(root, src, info, quality, steps)
		})
		if err != nil {
			return nil, err
		}
	}
	out := make([]Variant, len(steps))
	for i, s := range steps {
		out[i] = s.v
	}
	return out, nil
}

// touchAfter : un fichier du cache n'est « re-daté » que s'il est plus vieux que
// cela (la purge se fonde sur la date de modification ; les copies vers le site
// comparent aussi cette date, donc on évite de la changer à chaque build).
const touchAfter = 30 * 24 * time.Hour

// hasVariant dit si name est dans le cache (fichier régulier non vide ; un lien
// n'est jamais lu) et note son usage. Les écritures sont atomiques : un fichier
// présent est complet.
func hasVariant(root *os.Root, name string) bool {
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return false
	}
	if now := time.Now(); now.Sub(st.ModTime()) > touchAfter {
		_ = root.Chtimes(name, now, now) // meilleur effort : au pire la purge la verra plus vieille
	}
	return true
}

// decodeChecked décode src après avoir relu ses dimensions sur le descripteur même qui sert au décodage : le
// fichier a pu être remplacé depuis source() (par une image géante, ou de dimensions autres) ; il est alors
// refusé avant d'allouer le bitmap.
func decodeChecked(src string, info srcInfo) (image.Image, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := Probe(f)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", src, err)
	}
	if cfg.Width != info.W || cfg.Height != info.H {
		return nil, i18n.Errorf("%s : dimensions changées pendant la génération", src)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", src, err)
	}
	if b := img.Bounds(); b.Dx() != info.W || b.Dy() != info.H {
		return nil, i18n.Errorf("%s : dimensions changées pendant la génération", src)
	}
	return img, nil
}

// compute décode src et écrit les variantes manquantes de steps, en cascade :
// de la plus large à la plus étroite, chacune est tirée de la précédente (déjà
// réduite, en mémoire, sans repasser par du JPEG), la plus large de la source.
// Le résultat ne dépend pas de ce qui était déjà dans le cache : une largeur
// présente mais utile aux suivantes est recalculée sans être réécrite.
func (c *Cache) compute(root *os.Root, src string, info srcInfo, quality int, steps []*step) error {
	order := slices.Clone(steps)
	slices.SortStableFunc(order, func(a, b *step) int { return b.tw - a.tw })
	last := -1 // dernier rang à produire (manquant)
	for i, s := range order {
		if !s.have {
			last = i
		}
	}
	if last < 0 {
		return nil
	}
	release := memBudget.acquire(estimateCost(src, info, order))
	defer release()

	img, err := decodeChecked(src, info)
	if err != nil {
		return err
	}
	srcW := info.W
	cur := img
	for i := 0; i <= last; i++ {
		s := order[i]
		if s.tw != srcW { // la source elle-même quand aucune réduction n'est nécessaire
			rgba := image.NewRGBA(image.Rect(0, 0, s.tw, s.th))
			scale(rgba, cur)
			cur = rgba
		}
		if s.have {
			continue
		}
		if err := writeJPEG(root, s.name, cur, quality); err != nil {
			return err
		}
		s.have = true
	}
	return nil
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
// vers dstName sous dst, atomiquement. Si dstName existe déjà (fichier régulier)
// avec la même taille et la même date de modification que la variante, rien
// n'est recopié : la copie reçoit la date de la variante.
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
	if ds, err := dst.Lstat(dstName); err == nil && ds.Mode().IsRegular() &&
		ds.Size() == st.Size() && ds.ModTime().Equal(st.ModTime()) {
		return nil
	}
	in, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // lecture seule
	return safefs.CopyFromAt(dst, dstName, in, 0o644, st.ModTime())
}
