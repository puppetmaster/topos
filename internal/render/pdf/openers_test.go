package pdf_test

import (
	"context"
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

const openersSector = `name: Mur
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - num: "1"
    name: La fissure
    grade: 5c
    description: Suit une fissure évidente.
    openers: [Jean-Baptiste Martin-Delacroix, Lucie Roux, Anne-Sophie Vandenberghe, Pierre Durand]
    line: { photo: main, points: [[0.3, 0.9], [0.4, 0.2]] }
  - num: "2"
    name: Sans ouvreur
    grade: 6a
    description: Voie anonyme.
`

type pdfWord struct {
	text           string
	x0, y0, x1, y1 float64
}

var wordRe = regexp.MustCompile(`<word xMin="([\d.]+)" yMin="([\d.]+)" xMax="([\d.]+)" yMax="([\d.]+)">([^<]*)</word>`)

// Ouvreurs longs : la description garde toute sa largeur (une seule ligne), les ouvreurs passent dessous sans la
// recouvrir ; une voie sans ouvreur n'affiche pas « Inconnu ». Lit les mots du PDF avec pdftotext.
func TestPDFLongOpeners(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : PDF ignoré")
	}
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext absent")
	}
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-mur.yaml": openersSector,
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
	rc := &render.Context{Topo: topo, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache,
		Logf: func(string, ...any) {}, TypstTimeout: 120 * time.Second}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	pdfs, _ := filepath.Glob(filepath.Join(rc.OutDir, "*.pdf"))
	if len(pdfs) != 1 {
		t.Fatalf("PDF produits : %v", pdfs)
	}
	out, err := exec.Command(pdftotext, "-bbox", pdfs[0], "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	// les mots de la page du secteur (celle de la description), pas ceux de la liste des ouvreurs du topo
	var words []pdfWord
	for _, page := range strings.Split(string(out), "<page ") {
		if !strings.Contains(page, ">évidente.</word>") {
			continue
		}
		for _, m := range wordRe.FindAllStringSubmatch(page, -1) {
			f := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
			words = append(words, pdfWord{m[5], f(m[1]), f(m[2]), f(m[3]), f(m[4])})
		}
	}
	find := func(s string) *pdfWord {
		for i := range words {
			if words[i].text == s {
				return &words[i]
			}
		}
		return nil
	}
	for _, w := range words {
		if w.text == "Inconnu" {
			t.Errorf("« Inconnu » écrit pour une voie sans ouvreur")
		}
	}
	first, last := find("Suit"), find("évidente.")
	if first == nil || last == nil {
		t.Fatalf("description introuvable dans %d mots", len(words))
	}
	if d := last.y0 - first.y0; d > 1 || d < -1 {
		t.Errorf("description sur plusieurs lignes : « Suit » à %.1f, « évidente. » à %.1f", first.y0, last.y0)
	}
	for _, o := range []string{"Jean-Baptiste", "Martin-Delacroix,", "Lucie", "Roux,", "Anne-Sophie", "Vandenberghe,", "Pierre", "Durand"} {
		w := find(o)
		if w == nil {
			t.Fatalf("ouvreur %q introuvable", o)
		}
		if w.y0 < last.y0+(last.y1-last.y0)/2 { // une autre ligne, dessous (les boîtes de lignes serrées se frôlent)
			t.Errorf("ouvreur %q (y %.1f) sur la ligne de la description (y %.1f)", o, w.y0, last.y0)
		}
	}
}
