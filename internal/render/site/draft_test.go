package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Site en construction (draft: true) : à la publication (Topo.WithoutDrafts), aucune de ses pages n'est produite ;
// l'accueil et le menu le nomment, grisé et sans lien. Le topo garde ses adresses à plusieurs sites même s'il ne
// reste qu'un site publié. Sans WithoutDrafts (aperçu de l'éditeur), le site est là, avec la mention.
func TestDraftSite(t *testing.T) {
	dir := twoSiteTopo(t)
	p := filepath.Join(dir, "sites", "beta", "site.yaml")
	if err := os.WriteFile(p, []byte("name: Bêta\ndraft: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	render1 := func(publish bool) map[string][]byte {
		topo, err := model.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if publish {
			if topo, err = topo.WithoutDrafts(); err != nil {
				t.Fatal(err)
			}
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = th.Close() }()
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		defer func() { _ = cache.Close() }()
		out := filepath.Join(t.TempDir(), "site")
		if err := (Renderer{}).Render(context.Background(), &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		return fileList(t, out)
	}
	pub := render1(true)
	for f := range pub {
		if strings.HasPrefix(f, "beta/") {
			t.Errorf("page du site en construction publiée : %s", f)
		}
	}
	if _, ok := pub["alpha/index.html"]; !ok {
		t.Fatalf("le site publié n'a plus ses adresses à plusieurs sites : %v", names(pub))
	}
	home := string(pub["index.html"])
	if !strings.Contains(home, `class="card card-draft"`) || !strings.Contains(home, "Bêta") || !strings.Contains(home, "En construction") || strings.Contains(home, `href="beta/`) {
		t.Errorf("accueil : site en construction absent, ou avec un lien")
	}
	if !strings.Contains(string(pub["alpha/index.html"]), `class="nav-draft"`) {
		t.Error("menu : site en construction non nommé")
	}
	if strings.Contains(string(pub["voies.html"]), "X Bêta") {
		t.Error("index des voies : voies du site en construction publiées")
	}
	prev := render1(false)
	if _, ok := prev["beta/index.html"]; !ok {
		t.Errorf("aperçu : le site en construction doit rester consultable : %v", names(prev))
	}
	if !strings.Contains(string(prev["index.html"]), "card-draft-tag") {
		t.Error("aperçu : mention « En construction » absente de la carte")
	}
}
