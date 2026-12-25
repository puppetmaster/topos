package editor

import (
	"os"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
)

// L'éditeur propose tous les pictogrammes et tous les styles de chemin du modèle (listes d'annot.js), aux mêmes couleurs.
func TestAnnotListsMatchModel(t *testing.T) {
	b, err := os.ReadFile("web/annot.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	decl := func(name string) string {
		_, s, ok := strings.Cut(js, "const "+name+" = [[")
		if !ok {
			t.Fatalf("%s introuvable", name)
		}
		s, _, _ = strings.Cut(s, "]];")
		return "[" + s
	}
	signs, land := decl("ANNOT_PICTOS"), decl("ANNOT_LAND")
	for _, ty := range picto.Types() {
		in, out := signs, land
		if ty.Land {
			in, out = land, signs
		}
		if k := "['" + ty.ID + "',"; !strings.Contains(in, k) || strings.Contains(out, k) {
			t.Errorf("pictogramme %s mal rangé dans annot.js", ty.ID)
		}
	}
	styles := decl("ANNOT_STYLES")
	for _, st := range model.AnnotStyles() {
		if !strings.Contains(styles, "['"+st+"',") {
			t.Errorf("style %s absent d'annot.js", st)
		}
		if c := (model.Annotation{Kind: model.AnnotPath, Style: st}).EffColor(); !strings.Contains(js, st+": '"+c+"'") {
			t.Errorf("couleur de %s : attendu %s dans annot.js", st, c)
		}
	}
}
