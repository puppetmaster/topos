package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrEscape : le chemin demandé sort du dossier du topo.
var ErrEscape = errors.New("chemin hors du dossier du topo")

// SafeJoin joint rel (séparateur "/" ou natif) à root et refuse tout chemin
// qui en sortirait : absolu, "..", octet nul, ou lien symbolique pointant
// à l'extérieur. Le chemin résultant peut ne pas exister encore.
func SafeJoin(root, rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.Contains(rel, "\\") {
		return "", ErrEscape
	}
	rel = filepath.FromSlash(rel)
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", ErrEscape
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrEscape
	}
	full := filepath.Join(root, clean)
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// Résout le plus long préfixe existant (les liens symboliques comptent).
	probe := full
	for {
		real, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !within(rootReal, real) {
				return "", ErrEscape
			}
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", ErrEscape
		}
		probe = parent
	}
	return full, nil
}

func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
