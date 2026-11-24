package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTextScaleUnmarshal(t *testing.T) {
	cases := []struct {
		in   string
		want TextScale
		err  bool
	}{
		{"0.8", TextScale{0.8, 0.8, 0.8}, false},
		{"2", TextScale{2, 2, 2}, false},
		{"{ grade: 0.8, name: 1.2, badge: 1 }", TextScale{0.8, 1.2, 1}, false},
		{"{ grade: 1.5 }", TextScale{1.5, 1, 1}, false}, // clés absentes = 1
		{"{}", TextScale{1, 1, 1}, false},
		{"{ grade: 9 }", TextScale{9, 1, 1}, false}, // lu tel quel : Check signale
		{"{ size: 1 }", TextScale{}, true},
		{"{ grade: abc }", TextScale{}, true},
		{"abc", TextScale{}, true},
		{"[1, 2]", TextScale{}, true},
	}
	for _, c := range cases {
		var v struct {
			TS *TextScale `yaml:"text_scale"`
		}
		err := yaml.Unmarshal([]byte("text_scale: "+c.in+"\n"), &v)
		if c.err {
			if err == nil {
				t.Errorf("%q : erreur attendue", c.in)
			}
			continue
		}
		if err != nil || v.TS == nil || *v.TS != c.want {
			t.Errorf("%q : %+v (%v), attendu %+v", c.in, v.TS, err, c.want)
		}
	}
	var nilTS *TextScale
	if nilTS.Eff() != (TextScale{1, 1, 1}) {
		t.Error("Eff(nil) != 1")
	}
}

