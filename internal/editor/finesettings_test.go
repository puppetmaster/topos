package editor

import (
	"os"
	"strings"
	"testing"
)

// Réglages d'illustration (emplacement, voie, largeur) et sauts de page, de l'API au YAML et retour.
func TestFineSettingsAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if len(v.Illustrations) != 1 || v.Illustrations[0].Width != 0 || v.Illustrations[0].Place != "auto" || v.PageBreaks == nil || len(v.PageBreaks) != 0 {
		t.Fatalf("défauts : %+v %#v", v.Illustrations, v.PageBreaks)
	}
	ill := `"illustrations":[{"orig":0,"file":"../images/i1.jpg","place":"auto","route":"2","width":25}]`
	body := saveBody(v, `,`+routesKeep+`,`+ill+`,"page_breaks":["2","2"]`)
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	il := v.Illustrations[0]
	if il.Width != 25 || il.Route != "2" || len(v.PageBreaks) != 1 || v.PageBreaks[0] != "2" {
		t.Fatalf("relecture : %+v %v", il, v.PageBreaks)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "width: 25") || strings.Contains(string(b), "place:") || !strings.Contains(string(b), "page_breaks:") {
		t.Errorf("YAML :\n%s", b)
	}
	// hors bornes : 400, fichier intact
	before, _ := os.ReadFile(sector)
	for _, bad := range []string{`"width":5`, `"width":120`} {
		v = getSector(t, s, "a")
		b := saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":0,"file":"../images/i1.jpg",`+bad+`}]`)
		if w := do(s, "POST", "/api/sector/a", nil, b); w.Code != 400 {
			t.Errorf("%s : %d %s", bad, w.Code, w.Body)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié malgré les refus")
	}
	// retrait : largeur par défaut (0 : une colonne), page à part, liste vide
	v = getSector(t, s, "a")
	b := saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":0,"file":"../images/i1.jpg","place":"page","width":0}],"page_breaks":[]`)
	if w := do(s, "POST", "/api/sector/a", nil, b); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	after, _ := os.ReadFile(sector)
	if strings.Contains(string(after), "width") || strings.Contains(string(after), "page_breaks") || !strings.Contains(string(after), "place: page") {
		t.Errorf("YAML :\n%s", after)
	}
	if v = getSector(t, s, "a"); v.Illustrations[0].Place != "page" || v.Illustrations[0].Width != 0 {
		t.Errorf("relecture : %+v", v.Illustrations[0])
	}
}
