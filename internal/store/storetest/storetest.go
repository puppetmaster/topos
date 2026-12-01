// Package storetest : tests de conformité communs à toutes les implémentations de
// store.Store (disque aujourd'hui, base de données ensuite). Chaque implémentation
// les joue avec Run.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/puppetmaster/topos/internal/store"
)

// Run joue la suite sur des espaces vides fournis par fresh (un par sous-test). mkdir
// crée un dossier logique vide (les dossiers sont implicites dans une base, réels sur
// disque).
func Run(t *testing.T, fresh func(t *testing.T) (s store.Store, mkdir func(dir string))) {
	ctx := context.Background()

	t.Run("création, lecture, absent", func(t *testing.T) {
		s, mkdir := fresh(t)
		mkdir("sites/a/sectors")
		if _, _, err := s.Read(ctx, "topo.yaml"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("lecture d'un absent : %v", err)
		}
		v, err := s.Write(ctx, "topo.yaml", []byte("title: T\n"), store.Absent)
		if err != nil || v == "" || v == store.Any {
			t.Fatalf("création : %q %v", v, err)
		}
		if _, err := s.Write(ctx, "topo.yaml", []byte("title: U\n"), store.Absent); !errors.Is(err, store.ErrExists) {
			t.Errorf("recréation : %v", err)
		}
		b, rv, err := s.Read(ctx, "topo.yaml")
		if err != nil || string(b) != "title: T\n" || rv != v {
			t.Errorf("relecture : %q %q (attendu %q) %v", b, rv, v, err)
		}
		if _, err := s.Write(ctx, "sites/a/sectors/01-x.yaml", []byte("name: X\n"), store.Absent); err != nil {
			t.Errorf("création dans un sous-dossier : %v", err)
		}
	})

	t.Run("version : conflit, contenu identique, sans contrôle", func(t *testing.T) {
		s, _ := fresh(t)
		v1, err := s.Write(ctx, "a.yaml", []byte("x: 1\n"), store.Absent)
		if err != nil {
			t.Fatal(err)
		}
		v2, err := s.Write(ctx, "a.yaml", []byte("x: 2\n"), v1)
		if err != nil || v2 == v1 {
			t.Fatalf("mise à jour : %q -> %q %v", v1, v2, err)
		}
		if _, err := s.Write(ctx, "a.yaml", []byte("x: 3\n"), v1); !errors.Is(err, store.ErrConflict) {
			t.Errorf("version périmée acceptée : %v", err)
		}
		if v, err := s.Write(ctx, "a.yaml", []byte("x: 2\n"), v2); err != nil || v != v2 {
			t.Errorf("contenu identique : nouvelle version %q (attendu %q) %v", v, v2, err)
		}
		v3, err := s.Write(ctx, "a.yaml", []byte("x: 4\n"), store.Any)
		if err != nil || v3 == v2 {
			t.Errorf("sans contrôle : %q %v", v3, err)
		}
		if b, v, _ := s.Read(ctx, "a.yaml"); string(b) != "x: 4\n" || v != v3 {
			t.Errorf("après écriture sans contrôle : %q %q", b, v)
		}
		if v, err := s.Write(ctx, "neuf.yaml", []byte("n: 1\n"), store.Any); err != nil || v == "" {
			t.Errorf("création sans contrôle : %q %v", v, err)
		}
	})

	t.Run("suppression", func(t *testing.T) {
		s, _ := fresh(t)
		v, err := s.Write(ctx, "a.yaml", []byte("x: 1\n"), store.Absent)
		if err != nil {
			t.Fatal(err)
		}
		v2, err := s.Write(ctx, "a.yaml", []byte("x: 2\n"), v)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "a.yaml", v); !errors.Is(err, store.ErrConflict) {
			t.Errorf("suppression d'une version périmée : %v", err)
		}
		if err := s.Delete(ctx, "a.yaml", v2); err != nil {
			t.Errorf("suppression : %v", err)
		}
		if _, _, err := s.Read(ctx, "a.yaml"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("relecture après suppression : %v", err)
		}
		if err := s.Delete(ctx, "a.yaml", store.Any); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("suppression d'un absent : %v", err)
		}
	})

	t.Run("liste", func(t *testing.T) {
		s, mkdir := fresh(t)
		mkdir("sites/b")
		mkdir("sites/a/sectors")
		for _, p := range []string{"topo.yaml", "sites/a/site.yaml", "sites/a/sectors/02.yaml", "sites/a/sectors/01.yaml"} {
			if _, err := s.Write(ctx, p, []byte("k: v\n"), store.Absent); err != nil {
				t.Fatal(p, err)
			}
		}
		names := func(dir string) []string {
			es, err := s.List(ctx, dir)
			if err != nil {
				t.Fatalf("liste %q : %v", dir, err)
			}
			var out []string
			for _, e := range es {
				n := e.Name
				if e.Dir {
					n += "/"
				} else if e.Version == "" || e.Size != 5 {
					t.Errorf("%s/%s : version %q, taille %d", dir, e.Name, e.Version, e.Size)
				}
				out = append(out, n)
			}
			return out
		}
		if got := names(""); !slices.Equal(got, []string{"sites/", "topo.yaml"}) {
			t.Errorf("racine : %v", got)
		}
		if got := names("sites"); !slices.Equal(got, []string{"a/", "b/"}) {
			t.Errorf("sites : %v", got)
		}
		if got := names("sites/a/sectors"); !slices.Equal(got, []string{"01.yaml", "02.yaml"}) {
			t.Errorf("secteurs : %v", got)
		}
		if _, err := s.List(ctx, "nulle-part"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("dossier absent : %v", err)
		}
	})

	t.Run("chemins refusés", func(t *testing.T) {
		s, _ := fresh(t)
		for _, p := range []string{"", "/etc/passwd", "../x.yaml", "a/../../x", "a//b", "./a", "a\\b", "a\x00b", "a/\x01"} {
			if _, err := s.Write(ctx, p, []byte("x"), store.Any); !errors.Is(err, store.ErrBadPath) {
				t.Errorf("écriture %q : %v", p, err)
			}
			if _, _, err := s.Read(ctx, p); !errors.Is(err, store.ErrBadPath) {
				t.Errorf("lecture %q : %v", p, err)
			}
		}
		if _, err := s.List(ctx, "../"); !errors.Is(err, store.ErrBadPath) {
			t.Errorf("liste hors de l'espace : %v", err)
		}
	})

	t.Run("écritures concurrentes : une seule gagne", func(t *testing.T) {
		s, _ := fresh(t)
		v, err := s.Write(ctx, "a.yaml", []byte("x: 0\n"), store.Absent)
		if err != nil {
			t.Fatal(err)
		}
		const n = 8
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = s.Tx(ctx, func(tx store.Store) error {
					_, err := tx.Write(ctx, "a.yaml", fmt.Appendf(nil, "x: %d\n", i+1), v)
					if err == nil {
						mu.Lock()
						won++
						mu.Unlock()
					} else if !errors.Is(err, store.ErrConflict) {
						t.Errorf("écriture %d : %v", i, err)
					}
					return err
				})
			}()
		}
		wg.Wait()
		if won != 1 {
			t.Errorf("%d écritures sur la même version ont réussi (attendu 1)", won)
		}
	})
}
