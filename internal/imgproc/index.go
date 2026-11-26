package imgproc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/puppetmaster/topos/internal/safefs"
)

// indexFile mémorise, par fichier source, ce qui coûte à recalculer : le sha256
// du contenu et les dimensions (déjà contrôlées contre les plafonds de limits.go).
// Une entrée n'est reprise que si la taille, la date de modification ET la date
// de changement d'inode n'ont pas bougé ; cette dernière ne se pose pas à la main,
// donc une image remplacée « à date et taille identiques » est bien relue.
const indexFile = "index.json"

// srcInfo : ce que l'on sait d'une source.
type srcInfo struct {
	MTime int64  `json:"m"`
	CTime int64  `json:"c"`
	Size  int64  `json:"s"`
	Sum   string `json:"h"`
	W     int    `json:"w"`
	H     int    `json:"y"`
	Used  int64  `json:"u"` // dernier usage (secondes Unix, à la journée près)
}

type indexDoc struct {
	Version int                `json:"version"`
	Sources map[string]srcInfo `json:"sources"`
}

const indexVersion = 1

// indexMaxAge : une entrée non utilisée depuis aussi longtemps n'est pas réécrite.
const indexMaxAge = 90 * 24 * time.Hour

func (c *Cache) loadIndexLocked(root *os.Root) {
	if c.index != nil {
		return
	}
	c.index = map[string]srcInfo{}
	for p, e := range readIndex(root) {
		c.index[p] = e
	}
}

func readIndex(root *os.Root) map[string]srcInfo {
	st, err := root.Lstat(indexFile)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<20 {
		return nil
	}
	f, err := root.Open(indexFile)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }() // lecture seule
	var d indexDoc
	if err := json.NewDecoder(f).Decode(&d); err != nil || d.Version != indexVersion {
		return nil // un index illisible est simplement reconstruit
	}
	return d.Sources
}

// Flush écrit l'index des sources s'il a changé (fusionné avec celui du disque :
// deux processus qui construisent ensemble ne s'écrasent pas, au pire une entrée
// est recalculée plus tard). Close l'appelle.
func (c *Cache) Flush() error {
	c.mu.Lock()
	root, dirty := c.root, c.dirty
	mine := make(map[string]srcInfo, len(c.index))
	if dirty {
		for p, e := range c.index {
			mine[p] = e
		}
	}
	c.dirty = false
	c.mu.Unlock()
	if root == nil || !dirty {
		return nil
	}
	merged := readIndex(root)
	if merged == nil {
		merged = map[string]srcInfo{}
	}
	limit := time.Now().Add(-indexMaxAge).Unix()
	for p, e := range mine {
		if e.CTime != 0 && e.Used >= merged[p].Used {
			merged[p] = e
		}
	}
	for p, e := range merged {
		if e.Used < limit {
			delete(merged, p)
		}
	}
	data, err := json.Marshal(indexDoc{Version: indexVersion, Sources: merged})
	if err != nil {
		return err
	}
	return safefs.WriteFile(root, indexFile, data, 0o644)
}

// source renvoie le hachage et les dimensions de src, en les lisant seulement si
// le fichier a changé depuis la dernière fois (ce processus ou un précédent).
// Une image trop grande ou illisible est refusée ici, avant tout décodage.
func (c *Cache) source(root *os.Root, src string) (srcInfo, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return srcInfo{}, err
	}
	if abs, err := filepath.Abs(src); err == nil {
		src = abs
	}
	ct, _ := ctimeNS(fi)
	day := time.Now().Truncate(24 * time.Hour).Unix()
	c.mu.Lock()
	c.loadIndexLocked(root)
	if e, ok := c.index[src]; ok && e.MTime == fi.ModTime().UnixNano() && e.Size == fi.Size() && e.CTime == ct {
		if e.Used != day {
			e.Used = day
			c.index[src] = e
			c.dirty = true
		}
		c.mu.Unlock()
		return e, nil
	}
	c.mu.Unlock()

	f, err := os.Open(src)
	if err != nil {
		return srcInfo{}, err
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := Probe(f)
	if err != nil {
		return srcInfo{}, fmt.Errorf("%s : %w", src, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return srcInfo{}, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return srcInfo{}, err
	}
	e := srcInfo{
		MTime: fi.ModTime().UnixNano(), CTime: ct, Size: fi.Size(),
		Sum: hex.EncodeToString(h.Sum(nil)), W: cfg.Width, H: cfg.Height, Used: day,
	}
	c.mu.Lock()
	c.index[src] = e
	c.dirty = true
	c.mu.Unlock()
	return e, nil
}
