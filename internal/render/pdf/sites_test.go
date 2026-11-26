package pdf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

func writeSites(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte(c)
		if strings.HasSuffix(n, ".jpg") {
			img := image.NewRGBA(image.Rect(0, 0, 60, 40))
			for x := range 60 {
				for y := range 40 {
					img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 6), 120, 255})
				}
			}
			var b bytes.Buffer
			if err := jpeg.Encode(&b, img, nil); err != nil {
				t.Fatal(err)
			}
			data = b.Bytes()
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func buildData(t *testing.T, dir, scope string) (*pdf.Data, []byte, string, error) {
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
	out := t.TempDir()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, PDFScope: scope}
	d, err := pdf.BuildData(rc)
	if err != nil {
		return nil, nil, out, err
	}
	js, _ := json.Marshal(d)
	return d, js, out, nil
}

const pdfSector = `name: %s
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "1", name: "%s", grade: 6a, line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
`

func pdfSectorFor(name, route string) string {
	return strings.Replace(strings.Replace(pdfSector, "%s", name, 1), "%s", route, 1)
}

func twoSites(t *testing.T) string {
	return writeSites(t, map[string]string{
		"topo.yaml": "title: T\ncover: images/c.jpg\npanorama: { image: images/c.jpg, caption: Général }\n", "images/c.jpg": "",
		"sites/b/site.yaml":    "name: Bêta\ndescription: Du **texte**\napproach: 5 min\nlocation: { lat: 1.5, lon: 2.5 }\npanorama: { image: images/p.jpg, caption: PanoB }\n",
		"sites/b/images/p.jpg": "", "sites/b/sectors/01-x.yaml": pdfSectorFor("X", "Zèbre"),
		"sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"), "sites/a/sectors/02-y.yaml": pdfSectorFor("Y", "Bison"),
		"sites/b/sectors/02-w.yaml": pdfSectorFor("W", "Chat"),
	})
}

func TestPDFDataTwoSites(t *testing.T) {
	d, _, out, err := buildData(t, twoSites(t), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sites) != 2 || d.Sites[0].Slug != "a" || d.Sites[1].Slug != "b" {
		t.Fatalf("sites : %+v", d.Sites)
	}
	b := d.Sites[1]
	if b.Name != "Bêta" || b.Position != "1.50000, 2.50000" || !strings.Contains(b.MapURL, "openstreetmap") || b.NumRoutes != 2 ||
		b.Panorama == nil || b.Panorama.Caption != "PanoB" || !strings.Contains(b.Description, "texte") || strings.Join(b.Sectors, ",") != "b-x,b-w" {
		t.Errorf("site b : %+v", b)
	}
	if d.Panorama == nil || d.Panorama.Caption != "Général" {
		t.Errorf("panorama du topo : %+v", d.Panorama)
	}
	var keys []string
	for _, s := range d.Sectors {
		keys = append(keys, s.Key)
		if s.Site == "" {
			t.Errorf("secteur %s sans site", s.Slug)
		}
	}
	if strings.Join(keys, ",") != "a-x,a-y,b-x,b-w" {
		t.Errorf("clés de secteurs : %v", keys)
	}
	// l'index est groupé par site, alphabétique dans chaque site
	var idx []string
	for _, e := range d.Index {
		idx = append(idx, e.Site+":"+e.Name+":"+e.Key)
	}
	if strings.Join(idx, ",") != "a:Aigle:a-x,a:Bison:a-y,b:Chat:b-w,b:Zèbre:b-x" {
		t.Errorf("index : %v", idx)
	}
	// deux secteurs « x » : leurs images ne se marchent pas dessus
	for _, f := range []string{"img/a-x-main.jpg", "img/b-x-main.jpg", "img/b-panorama.jpg", "img/panorama.jpg"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("manque %s", f)
		}
	}
	if d.Labels["sites"] == "" || d.Labels["access"] == "" {
		t.Error("libellés des pages de site")
	}
}

