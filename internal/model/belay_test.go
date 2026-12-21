package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/testimg"
)

func TestBelayUnmarshalMarshal(t *testing.T) {
	var l Line
	src := "points: [[0, 0], [0.1, 0.1], [0.2, 0.2], [0.3, 0.3], [0.4, 0.4], [0.5, 0.5], [0.6, 0.6], [0.7, 0.7]]\nbelays: [3, {at: 6, type: rappel}]\ntop: moulinette\n"
	if err := yaml.Unmarshal([]byte(src), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Belays) != 2 || l.Belays[0] != (Belay{At: 3}) || l.Belays[1] != (Belay{At: 6, Type: "rappel"}) || l.Top != "moulinette" {
		t.Fatalf("lu : %+v top=%q", l.Belays, l.Top)
	}
	out, err := yaml.Marshal(struct {
		Belays []Belay `yaml:"belays"`
	}{l.Belays})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "belays:\n    - 3\n    - {at: 6, type: rappel}" {
		t.Errorf("écrit : %q", got)
	}
	for _, bad := range []string{"belays: [{type: rappel}]", "belays: [abc]", "belays: [[1]]"} {
		if err := yaml.Unmarshal([]byte(bad), &Line{}); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

const belaySector = `name: A
photos:
  - {id: main, file: ../images/a.jpg}
routes:
  - num: "1"
    name: Un # commentaire
    grade: 6a
    line:
      points: [[0.1, 0.9], [0.2, 0.7], [0.3, 0.5], [0.4, 0.1]]
      belays: [1, {at: 2, type: rappel}] # relais
      top: moulinette
`

func TestBelaySaveRoundTrip(t *testing.T) {
	p := writeSample(t)
	if err := os.WriteFile(p, []byte(belaySector), 0o644); err != nil {
		t.Fatal(err)
	}
	// enregistrement sans modification : fichier inchangé (commentaires compris)
	if _, err := SaveSector(p, edit(t, p), 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != belaySector {
		t.Fatalf("fichier modifié par un enregistrement à vide :\n%s", b)
	}
	// liste mixte : entier + type, relais final
	e := edit(t, p)
	l := e.Routes[0].Line
	l.Belays = []Belay{{At: 1, Type: "arbre"}, {At: 2}}
	l.Top = "sommet"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	if !strings.Contains(out, "belays: [{at: 1, type: arbre}, 2]") || !strings.Contains(out, "top: sommet") || !strings.Contains(out, "# commentaire") {
		t.Errorf("écriture :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Routes[0].Line
	if len(got.Belays) != 2 || got.Belays[0] != (Belay{At: 1, Type: "arbre"}) || got.Belays[1] != (Belay{At: 2}) || got.Top != "sommet" {
		t.Errorf("relu : %+v %q", got.Belays, got.Top)
	}
	// retrait : clés supprimées
	e = edit(t, p)
	e.Routes[0].Line.Belays, e.Routes[0].Line.Top = nil, ""
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "belays") || strings.Contains(string(b), "top:") {
		t.Errorf("clés non retirées :\n%s", b)
	}
	// type inconnu refusé, fichier intact
	before, _ := os.ReadFile(p)
	e = edit(t, p)
	e.Routes[0].Line.Belays = []Belay{{At: 1, Type: "lune"}}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("type inconnu accepté")
	}
	e.Routes[0].Line.Belays, e.Routes[0].Line.Top = nil, "lune"
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("top inconnu accepté")
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié par un enregistrement refusé")
	}
}

func TestBelayCheck(t *testing.T) {
	check := func(line string) []string {
		t.Helper()
		dir := t.TempDir()
		for _, d := range []string{"sectors", "images"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for n, c := range map[string]string{
			"topo.yaml":         "title: T\n",
			"images/p.jpg":      string(testimg.BombPNG(1, 1)),
			"sectors/01-a.yaml": "name: A\nphotos:\n  - { id: main, file: ../images/p.jpg }\nroutes:\n  - num: \"1\"\n    name: V\n    grade: 6a\n    line: { points: [[0.1, 0.9], [0.2, 0.5], [0.3, 0.1]], " + line + " }\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		topo, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		var msgs []string
		for _, is := range topo.Check() {
			if !is.Warning {
				msgs = append(msgs, is.Msg)
			}
		}
		return msgs
	}
	if m := check("belays: [1], top: rappel"); len(m) != 0 {
		t.Errorf("valide refusé : %v", m)
	}
	for line, want := range map[string]string{
		"belays: [{at: 1, type: lune}]":     "type \"lune\" inconnu",
		"belays: [5]":                       "relais 5 hors des points",
		"belays: [-1]":                      "relais -1 hors des points",
		"belays: [1, 1]":                    "relais 1 en double",
		"belays: [1, {at: 1, type: arbre}]": "relais 1 en double",
		"top: lune":                         "line.top \"lune\" inconnu",
	} {
		m := check(line)
		if len(m) == 0 || !strings.Contains(strings.Join(m, "|"), want) {
			t.Errorf("%s : %v, attendu %q", line, m, want)
		}
	}
}

// { at, type } est lu de façon stricte : une clé mal orthographiée est une erreur, pas un relais
// au type par défaut.
func TestBelayUnknownKey(t *testing.T) {
	var l Line
	err := yaml.Unmarshal([]byte("points: [[0, 0], [0.1, 0.1], [0.2, 0.2]]\nbelays: [{at: 1, typo: rappel}]\n"), &l)
	if err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatalf("clé inconnue d'un relais acceptée : %v (%+v)", err, l.Belays)
	}
	if err := yaml.Unmarshal([]byte("belays: [{at: 1, type: rappel}]\n"), &l); err != nil || l.Belays[0] != (Belay{At: 1, Type: "rappel"}) {
		t.Fatalf("relais valide refusé : %v %+v", err, l.Belays)
	}
}
