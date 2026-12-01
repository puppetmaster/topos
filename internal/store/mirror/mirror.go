// Package mirror : store.Store du service hébergé vu d'une instance. Chaque écriture
// va d'abord au Store distant (la base : contrôle de version, transaction), puis à la
// copie locale de l'espace (le miroir), que model, le rendu et l'éditeur lisent comme
// un dossier ordinaire (docs/hebergement.md § 3).
//
// La version distante est une date en nanosecondes ; le miroir la pose comme date de
// modification du fichier écrit. La date lue sur le disque est donc la version : les
// contrôles de conflit de l'éditeur (mtime) restent exacts.
package mirror

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store"
)

// ErrClock : le système de fichiers du miroir ne garde pas les dates à la nanoseconde
// (version et date ne coïncideraient plus) ou la version distante n'est pas une date.
var ErrClock = errors.New("miroir : date de modification inexacte (système de fichiers sans nanosecondes ?)")

// localOnly : dossiers de la racine propres à l'instance (sorties, Git), jamais
// synchronisés ni effacés par Sync.
var localOnly = map[string]bool{"build": true, ".git": true}

func isLocalOnly(rel string) bool {
	top, _, _ := strings.Cut(rel, "/")
	return localOnly[top]
}

// Mirror : le Store distant Remote et sa copie dans Dir.
type Mirror struct {
	Remote store.Store
	Dir    string
}

// New : miroir de remote dans dir (créé au besoin).
func New(remote store.Store, dir string) (*Mirror, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Mirror{Remote: remote, Dir: dir}, nil
}

func nano(v store.Version) (int64, error) {
	n, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w : version %q", ErrClock, v)
	}
	return n, nil
}

func (m *Mirror) root() (*os.Root, error) { return os.OpenRoot(m.Dir) }

// put écrit la copie locale de p avec la date = version v.
func (m *Mirror) put(p string, data []byte, v store.Version) error {
	n, err := nano(v)
	if err != nil {
		return err
	}
	root, err := m.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	w, err := safefs.Create(root, p, 0o644)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return err
	}
	mt, err := w.CommitAt(time.Unix(0, n))
	if err != nil {
		return err
	}
	if mt != n {
		return ErrClock
	}
	return nil
}

func (m *Mirror) Read(ctx context.Context, p string) ([]byte, store.Version, error) {
	return m.Remote.Read(ctx, p)
}

func (m *Mirror) Write(ctx context.Context, p string, data []byte, base store.Version) (store.Version, error) {
	v, err := m.Remote.Write(ctx, p, data, base)
	if err != nil {
		return "", err
	}
	if err := m.put(p, data, v); err != nil {
		return "", fmt.Errorf("copie locale de %s : %w", p, err)
	}
	return v, nil
}

func (m *Mirror) Delete(ctx context.Context, p string, base store.Version) error {
	if err := m.Remote.Delete(ctx, p, base); err != nil {
		return err
	}
	return m.local(func(r *os.Root) error { return ignoreMissing(r.Remove(p)) })
}

func (m *Mirror) Rename(ctx context.Context, from, to string) error {
	if err := m.Remote.Rename(ctx, from, to); err != nil {
		return err
	}
	return m.local(func(r *os.Root) error {
		if err := safefs.MkdirAll(r, path.Dir(to), 0o755); err != nil {
			return err
		}
		return r.Rename(from, to)
	})
}

func (m *Mirror) RemoveAll(ctx context.Context, dir string) error {
	if err := m.Remote.RemoveAll(ctx, dir); err != nil {
		return err
	}
	return m.local(func(r *os.Root) error { return safefs.RemoveAll(r, dir) })
}

func (m *Mirror) Mkdir(ctx context.Context, dir string) error {
	if err := m.Remote.Mkdir(ctx, dir); err != nil {
		return err
	}
	return m.local(func(r *os.Root) error { return safefs.MkdirAll(r, dir, 0o755) })
}

func (m *Mirror) List(ctx context.Context, dir string) ([]store.Entry, error) {
	return m.Remote.List(ctx, dir)
}

func (m *Mirror) Tx(ctx context.Context, fn func(store.Store) error) error {
	return m.Remote.Tx(ctx, func(rs store.Store) error { return fn(&Mirror{Remote: rs, Dir: m.Dir}) })
}

