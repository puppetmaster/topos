package render

import (
	"reflect"
	"testing"
)

// nameBoxesOf : emprise du nom d'un tracé, recalculée depuis son chemin (un
// corps de large, ±0,65 corps de haut), indépendamment de nameAlong. Le chemin
// dépasse le texte de 25 % (namePad) : on ignore 10 % à chaque bout.
func nameBoxesOf(g LineGeom, aspect float64) []box {
	fs := NameFontSize * g.NameScale
	var bs []box
	n := len(g.NamePath)
	for _, p := range g.NamePath[n/10 : n-n/10] {
		bs = append(bs, box{p.X - 0.6*fs, p.Y - 0.65*fs*aspect, p.X + 0.6*fs, p.Y + 0.65*fs*aspect})
	}
	return bs
}

func overlapsName(g LineGeom, b box, aspect float64) bool {
	for _, n := range nameBoxesOf(g, aspect) {
		if n.overlap(b) > 0 {
			return true
		}
	}
	return false
}

// Un long nom sur un tracé court, une cotation placée à la main au milieu : le
// nom s'écarte de la cotation (qui ne bouge pas).
func TestNameAvoidsManualGrade(t *testing.T) {
	in := LineInput{
		Points: [][2]float64{{0.5, 0.9}, {0.5, 0.2}}, Grade: "7a",
		NameText: "Préparez vos mouchoirs", NameAt: 0.5, NameSide: "left",
	}
	free := Layout([]LineInput{in}, 1.5, Scales{})[0]
	in.GradePos = &[2]float64{0.5, 0.55}
	g := Layout([]LineInput{in}, 1.5, Scales{})[0]
	if g.GradePos.X != 0.5 || g.GradePos.Y != 0.55 {
		t.Fatalf("la cotation imposée a bougé : %v", g.GradePos)
	}
	if !overlapsName(free, gradeBox("7a", g.GradePos, 1.5, 1), 1.5) {
		t.Fatal("le cas de test ne provoque aucun recouvrement sans correction")
	}
	if g.NameText == "" || len(g.NamePath) < 2 {
		t.Fatal("le nom a disparu")
	}
	if overlapsName(g, gradeBox("7a", g.GradePos, 1.5, 1), 1.5) {
		t.Errorf("le nom recouvre la cotation imposée : %v", g.NamePath[0])
	}
	// un nom décalé reste le long du tracé, du même côté
	for _, p := range g.NamePath {
		if p.X >= 0.5 {
			t.Fatalf("le nom a changé de côté : %v", p)
		}
	}
}

// Sans recouvrement, le nom reste exactement où il était demandé.
func TestNameUnchangedWithoutOverlap(t *testing.T) {
	in := LineInput{
		Points: [][2]float64{{0.5, 0.9}, {0.5, 0.1}}, Grade: "7a", Num: "3",
		NameText: "La TD-", NameAt: 0.7, NameSide: "left",
	}
	base := Layout([]LineInput{in}, 1.5, Scales{})[0]
	in.GradePos = &[2]float64{0.52, 0.3} // loin du nom
	g := Layout([]LineInput{in}, 1.5, Scales{})[0]
	if !reflect.DeepEqual(base.NamePath, g.NamePath) || base.NameScale != g.NameScale {
		t.Errorf("le nom a bougé sans recouvrement :\n%v\n%v", base.NamePath, g.NamePath)
	}
}

// Le nom s'écarte de la pastille du numéro (posée au pied, ou imposée).
func TestNameAvoidsBadge(t *testing.T) {
	in := LineInput{
		Points: [][2]float64{{0.5, 0.9}, {0.5, 0.2}}, Num: "5", Label: &[2]float64{0.5, 0.45},
		NameText: "Un nom", NameAt: 0.5, NameSide: "on",
	}
	g := Layout([]LineInput{in}, 1.5, Scales{})[0]
	if overlapsName(g, badgeBoxNum(g.Label, "5", 1.5, 1), 1.5) {
		t.Errorf("le nom recouvre la pastille : %v", g.NamePath[0])
	}
}

// Le nom glisse, puis change de côté, puis se réduit : sans place libre il
// reste au moins affiché (jamais supprimé), au plus près de la demande.
func TestNameNoRoomKeepsName(t *testing.T) {
	// la cotation imposée occupe toute la largeur utile autour d'un tracé court
	in := LineInput{
		Points: [][2]float64{{0.5, 0.6}, {0.5, 0.5}}, Grade: "7a/7b+/8a",
		GradePos: &[2]float64{0.5, 0.55}, NameText: "Nom", NameSide: "left",
	}
	g := Layout([]LineInput{in}, 1, Scales{})[0]
	if g.NameText != "Nom" || len(g.NamePath) < 2 || g.NameScale < nameMinScale {
		t.Errorf("nom : %+v", g)
	}
}

// Grande voie : l'étiquette de longueur automatique s'écarte du nom, qui
// s'écarte lui-même d'une cotation imposée.
func TestNameAndPitchLabels(t *testing.T) {
	in := gvLine(0.5, 3)
	in.NameText, in.NameAt, in.NameSide = "Droit d'hauteur", 0.4, "left"
	g := Layout([]LineInput{in}, 1.5, Scales{})[0]
	if len(g.PitchLabels) != 3 || len(g.NamePath) < 2 {
		t.Fatalf("étiquettes %d, nom %d", len(g.PitchLabels), len(g.NamePath))
	}
	for _, pl := range g.PitchLabels {
		if overlapsName(g, pitchBox(pl.Text, pl.Grade, pl.Pos, 1.5, 1), 1.5) {
			t.Errorf("étiquette %s recouverte par le nom", pl.Text)
		}
	}
}
