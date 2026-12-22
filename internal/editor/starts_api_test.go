package editor

import (
	"encoding/json"
	"fmt"
	"github.com/puppetmaster/topos/internal/model"
	"strings"
	"testing"
)

// /api/smooth : un chemin par autre départ, du pied à la jonction (même calcul que le PDF).
func TestSmoothStarts(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "POST", "/api/smooth", nil, `{"w":1000,"h":1000,"lines":[
	 {"key":"a","num":"1","grade":"6a","points":[[0.3,0.9],[0.3,0.5],[0.3,0.1]],"starts":[[[0.5,0.9],[0.3,0.5]]]},
	 {"key":"b","num":"2","grade":"5c","points":[[0.7,0.9],[0.7,0.1]]}]}`)
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	var res map[string]smoothResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if a := res["a"]; len(a.Starts) != 1 || !strings.HasPrefix(a.Starts[0], "M500") {
		t.Errorf("autres départs : %+v", a.Starts)
	}
	if len(res["b"].Starts) != 0 {
		t.Errorf("départ en trop : %+v", res["b"].Starts)
	}
	if w := do(s, "POST", "/api/smooth", nil, `{"w":10,"h":10,"lines":[{"key":"a","num":"1","points":[[0,0],[1,1]],"starts":[[[0,0]],[[0,0]],[[0,0]],[[0,0]]]}]}`); w.Code != 400 {
		t.Errorf("4 autres départs : %d", w.Code)
	}
}

// /api/simplify garde les jonctions des autres départs (keep) et renvoie leurs nouveaux indices.
func TestSimplifyKeepsStartJunctions(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "POST", "/api/simplify", nil, fmt.Sprintf(`{"w":4638,"h":2982,"points":%s,"tolerance":6,"keep":[12]}`, voie13JSON))
	if w.Code != 200 {
		t.Fatalf("code %d %s", w.Code, w.Body)
	}
	var o struct {
		Points [][2]float64 `json:"points"`
		Keep   []int        `json:"keep"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
		t.Fatal(err)
	}
	if len(o.Points) >= 33 || len(o.Keep) != 1 || o.Points[o.Keep[0]] != [2]float64{0.394, 0.7487} {
		t.Errorf("jonction : %d points, keep %v", len(o.Points), o.Keep)
	}
	if w := do(s, "POST", "/api/simplify", nil, fmt.Sprintf(`{"w":4638,"h":2982,"points":%s,"tolerance":6,"keep":[40]}`, voie13JSON)); w.Code != 400 {
		t.Errorf("point à garder hors du tracé : %d", w.Code)
	}
}

// lineFromJSON : autres départs vérifiés (jonction sur le tracé, 3 au plus) et points ramenés dans la photo.
func TestLineFromJSONStarts(t *testing.T) {
	ids := map[string]bool{"p": true}
	base := `{"photo":"p","points":[[0.1,0.9],[0.2,0.5],[0.2,0.1]],"starts":%s}`
	parse := func(starts string) (*lineJSON, error) {
		var lj lineJSON
		return &lj, json.Unmarshal(fmt.Appendf(nil, base, starts), &lj)
	}
	lj, _ := parse(`[{"at":1,"points":[[1.4,0.95]]}]`)
	l, err := lineFromJSON("1", lj, ids)
	if err != nil || len(l.Starts) != 1 || l.Starts[0].At != 1 || l.Starts[0].Points[0] != [2]float64{1, 0.95} {
		t.Fatalf("départ valide : %+v %v", l, err)
	}
	if back := lineToJSON(l); len(back.Starts) != 1 || back.Starts[0].At != 1 {
		t.Errorf("relecture : %+v", back.Starts)
	}
	for _, bad := range []string{`[{"at":0,"points":[[0.3,0.9]]}]`, `[{"at":3,"points":[[0.3,0.9]]}]`, `[{"at":1,"points":[]}]`,
		`[{"at":1,"points":[[0,0]]},{"at":1,"points":[[0,0]]},{"at":1,"points":[[0,0]]},{"at":1,"points":[[0,0]]}]`} {
		lj, _ := parse(bad)
		if _, err := lineFromJSON("1", lj, ids); err == nil {
			t.Errorf("accepté : %s", bad)
		}
	}
}

func TestLineFromJSONStyle(t *testing.T) {
	ids := map[string]bool{"p": true}
	parse := func(style string) (*model.Line, error) {
		var lj lineJSON
		if err := json.Unmarshal(fmt.Appendf(nil, `{"photo":"p","points":[[0.1,0.9],[0.2,0.1]],"style":%s}`, style), &lj); err != nil {
			t.Fatal(err)
		}
		return lineFromJSON("1", &lj, ids)
	}
	l, err := parse(`{"width":1.456,"dash":"dotted","halo":"#AABBCC"}`)
	if err != nil || l.Style == nil || *l.Style != (model.LineStyle{Width: 1.46, Dash: "dotted", Halo: "#aabbcc"}) {
		t.Fatalf("style valide : %+v %v", l, err)
	}
	if back := lineToJSON(l); back.Style == nil || back.Style.Dash != "dotted" {
		t.Errorf("relecture : %+v", back.Style)
	}
	if l, err = parse(`{}`); err != nil || l.Style != nil {
		t.Errorf("style vide : %+v %v", l.Style, err)
	}
	for _, bad := range []string{`{"width":9}`, `{"dash":"x"}`, `{"halo":"red"}`} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%s accepté", bad)
		}
	}
}
