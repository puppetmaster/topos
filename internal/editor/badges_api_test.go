package editor

import (
	"encoding/json"
	"math"
	"testing"
)

// /api/smooth renvoie la position des pastilles calculée par render.Layout (celle
// du PDF et de la page web) : l'éditeur n'a rien à recalculer.
func TestSmoothBadgePlacement(t *testing.T) {
	s, _ := newTestServer(t)
	post := func(body string) map[string]smoothResult {
		t.Helper()
		w := do(s, "POST", "/api/smooth", nil, body)
		if w.Code != 200 {
			t.Fatalf("POST : %d %s", w.Code, w.Body)
		}
		var res map[string]smoothResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	// trois pieds serrés, dont un numéro large ; la deuxième pastille est posée à la main
	body := `{"w":1500,"h":1000,"lines":[
	 {"key":"a","num":"22bis","points":[[0.50,0.9],[0.5,0.5]]},
	 {"key":"b","num":"23","label":[0.51,0.9],"points":[[0.51,0.9],[0.5,0.5]]},
	 {"key":"c","num":"24","points":[[0.52,0.9],[0.5,0.5]]}]}`
	res := post(body)
	if b := res["b"]; b.BadgePos != [2]float64{0.51, 0.9} || b.BadgeLeader {
		t.Errorf("position manuelle modifiée : %+v", b)
	}
	for _, k := range []string{"a", "c"} {
		r := res[k]
		if math.Hypot(r.BadgePos[0]-0.51, (r.BadgePos[1]-0.9)/1.5) < 0.02 {
			t.Errorf("%s : pastille automatique restée sous la pastille posée : %+v", k, r)
		}
	}
	if !res["a"].BadgeLeader && !res["c"].BadgeLeader {
		t.Error("une pastille très écartée devrait avoir un trait de rappel")
	}
	if res["a"].BadgeFoot != [2]float64{0.5, 0.9} {
		t.Errorf("pied : %v", res["a"].BadgeFoot)
	}
	// voies espacées : rien ne bouge, aucun trait de rappel
	res = post(`{"w":1500,"h":1000,"lines":[
	 {"key":"a","num":"1","points":[[0.2,0.9],[0.2,0.5]]},
	 {"key":"b","num":"2","points":[[0.6,0.9],[0.6,0.5]]}]}`)
	if a := res["a"]; a.BadgePos != [2]float64{0.2, 0.9} || a.BadgeLeader {
		t.Errorf("voie isolée déplacée : %+v", a)
	}
	// départ commun : label_hint est l'emplacement souhaité (non imposé)
	res = post(`{"w":1500,"h":1000,"lines":[{"key":"a","num":"5","label_hint":[0.3,0.8],"points":[[0.2,0.9],[0.2,0.5]]}]}`)
	if a := res["a"]; a.BadgePos != [2]float64{0.3, 0.8} || a.BadgeFoot != [2]float64{0.3, 0.8} {
		t.Errorf("label_hint : %+v", a)
	}
	// badge_min borné
	if w := do(s, "POST", "/api/smooth", nil, `{"w":10,"h":10,"badge_min":9,"lines":[]}`); w.Code != 400 {
		t.Errorf("badge_min hors bornes : %d", w.Code)
	}
}

// Le nom écrit le long du tracé s'écarte d'une cotation placée à la main : le
// serveur renvoie le chemin déjà décalé (l'éditeur ne recalcule rien).
func TestSmoothNameAvoidsManualGrade(t *testing.T) {
	s, _ := newTestServer(t)
	get := func(body string) smoothResult {
		t.Helper()
		w := do(s, "POST", "/api/smooth", nil, body)
		if w.Code != 200 {
			t.Fatalf("POST : %d %s", w.Code, w.Body)
		}
		var res map[string]smoothResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res["a"]
	}
	line := func(extra string) string {
		return `{"w":1500,"h":1000,"lines":[{"key":"a","num":"1","grade":"7a","name":"Préparez vos mouchoirs","name_at":0.5,` + extra +
			`"points":[[0.5,0.9],[0.5,0.2]]}]}`
	}
	free := get(line(""))
	fixed := get(line(`"grade_pos":[0.5,0.55],`))
	if fixed.GradePos != [2]float64{0.5, 0.55} {
		t.Errorf("cotation imposée déplacée : %v", fixed.GradePos)
	}
	if fixed.NamePath == "" || fixed.NamePath == free.NamePath {
		t.Errorf("le nom aurait dû s'écarter de la cotation imposée :\n%s\n%s", free.NamePath, fixed.NamePath)
	}
}
