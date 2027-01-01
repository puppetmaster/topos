package pdf_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

func TestSpineWidth(t *testing.T) {
	for _, c := range []struct {
		pages int
		p     render.Print
		want  float64
	}{
		{80, render.Print{Paper: 0.1}, 4},
		{81, render.Print{Paper: 0.1}, 4.1}, // feuille entamée
		{100, render.Print{}, 5},            // épaisseur par défaut
		{100, render.Print{Paper: 0.123}, 6.2},
		{100, render.Print{Spine: 9.3, Paper: 0.1}, 9.3}, // donnée par l'imprimeur
	} {
		if got := pdf.SpineWidth(c.pages, &c.p); got != c.want {
			t.Errorf("%d pages, %+v : %g, attendu %g", c.pages, c.p, got, c.want)
		}
	}
}

func TestPrintSpecText(t *testing.T) {
	s := pdf.PrintSpecText("a4", "landscape", 80, 4, &render.Print{Bleed: 3, Paper: 0.1}, "")
	for _, want := range []string{"297 × 210 mm (A4 paysage)", "Pages intérieures : 80", "303 × 216 mm", "4,0 mm (calculée : 40 feuilles de 0,1 mm",
		"Couverture à plat : 604,0 × 216 mm", "RVB"} {
		if !strings.Contains(s, want) {
			t.Errorf("manque %q :\n%s", want, s)
		}
	}
	s = pdf.PrintSpecText("a5", "portrait", 64, 3.2, &render.Print{Bleed: 5, Spine: 3.2}, "/x/FOGRA39L_coated.icc")
	for _, want := range []string{"148 × 210 mm (A5 portrait)", "3,2 mm (donnée par l'imprimeur)", "Couverture à plat : 309,2 × 220 mm", "PDF/X-4", "FOGRA39L_coated.icc"} {
		if !strings.Contains(s, want) {
			t.Errorf("manque %q :\n%s", want, s)
		}
	}
}

// boîte (MediaBox, TrimBox) de la première page d'un PDF de Typst, en mm : largeur, hauteur
func pdfBox(t *testing.T, b []byte, name string) (w, h float64) {
	t.Helper()
	m := regexp.MustCompile(`/` + name + `\s*\[\s*([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s*\]`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s absente", name)
	}
	f := func(i int) float64 { v, _ := strconv.ParseFloat(string(m[i]), 64); return v }
	pt := 25.4 / 72
	return (f(3) - f(1)) * pt, (f(4) - f(2)) * pt
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.1 }

// Imprimé : pages intérieures avec fond perdu (MediaBox = TrimBox + 2 × fond perdu), en nombre pair,
// sans la couverture ; couverture à plat de 2 pages + le dos ; récapitulatif pour l'imprimeur.
func TestPrintRender(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: Imprimé\n", "intro.md": "Un topo à imprimer.\n", "sites/a/site.yaml": "name: A\n",
		"sites/a/sectors/01-mur.yaml":   "name: Mur\nroutes:\n  - { num: \"1\", name: Un, grade: 6a }\n",
		"sites/a/sectors/02-dalle.yaml": "name: Dalle\nroutes:\n  - { num: \"1\", name: Deux, grade: 5c }\n",
	})
	topo, err := model.Load(dir)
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
	out := filepath.Join(t.TempDir(), "print")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {},
		TypstTimeout: 60 * time.Second, Print: &render.Print{Bleed: 3, Binding: 4, Spine: 7}}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	slug := topo.Slug
	in, err := os.ReadFile(filepath.Join(out, slug+pdf.PrintInterior))
	if err != nil {
		t.Fatal(err)
	}
	n := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(in, -1))
	if n == 0 || n%2 != 0 {
		t.Errorf("pages intérieures : %d, nombre pair attendu", n)
	}
	if bytes.Contains(in, []byte("/Link")) {
		t.Error("lien cliquable dans les pages intérieures : interdit dans un PDF/X")
	}
	mw, mh := pdfBox(t, in, "MediaBox")
	tw, th2 := pdfBox(t, in, "TrimBox")
	if !near(mw-tw, 6) || !near(mh-th2, 6) {
		t.Errorf("fond perdu : page %.1f × %.1f, coupée %.1f × %.1f", mw, mh, tw, th2)
	}
	co, err := os.ReadFile(filepath.Join(out, slug+pdf.PrintCover))
	if err != nil {
		t.Fatal(err)
	}
	if c := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(co, -1)); c != 1 {
		t.Errorf("couverture : %d pages, attendu 1", c)
	}
	cw, ch := pdfBox(t, co, "TrimBox")
	if !near(cw, 2*tw+7) || !near(ch, th2) {
		t.Errorf("couverture à plat : %.1f × %.1f, attendu %.1f × %.1f", cw, ch, 2*tw+7, th2)
	}
	spec, err := os.ReadFile(filepath.Join(out, slug+pdf.PrintSpecs))
	if err != nil || !strings.Contains(string(spec), "Pages intérieures : "+strconv.Itoa(n)) {
		t.Errorf("récapitulatif (%v) :\n%s", err, spec)
	}
}

