package hosting_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Recherche : voies et secteurs des espaces du compte seulement, sans accents.
func TestSearch(t *testing.T) {
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	n := time.Now().UnixNano() % 1e9
	mine, other := fmt.Sprintf("srcha%d", n), fmt.Sprintf("srchb%d", n)
	for _, slug := range []string{mine, other} {
		if err := pgstore.CreateWorkspace(ctx, pool, slug, "Club "+slug); err != nil {
			t.Fatal(err)
		}
		st, _ := pgstore.Open(ctx, pool, slug, pgstore.NewBlobs(pool))
		if _, err := mirror.Seed(ctx, st, filepath.Join("..", "..", "examples", "demo")); err != nil {
			t.Fatal(err)
		}
	}
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: "https://" + base, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a := h.Auth()
	u, _ := a.CreateUser(ctx, mine+"@exemple.org", "Lou", false)
	id, _, _ := a.WorkspaceID(ctx, mine)
	if err := a.Grant(ctx, id, u.ID, auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}, ""); err != nil {
		t.Fatal(err)
	}
	hits, err := h.Search(ctx, u, "PREMIERE marche")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Space != mine || len(hits[0].Routes) != 1 || hits[0].Routes[0].Num != "1" {
		t.Fatalf("voie : %+v", hits)
	}
	if hits[0].URL != "https://"+mine+"."+base+"/edit/site/demo/mur-echauffement" {
		t.Errorf("lien : %s", hits[0].URL)
	}
	if hits, _ := h.Search(ctx, u, "échauffement"); len(hits) != 1 || hits[0].Kind != "sector" {
		t.Errorf("secteur : %+v", hits)
	}
	if hits, _ := h.Search(ctx, u, "zzz introuvable"); len(hits) != 0 {
		t.Errorf("rien : %+v", hits)
	}
	if hits, _ := h.Search(ctx, u, "%"); len(hits) != 0 {
		t.Errorf("joker : %+v", hits)
	}
	// l'administrateur du service voit tous les espaces
	adm := auth.User{ID: u.ID, ServiceAdmin: true}
	if hits, _ := h.Search(ctx, adm, "premiere marche"); len(hits) < 2 {
		t.Errorf("administrateur : %d résultats", len(hits))
	}
}
