package editor

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// voie13JSON : tracé réel de 33 points (Les Enfants rois, photo de 4638 x 2982 px).
const voie13JSON = `[[0.3933,0.985],[0.3938,0.9668],[0.3934,0.9334],[0.3958,0.9082],[0.393,0.8895],[0.3981,0.8683],[0.4031,0.8563],[0.4054,0.8413],[0.4006,0.8157],[0.3953,0.8048],[0.3938,0.7901],[0.3927,0.7711],[0.394,0.7487],[0.3972,0.7167],[0.4009,0.6974],[0.4054,0.6785],[0.4098,0.66],[0.4113,0.6507],[0.4156,0.6357],[0.4186,0.6206],[0.4219,0.6063],[0.4261,0.5872],[0.4308,0.5812],[0.432,0.5713],[0.4248,0.5651],[0.4236,0.5547],[0.4246,0.541],[0.4271,0.5281],[0.4296,0.5143],[0.4295,0.5016],[0.4303,0.4829],[0.4304,0.4662],[0.4307,0.4531]]`

type simplifyOut struct {
	Points [][2]float64 `json:"points"`
	Nodes  []struct {
		At   int         `json:"at"`
		Type string      `json:"type"`
		In   *[2]float64 `json:"in"`
		Out  *[2]float64 `json:"out"`
	} `json:"nodes"`
	Belays []struct {
		At   int    `json:"at"`
		Type string `json:"type"`
	} `json:"belays"`
	MaxError float64           `json:"max_error"`
	Segs     []json.RawMessage `json:"segs"`
}

func TestSimplifyAPI(t *testing.T) {
	s, _ := newTestServer(t)
	post := func(body string) (int, simplifyOut) {
		w := do(s, "POST", "/api/simplify", nil, body)
		var o simplifyOut
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
				t.Fatalf("%v : %s", err, w.Body)
			}
		}
		return w.Code, o
	}
	body := func(tol float64, extra string) string {
		return fmt.Sprintf(`{"w":4638,"h":2982,"points":%s,"tolerance":%v%s}`, voie13JSON, tol, extra)
	}
	// tracé réel de 33 points, relais aux points 10 et 20 et un angle au point 15
	extra := `,"belays":[{"at":10,"type":"rappel"},{"at":20,"type":""}],"nodes":[{"at":15,"type":"corner","in":[-0.002,0.001],"out":[0.002,-0.001]}]`
	code, o := post(body(6, extra))
	if code != 200 {
		t.Fatalf("code %d", code)
	}
	if len(o.Points) >= 33 || len(o.Points) < 5 || o.MaxError > 6 || o.MaxError <= 0 {
		t.Errorf("33 -> %d points, écart %v", len(o.Points), o.MaxError)
	}
	if o.Points[0] != [2]float64{0.3933, 0.985} || o.Points[len(o.Points)-1] != [2]float64{0.4307, 0.4531} {
		t.Error("extrémités modifiées")
	}
	if len(o.Belays) != 2 || o.Belays[0].Type != "rappel" || o.Belays[1].Type != "" {
		t.Fatalf("relais : %+v", o.Belays)
	}
	if o.Points[o.Belays[0].At] != [2]float64{0.3938, 0.7901} || o.Points[o.Belays[1].At] != [2]float64{0.4219, 0.6063} {
		t.Errorf("relais déplacés : %v %v", o.Points[o.Belays[0].At], o.Points[o.Belays[1].At])
	}
	if len(o.Nodes) == 0 || len(o.Segs) != len(o.Points)-1 {
		t.Errorf("nœuds %d, segments %d pour %d points", len(o.Nodes), len(o.Segs), len(o.Points))
	}
	corner := false
	for _, n := range o.Nodes {
		corner = corner || (n.Type == "corner" && o.Points[n.At] == [2]float64{0.4054, 0.6785})
	}
	if !corner {
		t.Error("nœud corner perdu")
	}
	// moins de 3 points : renvoyé tel quel
	if code, o := post(`{"w":100,"h":100,"points":[[0.1,0.1],[0.9,0.9]],"tolerance":2}`); code != 200 || len(o.Points) != 2 || o.MaxError != 0 {
		t.Errorf("2 points : %d %+v", code, o)
	}
	// refus
	for name, b := range map[string]string{
		"tolérance nulle":   body(0, ""),
		"tolérance énorme":  body(5000, ""),
		"photo sans taille": `{"w":0,"h":10,"points":[[0,0],[1,1],[0.5,0.5]],"tolerance":2}`,
		"un seul point":     `{"w":10,"h":10,"points":[[0,0]],"tolerance":2}`,
		"relais hors tracé": body(3, `,"belays":[{"at":99}]`),
		"relais inconnu":    body(3, `,"belays":[{"at":3,"type":"zzz"}]`),
		"nœud hors tracé":   body(3, `,"nodes":[{"at":99,"type":"corner"}]`),
		"nœud sans poignée": body(3, `,"nodes":[{"at":3,"type":"smooth"}]`),
		"JSON cassé":        `{"w":`,
		"trop de relais":    body(3, `,"belays":[`+strings.Repeat(`{"at":1},`, 40)+`{"at":1}]`),
	} {
		if code, _ := post(b); code != 400 {
			t.Errorf("%s : code %d au lieu de 400", name, code)
		}
	}
	big := strings.Repeat("[0.1,0.1],", 5000) + "[0.5,0.5]"
	if code, _ := post(`{"w":100,"h":100,"points":[` + big + `],"tolerance":2}`); code != 400 {
		t.Errorf("5001 points : %d", code)
	}
	// protections communes : JSON seulement, Origin, méthode
	if w := do(s, "POST", "/api/simplify", map[string]string{"Content-Type": "text/plain"}, body(3, "")); w.Code < 400 {
		t.Errorf("Content-Type texte accepté : %d", w.Code)
	}
	if w := do(s, "POST", "/api/simplify", map[string]string{"Origin": "http://evil.example"}, body(3, "")); w.Code < 400 {
		t.Errorf("Origin étrangère acceptée : %d", w.Code)
	}
	if w := do(s, "GET", "/api/simplify", nil, ""); w.Code < 400 {
		t.Errorf("GET accepté : %d", w.Code)
	}
}
