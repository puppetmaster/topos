package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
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
	sw := &LocalSwitcher{Recent: rec, Current: func() string { return lib }, NoRoot: true,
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
	// même titre : le dossier distingue
	copie := filepath.Join(base, "copie")
	if err := os.MkdirAll(copie, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copie, "topo.yaml"), []byte("title: Bouilland\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec.Add(copie)
	if p, _ := sw.Places(nil); p.Items[1].Name != "Bouilland (copie)" || p.Items[2].Name != "Bouilland (autonome)" {
		t.Errorf("noms en double : %+v", p.Items)
	}
	rec.Forget(copie)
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
		if errs := topoErrors(tp, "fr"); len(errs) != 0 {
			t.Errorf("nouveau topo avec des erreurs : %v", errs)
		}
	}
	if _, err := sw.New(ctx, "topo", nouv, ""); err == nil || !strings.Contains(err.Error(), "bibliothèque") {
		t.Errorf("topo dans une bibliothèque : %v", err)
	}
	if _, err := sw.New(ctx, "x", nt, ""); err == nil {
		t.Error("création inconnue acceptée")
	}
	// sur le réseau : création à côté du dossier ouvert, d'après le titre seulement
	net := &LocalSwitcher{Recent: rec, Current: func() string { return lib }, Parent: base, NoRoot: true,
		Switch: func(d string) (string, error) { switched = append(switched, d); return "/edit", nil }}
	if p, _ := net.Places(nil); !p.New || !p.NewNamed || p.OpenPath {
		t.Errorf("réseau : %+v", p)
	}
	if _, err := net.New(ctx, "topo", "", "Vieux Château"); err != nil || switched[len(switched)-1] != filepath.Join(base, "vieux-chateau") {
		t.Fatalf("création sur le réseau : %v %v", switched, err)
	}
	if _, err := net.New(ctx, "topo", "", "Vieux Château"); err == nil {
		t.Error("dossier existant réutilisé")
	}
	if _, err := net.New(ctx, "topo", "/tmp/ailleurs", "X"); !errors.Is(err, errNoSwitch) {
		t.Errorf("chemin tapé sur le réseau : %v", err)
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
	s2, _ := newTestServerOpts(t, Options{Switcher: &LocalSwitcher{Recent: rec, Current: func() string { return dir }, NoRoot: true,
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

// Dossier des topos : tout ce qu'il contient est listé ; nouveau topo et copie s'y rangent
// d'après le titre ; sur le réseau, un dossier de la racine s'ouvre, pas un dossier d'ailleurs ;
// le dossier se change sur la machine seulement, jamais vers un topo.
func TestSwitchRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Topos")
	if err := os.MkdirAll(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "topo.yaml"), []byte("title: A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "pas-un-topo"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &recent.List{}
	rec.SetRoot(root)
	var to string
	sw := &LocalSwitcher{Recent: rec, Current: func() string { return "" }, Switch: func(d string) (string, error) { to = d; return "/edit", nil }}
	p, _ := sw.Places(nil)
	if len(p.Items) != 1 || p.Items[0].Name != "A" || !p.New || !p.NewNamed || !p.Clone || p.Parent != root || p.RootSet {
		t.Fatalf("places : %+v", p)
	}
	ctx := context.Background()
	if _, err := sw.New(ctx, "topo", "", "Le Saussois"); err != nil || to != filepath.Join(root, "le-saussois") {
		t.Fatalf("nouveau topo : %q %v", to, err)
	}
	if _, err := sw.Open(ctx, filepath.Join(root, "a")); err != nil || to != filepath.Join(root, "a") {
		t.Errorf("dossier de la racine (réseau) : %q %v", to, err)
	}
	if _, err := sw.Open(ctx, t.TempDir()); !errors.Is(err, errNoSwitch) {
		t.Errorf("dossier hors racine (réseau) : %v", err)
	}
	if err := sw.SetRoot(ctx, t.TempDir()); !errors.Is(err, errNoSwitch) {
		t.Errorf("changer la racine sur le réseau : %v", err)
	}
	sw.PathAllowed = true
	if err := sw.SetRoot(ctx, filepath.Join(root, "a")); err == nil {
		t.Error("racine dans un topo acceptée")
	}
	autre := filepath.Join(t.TempDir(), "Escalade")
	if err := sw.SetRoot(ctx, autre); err != nil || rec.Root() != autre {
		t.Fatalf("nouvelle racine : %q %v", rec.Root(), err)
	}
	if p, _ := sw.Places(nil); !p.RootSet || p.Parent != autre {
		t.Errorf("places après changement : %+v", p)
	}
}

// Copie par un serveur : git se connecte aux seules adresses vérifiées (pas de seconde
// résolution, donc pas de DNS rebinding vers le réseau interne).
func TestServerCloneEnvPinsAddresses(t *testing.T) {
	u, _ := url.Parse("https://depot.example/moi/topo.git")
	env := serverCloneEnv(u, []net.IP{net.ParseIP("1.1.1.1"), net.ParseIP("2606:4700::1111")}, "")
	want := map[string]bool{
		"GIT_CONFIG_COUNT=3":                                             true,
		"GIT_CONFIG_KEY_2=http.curloptResolve":                           true,
		"GIT_CONFIG_VALUE_2=depot.example:443:1.1.1.1,[2606:4700::1111]": true,
		"GIT_CONFIG_VALUE_0=false":                                       true,
		"GIT_CONFIG_PARAMETERS=":                                         true,
	}
	for _, e := range env {
		delete(want, e)
	}
	if len(want) > 0 {
		t.Errorf("manquent %v dans %v", want, env)
	}
	// adresse littérale : rien à figer
	u2, _ := url.Parse("https://1.1.1.1/moi/topo.git")
	for _, e := range serverCloneEnv(u2, []net.IP{net.ParseIP("1.1.1.1")}, "jeton") {
		if strings.Contains(e, "curloptResolve") || e == "GIT_CONFIG_COUNT=3" {
			t.Errorf("adresse littérale : %s", e)
		}
	}
	if _, ips, err := publicRepo(context.Background(), "https://1.1.1.1/moi/topo.git"); err != nil || len(ips) != 1 {
		t.Errorf("publicRepo : %v %v", ips, err)
	}
}
