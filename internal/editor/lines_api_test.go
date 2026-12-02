package editor

import (
	"os"
	"strings"
	"testing"
)

// Tracés d'une voie sur plusieurs photos : lecture (lines toujours une liste), écriture,
// « lines » absent = inchangés, [] = retirés, refus (photo inconnue, doublon, sans photo).
func TestLinesSectorAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if v.Routes[0].Lines == nil || len(*v.Routes[0].Lines) != 0 {
		t.Fatalf("lines à la lecture : %+v", v.Routes[0].Lines)
	}
	route := func(lines string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","line":{"photo":"p1","points":[[0.1,0.9],[0.2,0.5]],"belays":[],"label":null}` + lines + `},` +
			`{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	two := `,"lines":[{"photo":"p2","points":[[0.7,0.9],[0.8,0.4]],"belays":[],"label":null,"name":true}]`
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, route(two))); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), "lines:") || !strings.Contains(string(b), "photo: p2") {
		t.Fatalf("YAML sans lines :\n%s", b)
	}
	v = getSector(t, s, "a")
	if ls := v.Routes[0].Lines; ls == nil || len(*ls) != 1 || (*ls)[0].Photo != "p2" || !(*ls)[0].Name || len((*ls)[0].Points) != 2 {
		t.Fatalf("relecture : %+v", v.Routes[0].Lines)
	}
	// absent : inchangés
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, route(""))); w.Code != 200 {
		t.Fatalf("POST sans lines : %d %s", w.Code, w.Body)
	}
	if b, _ = os.ReadFile(sector); !strings.Contains(string(b), "photo: p2") {
		t.Errorf("lines effacé par un client qui ne l'envoie pas :\n%s", b)
	}
	// refus
	v = getSector(t, s, "a")
	for name, bad := range map[string]string{
		"photo inconnue": `,"lines":[{"photo":"p9","points":[[0.1,0.9],[0.2,0.5]],"belays":[]}]`,
		"photo de line":  `,"lines":[{"photo":"p1","points":[[0.1,0.9],[0.2,0.5]],"belays":[]}]`,
		"doublon":        `,"lines":[{"photo":"p2","points":[[0.1,0.9],[0.2,0.5]]},{"photo":"p2","points":[[0.1,0.9],[0.2,0.5]]}]`,
		"sans photo":     `,"lines":[{"photo":"","points":[[0.1,0.9],[0.2,0.5]]}]`,
		"relais":         `,"lines":[{"photo":"p2","points":[[0.1,0.9],[0.2,0.5]],"belays":[{"at":5}]}]`,
	} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, route(bad))); w.Code != 400 {
			t.Errorf("%s : %d %s", name, w.Code, w.Body)
		}
	}
	// [] : retirés
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, route(`,"lines":[]`))); w.Code != 200 {
		t.Fatalf("POST [] : %d %s", w.Code, w.Body)
	}
	if b, _ = os.ReadFile(sector); strings.Contains(string(b), "lines:") {
		t.Errorf("lines non retiré :\n%s", b)
	}
}
