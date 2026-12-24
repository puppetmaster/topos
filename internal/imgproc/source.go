package imgproc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// srcInfo : ce que l'on sait d'une source : le sha256 de son contenu et ses dimensions (déjà contrôlées contre
// les plafonds de limits.go).
type srcInfo struct {
	Sum  string
	W, H int
}

// source renvoie le hachage et les dimensions de src. Le contenu est relu et haché à chaque appel (voulu :
// l'empreinte des variantes suit toujours le contenu réel, jamais une date ou une taille ; correctif #49), donc
// aucun index n'est gardé entre deux appels. Une image trop grande ou illisible est refusée ici, avant tout décodage.
func (c *Cache) source(src string) (srcInfo, error) {
	if abs, err := filepath.Abs(src); err == nil {
		src = abs
	}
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
	return srcInfo{Sum: hex.EncodeToString(h.Sum(nil)), W: cfg.Width, H: cfg.Height}, nil
}
