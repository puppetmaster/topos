package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/puppetmaster/topos/examples"
)

// « Explorer l'exemple » (accueil, premier lancement) : une copie du topo de démonstration
// (examples/demo, embarqué) dans le dossier des topos, que l'on peut modifier sans rien
// casser ; le dépôt lui-même n'est jamais ouvert. Une copie déjà là est rouverte telle quelle.

// ExampleDir : nom du dossier de la copie, dans le dossier des topos.
const ExampleDir = "exemple"

// exampleBase : dossier où ranger la copie (vide : aucun).
func (l *LocalSwitcher) exampleBase() string {
	if r := l.root(); r != "" {
		return r
	}
	return l.Parent
}

// Example copie le topo d'exemple (une seule fois) et l'ouvre.
func (l *LocalSwitcher) Example(context.Context) (string, error) {
	base := l.exampleBase()
	if base == "" {
		return "", i18n.New("aucun dossier des topos où copier l'exemple")
	}
	dir := filepath.Join(base, ExampleDir)
	if !isWorkspaceDir(dir) {
		if _, err := os.Stat(dir); err == nil {
			return "", errors.New("un dossier « " + ExampleDir + " » qui n'est pas un topo existe déjà dans " + shortPath(base) + " : renommez-le pour copier l'exemple")
		}
		if err := copyExample(base, dir); err != nil {
			return "", err
		}
	}
	return l.Switch(dir)
}

// copyExample écrit le topo d'exemple dans un dossier temporaire de base, puis le renomme
// en dir : jamais de copie à moitié faite.
func copyExample(base, dir string) error {
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(base, ".exemple-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // sans effet une fois renommé
	src := examples.Demo()
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		dst := filepath.Join(tmp, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil { // MkdirTemp : 0700
		return err
	}
	return os.Rename(tmp, dir)
}
