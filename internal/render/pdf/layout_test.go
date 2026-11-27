package pdf_test

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// Non-régression de la mise en page du PDF : nombre de pages et pages peu remplies
// (contenu s'arrêtant avant 60 % de la hauteur) du topo de démonstration et d'un topo
// dense (sites, petits secteurs, secteur à longue liste, secteur sans photo), comparés à
// testdata/layout.golden. Un changement voulu de la mise en page se valide par
//
//	go test ./internal/render/pdf -run TestPDFLayout -update
//
// puis en relisant le diff du fichier de référence et les pages concernées :
// TOPO_LAYOUT_KEEP=<dossier> y garde les images des pages (<dossier>/<cas>/p-NN.png) et le
// dossier du PDF (<dossier>/<cas>-pdf : data.json, topo.typ, PDF).
var update = flag.Bool("update", false, "réécrit testdata/layout.golden")

const (
	layoutPPI = 12   // résolution des pages mesurées (suffit à repérer l'encre)
	lowFill   = 0.60 // en deçà : page « peu remplie »
)

func TestPDFLayout(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : mise en page du PDF ignorée")
	}
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst absent")
	}
	cases := []struct{ name, dir string }{
		{"demo", copyDemo(t)},
		{"dense", denseTopo(t)},
	}
	var got []string
	for _, c := range cases {
		pages, low := layoutOf(t, typst, c.name, c.dir)
		got = append(got, fmt.Sprintf("%s : %d pages ; peu remplies : %s", c.name, pages, strings.Join(low, " ")))
	}
	gotS := strings.Join(got, "\n") + "\n"
	golden := filepath.Join("testdata", "layout.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(gotS), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (créez-le avec -update)", err)
	}
	if gotS != string(want) {
		t.Errorf("mise en page du PDF changée :\nobtenu :\n%sattendu :\n%s(changement voulu : go test ./internal/render/pdf -run TestPDFLayout -update)", gotS, want)
	}
}

// layoutOf génère le PDF de dir, le rasterise et mesure chaque page.
func layoutOf(t *testing.T, typst, name, dir string) (int, []string) {
	t.Helper()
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
	out := filepath.Join(t.TempDir(), "pdf")
	if keep := os.Getenv("TOPO_LAYOUT_KEEP"); keep != "" {
		out = filepath.Join(keep, name+"-pdf") // data.json, topo.typ et PDF, pour mettre au point le gabarit
	}
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 120 * time.Second}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(t.TempDir(), "png")
	if keep := os.Getenv("TOPO_LAYOUT_KEEP"); keep != "" {
		png = filepath.Join(keep, name)
		_ = os.RemoveAll(png)
	}
	if err := os.MkdirAll(png, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(typst, "compile", "--root", out, "--font-path", filepath.Join(out, "fonts"), "--ignore-system-fonts",
		"--format", "png", "--ppi", fmt.Sprint(layoutPPI), filepath.Join(out, "topo.typ"), filepath.Join(png, "p-{0p}.png"))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("typst : %v\n%s", err, b)
	}
	files, _ := filepath.Glob(filepath.Join(png, "p-*.png"))
	sort.Strings(files)
	var low []string
	for i, f := range files {
		if fill := pageFill(t, f); fill < lowFill {
			low = append(low, fmt.Sprint(i+1))
		}
	}
	return len(files), low
}

// pageFill : hauteur (fraction de la page) de la dernière ligne encrée, pied de page exclu.
func pageFill(t *testing.T, file string) float64 {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	body := b.Min.Y + b.Dy()*9/10 // le dixième du bas porte le numéro de page
	last := -1
	for y := b.Min.Y; y < body; y++ {
		ink := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			if lum(img, x, y) < 235 {
				ink++
			}
		}
		if ink*100 > b.Dx() {
			last = y - b.Min.Y
		}
	}
	return float64(last+1) / float64(b.Dy())
}

func lum(img image.Image, x, y int) int {
	r, g, b, _ := img.At(x, y).RGBA()
	return int((299*r + 587*g + 114*b) / 1000 >> 8)
}

// copyDemo copie examples/demo (le test ne doit jamais écrire dans le dépôt).
func copyDemo(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "..", "examples", "demo")
	dst := filepath.Join(t.TempDir(), "demo")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if d.Name() == "build" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// denseTopo : deux sites ; petits secteurs (photo et liste sur une page), un secteur à
// longue liste (pages « (suite) »), un secteur moyen, un secteur sans photo.
func denseTopo(t *testing.T) string {
	grades := []string{"5a", "5c", "6a", "6a+", "6b", "6c", "7a", "7b"}
	sector := func(name string, n int, photo bool) string {
		var b strings.Builder
		fmt.Fprintf(&b, "name: %s\ndescription: Secteur %s, rocher compact et bien équipé.\n", name, name)
		if photo {
			b.WriteString("photos:\n  - { id: main, file: ../images/p.jpg }\n")
		}
		if strings.HasPrefix(name, "Petit") || name == "Moyen" {
			// illustration (portrait) : placée sous la photo ou à côté de la liste si la place le permet
			b.WriteString("illustrations:\n  - { file: ../images/ill.jpg, caption: Illustration de test, credit: Testeur }\n")
		}
		b.WriteString("routes:\n")
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "  - num: %q\n    name: Voie %s %d\n    grade: %s\n    description: Belle ligne, pas clé au milieu.\n    openers: [Ouvreur %d]\n",
				fmt.Sprint(i), name, i, grades[i%len(grades)], i%5)
			if photo && i <= 12 {
				x := 0.05 + 0.9*float64(i)/13
				fmt.Fprintf(&b, "    line: { photo: main, points: [[%.3f, 0.9], [%.3f, 0.5], [%.3f, 0.15]] }\n", x, x+0.01, x-0.01)
			}
		}
		return b.String()
	}
	files := map[string]string{
		"topo.yaml":            "title: Topo dense\nauthors:\n  - { role: Auteur, names: [A. Grimpeur, B. Grimpeuse] }\n",
		"sites/a/site.yaml":    "name: Alpha\ndescription: Grande falaise.\npanorama: { image: images/p.jpg, caption: Vue }\n",
		"sites/a/images/p.jpg": "", "sites/a/images/ill.jpg": "",
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/images/p.jpg": "",
	}
	for i, s := range []struct {
		name  string
		n     int
		photo bool
	}{{"Petit un", 3, true}, {"Petit deux", 4, true}, {"Moyen", 15, true}, {"Long", 70, true}, {"Sans photo", 6, false}, {"Petit trois", 2, true}} {
		files[fmt.Sprintf("sites/a/sectors/%02d-s%d.yaml", i+1, i)] = sector(s.name, s.n, s.photo)
	}
	for i := range 3 {
		files[fmt.Sprintf("sites/b/sectors/%02d-b%d.yaml", i+1, i)] = sector(fmt.Sprintf("Bloc %d", i+1), 5+i*4, true)
	}
	return writeSites(t, files)
}
