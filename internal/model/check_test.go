package model

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/testimg"
)

func TestCheckReferences(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"sectors", "images/refs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: images/a.jpg\n")
	write("images/a.jpg", string(testimg.BombPNG(1, 1)))
	write("images/refs/ok.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: main
    file: ../images/a.jpg
    references:
      - file: ../images/refs/ok.jpg
        opacity: 0.4
        transform: [0.1, 0.2, 1.1, 5]
      - file: ../images/refs/absente.jpg
      - file: ../images/refs/ok.jpg
        opacity: 1.2
      - file: ../images/refs/ok.jpg
        transform: [0, 0, 0, 0]
      - file: ../images/refs/ok.jpg
        transform: [0, 0, 1]
routes: []
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Where, "référence") {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	want := []string{"référence 2 | image de référence introuvable", "référence 3 | référence : opacity 1.2", "référence 4 | référence : échelle", "référence 5 | référence : transform doit"}
	if len(msgs) != len(want) {
		t.Fatalf("%d erreurs : %q", len(msgs), msgs)
	}
	for i, w := range want {
		if !strings.Contains(msgs[i], w) {
			t.Errorf("erreur %d = %q, attendu %q", i, msgs[i], w)
		}
	}
}

func TestCheckOverlay(t *testing.T) {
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
	write("a.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: p1
    file: ../a.jpg
    overlay: none
  - id: p2
    file: ../a.jpg
    overlay: badges
  - id: p3
    file: ../a.jpg
    overlay: full
  - id: p4
    file: ../a.jpg
  - id: p5
    file: ../a.jpg
    overlay: hidden
routes: []
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "overlay") {
			msgs = append(msgs, is.Msg)
		}
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0], `"p5"`) || !strings.Contains(msgs[0], `"hidden"`) {
		t.Fatalf("erreurs overlay : %q", msgs)
	}
}

func TestCheckNameOnLine(t *testing.T) {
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
	write("a.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: p
    file: ../a.jpg
routes:
  - {num: "1", name: ok, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name: true, name_at: 0.5, name_side: right}}
  - {num: "2", name: at0, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name: true, name_at: 0}}
  - {num: "3", name: at1, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name_at: 1.0}}
  - {num: "4", name: side, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name_side: top}}
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && (strings.Contains(is.Msg, "name_at") || strings.Contains(is.Msg, "name_side")) {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	if len(msgs) != 3 || !strings.Contains(msgs[0], "voie \"2\"") || !strings.Contains(msgs[1], "voie \"3\"") || !strings.Contains(msgs[2], "name_side \"top\"") {
		t.Fatalf("erreurs : %q", msgs)
	}
}

func TestCheckRecallLabels(t *testing.T) {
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
	write("a.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: p
    file: ../a.jpg
routes:
  - {num: "1", name: ok, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], labels: [0.3, 0.7]}}
  - {num: "2", name: out, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], labels: [1.2]}}
  - {num: "3", name: many, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], labels: [0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7]}}
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "labels") {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	if len(msgs) != 2 || !strings.Contains(msgs[0], "hors de ]0,1[") || !strings.Contains(msgs[1], "6 au plus") {
		t.Fatalf("erreurs : %q", msgs)
	}
}

func TestCheckRejectsBadImageFormat(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: images/a.jpg\n")
	write("images/a.jpg", "pas une image")
	write("sectors/01-a.yaml", "name: A\nroutes: []\n")
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "image illisible") {
			found = true
		}
	}
	if !found {
		t.Errorf("format invalide non signalé : %+v", topo.Check())
	}
}

func writeGeoTopo(t *testing.T, site string) *Topo {
	t.Helper()
	dir := t.TempDir()
	for rel, s := range map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/a/site.yaml":         "name: A\n" + site,
		"sites/a/sectors/01-x.yaml": "name: X\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
		"sites/b/site.yaml":         "name: B\n",
		"sites/b/sectors/01-y.yaml": "name: Y\nroutes:\n  - { num: \"1\", name: W, grade: 6a }\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return topo
}

func errorsOf(topo *Topo) string {
	var b strings.Builder
	for _, is := range topo.Check() {
		if !is.Warning {
			b.WriteString(is.String() + "\n")
		}
	}
	return b.String()
}

