package editor

import (
	"os"
	"strings"
	"testing"
)

// Réglages fins : illustration scale / offset et secteur page_breaks, de l'API au YAML et retour.
func TestFineSettingsAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if len(v.Illustrations) != 1 || v.Illustrations[0].Scale != 1 || v.Illustrations[0].Offset.X != 0 || v.PageBreaks == nil || len(v.PageBreaks) != 0 {
		t.Fatalf("défauts : %+v %#v", v.Illustrations, v.PageBreaks)
	}
	ill := `"illustrations":[{"orig":0,"file":"../images/i1.jpg","scale":0.5,"offset":{"x":4,"y":-2.5}}]`
	body := saveBody(v, `,`+routesKeep+`,`+ill+`,"page_breaks":["2","2"]`)
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	il := v.Illustrations[0]
	if il.Scale != 0.5 || il.Offset.X != 4 || il.Offset.Y != -2.5 || len(v.PageBreaks) != 1 || v.PageBreaks[0] != "2" {
		t.Fatalf("relecture : %+v %v", il, v.PageBreaks)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "scale: 0.5") || !strings.Contains(string(b), "offset: {x: 4.0, y: -2.5}") || !strings.Contains(string(b), "page_breaks:") {
		t.Errorf("YAML :\n%s", b)
	}
	// hors bornes : 400, fichier intact
	before, _ := os.ReadFile(sector)
	for _, bad := range []string{`"scale":2`, `"offset":{"x":41,"y":0}`} {
		v = getSector(t, s, "a")
		b := saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":0,"file":"../images/i1.jpg",`+bad+`}]`)
		if w := do(s, "POST", "/api/sector/a", nil, b); w.Code != 400 {
			t.Errorf("%s : %d %s", bad, w.Code, w.Body)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié malgré les refus")
	}
	// retrait : échelle 1, décalage nul, liste vide
	v = getSector(t, s, "a")
	b := saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":0,"file":"../images/i1.jpg","scale":1,"offset":{"x":0,"y":0}}],"page_breaks":[]`)
	if w := do(s, "POST", "/api/sector/a", nil, b); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if after, _ := os.ReadFile(sector); strings.Contains(string(after), "scale") || strings.Contains(string(after), "offset") || strings.Contains(string(after), "page_breaks") {
		t.Errorf("non retirés :\n%s", after)
	}
}
