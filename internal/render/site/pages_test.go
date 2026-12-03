package site

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Pages libres d'un site : page web <site>/page-<nom>.html (texte, figure publiée en
// variantes), liens « À lire » depuis la page du site ; PDF du site joint et lié.
func TestSitePagesAndSitePDF(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"topo.yaml":                        "title: Topo\n",
		"sites/alpha/site.yaml":            "name: Alpha\npages:\n  - { title: Notre histoire, file: pages/01-histoire.md }\n",
		"sites/alpha/pages/01-histoire.md": "Il était **une fois**.\n\n![Le mur](images/p.jpg \"Le mur en 1985\")\n\nFin.\n\n![Détail](images/p.jpg){moyenne droite}\n\nÀ côté.\n",
		"sites/alpha/images/p.jpg":         "", "sites/alpha/sectors/01-x.yaml": sectorFor("X"),
		"sites/beta/site.yaml": "name: Bêta\n", "sites/beta/images/p.jpg": "", "sites/beta/sectors/01-x.yaml": sectorFor("Y"),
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
	fakePDF := filepath.Join(t.TempDir(), "alpha.pdf")
	if err := os.WriteFile(fakePDF, []byte("%PDF-1.7 essai"), 0o644); err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(t.TempDir(), "cover.png")
	cf, err := os.Create(cover)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(cf, image.NewRGBA(image.Rect(0, 0, 40, 28))); err != nil {
		t.Fatal(err)
	}
	_ = cf.Close()
	out := filepath.Join(t.TempDir(), "site")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	r := Renderer{PDF: fakePDF, SitePDFs: map[string]string{"alpha": fakePDF}, Covers: map[string]string{"": cover, "alpha": cover}}
	if err := r.Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	files := fileList(t, out)
	page := string(files["alpha/page-histoire.html"])
	for _, want := range []string{"<h1>Notre histoire</h1>", "<strong>une fois</strong>", `<figure class="page-figure"><img src="../images/alpha-page-histoire-1-`,
		"<figcaption>Le mur en 1985</figcaption>", "<p>Fin.</p>", `href="../alpha/index.html">Alpha</a>`,
		`<figure class="page-figure fig-medium fig-right"><img`, `sizes="(min-width: 900px) 23rem, 50vw"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page : manque %q", want)
		}
	}
	idx := string(files["alpha/index.html"])
	if !strings.Contains(idx, `href="../alpha/page-histoire.html">Notre histoire</a>`) {
		t.Error("lien « À lire » absent de la page du site")
	}
	if !strings.Contains(idx, `href="../alpha/Topo-alpha.pdf"`) && !strings.Contains(idx, "-alpha.pdf\" download") {
		t.Errorf("lien du PDF du site absent : %s", idx[strings.Index(idx, "site-head"):][:400])
	}
	if _, ok := files["alpha/"+topo.Slug+"-alpha.pdf"]; !ok {
		t.Errorf("PDF du site non joint : %v", names(files))
	}
	if strings.Contains(string(files["beta/index.html"]), "readmore") {
		t.Error("section « À lire » sur un site sans page")
	}
	// accueil : fenêtre de choix (topo complet, puis Alpha), miniatures en JPEG
	home := string(files["index.html"])
	for _, want := range []string{`data-dialog="pdf-choice"`, `<dialog id="pdf-choice"`, "<strong>Topo</strong>", "<strong>Alpha</strong>",
		`src="images/pdf-couverture.jpg"`, `src="images/pdf-couverture-alpha.jpg"`, "Site seul · 1 secteurs"} {
		if !strings.Contains(home, want) {
			t.Errorf("accueil : manque %q", want)
		}
	}
	if strings.Contains(home, "<strong>Bêta</strong>") {
		t.Error("site sans PDF proposé dans la fenêtre")
	}
	// page de secteur : bouton de la vue agrandie (masqué sans JavaScript) et ses libellés
	sec := string(files["alpha/x.html"])
	for _, want := range []string{`class="zoom-btn js-only" data-zoom hidden aria-label="Agrandir la photo"`, `data-zoom-labels="Fermer|Zoomer|Dézoomer"`} {
		if !strings.Contains(sec, want) {
			t.Errorf("secteur : manque %q", want)
		}
	}
	checkLinks(t, out, files)
}
