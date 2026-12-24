package model

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestChoiceValidate(t *testing.T) {
	f := func(x, y, w, h float64) *[4]float64 { return &[4]float64{x, y, w, h} }
	for _, c := range []*Choice{nil, {Draws: 1}, {Draws: 3, Why: "Le rocher", Frame: f(0, 0, 1, 1)}, {Draws: 2, Frame: f(0.5, 0.5, 0.5, 0.5)}} {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v : %v", c, err)
		}
	}
	for _, c := range []*Choice{{Draws: 0}, {Draws: 4}, {Draws: -1}, {Draws: 1, Tips: strings.Repeat("é", MaxChoiceText+1)},
		{Draws: 1, Frame: f(0.6, 0, 0.5, 0.5)}, {Draws: 1, Frame: f(0, 0, 0.01, 0.5)}, {Draws: 1, Frame: f(-0.1, 0, 0.5, 0.5)}} {
		if c.Validate() == nil {
			t.Errorf("%+v accepté", c)
		}
	}
}

func TestAutoFrame(t *testing.T) {
	for _, c := range []struct {
		pts  [][2]float64
		want [4]float64
	}{
		{nil, [4]float64{0, 0, 1, 1}},
		// tracé étroit au milieu : marge, puis côté minimal centré
		{[][2]float64{{0.5, 0.3}, {0.52, 0.7}}, [4]float64{0.385, 0.24, 0.25, 0.52}},
		// collé aux bords : décalé dans la photo, taille gardée
		{[][2]float64{{0, 0.9}, {0.02, 1}}, [4]float64{0, 0.75, 0.25, 0.25}},
		// largeur minimale à un arrondi près (0,585 - 0,335 < 0,25 en flottants)
		{[][2]float64{{0.45, 0.92}, {0.47, 0.3}}, [4]float64{0.335, 0.24, 0.25, 0.74}},
		// toute la photo
		{[][2]float64{{0, 0}, {1, 1}}, [4]float64{0, 0, 1, 1}},
	} {
		got := AutoFrame(c.pts)
		if got != c.want {
			t.Errorf("%v : %v, attendu %v", c.pts, got, c.want)
		}
		if !ValidFrame(got) {
			t.Errorf("%v : cadre invalide %v", c.pts, got)
		}
	}
}

// Une voie choisie se lit (format 6), se vérifie, s'écrit et se retire par SaveSector sans toucher
// au reste ; un client qui ignore la clé (ChoiceSet faux) ne l'efface pas.
func TestSaveChoice(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	p := filepath.Join(dir, "sites/s/sectors/01-a.yaml")
	e := edit(t, p)
	e.Routes[0].ChoiceSet = true
	e.Routes[0].Choice = &Choice{Draws: 3, Why: "  Le plus beau mur  ", Crux: "Le **dévers**", Frame: &[4]float64{0.123456, 0.2, 0.5, 0.5}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b := read(t, p)
	want := "    choice:\n      draws: 3\n      why: Le plus beau mur\n      crux: Le **dévers**\n      frame: [0.1235, 0.2, 0.5, 0.5]\n"
	if !strings.Contains(b, want) {
		t.Errorf("secteur :\n%s\nattendu :\n%s", b, want)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := tp.Sites[0].Sectors[0].Routes[0]
	if !r.Chosen() || !r.Choice.FullPage() || r.Choice.Crux != "Le **dévers**" {
		t.Errorf("relu : %+v", r.Choice)
	}
	// sans tracé, le cadre réglé est sans objet : signalé
	if s := issues(tp); !strings.Contains(s, "choice.frame ignoré") || strings.Count(s, "\n") > 0 {
		t.Errorf("check : %s", s)
	}
	// ChoiceSet faux : inchangée
	e = edit(t, p)
	e.Routes[0].Choice = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, p), "draws: 3") {
		t.Error("choice effacée par un client qui l'ignore")
	}
	// retirée
	e.Routes[0].ChoiceSet = true
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, p), "choice") {
		t.Errorf("choice gardée :\n%s", read(t, p))
	}
	// refusée : dégaines hors bornes
	e.Routes[0].Choice = &Choice{Draws: 5}
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), "draws") {
		t.Errorf("draws 5 : %v", err)
	}
}

// choice et pdf.booklet demandent le format 6 ; Check le signale dans un topo plus ancien.
func TestChoiceFormat(t *testing.T) {
	s := "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a, choice: { draws: 2 } }\n"
	dir := tree(t, map[string]string{"topo.yaml": "title: T\npdf: { booklet: true }\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": s})
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := tp.Sites[0].Sectors[0].FormatNeeded(); n != FormatChoice {
		t.Errorf("FormatNeeded %d", n)
	}
	got := issues(tp)
	for _, w := range []string{"voies choisies (choice)", "pdf.booklet demande « format: 6 »"} {
		if !strings.Contains(got, w) {
			t.Errorf("check sans %q :\n%s", w, got)
		}
	}
}

// Le réglage du fascicule s'écrit dans pdf: et fait passer topo.yaml au format 6 ; faux, il part.
func TestSaveTopoBooklet(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	on, off := true, false
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, PDFBooklet: &on}, 0); err != nil {
		t.Fatal(err)
	}
	b := read(t, filepath.Join(dir, "topo.yaml"))
	if !strings.HasPrefix(b, "format: 6\n") || !strings.Contains(b, "booklet: true") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	if tp, err := Load(dir); err != nil || !tp.PDF.Booklet {
		t.Fatalf("relu : %v", err)
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, PDFBooklet: &off}, 0); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(dir, "topo.yaml")); strings.Contains(b, "booklet") || strings.Contains(b, "pdf:") {
		t.Errorf("topo.yaml :\n%s", b)
	}
}

