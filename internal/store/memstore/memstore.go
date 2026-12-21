// Package memstore : store.Store en mémoire. Référence des tests (miroir, éditeur) et
// modèle de comportement de l'implémentation PostgreSQL : dossiers implicites (plus
// ceux créés par Mkdir), version = date en nanosecondes strictement croissante, comme
// la date de modification que le miroir pose sur ses fichiers.
package memstore

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/store"
)

type doc struct {
	data []byte
	ver  int64
}

// Mem : un espace en mémoire, sûr en concurrence. Le zéro n'est pas utilisable : New.
type Mem struct {
	mu   sync.Mutex
	tx   sync.Mutex
	docs map[string]doc
	dirs map[string]bool // dossiers créés par Mkdir (et leurs parents)
	last int64
}

// New : espace vide.
func New() *Mem { return &Mem{docs: map[string]doc{}, dirs: map[string]bool{}} }

// next : nouvelle version, strictement croissante (horloge, ou +1 si elle n'avance pas).
func (m *Mem) next() int64 {
	n := time.Now().UnixNano()
	if n <= m.last {
		n = m.last + 1
	}
	m.last = n
	return n
}

func ver(n int64) store.Version { return store.Version(strconv.FormatInt(n, 10)) }

// isDir : dossier explicite, ou préfixe d'un document.
func (m *Mem) isDir(p string) bool {
	if p == "" || m.dirs[p] {
		return true
	}
	pre := p + "/"
	for k := range m.docs {
		if strings.HasPrefix(k, pre) {
			return true
		}
	}
	return false
}

func parent(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func (m *Mem) Read(_ context.Context, p string) ([]byte, store.Version, error) {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return nil, "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[p]
	if !ok {
		return nil, "", store.ErrNotFound
	}
	return bytes.Clone(d.data), ver(d.ver), nil
}

func (m *Mem) Write(_ context.Context, p string, data []byte, base store.Version) (store.Version, error) {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[p]
	switch {
	case m.isDir(p):
		return "", store.ErrExists
	case base == store.Absent && ok:
		return "", store.ErrExists
	case base != store.Absent && base != store.Any && (!ok || ver(d.ver) != base):
		return "", store.ErrConflict
	}
	if ok && bytes.Equal(d.data, data) {
		return ver(d.ver), nil
	}
	n := m.next()
	m.docs[p] = doc{data: bytes.Clone(data), ver: n}
	return ver(n), nil
}

func (m *Mem) Delete(_ context.Context, p string, base store.Version) error {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[p]
	if !ok {
		return store.ErrNotFound
	}
	if base != store.Any && ver(d.ver) != base {
		return store.ErrConflict
	}
	delete(m.docs, p)
	m.keepParent(p)
	return nil
}

// keepParent : un dossier vidé reste (comme sur disque).
func (m *Mem) keepParent(p string) {
	if d := parent(p); d != "" {
		m.dirs[d] = true
	}
}

func (m *Mem) Rename(_ context.Context, from, to string) error {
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
	m.mu.Lock()
	defer m.mu.Unlock()
	_, isDoc := m.docs[from]
	isDir := m.isDir(from)
	if !isDoc && !isDir {
		return store.ErrNotFound
	}
	if _, ok := m.docs[to]; ok || m.isDir(to) {
		return store.ErrExists
	}
	if pd := parent(to); !m.isDir(pd) {
		return store.ErrNotFound
	}
	if isDoc {
		d := m.docs[from]
		delete(m.docs, from)
		m.docs[to] = d // la version suit le document (un fichier renommé garde sa date)
		m.keepParent(from)
		return nil
	}
	pre := from + "/"
	for k, d := range m.docs {
		if strings.HasPrefix(k, pre) {
			delete(m.docs, k)
			m.docs[to+"/"+k[len(pre):]] = d
		}
	}
	for k := range m.dirs {
		if k == from || strings.HasPrefix(k, pre) {
			delete(m.dirs, k)
			m.dirs[to+k[len(from):]] = true
		}
	}
	m.keepParent(from)
	return nil
}

func (m *Mem) RemoveAll(_ context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	pre := dir + "/"
	delete(m.docs, dir)
	for k := range m.docs {
		if strings.HasPrefix(k, pre) {
			delete(m.docs, k)
		}
	}
	for k := range m.dirs {
		if k == dir || strings.HasPrefix(k, pre) {
			delete(m.dirs, k)
		}
	}
	return nil
}

func (m *Mem) Mkdir(_ context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for d := dir; d != ""; d = parent(d) {
		if _, ok := m.docs[d]; ok {
			return store.ErrExists // un document barre le chemin
		}
	}
	for d := dir; d != ""; d = parent(d) {
		m.dirs[d] = true
	}
	return nil
}

func (m *Mem) List(_ context.Context, dir string) ([]store.Entry, error) {
	dir, err := store.CleanPath(dir, true)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.isDir(dir) {
		return nil, store.ErrNotFound
	}
	pre := ""
	if dir != "" {
		pre = dir + "/"
	}
	seen := map[string]store.Entry{}
	child := func(k string) (string, bool) {
		if !strings.HasPrefix(k, pre) || k == dir {
			return "", false
		}
		rest := k[len(pre):]
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			return rest[:i], true
		}
		return rest, false
	}
	for k, d := range m.docs {
		if n, sub := child(k); n != "" {
			if sub {
				seen[n] = store.Entry{Name: n, Dir: true}
			} else {
				seen[n] = store.Entry{Name: n, Size: int64(len(d.data)), Version: ver(d.ver)}
			}
		}
	}
	for k := range m.dirs {
		if n, _ := child(k); n != "" {
			if _, ok := seen[n]; !ok {
				seen[n] = store.Entry{Name: n, Dir: true}
			}
		}
	}
	out := make([]store.Entry, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Tx : accès exclusif ; pas d'annulation (comme le disque : la référence ne promet pas plus).
func (m *Mem) Tx(_ context.Context, fn func(store.Store) error) error {
	m.tx.Lock()
	defer m.tx.Unlock()
	return fn(m)
}

var _ store.Store = (*Mem)(nil)
