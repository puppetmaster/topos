// Package blob : stockage des binaires d'un espace hébergé (photos, illustrations,
// polices), adressés par une clé ; implémentations : Mem (tests) et s3blob (S3 :
// SeaweedFS, Garage…). Réservé au service hébergé (cmd/croquis-host).
package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
)

// ErrNotFound : clé inconnue.
var ErrNotFound = errors.New("binaire introuvable")

// Store : binaires par clé. Put écrase ; une clé dérivée du contenu (sha256) rend les
// écritures idempotentes.
type Store interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Open(ctx context.Context, key string) (ReadSeekCloser, int64, error)
	Delete(ctx context.Context, key string) error
}

// ReadSeekCloser : binaire ouvert pour une diffusion sans charger son contenu entier.
type ReadSeekCloser interface {
	io.ReadSeeker
	io.Closer
}

type memReader struct {
	*bytes.Reader
}

func (*memReader) Close() error { return nil }

// Mem : binaires en mémoire.
type Mem struct {
	mu sync.Mutex
	m  map[string][]byte
}

// NewMem : stockage vide.
func NewMem() *Mem { return &Mem{m: map[string][]byte{}} }

func (b *Mem) Put(_ context.Context, key string, data []byte, _ string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m[key] = bytes.Clone(data)
	return nil
}

func (b *Mem) Get(_ context.Context, key string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.m[key]
	if !ok {
		return nil, ErrNotFound
	}
	return bytes.Clone(d), nil
}

func (b *Mem) Open(_ context.Context, key string) (ReadSeekCloser, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.m[key]
	if !ok {
		return nil, 0, ErrNotFound
	}
	r := &memReader{Reader: bytes.NewReader(bytes.Clone(d))}
	return r, int64(len(d)), nil
}

func (b *Mem) Delete(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.m, key)
	return nil
}

// Len : nombre de binaires (tests).
func (b *Mem) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.m)
}