func TestPDFDataSingleSiteHasNoSiteFields(t *testing.T) {
	cases := map[string]string{
		"hérité": writeSites(t, map[string]string{"topo.yaml": "title: T\n", "images/p.jpg": "", "sectors/01-x.yaml": pdfSectorFor("X", "Aigle")}),
		"à sites": writeSites(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/images/p.jpg": "",
			"sites/s/sectors/01-x.yaml": pdfSectorFor("X", "Aigle")}),
	}
	var first []byte
	for name, dir := range cases {
		d, js, _, err := buildData(t, dir, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Sites) != 0 || bytes.Contains(js, []byte(`"sites":`)) || bytes.Contains(js, []byte(`"site":`)) || bytes.Contains(js, []byte(`"slug":"x","key"`)) {
			t.Errorf("%s : data.json d'un seul site : pas de champ de site\n%s", name, js)
		}
		if d.Labels["sites"] != "" {
			t.Errorf("%s : libellé multi-sites présent", name)
		}
		if first == nil {
			first = js
		} else if !bytes.Equal(first, js) {
			t.Errorf("les deux formats doivent donner le même data.json")
		}
	}
}

func TestPDFDataScopesWithSites(t *testing.T) {
	dir := twoSites(t)
	for _, c := range []struct {
		scope   string
		sectors string
		err     string
	}{
		{"sector:b/x", "b-x", ""},
		{"sector:a/y", "a-y", ""},
		{"sector:y", "a-y", ""}, // slug unique : le site peut être omis
		{"sector:x", "", "plusieurs sites"},
		{"sector:c/x", "", "introuvable"},
		{"sector:a/w", "", "introuvable"},
		{"front", "a-x,a-y,b-x,b-w", ""},
	} {
		d, _, _, err := buildData(t, dir, c.scope)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s : erreur attendue %q, obtenu %v", c.scope, c.err, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s : %v", c.scope, err)
			continue
		}
		var keys []string
		for _, s := range d.Sectors {
			keys = append(keys, s.Key)
		}
		if strings.Join(keys, ",") != c.sectors {
			t.Errorf("%s : secteurs %v, attendu %s", c.scope, keys, c.sectors)
		}
	}
}

// Le gabarit Typst compile un topo à deux sites (pages d'ouverture, table et
// index par site) et un seul site donne toujours le même nombre de pages.
func TestPDFRendersTwoSites(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	topo, err := model.Load(twoSites(t))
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
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 30}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	pages, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
	// couverture, présentation, crédits, 2 pages de site, 4 secteurs (au moins une page chacun), index
	if len(pages) < 9 {
		t.Errorf("%d pages seulement", len(pages))
	}
}

func TestPDFDataAccessQR(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml":            "title: T\n",
		"sites/a/site.yaml":    "name: Alpha\nlocation: { lat: 47.1, lon: 4.78 }\nparking: { lat: 47.09871, lon: 4.77632 }\nfoot: { lat: 47.09934, lon: 4.77705 }\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"),
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-y.yaml": pdfSectorFor("Y", "Bison"),
	})
	d, js, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	a := d.Sites[0].Access
	if a == nil {
		t.Fatal("pas d'accès pour un site avec coordonnées")
	}
	if a.RouteLabel != "Itinéraire vers le parking" || len(a.Points) != 2 || a.Points[0].Coords != "47.09871, 4.77632" {
		t.Errorf("accès : %+v", a)
	}
	if !strings.Contains(a.URL, "route=%3B47.09871%2C4.77632") {
		t.Errorf("le QR doit viser le parking : %s", a.URL)
	}
	n := len(a.QR)
	if n < 21 || (n-17)%4 != 0 {
		t.Fatalf("taille de matrice QR %d invalide", n)
	}
	for _, r := range a.QR {
		if len(r) != n || strings.Trim(r, "01") != "" {
			t.Fatalf("ligne QR invalide : %q", r)
		}
	}
	if !strings.HasPrefix(a.QR[0], "1111111") { // motif de repérage
		t.Errorf("motif de repérage absent : %s", a.QR[0])
	}
	if d.Sites[1].Access != nil || strings.Contains(string(js), `"access":null`) {
		t.Error("rien ne doit être émis sans coordonnées")
	}
	// décodage du QR de data.json avec zbarimg quand il est installé
	if zbar, err := exec.LookPath("zbarimg"); err == nil {
		const scale, quiet = 8, 4
		sz := (n + 2*quiet) * scale
		img := image.NewGray(image.Rect(0, 0, sz, sz))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		for y, r := range a.QR {
			for x, c := range r {
				if c != '1' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						img.SetGray((x+quiet)*scale+dx, (y+quiet)*scale+dy, color.Gray{})
					}
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "qr.png")
		if err := os.WriteFile(f, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := exec.Command(zbar, "--quiet", "--raw", f).Output()
		if err != nil || strings.TrimSpace(string(got)) != a.URL {
			t.Errorf("QR décodé %q (%v), attendu %q", got, err, a.URL)
		}
	}
}
