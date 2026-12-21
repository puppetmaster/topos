package editor

import (
	"os"
	"strings"
	"testing"
)

func TestFromSectorAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	body := func(from string) string {
		return `,"routes":[` +
			`{"orig":0,"num":"1","name":"V1","grade":"6a","pitches":[{"orig":-1,"grade":"6a"},{"orig":-1,"grade":"6b"}],"line":{"photo":"p1","points":[[0.1,0.9],[0.1,0.5],[0.1,0.2]],"belays":[{"at":1,"type":""}],"label":null}},` +
			`{"orig":1,"num":"2","name":"V2","grade":"6b","pitches":[{"orig":-1,"grade":"6a"},{"orig":-1,"grade":"7a"}],"line":{"photo":"p1",` + from + `"points":[[0.12,0.52],[0.3,0.3],[0.35,0.1]],"belays":[],"label":null}}]`
	}
	good := `"from":{"route":"1","belay":1,"rid":7},`
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body(good))); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), `from: {route: "1", belay: 1}`) {
		t.Errorf("YAML sans from :\n%s", b)
	}
	// le premier point propre est recollé sur le relais 1 de la voie 1 à l'enregistrement
	if !strings.Contains(string(b), "[0.1, 0.5], [0.3, 0.3]") {
		t.Errorf("premier point non recollé sur le relais :\n%s", b)
	}
	// relecture : from renvoyé, sans le champ interne du client
	v = getSector(t, s, "a")
	f := v.Routes[1].Line.From
	if f == nil || f.Route != "1" || f.Belay != 1 {
		t.Fatalf("relecture : %+v", f)
	}
	if w := do(s, "GET", "/api/sector/a", nil, ""); !strings.Contains(w.Body.String(), `"from":{"route":"1","belay":1}`) {
		t.Errorf("JSON : %s", w.Body)
	}
	if v.Routes[0].Line.From != nil {
		t.Error("la voie 1 n'a pas de départ commun")
	}
	// refus : relais 0, voie vide, propre numéro
	for name, bad := range map[string]string{
		"relais 0":   `"from":{"route":"1","belay":0},`,
		"sans voie":  `"from":{"route":"","belay":1},`,
		"soi-même":   `"from":{"route":"2","belay":1},`,
		"relais <0":  `"from":{"route":"1","belay":-2},`,
		"relais mur": `"from":{"route":"1","belay":9999},`,
		"les deux":   `"from":{"route":"1","belay":1,"point":1},`,
		"point <0":   `"from":{"route":"1","point":-1},`,
	} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body(bad))); w.Code != 400 {
			t.Errorf("%s : %d", name, w.Code)
		}
	}
	// départ d'un point (variante) : point 1 de la voie 1, écrit et recollé
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body(`"from":{"route":"1","point":1,"rid":7},`))); w.Code != 200 {
		t.Fatalf("POST point : %d %s", w.Code, w.Body)
	}
	if b, _ = os.ReadFile(sector); !strings.Contains(string(b), `from: {route: "1", point: 1}`) {
		t.Errorf("YAML sans from point :\n%s", b)
	}
	v = getSector(t, s, "a")
	if f := v.Routes[1].Line.From; f == nil || f.Point != 1 || f.Belay != 0 {
		t.Errorf("relecture point : %+v", f)
	}
	// détacher : la clé disparaît, le tracé propre reste
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body(""))); w.Code != 200 {
		t.Fatalf("détacher : %d %s", w.Code, w.Body)
	}
	b, _ = os.ReadFile(sector)
	if strings.Contains(string(b), "from:") || !strings.Contains(string(b), "[0.3, 0.3]") {
		t.Errorf("YAML après détachement :\n%s", b)
	}
}