func (m *Mirror) local(fn func(*os.Root) error) error {
	r, err := m.root()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	if err := fn(r); err != nil {
		return fmt.Errorf("copie locale : %w", err)
	}
	return nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Sync aligne la copie locale sur le Store distant : documents absents ou d'une autre
// version recopiés (date = version), fichiers et dossiers locaux inconnus du distant
// supprimés. Renvoie le nombre de documents recopiés.
func (m *Mirror) Sync(ctx context.Context) (int, error) {
	r, err := m.root()
	if err != nil {
		return 0, err
	}
	defer func() { _ = r.Close() }()
	copied := 0
	var walk func(dir string) error
	walk = func(dir string) error {
		es, err := m.Remote.List(ctx, dir)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, e := range es {
			p := path.Join(dir, e.Name)
			known[e.Name] = true
			if e.Dir {
				if err := safefs.MkdirAll(r, p, 0o755); err != nil {
					return err
				}
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			n, err := nano(e.Version)
			if err != nil {
				return err
			}
			if st, err := r.Lstat(p); err == nil && st.Mode().IsRegular() && st.ModTime().UnixNano() == n {
				continue // à jour
			}
			data, v, err := m.Remote.Read(ctx, p)
			if err != nil {
				return err
			}
			if err := m.put(p, data, v); err != nil {
				return err
			}
			copied++
		}
		ld := dir
		if ld == "" {
			ld = "."
		}
		f, err := r.Open(ld)
		if err != nil {
			return err
		}
		names, err := f.Readdirnames(-1)
		_ = f.Close()
		if err != nil {
			return err
		}
		for _, n := range names {
			if !known[n] && !isLocalOnly(path.Join(dir, n)) {
				if err := safefs.RemoveAll(r, path.Join(dir, n)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return copied, walk("")
}

// Seed copie dans le Store distant les documents du dossier dir (import d'un topo ou
// d'une bibliothèque existante). Les liens ne sont pas suivis ; les fichiers .bak
// (sauvegardes de session) et les dossiers build/ et .git/ de la racine sont ignorés.
func Seed(ctx context.Context, remote store.Store, dir string) (int, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }() // lecture seule
	n := 0
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." {
			return err
		}
		switch {
		case isLocalOnly(rel):
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			return nil
		case d.IsDir():
			return remote.Mkdir(ctx, rel)
		case !d.Type().IsRegular() || path.Ext(rel) == ".bak":
			return nil
		}
		data, err := root.ReadFile(rel)
		if err != nil {
			return err
		}
		if _, err := remote.Write(ctx, rel, data, store.Any); err != nil {
			return err
		}
		n++
		return nil
	})
	return n, err
}

var _ store.Store = (*Mirror)(nil)

// Check compare la copie locale au Store distant sans rien modifier et renvoie les
// écarts (vide : identiques, dates = versions). Contrôle d'exploitation et des tests.
func (m *Mirror) Check(ctx context.Context) ([]string, error) {
	var diffs []string
	seen := map[string]bool{}
	var walk func(dir string) error
	walk = func(dir string) error {
		es, err := m.Remote.List(ctx, dir)
		if err != nil {
			return err
		}
		for _, e := range es {
			p := path.Join(dir, e.Name)
			seen[p] = true
			if e.Dir {
				if st, err := os.Lstat(filepath.Join(m.Dir, filepath.FromSlash(p))); err != nil || !st.IsDir() {
					diffs = append(diffs, p+"/ : dossier absent de la copie locale")
					continue
				}
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			data, v, err := m.Remote.Read(ctx, p)
			if err != nil {
				return err
			}
			lp := filepath.Join(m.Dir, filepath.FromSlash(p))
			b, err := os.ReadFile(lp)
			st, serr := os.Lstat(lp)
			n, _ := nano(v)
			switch {
			case err != nil || serr != nil:
				diffs = append(diffs, p+" : absent de la copie locale")
			case string(b) != string(data):
				diffs = append(diffs, p+" : contenu différent")
			case st.ModTime().UnixNano() != n:
				diffs = append(diffs, fmt.Sprintf("%s : date %d ≠ version %s", p, st.ModTime().UnixNano(), v))
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	err := filepath.WalkDir(m.Dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(m.Dir, p)
		if err != nil || rel == "." {
			return err
		}
		if r := filepath.ToSlash(rel); !seen[r] && !isLocalOnly(r) {
			diffs = append(diffs, r+" : inconnu du distant")
		}
		return nil
	})
	return diffs, err
}