func TestCheckParkingAndFoot(t *testing.T) {
	ok := writeGeoTopo(t, "parking: {lat: 47.09871, lon: 4.77632}\nfoot: {lat: -45, lon: 179.9}\n")
	if e := errorsOf(ok); e != "" {
		t.Errorf("coordonnées valides refusées : %s", e)
	}
	if st := ok.Sites[0]; st.Parking == nil || st.Parking.Lat != 47.09871 || st.Foot == nil || st.Foot.Lon != 179.9 {
		t.Errorf("parking et pied mal lus : %+v %+v", st.Parking, st.Foot)
	}
	for _, tc := range []struct{ yaml, want string }{
		{"parking: {lat: 91, lon: 4}\n", "parking : latitude"},
		{"foot: {lat: 45, lon: 181}\n", "foot : longitude"},
		{"location: {lat: 45, lon: -200}\n", "location : longitude"},
	} {
		if e := errorsOf(writeGeoTopo(t, tc.yaml)); !strings.Contains(e, tc.want) {
			t.Errorf("%q : erreur attendue %q, obtenu %q", tc.yaml, tc.want, e)
		}
	}
	// format : clé inconnue ou valeur non numérique refusée au chargement
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "sites/a/sectors"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sites/a/site.yaml"), []byte("name: A\nparking: {lat: nord, lon: 4}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sites/a/sectors/01-x.yaml"), []byte("name: X\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"), 0o644)
	if _, err := Load(dir); err == nil {
		t.Error("latitude non numérique acceptée")
	}
}

func TestLegacyParkingAndFoot(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "sectors"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\nlocation: {lat: 1, lon: 2}\nparking: {lat: 1.1, lon: 2.1}\nfoot: {lat: 99, lon: 2.2}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sectors/01-x.yaml"), []byte("name: X\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"), 0o644)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st := topo.Sites[0]; st.Parking == nil || st.Parking.Lat != 1.1 || st.Foot == nil {
		t.Errorf("site implicite sans parking ni pied : %+v", st)
	}
	if e := errorsOf(topo); !strings.Contains(e, "foot : latitude") {
		t.Errorf("pied hors bornes non signalé : %q", e)
	}
}

// NaN dans une coordonnée de [0,1] : « v < 0 || v > 1 » le laissait passer (check « ok », puis
// build en échec sur le JSON). Chaque champ est maintenant refusé par Check.
func TestCheckRejectsNaNCoords(t *testing.T) {
	const sector = `name: S
photos:
  - { id: main, file: ../a.png }
routes:
  - num: "1"
    name: V
    grade: 5a
    pitches: [{ grade: 5a }, { grade: 5b }]
    line:
      photo: main
      points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]]
      belays: [1]
`
	cases := map[string]struct{ old, new, want string }{
		"point":     {"[0.1, 0.5], [0.1, 0.1]]", "[.nan, 0.5], [0.1, 0.1]]", "point 1 hors [0,1]"},
		"label":     {"belays: [1]", "belays: [1]\n      label: [.nan, 0.5]", "line.label hors [0,1]"},
		"pitch_pos": {"belays: [1]", "belays: [1]\n      pitch_pos: { 1: [0.5, .nan] }", "pitch_pos : position de L1"},
		"grade_pos": {"belays: [1]", "belays: [1]\n      grade_pos: [.nan, 0.5]", "grade_pos"},
		"border":    {"routes:", "borders:\n  - { sector: autre, route: \"1\", line: { photo: main, points: [[.nan, 0.5], [0.2, 0.1]] } }\nroutes:", "point 0 hors [0,1]"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, topo := writeFine(t, strings.Replace(sector, c.old, c.new, 1))
			if errs := fineIssues(topo, false); !strings.Contains(errs, c.want) {
				t.Errorf("erreurs :\n%s\nattendu %q", errs, c.want)
			}
		})
	}
	_, topo := writeFine(t, sector)
	if errs := fineIssues(topo, false); errs != "" {
		t.Errorf("secteur valide refusé :\n%s", errs)
	}
}

// inPhoto : NaN et infini refusés, bornes acceptées.
func TestInPhoto(t *testing.T) {
	if inPhoto([2]float64{math.NaN(), 0.5}) || inPhoto([2]float64{0.5, math.Inf(1)}) || !inPhoto([2]float64{0, 1}) {
		t.Error("inPhoto : NaN ou infini accepté, ou bornes refusées")
	}
}

func TestCheckSameSectorName(t *testing.T) {
	dir := t.TempDir()
	for rel, s := range map[string]string{
		"topo.yaml":         "title: T\n",
		"sectors/01-a.yaml": "name: Mur d'échauffement\nroutes: []\n",
		"sectors/02-b.yaml": "name: Mur d’échauffement\nroutes: []\n",
		"sectors/03-c.yaml": "name: Autre\nroutes: []\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, is := range topo.Check() {
		if strings.Contains(is.Msg, "même nom de secteur") {
			n++
			if !is.Warning || !strings.Contains(is.Where, "02-b") {
				t.Errorf("avertissement attendu sur 02-b : %+v", is)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d avertissements de nom en double", n)
	}
}