// Nombre de pages pair, que le contenu en compte un nombre pair ou impair : une seule page blanche, et seulement s'il
// en manque une. PDF/X-4 (avec Ghostscript) : la marque de conformité est écrite dans les deux fichiers.
func TestPrintEvenPages(t *testing.T) {
	_, noGS := exec.LookPath("gs")
	counts := map[int]bool{}
	for _, sectors := range []int{1, 2, 3} {
		files := map[string]string{"topo.yaml": "title: Imprimé\nlicense: CC BY 4.0\n", "intro.md": "Voir [le site](https://example.org).\n", "sites/a/site.yaml": "name: A\n"}
		for i := range sectors {
			files[fmt.Sprintf("sites/a/sectors/%02d-mur-%d.yaml", i+1, i+1)] = fmt.Sprintf("name: Mur %d\nroutes:\n  - { num: \"1\", name: Un, grade: 6a }\n", i+1)
		}
		topo, err := model.Load(writeSites(t, files))
		if err != nil {
			t.Fatal(err)
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatal(err)
		}
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		out := filepath.Join(t.TempDir(), "print")
		var logs []string
		rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, TypstTimeout: 60 * time.Second,
			Logf:  func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) },
			Print: &render.Print{Bleed: 3, Binding: 4, PDFX: noGS == nil && sectors == 1}}
		err = (pdf.Renderer{}).Render(context.Background(), rc)
		_ = th.Close()
		_ = cache.Close()
		if err != nil {
			t.Fatal(err)
		}
		if l := strings.Join(logs, "\n"); strings.Contains(l, "converge") || strings.Contains(l, "stabilize") {
			t.Errorf("%d secteurs, mise en page instable :\n%s", sectors, l)
		}
		in, err := os.ReadFile(filepath.Join(out, topo.Slug+pdf.PrintInterior))
		if err != nil {
			t.Fatal(err)
		}
		n := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(in, -1))
		counts[n] = true
		if n == 0 || n%2 != 0 {
			t.Errorf("%d secteurs : %d pages intérieures, nombre pair attendu", sectors, n)
		}
		if rc.Print.PDFX {
			for _, f := range []string{pdf.PrintInterior, pdf.PrintCover} {
				b, err := os.ReadFile(filepath.Join(out, topo.Slug+strings.TrimSuffix(f, ".pdf")+pdf.PrintX4+".pdf"))
				if err != nil || !bytes.Contains(b, []byte("pdfxid:GTS_PDFXVersion")) {
					t.Errorf("%s : pas marqué PDF/X-4 (%v)", f, err)
				}
			}
		}
	}
	if len(counts) < 2 {
		t.Errorf("même nombre de pages pour 1, 2 et 3 secteurs (%v) : le test ne couvre pas les deux parités", counts)
	}
}

// Photos trop petites pour le papier : signalées avec leur secteur et la largeur conseillée ; une photo assez grande, non.
func TestPrintLowPhotos(t *testing.T) {
	files := map[string]string{"topo.yaml": "title: Imprimé\n", "sites/a/site.yaml": "name: A\n"}
	for i, n := range []string{"petite", "grande"} {
		files[fmt.Sprintf("sites/a/sectors/%02d-%s.yaml", i+1, n)] = fmt.Sprintf("name: %s\nphotos:\n  - { id: p, file: ../images/%s.jpg }\nroutes:\n  - { num: \"1\", name: Un, grade: 6a, line: { photo: p, points: [[0.5, 0.9], [0.5, 0.1]] } }\n", n, n)
	}
	dir := writeSites(t, files)
	if err := os.MkdirAll(filepath.Join(dir, "sites/a/images"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, w := range map[string]int{"petite": 600, "grande": 3600} {
		f, err := os.Create(filepath.Join(dir, "sites/a/images", n+".jpg"))
		if err != nil {
			t.Fatal(err)
		}
		if err := jpeg.Encode(f, image.NewGray(image.Rect(0, 0, w, w*2/3)), nil); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	topo, err := model.Load(dir)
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
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "print"), Cache: cache, TypstTimeout: 60 * time.Second,
		Logf: func(string, ...any) {}, Print: &render.Print{Bleed: 3, Binding: 4}}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	low := rc.Print.Low
	if len(low) != 1 || low[0].Sector != "petite" || low[0].Width != 600 || low[0].DPI >= pdf.MinPhotoDPI || low[0].Want <= 600 {
		t.Errorf("photos signalées : %+v", low)
	}
}
