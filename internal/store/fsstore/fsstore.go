// Package fsstore : store.Store sur un dossier du disque, le fonctionnement
// autonome de topo. La version d'un document est sa date de modification en
// nanosecondes. Les règles d'écriture sont celles de l'éditeur depuis toujours
// (voir Write) : remplacement atomique, sauvegarde .bak de la session, date
// strictement croissante, lien jamais suivi à l'écriture.
package fsstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store"
)

// FS : un dossier racine. Le zéro n'est pas utilisable : New.
type FS struct {
	root string
	tx   *sync.Mutex
}

// New ouvre (sans rien vérifier) le dossier dir comme espace.
func New(dir string) *FS {
	dir = filepath.Clean(dir)
	m, _ := txLocks.LoadOrStore(dir, &sync.Mutex{})
	return &FS{root: dir, tx: m.(*sync.Mutex)}
}

// txLocks : un verrou de Tx par dossier racine (partagé entre les FS d'un même dossier).
var txLocks sync.Map

// Root : le dossier racine.
func (f *FS) Root() string { return f.root }

// Hook : point d'arrêt des tests (nil hors tests), voir model.TestHook :
// « read:after-stat », « write:before-commit », « write:after-commit ».
var Hook func(point string)

func hook(p string) {
	if h := Hook; h != nil {
		h(p)
	}
}

// VersionOf : version d'une date de modification (0 : store.Any, l'absence de contrôle
// historique de l'éditeur).
func VersionOf(nano int64) store.Version {
	if nano == 0 {
		return store.Any
	}
	return store.Version(strconv.FormatInt(nano, 10))
}

// Nano : date de modification d'une version de ce stockage (0 si la version n'en est pas une).
func Nano(v store.Version) int64 {
	n, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (f *FS) abs(p string, dir bool) (string, error) {
	p, err := store.CleanPath(p, dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(f.root, filepath.FromSlash(p)), nil
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w : %w", store.ErrNotFound, err)
	}
	return err
}

// Read lit le document et la date de modification de CE contenu (voir ReadStable).
// Un lien est suivi à la lecture (un secteur peut être un lien vers un autre dossier).
func (f *FS) Read(_ context.Context, p string) ([]byte, store.Version, error) {
	a, err := f.abs(p, false)
	if err != nil {
		return nil, "", err
	}
	data, mt, err := ReadStable(os.Stat, os.ReadFile, a)
	if err != nil {
		return nil, "", notFound(err)
	}
	return data, VersionOf(mt), nil
}

// ReadStable lit name et renvoie son contenu avec la date de modification (ns) de CE
// contenu : la date est lue avant, puis vérifiée après la lecture (même fichier, même
// date, même taille) ; sinon on recommence. Une date qui n'est pas celle du contenu
// renvoyé laisserait un client écraser une version qu'il n'a jamais vue : en cas de
// doute, store.ErrConflict.
func ReadStable(stat func(string) (fs.FileInfo, error), read func(string) ([]byte, error), name string) ([]byte, int64, error) {
	for range 5 {
		st1, err := stat(name)
		if err != nil {
			return nil, 0, err
		}
		hook("read:after-stat")
		data, err := read(name)
		if err != nil {
			return nil, 0, err
		}
		st2, err := stat(name)
		if err != nil {
			return nil, 0, err
		}
		if os.SameFile(st1, st2) && st1.ModTime().Equal(st2.ModTime()) && st1.Size() == st2.Size() {
			return data, st1.ModTime().UnixNano(), nil
		}
	}
	return nil, 0, store.ErrConflict
}

// bakDone : fichiers dont la sauvegarde .bak de la session a déjà été faite (voir Write).
var bakDone sync.Map

// Write remplace le document par data (atomiquement), sans suivre de lien, et renvoie
// la nouvelle version. Les dossiers manquants ne sont pas créés.
//
// Sauvegarde : <fichier>.bak garde l'état d'AVANT la première modification de ce
// fichier par ce processus (donc par session d'édition) ; les écritures suivantes ne
// la touchent plus. Avec l'enregistrement automatique, une sauvegarde réécrite à
// chaque fois ne vaudrait rien.
//
// Écriture inchangée : si data est identique au contenu actuel, rien n'est écrit (ni
// fichier, ni .bak, ni date de modification) ; la version renvoyée est celle du
// contenu lu (jamais celle d'une version qu'on n'a pas comparée).
//
// base : version du contenu dont data est tiré. Le fichier doit encore l'avoir au
// moment d'écrire (store.ErrConflict sinon) : une modification faite hors de
// l'éditeur entre la lecture et l'écriture n'est jamais écrasée.
//
// Date : posée sur le fichier temporaire AVANT le renommage (jamais d'instant où le
// nouveau contenu porte l'ancienne date) ; strictement postérieure à celle de
// l'ancien contenu même sur un système de fichiers à horloge grossière. La version
// renvoyée est celle du fichier écrit, relue sur le temporaire.
func (f *FS) Write(_ context.Context, p string, data []byte, base store.Version) (store.Version, error) {
	a, err := f.abs(p, false)
	if err != nil {
		return "", err
	}
	mt, err := writeBytes(a, data, base)
	if err != nil {
		return "", err
	}
	return VersionOf(mt), nil
}

func writeBytes(abs string, data []byte, base store.Version) (int64, error) {
	// Toutes les écritures se font dans le dossier du document, par fichier
	// temporaire + renommage : un lien (.bak, document) est remplacé et jamais suivi.
	dir, name := filepath.Split(abs)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	mode := os.FileMode(0o644)
	var oldMTime time.Time
	old, oldNano, oldErr := ReadStable(root.Stat, root.ReadFile, name)
	if oldErr == nil {
		oldMTime = time.Unix(0, oldNano)
		if st, err := root.Stat(name); err == nil {
			mode = st.Mode().Perm()
		}
	}
	if errors.Is(oldErr, store.ErrConflict) {
		return 0, oldErr // fichier qui change sous nos yeux
	}
	switch {
	case base == store.Absent:
		if oldErr == nil {
			return 0, store.ErrExists
		}
		if _, err := os.Lstat(abs); err == nil {
			return 0, store.ErrExists // lien (vers l'extérieur) : présent aussi
		}
	case base != store.Any:
		want := Nano(base)
		if oldErr == nil && oldNano != want {
			return 0, store.ErrConflict
		}
		if oldErr != nil {
			// lien vers un fichier hors du dossier (remplacé, jamais suivi) : la version de
			// référence est la date de sa cible, lue comme Read l'a lue
			if st, err := os.Stat(abs); err != nil || st.ModTime().UnixNano() != want {
				return 0, store.ErrConflict
			}
		}
	}
	if oldErr == nil && bytes.Equal(old, data) {
		return oldNano, nil // aucun changement réel
	}
	if _, done := bakDone.LoadOrStore(filepath.Clean(abs), true); !done && oldErr == nil {
		// la sauvegarde garde le mode du fichier d'origine (un secteur en 0600 reste privé)
		if err := safefs.WriteFile(root, name+".bak", old, mode); err != nil {
			bakDone.Delete(filepath.Clean(abs))
			return 0, fmt.Errorf("écriture de la sauvegarde : %w", err)
		}
	}
	w, err := safefs.Create(root, name, mode)
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return 0, err
	}
	nm := time.Now()
	if !oldMTime.IsZero() && !nm.After(oldMTime) {
		nm = oldMTime.Add(time.Microsecond)
	}
	hook("write:before-commit")
	// Dernier contrôle, au plus près du renommage : le fichier n'a pas bougé depuis la lecture.
	if oldErr == nil {
		if st, err := root.Stat(name); err != nil || st.ModTime().UnixNano() != oldNano {
			w.Abort()
			return 0, store.ErrConflict
		}
	}
	mt, err := w.CommitAt(nm)
	hook("write:after-commit")
	return mt, err
}

