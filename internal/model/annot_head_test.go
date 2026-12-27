package model

import (
	"testing"
)

// Pointe d'un tracé fléché : valeurs connues, tracés fléchés seulement ; pointe par défaut omise à l'écriture ;
// une pointe choisie exige le format 10.
func TestAnnotHead(t *testing.T) {
	seg := [][2]float64{{0.1, 0.1}, {0.5, 0.5}}
	for _, h := range AnnotHeads() {
		a := Annotation{Kind: AnnotPath, Style: StyleArrow, Head: h, Points: seg}
		if err := a.Validate(); err != nil {
			t.Errorf("%s : %v", h, err)
		}
	}
	for _, a := range []Annotation{
		{Kind: AnnotPath, Style: StyleArrow, Head: "fleur", Points: seg},
		{Kind: AnnotPath, Style: StyleTrail, Head: HeadChevron, Points: seg},
		{Kind: AnnotPath, Style: StylePlain, Head: HeadChevron, Points: seg},
		{Kind: AnnotZone, Head: HeadChevron, Points: [][2]float64{{0, 0}, {1, 0}, {1, 1}}},
	} {
		if a.Validate() == nil {
			t.Errorf("pointe acceptée : %+v", a)
		}
	}
	if h := (Annotation{Kind: AnnotPath, Style: StyleBoth}).EffHead(); h != HeadDefault {
		t.Errorf("pointe par défaut : %q", h)
	}
	if h := (Annotation{Kind: AnnotPath, Style: StyleLimit}).EffHead(); h != "" {
		t.Errorf("limite sans pointe : %q", h)
	}
	// écriture : la pointe par défaut n'est pas écrite ; une autre l'est
	c := cleanAnnotations([]Annotation{
		{Kind: AnnotPath, Style: StyleArrow, Head: HeadDefault, Points: seg},
		{Kind: AnnotPath, Style: StyleArrow, Head: HeadHarpoon, Points: seg},
	})
	if c[0].Head != "" || c[1].Head != HeadHarpoon {
		t.Errorf("écriture : %+v", c)
	}
	if f := AnnotFormat(c[:1]); f != 1 {
		t.Errorf("pointe par défaut : format %d", f)
	}
	if f := AnnotFormat(c); f != FormatHead {
		t.Errorf("pointe choisie : format %d", f)
	}
	s := &Sector{Photos: []Photo{{Annotations: c}}}
	if f := s.FormatNeeded(); f != FormatHead {
		t.Errorf("secteur : format %d", f)
	}
	// style enregistré : la pointe est reprise et contrôlée
	if err := (AnnotStyle{Name: "Flèche fine", Kind: AnnotPath, Style: StyleArrow, Head: HeadChevron}).Validate(); err != nil {
		t.Error(err)
	}
	if (AnnotStyle{Name: "Sentier", Kind: AnnotPath, Style: StyleTrail, Head: HeadChevron}).Validate() == nil {
		t.Error("pointe d'un sentier acceptée")
	}
}