func TestCheckTextScale(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: a.jpg\n")
	write("a.jpg", "x")
	write("sectors/01-a.yaml", `name: A
photos:
  - { id: ok1, file: ../a.jpg, text_scale: 0.3 }
  - { id: ok2, file: ../a.jpg, text_scale: { grade: 3, name: 0.5 } }
  - { id: bad1, file: ../a.jpg, text_scale: 0.2 }
  - { id: bad2, file: ../a.jpg, text_scale: { grade: 1, name: 3.5, badge: 0 } }
routes:
  - {num: "1", name: ok, grade: 5a, line: {photo: ok1, points: [[0.1, 0.9], [0.2, 0.2]], name_size: 3}}
  - {num: "2", name: bad, grade: 5a, line: {photo: ok1, points: [[0.1, 0.9], [0.2, 0.2]], name_size: 0.1}}
  - {num: "3", name: bad, grade: 5a, line: {photo: ok1, points: [[0.1, 0.9], [0.2, 0.2]], name_size: 3.1}}
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && (strings.Contains(is.Msg, "text_scale") || strings.Contains(is.Msg, "name_size")) {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	all := strings.Join(msgs, "\n")
	if len(msgs) != 7 { // bad1 : 3 clés ; bad2 : 2 ; 2 voies
		t.Fatalf("%d erreurs, attendu 7 :\n%s", len(msgs), all)
	}
	for _, want := range []string{`"bad1"`, `text_scale.name 3.5`, `text_scale.badge 0`, `voie "2"`, `voie "3"`} {
		if !strings.Contains(all, want) {
			t.Errorf("%q absent :\n%s", want, all)
		}
	}
	if strings.Contains(all, `"ok1"`) || strings.Contains(all, `"ok2"`) || strings.Contains(all, `voie "1"`) {
		t.Errorf("valeur valide refusée :\n%s", all)
	}
}

func TestSaveTextScale(t *testing.T) {
	p := writeSample(t)
	set := func(ts *TextScale) string {
		t.Helper()
		e := edit(t, p)
		e.Photos = []PhotoEdit{{ID: "main", TextScale: ts}}
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	load := func() *TextScale {
		t.Helper()
		s, err := LoadSector(p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s.Photos[0].TextScale
	}

	// toutes égales : forme scalaire
	out := set(&TextScale{0.8, 0.8, 0.8})
	if !strings.Contains(out, "    text_scale: 0.8\n") || !strings.Contains(out, "# En-tête du fichier") || !strings.Contains(out, "# commentaire de ligne") {
		t.Fatalf("scalaire :\n%s", out)
	}
	if ts := load(); ts == nil || *ts != (TextScale{0.8, 0.8, 0.8}) {
		t.Errorf("relecture scalaire : %+v", ts)
	}
	// ordre des clés : après file, avant routes
	if strings.Index(out, "file: ../images/a.jpg") > strings.Index(out, "text_scale") {
		t.Errorf("ordre des clés :\n%s", out)
	}
	// différentes : table
	out = set(&TextScale{1.5, 1.2, 0.8})
	if !strings.Contains(out, "text_scale: {grade: 1.5, name: 1.2, badge: 0.8}") || strings.Count(out, "text_scale") != 1 {
		t.Fatalf("table :\n%s", out)
	}
	if ts := load(); ts == nil || *ts != (TextScale{1.5, 1.2, 0.8}) {
		t.Errorf("relecture table : %+v", ts)
	}
	// nil : ne touche pas
	if out = set(nil); !strings.Contains(out, "grade: 1.5") {
		t.Errorf("nil a modifié text_scale :\n%s", out)
	}
	// arrondi à 2 décimales
	if out = set(&TextScale{1.234, 1.234, 1.234}); !strings.Contains(out, "text_scale: 1.23\n") {
		t.Errorf("arrondi :\n%s", out)
	}
	// tout à 1 : clé retirée
	if out = set(&TextScale{1, 1, 1}); strings.Contains(out, "text_scale") {
		t.Errorf("clé conservée :\n%s", out)
	}
	if ts := load(); ts != nil {
		t.Errorf("relecture : %+v", ts)
	}
	// valeur inchangée : forme d'origine (et commentaire) conservée
	data, _ := os.ReadFile(p)
	custom := strings.Replace(string(data), "    file: ../images/a.jpg\n", "    file: ../images/a.jpg\n    text_scale: { badge: 0.8, grade: 1.5 }  # mon réglage\n", 1)
	if err := os.WriteFile(p, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	out = set(&TextScale{1.5, 1, 0.8})
	if !strings.Contains(out, "text_scale: {badge: 0.8, grade: 1.5} # mon réglage") {
		t.Errorf("valeur inchangée réécrite :\n%s", out)
	}
	// hors bornes ou NaN : refus, fichier intact
	before, _ := os.ReadFile(p)
	for _, bad := range []TextScale{{0.1, 1, 1}, {1, 4, 1}, {1, 1, 0}, {nan(), 1, 1}} {
		e := edit(t, p)
		e.Photos = []PhotoEdit{{ID: "main", TextScale: &bad}}
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("%+v accepté", bad)
		}
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié malgré l'erreur")
	}
}

func TestSaveNameSize(t *testing.T) {
	p := writeSample(t)
	set := func(v *float64) string {
		t.Helper()
		e := edit(t, p)
		e.Routes[0].Line.NameOnLine = true
		e.Routes[0].Line.NameSize = v
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	if out := set(f64(1.3)); !strings.Contains(out, "name_size: 1.3") || !strings.Contains(out, "# première voie") {
		t.Fatalf("écriture :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil || s.Routes[0].Line.EffNameSize() != 1.3 {
		t.Fatalf("relecture : %v %+v", err, s.Routes[0].Line)
	}
	if out := set(f64(1.0)); strings.Contains(out, "name_size") {
		t.Errorf("1 non omis :\n%s", out)
	}
	set(f64(2))
	if out := set(nil); strings.Contains(out, "name_size") {
		t.Errorf("nil non omis :\n%s", out)
	}
	for _, bad := range []float64{0.2, 3.2, nan()} {
		e := edit(t, p)
		e.Routes[0].Line.NameSize = &bad
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("%v accepté", bad)
		}
	}
}

func nan() float64 { var z float64; return z / z }
