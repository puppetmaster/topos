package imgproc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/safefs"
)

// EnvCacheDir : variable d'environnement qui remplace le dossier du cache d'images.
const EnvCacheDir = "TOPO_CACHE_DIR"

// DefaultDir est le dossier du cache d'images, partagé par build et serve :
// $TOPO_CACHE_DIR s'il est défini, sinon <dossier de cache de l'utilisateur>/topo/img.
// Le chemin est absolu.
func DefaultDir() (string, error) {
	if d := os.Getenv(EnvCacheDir); d != "" {
		return filepath.Abs(d)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "topo", "img"), nil
}

// Valeurs par défaut de la purge automatique.
const (
	DefaultMaxAge   = 60 * 24 * time.Hour // une variante non utilisée depuis aussi longtemps est supprimée
	DefaultMaxBytes = 4 << 30             // taille maximale du cache : les plus anciennes partent d'abord
	purgeEvery      = 24 * time.Hour      // intervalle minimal entre deux purges automatiques
	purgeStamp      = ".purge"
	staleTmp        = time.Hour // un fichier temporaire abandonné depuis aussi longtemps est supprimé
)

// variantName reconnaît les seuls fichiers que la purge a le droit de supprimer : variantes JPEG, variantes
// détourées (PNG) et marqueurs « ne se détoure pas » (-nocut).
var variantName = regexp.MustCompile(`^[0-9a-f]{24}-([0-9]+\.(jpg|png)|nocut)$`)

// PurgeResult : bilan d'une purge.
type PurgeResult struct {
	Removed, Kept         int
	FreedBytes, KeptBytes int64
}

func (r PurgeResult) String() string {
	return fmt.Sprintf("%d fichier(s) supprimé(s) (%d Mo), %d conservé(s) (%d Mo)",
		r.Removed, r.FreedBytes>>20, r.Kept, r.KeptBytes>>20)
}

// Purge supprime du cache les variantes non utilisées depuis maxAge (date de
// modification, mise à jour à l'usage ; 0 : pas de limite d'âge), puis les plus
// anciennes tant que le total dépasse maxBytes (0 : pas de limite de taille), et
// les fichiers temporaires abandonnés. Seuls les fichiers réguliers du dossier du
// cache dont le nom est celui d'une variante (ou un temporaire de safefs) sont
// touchés, par l'intermédiaire d'os.Root : rien n'est jamais supprimé en dehors.
func (c *Cache) Purge(maxAge time.Duration, maxBytes int64) (PurgeResult, error) {
	return c.purgeAt(time.Now(), maxAge, maxBytes)
}

func (c *Cache) purgeAt(now time.Time, maxAge time.Duration, maxBytes int64) (PurgeResult, error) {
	var res PurgeResult
	root, err := c.open()
	if err != nil {
		return res, err
	}
	d, err := root.Open(".")
	if err != nil {
		return res, err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close() // lecture seule
	if err != nil {
		return res, err
	}
	type file struct {
		name string
		size int64
		mt   time.Time
	}
	var keep []file
	var errs []error
	remove := func(name string, size int64) {
		if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
			return
		}
		res.Removed++
		res.FreedBytes += size
	}
	for _, e := range entries {
		name := e.Name()
		isTmp := strings.HasPrefix(name, ".topo-") && strings.HasSuffix(name, ".tmp")
		if !isTmp && !variantName.MatchString(name) {
			continue
		}
		st, err := root.Lstat(name)
		if err != nil || !st.Mode().IsRegular() {
			continue // lien, dossier : jamais touchés
		}
		switch {
		case isTmp:
			if now.Sub(st.ModTime()) > staleTmp {
				remove(name, st.Size())
			}
		case maxAge > 0 && now.Sub(st.ModTime()) > maxAge:
			remove(name, st.Size())
		default:
			keep = append(keep, file{name, st.Size(), st.ModTime()})
		}
	}
	var total int64
	for _, f := range keep {
		total += f.size
	}
	if maxBytes > 0 && total > maxBytes {
		slices.SortFunc(keep, func(a, b file) int { return a.mt.Compare(b.mt) })
		for len(keep) > 0 && total > maxBytes {
			remove(keep[0].name, keep[0].size)
			total -= keep[0].size
			keep = keep[1:]
		}
	}
	res.Kept, res.KeptBytes = len(keep), total
	return res, errors.Join(errs...)
}

// AutoPurge purge le cache (valeurs par défaut) au plus une fois par jour : la
// date du fichier .purge sert de mémoire, partagée entre les processus. Meilleur
// effort : une erreur est renvoyée mais sans conséquence pour la génération.
func (c *Cache) AutoPurge() (PurgeResult, bool, error) {
	return c.autoPurgeAt(time.Now(), DefaultMaxAge, DefaultMaxBytes)
}

func (c *Cache) autoPurgeAt(now time.Time, maxAge time.Duration, maxBytes int64) (PurgeResult, bool, error) {
	root, err := c.open()
	if err != nil {
		return PurgeResult{}, false, err
	}
	if st, err := root.Lstat(purgeStamp); err == nil && st.Mode().IsRegular() && now.Sub(st.ModTime()) < purgeEvery {
		return PurgeResult{}, false, nil
	}
	// la date est posée d'abord : un autre processus lancé maintenant ne purge pas aussi
	if err := safefs.WriteFile(root, purgeStamp, []byte("dernière purge du cache d'images\n"), 0o644); err != nil {
		return PurgeResult{}, false, err
	}
	res, err := c.purgeAt(now, maxAge, maxBytes)
	return res, true, err
}
