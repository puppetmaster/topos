package editor

import (
	"os"
	"strings"
	"testing"
)

// Voie choisie (carte « Voie choisie ») : enregistrée avec ses textes nettoyés et son cadre arrondi, relue,
// conservée quand le champ est absent, refusée quand elle est invalide, retirée par draws 0.
func TestChoiceAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	routes := func(choice string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a"` + choice + `},{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	save := func(choice string) int {
		t.Helper()
		return do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(choice))).Code
	}
	if code := save(`,"choice":{"draws":3,"why":"  Belle **ligne**  ","crux":"","tips":"Rappel","frame":[0.123456,0.2,0.3,0.4]}`); code != 200 {
		t.Fatalf("enregistrement : %d", code)
	}
	v = getSector(t, s, "a")
	c := v.Routes[0].Choice
	if c == nil || c.Draws != 3 || c.Why != "Belle **ligne**" || c.Tips != "Rappel" || c.Frame == nil || c.Frame[0] != 0.1235 {
		t.Fatalf("relue : %+v", c)
	}
	if v.Routes[1].Choice != nil {
		t.Errorf("voie non choisie : %+v", v.Routes[1].Choice)
	}
	// absent : conservée
	if code := save(""); code != 200 {
		t.Fatalf("sans choice : %d", code)
	}
	if v = getSector(t, s, "a"); v.Routes[0].Choice == nil || v.Routes[0].Choice.Draws != 3 {
		t.Fatalf("perdue : %+v", v.Routes[0].Choice)
	}
	// invalides : note hors de 1..3, texte trop long, cadre hors de la photo ou trop petit
	before, _ := os.ReadFile(sector)
	long := strings.Repeat("a", 2001)
	for _, cj := range []string{
		`{"draws":4}`, `{"draws":-1}`, `{"draws":2,"why":"` + long + `"}`,
		`{"draws":1,"frame":[0.9,0.9,0.5,0.5]}`, `{"draws":1,"frame":[0.1,0.1,0.01,0.3]}`,
	} {
		if code := save(`,"choice":` + cj); code != 400 {
			t.Errorf("%.40s : %d", cj, code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	// draws 0 : retirée, clé effacée du fichier
	if code := save(`,"choice":{"draws":0}`); code != 200 {
		t.Fatalf("retrait : %d", code)
	}
	if v = getSector(t, s, "a"); v.Routes[0].Choice != nil {
		t.Errorf("non retirée : %+v", v.Routes[0].Choice)
	}
	if b, _ := os.ReadFile(sector); strings.Contains(string(b), "choice:") {
		t.Errorf("clé restée :\n%s", b)
	}
}
