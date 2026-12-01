package editor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/store/memstore"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Mode hébergé (docs/hebergement.md § 3) : l'éditeur travaille sur un miroir monté.
// Chaque écriture passe par le Store distant (ici en mémoire, comme la future base)
// puis la copie locale ; après chaque opération, les deux sont identiques et la date
// de chaque fichier est sa version distante.
func TestEditorOnMountedMirror(t *testing.T) {
	ctx := context.Background()
	s, dir := newTestServer(t)
	if err := os.WriteFile(filepath.Join(dir, "images", "p.jpg"), jpegBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	remote := memstore.New()
	if _, err := mirror.Seed(ctx, remote, dir); err != nil {
		t.Fatal(err)
	}
	m, err := mirror.New(remote, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	unmount, err := mount.Mount(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	defer unmount()
	same := func(step string) {
		t.Helper()
		d, err := m.Check(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range d {
			t.Errorf("%s : %s", step, x)
		}
	}
	remoteHas := func(p, want string) {
		t.Helper()
		b, _, err := remote.Read(ctx, p)
		if err != nil {
			t.Errorf("distant %s : %v", p, err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("distant %s : %q ne contient pas %q", p, b, want)
		}
	}

	// enregistrement d'un secteur (writeBytes)
	sec := getSec(t, s)
	if w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(sec.MTime), "Renommé")); w.Code != 200 {
		t.Fatalf("enregistrement : %d %s", w.Code, w.Body)
	}
	remoteHas("sectors/01-a.yaml", "Renommé")
	same("enregistrement")

	// une autre instance a écrit en base, ce miroir est en retard : conflit, rien d'écrasé
	_, v, _ := remote.Read(ctx, "sectors/01-a.yaml")
	if _, err := remote.Write(ctx, "sectors/01-a.yaml", []byte("name: Ailleurs\nroutes: []\n"), v); err != nil {
		t.Fatal(err)
	}
	sec = getSec(t, s) // lit le miroir, pas encore à jour
	if w := do(s, "POST", "/api/sector/a", nil, sectorBody(itoa(sec.MTime), "Moi")); w.Code != 409 {
		t.Errorf("écriture sur un miroir en retard : %d (attendu 409)", w.Code)
	}
	remoteHas("sectors/01-a.yaml", "Ailleurs")
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	same("synchro après écriture d'une autre instance")

	// envoi d'une photo (nom réservé, fichier binaire, ajout au secteur)
	sec = getSec(t, s)
	if w := upload(t, s, map[string]string{"mtime": itoa(sec.MTime)}, "Falaise.jpg", jpegBytes(t, 60, 40)); w.Code != 200 {
		t.Fatalf("envoi de photo : %d %s", w.Code, w.Body)
	}
	if es, err := remote.List(ctx, "images"); err != nil || len(es) < 2 {
		t.Errorf("photo absente du distant : %v %v", es, err)
	}
	same("envoi de photo")

	// création d'un secteur, puis suppression (corbeille)
	if w := do(s, "POST", "/api/sectors", nil, `{"name":"Grand Mur"}`); w.Code != 200 {
		t.Fatalf("création : %d %s", w.Code, w.Body)
	}
	remoteHas("sectors/02-grand-mur.yaml", "Grand Mur")
	same("création de secteur")
	if w := do(s, "POST", "/api/sector/grand-mur/delete", nil, `{"name":"Grand Mur"}`); w.Code != 200 {
		t.Fatalf("suppression : %d %s", w.Code, w.Body)
	}
	if _, _, err := remote.Read(ctx, "sectors/02-grand-mur.yaml"); err == nil {
		t.Error("secteur supprimé encore présent dans le distant")
	}
	same("suppression de secteur")

	// ordre des secteurs (topo.yaml)
	if w := do(s, "POST", "/api/sectors/order", nil, `{"slugs":["a"],"topo_mtime":"`+topoMT(t, dir)+`"}`); w.Code != 200 {
		t.Fatalf("ordre : %d %s", w.Code, w.Body)
	}
	same("ordre des secteurs")
}

// Même chose sur une bibliothèque : création, renommage, duplication et suppression
// de topos, création et suppression de sites, pages de site.
func TestLibraryOnMountedMirror(t *testing.T) {
	ctx := context.Background()
	s, lib := libServer(t, nil)
	remote := memstore.New()
	if _, err := mirror.Seed(ctx, remote, lib); err != nil {
		t.Fatal(err)
	}
	m, err := mirror.New(remote, lib)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	unmount, err := mount.Mount(lib, m)
	if err != nil {
		t.Fatal(err)
	}
	defer unmount()
	steps := []struct{ name, url, body string }{
		{"création de topo", "/api/library/topos", `{"title":"Nouveau topo","sites":["b","a"]}`},
		{"renommage de topo", "/api/library/topos/t1/rename", `{"title":"Topo Un bis"}`},
		{"duplication de topo", "/api/library/topos/t1/duplicate", `{"title":"Copie de un"}`},
		{"sites d'un topo", "/api/library/topos/t2/sites", `{"sites":["a","c"]}`},
		{"suppression de topo", "/api/library/topos/copie-de-un/delete", `{"title":"Copie de un"}`},
		{"création de site", "/api/library/sites", `{"name":"Site D","sector":"Premier","add_to":"t1"}`},
		{"page de site", "/api/t/t1/site/a/pages", `{"title":"Histoire du site"}`},
		{"suppression de page", "/api/t/t1/site/a/page/histoire-du-site/delete", `{"title":"Histoire du site"}`},
	}
	for _, st := range steps {
		if w := do(s, "POST", st.url, nil, st.body); w.Code != 200 {
			t.Fatalf("%s : %d %s", st.name, w.Code, w.Body)
		}
		d, err := m.Check(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range d {
			t.Errorf("%s : %s", st.name, x)
		}
	}
	if _, _, err := remote.Read(ctx, "topos/nouveau-topo/topo.yaml"); err != nil {
		t.Errorf("topo créé absent du distant : %v", err)
	}
	if _, _, err := remote.Read(ctx, "topos/copie-de-un/topo.yaml"); err == nil {
		t.Error("topo supprimé encore dans le distant")
	}
}
