package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/testimg"
)

// Autres départs (line.starts) : écrits en flux, relus, retirés avec une liste vide, inchangés s'ils ne bougent pas.
func TestSaveStarts(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Line.Starts = []Start{{At: 1, Points: [][2]float64{{0.3, 0.95}, {0.25, 0.7}}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"starts:", "at: 1", "points: [[0.3, 0.95], [0.25, 0.7]]"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%q absent :\n%s", want, b)
		}
	}
	if strings.Index(string(b), "starts:") < strings.Index(string(b), "points:") {
		t.Errorf("starts avant points :\n%s", b)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := s.Routes[0].Line
	if len(l.Starts) != 1 || l.Starts[0].At != 1 || len(l.Starts[0].Points) != 2 {
		t.Fatalf("relecture : %+v", l.Starts)
	}
	if got := l.Starts[0].Path(l); len(got) != 3 || got[2] != l.Points[1] {
		t.Errorf("Path : %v", got)
	}
	// jonction hors du tracé : refusée
	e = edit(t, p)
	e.Routes[0].Line.Starts = []Start{{At: 2, Points: [][2]float64{{0.3, 0.95}}}}
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), "hors du tracé") {
		t.Errorf("jonction hors du tracé acceptée : %v", err)
	}
	// liste vide : clé retirée
	e = edit(t, p)
	e.Routes[0].Line.Starts = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(p); strings.Contains(string(b), "starts") {
		t.Errorf("starts non retiré :\n%s", b)
	}
}

func TestCheckStarts(t *testing.T) {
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
  - {num: "1", name: ok, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.5], [0.2, 0.2]], starts: [{at: 1, points: [[0.3, 0.9]]}]}}
  - {num: "2", name: pied, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], starts: [{at: 0, points: [[0.3, 0.9]]}]}}
  - {num: "3", name: dehors, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], starts: [{at: 1, points: [[1.3, 0.9]]}]}}
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "starts") {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	if len(msgs) != 2 || !strings.Contains(msgs[0], "jonction au point 0") || !strings.Contains(msgs[1], "hors [0,1]") {
		t.Fatalf("erreurs : %q", msgs)
	}
}

// Un zoom reporte les autres départs avec le tracé.
func TestZoomMapsStarts(t *testing.T) {
	z := &Zoom{Of: "main", Rect: [4]float64{0.5, 0.5, 0.5, 0.5}}
	l := &Line{Photo: "z", Points: [][2]float64{{0, 1}, {0.5, 0.5}}, Starts: []Start{{At: 1, Points: [][2]float64{{1, 1}}}}}
	out := z.OutLine(l)
	if len(out.Starts) != 1 || out.Starts[0].Points[0] != [2]float64{1, 1} || out.Starts[0].At != 1 {
		t.Fatalf("départs reportés : %+v", out.Starts)
	}
	if &out.Starts[0] == &l.Starts[0] {
		t.Error("départs partagés avec l'original")
	}
}
