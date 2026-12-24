package pdf_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/safefs"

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
	topo.Sites[0].Sectors[0].Photos = []model.Photo{{ID: "../../../pwn", File: "x.jpg", Abs: filepath.Join(topo.Dir, "x.jpg")}}
	out := filepath.Join(t.TempDir(), "pdf")
	if err := render1(t, topo, th, out); err == nil {
		t.Fatal("identifiant hostile accepté")
	}
	if _, err := os.Stat(filepath.Join(out, "..", "pwn.jpg")); err == nil {
		t.Error("fichier écrit hors de la sortie")
	}
}

func TestParseScope(t *testing.T) {
	for in, want := range map[string][2]string{
		"": {"", ""}, "front": {"front", ""}, "sample": {"sample", ""}, "sector:td-moins": {"sector", "td-moins"}, "sector:site-a/td-moins": {"sector", "site-a/td-moins"},
	} {
		k, s, err := pdf.ParseScope(in)
		if err != nil || k != want[0] || s != want[1] {
			t.Errorf("%q : %q %q %v", in, k, s, err)
		}
	}
	for _, bad := range []string{"all", "sector:", "sector:../x", "sector:A B", "Front", "sector:a/b/c", "sector:a/", "sector:/b", "sector:a/B"} {
		if _, _, err := pdf.ParseScope(bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

// pngPages rend l'exemple (copie lue en place, rien n'y est écrit) à 40 ppi dans
// un dossier temporaire et renvoie le nombre de pages.
func pngPages(t *testing.T, cache *imgproc.Cache, topo *model.Topo, th *theme.Theme, scope string) int {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {},
		TypstTimeout: 2 * time.Minute, PDFScope: scope, PreviewPPI: 40}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatalf("%q : %v", scope, err)
	}
	m, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
	return len(m)
}

// Un périmètre ne rend que ses pages : couverture + présentation + crédits
// (front), les pages d'un secteur, mais jamais l'index ni les autres secteurs.
func TestScopesRenderSubsets(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(topo.Sites) != 1 {
		t.Fatalf("l'exemple demo doit compter un seul site (aperçu PNG plafonné en pages) : %d", len(topo.Sites))
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")} // partagé : les images ne sont redimensionnées qu'une fois
	defer func() { _ = cache.Close() }()
	full := pngPages(t, cache, topo, th, "") // pas de périmètre : tout le document
	front := pngPages(t, cache, topo, th, "front")
	sum := front
	for _, s := range topo.Sites[0].Sectors {
		n := pngPages(t, cache, topo, th, "sector:"+s.Slug)
		if n < 1 || n >= full {
			t.Errorf("secteur %s : %d pages (document : %d)", s.Slug, n, full)
		}
		sum += n
	}
	if front < 1 || front >= full {
		t.Errorf("front : %d pages (document : %d)", front, full)
	}
	// le document = front + secteurs + index (une page ici)
	if sum >= full || full-sum < 1 {
		t.Errorf("front %d + secteurs = %d ; document %d (l'index doit manquer)", front, sum, full)
	}
	if n := pngPages(t, cache, topo, th, "sample"); n < 1 || n >= full {
		t.Errorf("sample : %d pages", n)
	}
	// secteur inconnu
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "o"), Cache: cache, Logf: func(string, ...any) {}, PDFScope: "sector:nope", PreviewPPI: 40}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err == nil {
		t.Error("secteur inconnu accepté")
	}
}

// Mesure seule (éditeur) : typst query rend la largeur de chaque photo du secteur dans le
// document, en points, sans produire de page ; jamais plus large que la largeur utile.
func TestPhotoWidths(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	sec := topo.Sites[0].Sectors[0]
	out := filepath.Join(t.TempDir(), "o")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, PDFScope: "sector:" + sec.Slug, PreviewPPI: 40, TypstTimeout: 60 * time.Second}
	ws := map[string]float64{}
	if err := (pdf.Renderer{PhotoWidths: ws}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if len(ws) != len(sec.Photos) {
		t.Fatalf("largeurs %v pour %d photo(s)", ws, len(sec.Photos))
	}
	for id, w := range ws {
		if w < 100 || w > 800 { // A4 paysage : largeur utile ≈ 774 pt
			t.Errorf("photo %s : %.1f pt", id, w)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(out, "*.png")); len(m) > 0 {
		t.Errorf("mesure : pages rendues %v", m)
	}
}

// Accessibilité du PDF : les titres sont de vrais titres (signets dans le PDF), les photos ont un
// texte alternatif et la langue du document est déclarée.
func TestPDFAccessibility(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	out := filepath.Join(t.TempDir(), "pdf")
	if err := render1(t, topo, th, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, topo.FileBase()+".pdf"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/Outlines", "/Alt", "/Lang"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("le PDF ne contient pas %s (titres, texte alternatif ou langue manquants)", want)
		}
	}
}
