package belay

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestTypes(t *testing.T) {
	want := []string{"relais", "moulinette", "rappel", "chaine", "non_relie", "arbre", "sommet", "a_equiper", "aucun"}
	got := IDs()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("IDs = %v", got)
	}
	for i, id := range want {
		if !Valid(id) || Index(id) != i {
			t.Errorf("%s : valide=%v index=%d", id, Valid(id), Index(id))
		}
		if Label(id, "fr") == id || Label(id, "en") == id {
			t.Errorf("%s : libellé absent", id)
		}
	}
	if Valid("") || Valid("rappelx") || Valid("../x") || Index("x") != -1 {
		t.Error("identifiant inconnu accepté")
	}
	if Label("chaine", "fr") != "Relais chaîné" || Label("sommet", "fr") != "Sortie au sommet" || Label("a_equiper", "fr") != "Relais à équiper" {
		t.Error("libellés français")
	}
}

func TestSprite(t *testing.T) {
	svg := "<svg>" + Symbols() + "</svg>"
	if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
		t.Fatalf("SVG mal formé : %v", err)
	}
	for _, id := range IDs() {
		if !strings.Contains(svg, `id="bel-`+id+`"`) {
			t.Errorf("symbole %s absent", id)
		}
	}
	if strings.Contains(svg, "<script") || strings.Contains(svg, "style=") || strings.Contains(svg, "href") {
		t.Error("le sprite ne doit contenir ni script, ni style en ligne, ni lien")
	}
	if s := Symbols("rappel", "inconnu"); strings.Count(s, "<symbol") != 1 || !strings.Contains(s, "bel-rappel") {
		t.Errorf("Symbols filtré : %s", s)
	}
}
