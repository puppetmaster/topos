package editor

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func TestNodesSectorAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if v.Routes[0].Line.Nodes == nil || len(v.Routes[0].Line.Nodes) != 0 {
		t.Errorf("lecture sans nœud : %#v (liste vide attendue)", v.Routes[0].Line.Nodes)
	}
	if w := do(s, "GET", "/api/sector/a", nil, ""); !strings.Contains(w.Body.String(), `"nodes":[]`) {
		t.Errorf("JSON sans nœud : %s", w.Body)
	}
	line := func(nodes string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","line":{"photo":"p1","points":[[0.1,0.9],[0.2,0.5],[0.3,0.2]],"belays":[]` + nodes + `,"label":null}},` +
			`{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	good := `,"nodes":[{"at":1,"type":"smooth","in":[0.01,0.08],"out":[-0.01,-0.1]},{"at":2,"type":"corner","in":null,"out":null}]`
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, line(good))); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), "nodes: [{at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.1]}, {at: 2, type: corner}]") {
		t.Errorf("YAML :\n%s", b)
	}
	v = getSector(t, s, "a")
	if got := v.Routes[0].Line.Nodes; len(got) != 2 || got[0].Type != "smooth" || *got[0].Out != [2]float64{-0.01, -0.1} || got[1].In != nil {
		t.Errorf("relecture : %+v", got)
	}
	if w := do(s, "GET", "/api/sector/a", nil, ""); !strings.Contains(w.Body.String(), `"nodes":[{"at":1,"type":"smooth","in":[0.01,0.08],"out":[-0.01,-0.1]},{"at":2,"type":"corner","in":null,"out":null}]`) {
		t.Errorf("JSON : %s", w.Body)
	}
	// client qui n'envoie pas « nodes » : nœuds conservés
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, line(""))); w.Code != 200 {
		t.Fatalf("POST sans nodes : %d %s", w.Code, w.Body)
	}
	if b2, _ := os.ReadFile(sector); !strings.Contains(string(b2), "nodes: [") {
		t.Errorf("nœuds perdus par un client qui les ignore :\n%s", b2)
	}
	// ... mais un point retiré par ce client qui orphelinerait un nœud : 400, pas de perte
	v = getSector(t, s, "a")
	before, _ := os.ReadFile(sector)
	short := `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","line":{"photo":"p1","points":[[0.1,0.9],[0.2,0.5]],"belays":[],"label":null}},{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, short)); w.Code != 400 {
		t.Errorf("orphelin : %d", w.Code)
	}
	// entrées refusées
	for name, bad := range map[string]string{
		"hors des points": `,"nodes":[{"at":3,"type":"corner"}]`,
		"négatif":         `,"nodes":[{"at":-1,"type":"corner"}]`,
		"doublon":         `,"nodes":[{"at":1,"type":"corner"},{"at":1,"type":"corner"}]`,
		"type inconnu":    `,"nodes":[{"at":1,"type":"auto"}]`,
		"poignée absente": `,"nodes":[{"at":1,"type":"smooth","in":[0,0.1]}]`,
		"hors [-1,1]":     `,"nodes":[{"at":1,"type":"corner","in":[1.5,0]}]`,
		"trop de nœuds":   `,"nodes":[{"at":0,"type":"corner"},{"at":1,"type":"corner"},{"at":2,"type":"corner"},{"at":2,"type":"corner"}]`,
	} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, line(bad))); w.Code != 400 {
			t.Errorf("%s : %d", name, w.Code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	// liste vide : clé retirée
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, line(`,"nodes":[]`))); w.Code != 200 {
		t.Fatalf("POST vide : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(sector); strings.Contains(string(b), "nodes") {
		t.Errorf("clé non retirée :\n%s", b)
	}
}

func TestSmoothNodesAPI(t *testing.T) {
	s, _ := newTestServer(t)
	post := func(body string) (int, map[string]smoothResult, string) {
		w := do(s, "POST", "/api/smooth", nil, body)
		var res map[string]smoothResult
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res, w.Body.String()
	}
	pts := `[[0.1,0.9],[0.3,0.6],[0.3,0.6],[0.2,0.3],[0.4,0.1]]`
	// sans « nodes » : comme avant, avec les segments en plus
	code, base, raw := post(`{"w":1000,"h":500,"lines":[{"key":"a","points":` + pts + `}]}`)
	if code != 200 || len(base["a"].Segs) != 3 {
		t.Fatalf("sans nodes : %d %s", code, raw)
	}
	// points fusionnés : segments 0 (0->1), 1 (2->3), 2 (3->4)
	for i, want := range [][2]int{{0, 1}, {2, 3}, {3, 4}} {
		if g := base["a"].Segs[i]; g.From != want[0] || g.To != want[1] {
			t.Errorf("seg %d : %d->%d, attendu %v", i, g.From, g.To, want)
		}
	}
	if sg := base["a"].Segs[0]; sg.P0 != [2]float64{0.1, 0.9} || sg.P1 != [2]float64{0.3, 0.6} {
		t.Errorf("extrémités : %+v", sg)
	}
	// avec nœud : poignées appliquées dans les segments et dans le chemin d
	code, res, raw := post(`{"w":1000,"h":500,"lines":[{"key":"a","points":` + pts + `,"nodes":[{"at":3,"type":"corner","in":[0,0.05],"out":[0.02,-0.04]}]}]}`)
	if code != 200 {
		t.Fatalf("avec nodes : %d %s", code, raw)
	}
	sg := res["a"].Segs
	if sg[1].C2 != [2]float64{0.2, 0.35} || sg[2].C1 != [2]float64{0.22, 0.26} {
		t.Errorf("poignées non appliquées : %+v", sg)
	}
	if sg[0] != base["a"].Segs[0] || res["a"].D == base["a"].D {
		t.Errorf("segment voisin changé ou chemin identique")
	}
	for _, g := range sg {
		for _, p := range [][2]float64{g.P0, g.C1, g.C2, g.P1} {
			if math.IsNaN(p[0]) || math.IsNaN(p[1]) {
				t.Fatalf("NaN : %+v", g)
			}
		}
	}
	for name, bad := range map[string]string{
		"hors des points": `[{"at":9,"type":"corner"}]`,
		"type inconnu":    `[{"at":1,"type":"x"}]`,
		"trop de nœuds":   `[{"at":0,"type":"corner"},{"at":1,"type":"corner"},{"at":2,"type":"corner"},{"at":3,"type":"corner"},{"at":4,"type":"corner"},{"at":4,"type":"corner"}]`,
		"valeur énorme":   `[{"at":1,"type":"corner","in":[1e9,0]}]`,
		"poignée absente": `[{"at":1,"type":"smooth","in":[0,0.1]}]`,
	} {
		if c, _, _ := post(`{"w":1000,"h":500,"lines":[{"key":"a","points":` + pts + `,"nodes":` + bad + `}]}`); c != 400 {
			t.Errorf("%s : %d", name, c)
		}
	}
}
