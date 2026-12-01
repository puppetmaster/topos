package memstore_test

import (
	"context"
	"testing"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/memstore"
	"github.com/puppetmaster/topos/internal/store/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (store.Store, func(string)) {
		m := memstore.New()
		return m, func(d string) {
			if err := m.Mkdir(context.Background(), d); err != nil {
				t.Fatal(err)
			}
		}
	})
}
