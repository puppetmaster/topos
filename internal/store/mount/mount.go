// Package mount aiguille les écritures d'un espace vers le store.Store monté sur son
// dossier (le miroir local du service hébergé, voir docs/hebergement.md § 3).
//
// Rien n'est monté en autonome : chaque fonction fait alors exactement l'opération
// disque d'avant (safefs, os.Root), si bien que topo se comporte à l'identique.
// Monté, la même opération passe par le Store (base puis copie locale) avec le
// chemin logique relatif au dossier monté. Les lectures ne passent jamais par ici :
// elles lisent le dossier (le miroir).
package mount

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store"
)

type point struct {
	dir string
	st  store.Store
}

var (
	mu     sync.RWMutex
	points []point // le plus long dossier d'abord
)

// Mount monte st sur le dossier dir (absolu après nettoyage) ; renvoie le démontage.
// Un dossier déjà monté est remplacé.
func Mount(dir string, st store.Store) (unmount func(), err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	points = slicesDelete(points, dir)
	points = append(points, point{dir, st})
	sort.Slice(points, func(i, j int) bool { return len(points[i].dir) > len(points[j].dir) })
	return func() {
		mu.Lock()
		defer mu.Unlock()
		points = slicesDelete(points, dir)
	}, nil
}

func slicesDelete(ps []point, dir string) []point {
	out := ps[:0]
	for _, p := range ps {
		if p.dir != dir {
			out = append(out, p)
		}
	}
	return out
}

// Of renvoie le Store monté qui contient le chemin absolu abs et le chemin logique de
// abs dans cet espace (ok faux : rien de monté, écrire le disque comme avant). Le
// dossier monté lui-même n'a pas de chemin logique : ok faux.
func Of(abs string) (st store.Store, rel string, ok bool) {
	mu.RLock()
	defer mu.RUnlock()
	if len(points) == 0 {
		return nil, "", false
	}
	a, err := filepath.Abs(abs)
	if err != nil {
		return nil, "", false
	}
	for _, p := range points {
		r, err := filepath.Rel(p.dir, a)
		if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			continue
		}
		return p.st, filepath.ToSlash(r), true
	}
	return nil, "", false
}

// Active : au moins un espace est monté (service hébergé).
func Active() bool {
	mu.RLock()
	defer mu.RUnlock()
	return len(points) > 0
}

func under(root *os.Root, name string) (store.Store, string, bool) {
	if !Active() {
		return nil, "", false
	}
	return Of(filepath.Join(root.Name(), filepath.FromSlash(name)))
}

var bg = context.Background()

// asFS : les appelants testent errors.Is(err, fs.ErrNotExist / fs.ErrExist) comme sur disque.
func asFS(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return errors.Join(err, fs.ErrNotExist)
	case errors.Is(err, store.ErrExists):
		return errors.Join(err, fs.ErrExist)
	}
	return err
}

// WriteFile : safefs.WriteFile (création ou remplacement, atomique, dossiers créés).
func WriteFile(root *os.Root, name string, data []byte, mode fs.FileMode) error {
	if st, rel, ok := under(root, name); ok {
		if d := path.Dir(rel); d != "." {
			if err := st.Mkdir(bg, d); err != nil {
				return asFS(err)
			}
		}
		_, err := st.Write(bg, rel, data, store.Any)
		return asFS(err)
	}
	return safefs.WriteFile(root, name, data, mode)
}

// MkdirAll : safefs.MkdirAll.
func MkdirAll(root *os.Root, name string, perm fs.FileMode) error {
	if st, rel, ok := under(root, name); ok {
		return asFS(st.Mkdir(bg, rel))
	}
	return safefs.MkdirAll(root, name, perm)
}

// RemoveAll : safefs.RemoveAll.
func RemoveAll(root *os.Root, name string) error {
	if st, rel, ok := under(root, name); ok {
		return asFS(st.RemoveAll(bg, rel))
	}
	return safefs.RemoveAll(root, name)
}

// Remove : root.Remove d'un fichier.
func Remove(root *os.Root, name string) error {
	if st, rel, ok := under(root, name); ok {
		return asFS(st.Delete(bg, rel, store.Any))
	}
	return root.Remove(name)
}

// RemoveFile : os.Remove d'un fichier désigné par son chemin absolu.
func RemoveFile(abs string) error {
	if st, rel, ok := Of(abs); ok {
		return asFS(st.Delete(bg, rel, store.Any))
	}
	return os.Remove(abs)
}

// Rename : root.Rename (document ou dossier).
func Rename(root *os.Root, from, to string) error {
	if st, rel, ok := under(root, from); ok {
		_, relTo, ok2 := under(root, to)
		if !ok2 {
			return i18n.New("renommage hors de l'espace monté")
		}
		return asFS(st.Rename(bg, rel, relTo))
	}
	return root.Rename(from, to)
}

// Reserve : safefs.Reserve (nom libre dir/stem+ext, stem-2+ext… réservé par un
// document vide créé en exclusivité ; l'appelant le remplace par WriteFile).
func Reserve(root *os.Root, dir, stem, ext string) (string, error) {
	st, relDir, ok := under(root, dir)
	if !ok {
		if dir == "." || dir == "" {
			if st, _, ok = under(root, "x"); ok {
				relDir = ""
			}
		}
	}
	if !ok {
		return safefs.Reserve(root, dir, stem, ext)
	}
	if relDir != "" {
		if err := st.Mkdir(bg, relDir); err != nil {
			return "", asFS(err)
		}
	}
	name := stem + ext
	for n := 2; n < 10000; n++ {
		rel := path.Join(relDir, name)
		_, err := st.Write(bg, rel, nil, store.Absent)
		if err == nil {
			return path.Join(dir, name), nil
		}
		if !errors.Is(err, store.ErrExists) {
			return "", asFS(err)
		}
		name = stemN(stem, n, ext)
	}
	return "", i18n.New("aucun nom libre")
}

func stemN(stem string, n int, ext string) string { return stem + "-" + strconv.Itoa(n) + ext }

// CopyFrom : safefs.CopyFrom (contenu de r dans name, atomique).
func CopyFrom(root *os.Root, name string, r io.Reader, mode fs.FileMode) error {
	if _, _, ok := under(root, name); ok {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		return WriteFile(root, name, data, mode)
	}
	return safefs.CopyFrom(root, name, r, mode)
}
