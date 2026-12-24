package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Un site qui n'a plus de fascicule (pdf.booklet retiré, plus de voie choisie) ne garde pas l'ancien PDF dans le
// dossier de sortie : seuls les sites qui en ont encore gardent leur dossier (images en cache).
func TestBuildSitePDFsDropsStaleBooklet(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pdf-choices")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := safefs.Adopt(dir); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"foo/t-foo-voies-choisies.pdf", "bar/t-bar-voies-choisies.pdf"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("%PDF"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tp := &model.Topo{Sites: []*model.Site{{Slug: "foo"}, {Slug: "bar"}}}
	out, err := buildSitePDFs(context.Background(), tp, dir, false, func(*model.Topo, string) *render.Context { return nil },
		func(string) *model.Topo { return nil }, "choices")
	if err != nil || out != nil {
		t.Fatalf("sortie %v, erreur %v", out, err)
	}
	for _, f := range []string{"foo", "bar"} {
		if _, err := os.Lstat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s : ancien fascicule resté dans la sortie", f)
		}
	}
}
