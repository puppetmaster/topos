package model

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestLocalizedCopies : la traduction de la couverture, du panorama et des annotations rend des copies ; le topo
// d'origine (partagé par les autres langues) garde ses textes.
func TestLocalizedCopies(t *testing.T) {
	tx := func(s string) string { return "EN:" + s }

	if localizedCover(nil, tx) != nil || localizedPanorama(nil, tx) != nil || localizedAnnotations(nil, tx) != nil {
		t.Error("nil traduit en non-nil")
	}
	empty := &CoverDesign{}
	if localizedCover(empty, tx) != empty {
		t.Error("couverture sans texte recopiée")
	}

	cov := &CoverDesign{Texts: []CoverText{{Text: "Titre"}, {Text: "Sous-titre"}}}
	c := localizedCover(cov, tx)
	if c.Texts[0].Text != "EN:Titre" || c.Texts[1].Text != "EN:Sous-titre" {
		t.Errorf("couverture : %+v", c.Texts)
	}
	if cov.Texts[0].Text != "Titre" || cov.Texts[1].Text != "Sous-titre" {
		t.Errorf("couverture d'origine modifiée : %+v", cov.Texts)
	}

	pan := &Panorama{Caption: "Vue", Annotations: []Annotation{{Text: "Parking"}}}
	p := localizedPanorama(pan, tx)
	if p.Caption != "EN:Vue" || p.Annotations[0].Text != "EN:Parking" {
		t.Errorf("panorama : %q %+v", p.Caption, p.Annotations)
	}
	if pan.Caption != "Vue" || pan.Annotations[0].Text != "Parking" {
		t.Errorf("panorama d'origine modifié : %q %+v", pan.Caption, pan.Annotations)
	}
}

// TestNodeStrictKeys : un nœud de tracé refuse une clé inconnue (avec sa ligne et son nom), exige « at », et lit
// sans erreur ses poignées.
func TestNodeStrictKeys(t *testing.T) {
	var l Line
	err := yaml.Unmarshal([]byte("points: [[0, 0], [0.1, 0.1], [0.2, 0.2]]\nnodes:\n  - {at: 1, tipe: smooth}\n"), &l)
	if err == nil || !strings.Contains(err.Error(), "tipe") || !strings.Contains(err.Error(), "ligne 3") {
		t.Errorf("clé inconnue d'un nœud : %v", err)
	}
	if err := yaml.Unmarshal([]byte("points: [[0, 0], [0.1, 0.1]]\nnodes: [{type: smooth}]\n"), &l); err == nil || !strings.Contains(err.Error(), "« at »") {
		t.Errorf("nœud sans at : %v", err)
	}
	if err := yaml.Unmarshal([]byte("points: [[0, 0], [0.1, 0.1]]\nnodes: [3]\n"), &l); err == nil {
		t.Error("nœud qui n'est pas un dictionnaire accepté")
	}
	l = Line{}
	if err := yaml.Unmarshal([]byte("points: [[0, 0], [0.1, 0.1], [0.2, 0.2]]\nnodes: [{at: 1, type: smooth, in: [0.05, 0.05], out: [0.15, 0.15]}]\n"), &l); err != nil {
		t.Fatal(err)
	}
	if n := l.Nodes; len(n) != 1 || n[0].At != 1 || n[0].Type != "smooth" || n[0].In == nil || n[0].Out[0] != 0.15 {
		t.Errorf("nœud lu : %+v", n)
	}
}