// Delete supprime le document (le lien lui-même, jamais sa cible) s'il a encore la version base.
func (f *FS) Delete(_ context.Context, p string, base store.Version) error {
	a, err := f.abs(p, false)
	if err != nil {
		return err
	}
	dir, name := filepath.Split(a)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return notFound(err)
	}
	defer func() { _ = root.Close() }()
	if _, err := root.Lstat(name); err != nil {
		return notFound(err)
	}
	if base != store.Any {
		st, err := os.Stat(a)
		if err != nil || VersionOf(st.ModTime().UnixNano()) != base {
			return store.ErrConflict
		}
	}
	return notFound(root.Remove(name))
}

// openRoot ouvre la racine de l'espace : les opérations de dossier ne suivent aucun lien
// qui en sort (os.Root), comme les créations et suppressions de l'éditeur depuis toujours.
func (f *FS) openRoot() (*os.Root, error) { return os.OpenRoot(f.root) }

// Rename déplace un document ou un dossier dans l'espace (le lien lui-même, jamais sa cible).
func (f *FS) Rename(_ context.Context, from, to string) error {
	from, err := store.CleanPath(from, false)
	if err != nil {
		return err
	}
	if to, err = store.CleanPath(to, false); err != nil {
		return err
	}
	if store.Within(from, to) {
		return fmt.Errorf("%w : %s déplacé dans lui-même", store.ErrBadPath, from)
	}
	root, err := f.openRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if _, err := root.Lstat(from); err != nil {
		return notFound(err)
	}
	if _, err := root.Lstat(to); err == nil {
		return store.ErrExists
	}
	return root.Rename(from, to)
}

// RemoveAll supprime un dossier et son contenu, sans jamais suivre de lien.
func (f *FS) RemoveAll(_ context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	root, err := f.openRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return safefs.RemoveAll(root, dir)
}

// Mkdir crée le dossier et ses parents (un lien rencontré en chemin est refusé).
func (f *FS) Mkdir(_ context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	root, err := f.openRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return safefs.MkdirAll(root, dir, 0o755)
}

// List : entrées directes du dossier, triées par nom ; un lien est décrit par sa cible.
func (f *FS) List(_ context.Context, dir string) ([]store.Entry, error) {
	a, err := f.abs(dir, true)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(a)
	if err != nil {
		return nil, notFound(err)
	}
	out := make([]store.Entry, 0, len(des))
	for _, de := range des {
		st, err := os.Stat(filepath.Join(a, de.Name()))
		if err != nil {
			continue // lien cassé
		}
		e := store.Entry{Name: de.Name(), Dir: st.IsDir()}
		if !e.Dir {
			e.Size, e.Version = st.Size(), VersionOf(st.ModTime().UnixNano())
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Tx : accès exclusif (dans ce processus) aux écritures enchaînées de l'espace. Pas
// d'annulation : le disque n'est pas transactionnel.
func (f *FS) Tx(_ context.Context, fn func(store.Store) error) error {
	f.tx.Lock()
	defer f.tx.Unlock()
	return fn(f)
}

// Split : dossier racine et chemin logique d'un fichier absolu, pour les appelants
// qui raisonnent encore en chemins de fichiers.
func Split(abs string) (root, p string) {
	d, n := filepath.Split(filepath.Clean(abs))
	return filepath.Clean(d), path.Clean(n)
}

var _ store.Store = (*FS)(nil)