// Les textes d'une fiche se traduisent comme les descriptions.
func TestChoiceTexts(t *testing.T) {
	s := "name: A\nroutes:\n  - num: \"1\"\n    name: V\n    choice: { draws: 1, why: Pourquoi, crux: Pas, tips: Conseil }\n"
	dir := tree(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": s})
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, x := range tp.Sites[0].SiteTexts("") {
		texts = append(texts, x.Text)
	}
	for _, w := range []string{"Pourquoi", "Pas", "Conseil"} {
		if !strings.Contains(strings.Join(texts, "|"), w) {
			t.Errorf("%q absent de %v", w, texts)
		}
	}
}

// La place du gros plan : la page entière montre plus large et plus haut que la demi-page ; une photo portrait
// avec un cadre haut y est réduite (demi-page), pas en page entière, et le contrôle le signale.
func TestChoiceZoneFill(t *testing.T) {
	tp := &Topo{}
	hw, hh, hbox := tp.ChoiceZone(false)
	fw, fh, fbox := tp.ChoiceZone(true)
	if hw <= 0 || hh <= 0 || fw <= hw || fh <= hh || hbox >= fbox {
		t.Fatalf("zones : demi %.0f×%.0f (boîte %.0f), pleine %.0f×%.0f (boîte %.0f)", hw, hh, hbox, fw, fh, fbox)
	}
	tall := [4]float64{0.3, 0.05, 0.35, 0.9}
	if f := tp.ChoiceFill(false, 0.75, tall); f >= ChoiceMinFill {
		t.Errorf("demi-page, portrait, cadre haut : la photo couvre %.2f de la boîte", f)
	}
	if f := tp.ChoiceFill(true, 0.75, tall); f < ChoiceMinFill {
		t.Errorf("page entière, portrait, cadre haut : la photo couvre %.2f de la boîte", f)
	}
	if f := tp.ChoiceFill(false, 1.5, tall); f < ChoiceMinFill {
		t.Errorf("demi-page, paysage, cadre haut : la photo couvre %.2f de la boîte", f)
	}
	if f := tp.ChoiceFill(false, 0, tall); f != 1 {
		t.Errorf("proportions inconnues : %.2f", f)
	}
}

// Une demi-page au zoom trop haut passe d'elle-même en pleine page (voir le PDF) : le contrôle ne signale plus que
// le cadre de toute la hauteur de la photo, mal rendu même en pleine page.
func TestChoiceTallFrame(t *testing.T) {
	if !ChoiceTallFrame([4]float64{0.3, 0.01, 0.3, 0.97}) || ChoiceTallFrame([4]float64{0.3, 0.05, 0.35, 0.9}) {
		t.Error("cadre de toute la hauteur mal reconnu")
	}
	sector := "name: S\nroutes:\n  - { num: \"1\", name: V, grade: 6a, choice: { draws: 1, frame: [0.3, 0.0, 0.3, 1.0] },\n      line: { photo: main, points: [[0.5, 0.95], [0.5, 0.05]] } }\nphotos:\n  - { id: main, file: ../images/p.jpg }\n"
	dir := tree(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-s.yaml": sector, "sites/a/images/p.jpg": ""})
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(issues(tp), "presque toute la hauteur") {
		t.Errorf("avertissement absent :\n%s", issues(tp))
	}
}

// Un nombre de dégaines hors bornes (fichier non vérifié) : la voie n'est pas choisie, aucun index hors tableau.
func TestChosenOutOfRange(t *testing.T) {
	for _, d := range []int{-1, 0, 4, 7} {
		r := &Route{Choice: &Choice{Draws: d}}
		if r.Chosen() {
			t.Errorf("draws %d : choisie", d)
		}
		if got := ChoiceLabel(d); got != "" {
			t.Errorf("draws %d : libellé %q", d, got)
		}
	}
	for d := MinDraws; d <= MaxDraws; d++ {
		r := &Route{Choice: &Choice{Draws: d}}
		if !r.Chosen() || ChoiceLabel(d) == "" {
			t.Errorf("draws %d : non choisie", d)
		}
	}
}

// La boîte du gros plan (ChoiceBox) : sa partie nette est celle de ChoiceZone, en pleine page elle couvre la
// hauteur du papier ; le JavaScript de l'éditeur (choice-zoom.js) en dessine la zone imprimée.
func TestChoiceBox(t *testing.T) {
	for _, tp := range []*Topo{{}, {PDF: PDFOptions{Paper: "a5", Orientation: "portrait"}}} {
		_, ph, mg, _, _ := tp.choiceGeom()
		for _, full := range []bool{false, true} {
			sw, sh, bw := tp.ChoiceZone(full)
			w, h, il, it, ib := tp.ChoiceBox(full)
			if w != bw || il != mg || it != mg || h-it-ib != sh || bw-bw*choiceFadeRatio/2-il != sw {
				t.Errorf("full=%v : boîte %.1f×%.1f retraits %.1f %.1f %.1f, zone %.1f×%.1f", full, w, h, il, it, ib, sw, sh)
			}
			if full && h != ph {
				t.Errorf("pleine page : hauteur %.1f, papier %.1f", h, ph)
			}
		}
	}
}
