package pdf_test

import (
	"context"
	"github.com/puppetmaster/topos/internal/safefs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

func newTopo(t *testing.T) (*model.Topo, *theme.Theme) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, c := range map[string]string{
		"topo.yaml":         "title: T\n",
		"sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	return topo, th
}

func render1(t *testing.T, topo *model.Topo, th *theme.Theme, out string) error {
	t.Helper()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second}
	return pdf.Renderer{}.Render(context.Background(), rc)
}

// F02 : des liens symboliques dans build/pdf (data.json, gabarit, polices, img) ne sont jamais suivis.
func TestPDFWritesDoNotFollowSymlinks(t *testing.T) {
	topo, th := newTopo(t)
	out := filepath.Join(topo.Dir, "build", "pdf")
	victims := t.TempDir()
	targets := map[string]string{}
	for _, f := range []string{"data.json", "topo.typ", "fonts/Kalam-Bold.ttf", "img/main.jpg"} {
		v := filepath.Join(victims, filepath.Base(f))
		if err := os.WriteFile(v, []byte("intact"), 0o644); err != nil {
			t.Fatal(err)
		}
		targets[f] = v
		p := filepath.Join(out, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(v, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := safefs.Adopt(out); err != nil { // sortie d'une génération précédente de topo
		t.Fatal(err)
	}
	// typst peut être absent : les écritures ont lieu avant son appel, c'est ce qui compte
	_ = render1(t, topo, th, out)
	for f, v := range targets {
		if b, _ := os.ReadFile(v); string(b) != "intact" {
			t.Errorf("%s : la cible du lien a été écrasée (%d octets)", f, len(b))
		}
	}
	if st, err := os.Lstat(filepath.Join(out, "data.json")); err != nil || !st.Mode().IsRegular() {
		t.Errorf("data.json devrait être un fichier ordinaire : %v %v", st, err)
	}
}

// F06 : build/pdf lui-même est un lien : refus, la cible est intacte.
func TestPDFRefusesSymlinkedOutputDir(t *testing.T) {
	topo, th := newTopo(t)
	victim := t.TempDir()
	keep := filepath.Join(victim, "précieux.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(topo.Dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(topo.Dir, "build", "pdf")
	if err := os.Symlink(victim, out); err != nil {
		t.Fatal(err)
	}
	if err := render1(t, topo, th, out); err == nil {
		t.Fatal("la sortie en lien symbolique aurait dû être refusée")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("la cible du lien a été modifiée : %v", err)
	}
}

// F05 : un identifiant de photo hostile n'est jamais utilisé dans un nom de fichier.
func TestPDFRejectsUnsafePhotoID(t *testing.T) {
	topo, th := newTopo(t)
	topo.Sectors[0].Photos = []model.Photo{{ID: "../../../pwn", File: "x.jpg", Abs: filepath.Join(topo.Dir, "x.jpg")}}
	out := filepath.Join(t.TempDir(), "pdf")
	if err := render1(t, topo, th, out); err == nil {
		t.Fatal("identifiant hostile accepté")
	}
	if _, err := os.Stat(filepath.Join(out, "..", "pwn.jpg")); err == nil {
		t.Error("fichier écrit hors de la sortie")
	}
}
