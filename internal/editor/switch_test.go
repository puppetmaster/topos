package editor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/recent"
)

// Navigation locale : dossiers ouverts et récents (nom, disparus), ouverture d'un récent
// toujours permise, d'un chemin tapé seulement si PathAllowed ; nouvelle bibliothèque ;
// le changement passe par Switch.
func TestLocalSwitcher(t *testing.T) {
	base := t.TempDir()
	lib := filepath.Join(base, "biblio")
	if err := model.CreateLibrary(lib, "Ma biblio"); err != nil {
		t.Fatal(err)
	}
	topo := filepath.Join(base, "autonome")
	if err := os.MkdirAll(topo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(topo, "topo.yaml"), []byte("title: \"Bouilland\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := &recent.List{}
	rec.Add(filepath.Join(base, "parti"))
	rec.Add(topo)
	var switched []string
	sw := &LocalSwitcher{Recent: rec, Current: func() string { return lib },
		Switch: func(d string) (string, error) { switched = append(switched, d); return "/edit", nil }}
	p, err := sw.Places(nil)
	if err != nil || len(p.Items) != 3 || p.OpenPath || p.Clone || p.New {
		t.Fatalf("places : %+v %v", p, err)
	}
	if it := p.Items[0]; it.Name != "Ma biblio" || !it.Current {
		t.Errorf("dossier ouvert : %+v", it)
	}
	if it := p.Items[1]; it.Name != "Bouilland" || it.Missing {
		t.Errorf("topo récent : %+v", it)
	}
	if it := p.Items[2]; !it.Missing {
		t.Errorf("dossier disparu : %+v", it)
	}
	ctx := context.Background()
	if _, err := sw.Open(ctx, topo); err != nil || len(switched) != 1 || switched[0] != topo {
		t.Fatalf("ouverture d'un récent : %v %v", switched, err)
	}
	other := filepath.Join(base, "inconnu")
	if _, err := sw.Open(ctx, other); !errors.Is(err, errNoSwitch) {
		t.Errorf("chemin tapé sans permission : %v", err)
	}
	sw.PathAllowed = true
	if _, err := sw.Open(ctx, other); err == nil || !strings.Contains(err.Error(), "ni un topo") {
		t.Errorf("dossier qui n'est pas un topo : %v", err)
	}
	nouv := filepath.Join(base, "nouvelle-biblio")
	if _, err := sw.New(ctx, "library", nouv, ""); err != nil || switched[len(switched)-1] != nouv {
		t.Fatalf("nouvelle bibliothèque : %v %v", switched, err)
	}
	if _, err := os.Stat(filepath.Join(nouv, model.LibraryFile)); err != nil {
		t.Error(err)
	}
	nt := filepath.Join(base, "nouveau-topo")
	if _, err := sw.New(ctx, "topo", nt, "Les Dentelles"); err != nil || switched[len(switched)-1] != nt {
		t.Fatalf("nouveau topo : %v %v", switched, err)
	}
	if b, err := os.ReadFile(filepath.Join(nt, "topo.yaml")); err != nil || !strings.Contains(string(b), "title: Les Dentelles") {
		t.Errorf("topo.yaml : %s %v", b, err)
	}
	if _, err := model.Load(nt); err != nil {
		t.Errorf("nouveau topo invalide : %v", err)
	}
	if tp, err := model.Load(nt); err == nil {
		if errs := topoErrors(tp); len(errs) != 0 {
			t.Errorf("nouveau topo avec des erreurs : %v", errs)
		}
	}
	if _, err := sw.New(ctx, "topo", nouv, ""); err == nil || !strings.Contains(err.Error(), "bibliothèque") {
		t.Errorf("topo dans une bibliothèque : %v", err)
	}
	if _, err := sw.New(ctx, "x", nt, ""); err == nil {
		t.Error("création inconnue acceptée")
	}
	sw.Forget(lib) // le dossier ouvert reste
	sw.Forget(filepath.Join(base, "parti"))
	if got := rec.Paths(); len(got) != 1 || got[0] != topo {
		t.Errorf("oubli : %v", got)
	}
}

// API : GET /api/switch, ouverture (réponse : adresse) ; sans Switcher, pas de route.
func TestSwitchAPI(t *testing.T) {
	s, dir := newTestServer(t)
	if w := do(s, "GET", "/api/switch", nil, ""); w.Code != 404 && w.Code != 405 {
		t.Fatalf("sans Switcher : %d", w.Code)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "topo.yaml"), []byte("title: Autre\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := &recent.List{}
	rec.Add(other)
	var to string
	s2, _ := newTestServerOpts(t, Options{Switcher: &LocalSwitcher{Recent: rec, Current: func() string { return dir },
		Switch: func(d string) (string, error) { to = d; return "/edit?x", nil }}})
	var p Places
	if w := do(s2, "GET", "/api/switch", nil, ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.Items) != 2 {
		t.Fatalf("places : %d %s", w.Code, w.Body)
	}
	w := do(s2, "POST", "/api/switch/open", nil, `{"path":"`+other+`"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"/edit?x"`) || to != other {
		t.Fatalf("ouverture : %d %s", w.Code, w.Body)
	}
	if w := do(s2, "POST", "/api/switch/open", nil, `{"path":"/etc"}`); w.Code != 403 {
		t.Errorf("chemin tapé : %d %s", w.Code, w.Body)
	}
}

// Copie par un serveur : https vers un hôte public seulement.
func TestPublicRepoURL(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []string{"http://1.1.1.1/a.git", "file:///etc", "https://u:p@1.1.1.1/a.git", "https://127.0.0.1/a.git",
		"https://10.0.0.1/a.git", "https://[::1]/a.git", "https://169.254.169.254/a", "https://1.1.1.1:8443/a.git", "https://localhost/a.git", "/srv/depot"} {
		if _, err := PublicRepoURL(ctx, bad); err == nil {
			t.Errorf("%s accepté", bad)
		}
	}
	if _, err := PublicRepoURL(ctx, "https://1.1.1.1/moi/topo.git"); err != nil {
		t.Errorf("adresse publique refusée : %v", err)
	}
}

// Service hébergé : la liste des espaces est une lecture ; ouvrir, copier ou créer sur le
// disque du serveur est fermé.
func TestSwitchHostedRoutes(t *testing.T) {
	if classify("GET /api/switch") != ActRead || hostedOff("GET /api/switch") {
		t.Error("liste des espaces : lecture permise")
	}
	for _, a := range []string{"open", "clone", "new", "forget"} {
		if !hostedOff("POST /api/switch/" + a) {
			t.Errorf("%s ouvert en mode hébergé", a)
		}
	}
}
