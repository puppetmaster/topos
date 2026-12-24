package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/puppetmaster/topos/internal/store/memstore"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Service hébergé : la page Apparence écrit dans le Store (pas seulement dans le miroir),
// si bien que le thème survit à une synchronisation, qu'un second enregistrement marche
// et que le topo reste publiable (A-02 de l'audit).
func TestHostedThemeSavePublish(t *testing.T) {
	ctx := context.Background()
	const o = "https://club.topos.test"
	s, _ := hostedServer(t, map[string]string{
		"topo.yaml":         "title: T\n",
		"sectors/01-a.yaml": "name: A\nroutes:\n  - num: \"1\"\n    name: V\n",
	})
	dir := s.opts.Dir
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

	save := func(mode, topoMT, themeMT, color string) map[string]any {
		t.Helper()
		body := `{"mode":"` + mode + `","topo_mtime":"` + topoMT + `","theme_mtime":"` + themeMT + `","overrides":{"colors":{"accent":"` + color + `"}}}`
		w := hreq(s, "admin", "POST", "/api/theme", body, o)
		if w.Code != 200 {
			t.Fatalf("POST /api/theme (%s) : %d %s", mode, w.Code, w.Body)
		}
		var m map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	// premier enregistrement : crée theme/theme.yaml et règle « theme: theme »
	m1 := save("embedded", mtStr(t, filepath.Join(dir, "topo.yaml")), "0", "#112233")
	if _, _, err := remote.Read(ctx, "theme/theme.yaml"); err != nil {
		t.Fatalf("theme/theme.yaml absent du Store : %v", err)
	}
	// la synchronisation ne l'efface pas
	if _, err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme", "theme.yaml")); err != nil {
		t.Fatalf("theme.yaml effacé par Sync : %v", err)
	}
	if d, err := m.Check(ctx); err != nil || len(d) > 0 {
		t.Fatalf("miroir et Store diffèrent : %v %v", d, err)
	}
	// second enregistrement : le thème est local, modifiable
	m2 := save("local", mtStr(t, filepath.Join(dir, "topo.yaml")), mtStr(t, filepath.Join(dir, "theme", "theme.yaml")), "#445566")
	if m2["mode"] != "local" || m1["mode"] == "external" {
		t.Errorf("modes : %v puis %v", m1["mode"], m2["mode"])
	}
	// publication : le thème local réduit à theme.yaml est permis
	site, cleanup, err := BuildSite(ctx, BuildOptions{Dir: dir, TmpDir: t.TempDir(), EmbeddedThemeOnly: true})
	if err != nil {
		t.Fatalf("publication : %v", err)
	}
	cleanup()
	_ = site
}
