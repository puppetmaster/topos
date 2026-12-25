package model

import (
	"testing"

	"github.com/puppetmaster/topos/internal/picto"
)

// Les traits et pictogrammes ajoutés aux annotations demandent le format 8 : une version antérieure les refuserait.
func TestAnnotFormat(t *testing.T) {
	cases := []struct {
		name string
		list []Annotation
		want int
	}{
		{"aucune", nil, 1},
		{"anciennes valeurs", []Annotation{{Kind: AnnotPath, Style: StyleArrow}, {Kind: AnnotPicto, Picto: picto.Danger}}, 1},
		{"linkup", []Annotation{{Kind: AnnotPath, Style: StyleLink}}, FormatAnnot},
		{"trait simple", []Annotation{{Kind: AnnotPath, Style: StylePlain}}, FormatAnnot},
		{"panneau ajouté", []Annotation{{Kind: AnnotPicto, Picto: picto.Secours}}, FormatAnnot},
		{"dessin du terrain", []Annotation{{Kind: AnnotPicto, Picto: picto.Sapin}}, FormatAnnot},
		// un texte qui s'appelle « sapin » n'est pas un pictogramme
		{"texte", []Annotation{{Kind: AnnotText, Text: "sapin", Picto: ""}}, 1},
	}
	for _, c := range cases {
		if got := AnnotFormat(c.list); got != c.want {
			t.Errorf("%s : format %d, attendu %d", c.name, got, c.want)
		}
	}
	// les dessins et panneaux nouveaux sont tous connus du format 8, les anciens non
	for _, id := range picto.IDs() {
		old := map[string]bool{picto.Interdit: true, picto.Faune: true, picto.ChutePierres: true, picto.Danger: true, picto.Info: true,
			picto.Eau: true, picto.Parking: true, picto.Acces: true, picto.Descente: true, picto.Instable: true, picto.Abri: true, picto.Vue: true}[id]
		if got := AnnotFormat([]Annotation{{Kind: AnnotPicto, Picto: id}}); (got == FormatAnnot) == old {
			t.Errorf("pictogramme %s : format %d", id, got)
		}
	}
}

// Un secteur ou un panorama qui emploie ces valeurs : FormatNeeded et croquis check le disent.
func TestAnnotFormatNeeded(t *testing.T) {
	topo, _ := gvTopo(t, secJoin)
	sec := topo.Sites[0].Sectors[0]
	sec.Photos[0].Annotations = []Annotation{{Kind: AnnotPicto, Picto: picto.Sapin, At: &[2]float64{0.5, 0.5}, Size: 1}}
	if n := sec.FormatNeeded(); n != FormatAnnot {
		t.Errorf("secteur : format demandé %d", n)
	}
	if out := issues(topo); out != formatAnnotWarning {
		t.Errorf("contrôle (secteur) :\n%s", out)
	}
	// le panorama du topo, sans nouveauté dans les secteurs : même avertissement
	topo, _ = gvTopo(t, secJoin)
	for _, r := range topo.Sites[0].Sectors[0].Routes {
		for _, l := range r.AllLines() {
			if l != nil {
				l.Join = nil
			}
		}
	}
	topo.Panorama = &Panorama{Image: "p.jpg", Abs: topo.Sites[0].Sectors[0].Photos[0].Abs, Annotations: []Annotation{{Kind: AnnotPath, Style: StyleLink, Points: [][2]float64{{0.1, 0.5}, {0.4, 0.5}}}}}
	if out := issues(topo); out != formatAnnotWarning {
		t.Errorf("contrôle (panorama) :\n%s", out)
	}
}

const formatAnnotWarning = "avertissement: topo.yaml: les nouveaux traits et pictogrammes des annotations (linkup, trait, dessins du terrain…) demandent « format: 8 » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)"
