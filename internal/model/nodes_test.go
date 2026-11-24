package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/testimg"
)

func pr(x, y float64) *[2]float64 { return &[2]float64{x, y} }

func TestNodeUnmarshal(t *testing.T) {
	var l Line
	src := "points: [[0.1, 0.9], [0.2, 0.5], [0.3, 0.1]]\nnodes:\n  - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.1]}\n  - {at: 2, type: corner, in: [0.0, 0.05]}\n"
	if err := yaml.Unmarshal([]byte(src), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Nodes) != 2 || l.Nodes[0].At != 1 || l.Nodes[0].Type != "smooth" || *l.Nodes[0].Out != [2]float64{-0.01, -0.1} ||
		l.Nodes[1].Out != nil || *l.Nodes[1].In != [2]float64{0, 0.05} {
		t.Fatalf("lu : %+v", l.Nodes)
	}
	for _, bad := range []string{
		"nodes: [{type: smooth}]",
		"nodes: [3]",
		"nodes: [{at: 1, type: smooth, couleur: rouge}]",
		"nodes: [{at: 1, type: smooth, in: [0.1]}]",
		"nodes: [{at: x, type: smooth}]",
	} {
		if err := yaml.Unmarshal([]byte(bad), &Line{}); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
	out, err := yaml.Marshal(struct {
		Nodes []Node `yaml:"nodes"`
	}{l.Nodes})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "nodes:\n    - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.1]}\n    - {at: 2, type: corner, in: [0.0, 0.05]}" {
		t.Errorf("écrit : %q", got)
	}
}

func TestCheckNodes(t *testing.T) {
	sm := func(at int, typ string, in, out *[2]float64) Node { return Node{At: at, Type: typ, In: in, Out: out} }
	tests := []struct {
		name    string
		nodes   []Node
		n       int
		aspect  float64
		errs    string // sous-chaîne attendue dans une erreur ("" : aucune)
		warns   string // idem pour un avertissement
		noIssue bool
	}{
		{"valide", []Node{sm(1, "smooth", pr(0, 0.05), pr(0, -0.05))}, 4, 1, "", "", true},
		{"hors des points", []Node{sm(4, "corner", nil, nil)}, 4, 1, "nœud 4 hors des points", "", false},
		{"indice négatif", []Node{sm(-1, "corner", nil, nil)}, 4, 1, "nœud -1 hors des points", "", false},
		{"doublon", []Node{sm(1, "corner", nil, nil), sm(1, "corner", nil, nil)}, 4, 1, "nœud 1 en double", "", false},
		{"type inconnu", []Node{sm(1, "auto", nil, nil)}, 4, 1, `type "auto" inconnu`, "", false},
		{"type vide", []Node{sm(1, "", nil, nil)}, 4, 1, "inconnu", "", false},
		{"in manquant", []Node{sm(1, "smooth", nil, pr(0, -0.05))}, 4, 1, "« in » et « out » sont obligatoires", "", false},
		{"out manquant symmetric", []Node{sm(2, "symmetric", pr(0, 0.05), nil)}, 4, 1, "obligatoires", "", false},
		{"premier sans out", []Node{sm(0, "smooth", pr(0, 0.05), nil)}, 4, 1, "« out » est obligatoire", "", false},
		{"dernier sans in", []Node{sm(3, "smooth", nil, pr(0, 0.05))}, 4, 1, "« in » est obligatoire", "", false},
		{"premier : in toléré", []Node{sm(0, "smooth", pr(5e-3, 0.05), pr(0, -0.05))}, 4, 1, "", "", true},
		{"corner sans poignée", []Node{sm(1, "corner", nil, nil)}, 4, 1, "", "", true},
		{"corner non aligné : ok", []Node{sm(1, "corner", pr(0.1, 0), pr(0.1, 0))}, 4, 1, "", "", true},
		{"valeur > 1", []Node{sm(1, "corner", pr(1.5, 0), nil)}, 4, 1, "[-1, 1]", "", false},
		{"valeur NaN", []Node{sm(1, "corner", nil, pr(nan(), 0))}, 4, 1, "[-1, 1]", "", false},
		{"non aligné", []Node{sm(1, "smooth", pr(0, 0.05), pr(0.05, -0.05))}, 4, 1, "", "non alignées", false},
		{"même sens", []Node{sm(1, "smooth", pr(0, 0.05), pr(0, 0.05))}, 4, 1, "", "non alignées", false},
		{"alignés, longueurs libres", []Node{sm(1, "smooth", pr(0, 0.05), pr(0, -0.2))}, 4, 1, "", "", true},
		{"symmetric longueurs différentes", []Node{sm(1, "symmetric", pr(0, 0.05), pr(0, -0.2))}, 4, 1, "", "longueurs différentes", false},
		{"symmetric ok à l'arrondi près", []Node{sm(1, "symmetric", pr(0.0123, 0.05), pr(-0.0123, -0.0501))}, 4, 1, "", "", true},
		// alignés en pixels (aspect 2 : x compte double), pas en normalisé
		{"aligné en pixels seulement", []Node{sm(1, "smooth", pr(0.1, 0.1), pr(-0.05, -0.1))}, 4, 2, "", "non alignées", false},
		{"aligné en pixels", []Node{sm(1, "smooth", pr(0.05, 0.1), pr(-0.1, -0.2))}, 4, 2, "", "", true},
		{"aspect inconnu : alignement omis", []Node{sm(1, "symmetric", pr(0, 0.05), pr(0.3, 0.3))}, 4, 0, "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errs, warns []string
			for _, is := range CheckNodes(tt.nodes, tt.n, tt.aspect) {
				if is.Warning {
					warns = append(warns, is.Msg)
				} else {
					errs = append(errs, is.Msg)
				}
			}
			e, w := strings.Join(errs, "|"), strings.Join(warns, "|")
			if tt.errs == "" && e != "" || tt.errs != "" && !strings.Contains(e, tt.errs) {
				t.Errorf("erreurs %q, attendu %q", e, tt.errs)
			}
			if tt.warns == "" && w != "" || tt.warns != "" && !strings.Contains(w, tt.warns) {
				t.Errorf("avertissements %q, attendu %q", w, tt.warns)
			}
		})
	}
}

func TestCheckNodesViaTopo(t *testing.T) {
	check := func(nodes string) (errs, warns string) {
		dir := t.TempDir()
		for _, d := range []string{"sectors", "images"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for n, c := range map[string]string{
			"topo.yaml":         "title: T\n",
			"images/p.jpg":      string(testimg.BombPNG(1, 1)),
			"sectors/01-a.yaml": "name: A\nphotos:\n  - { id: main, file: ../images/p.jpg }\nroutes:\n  - num: \"1\"\n    name: V\n    grade: 6a\n    line: { points: [[0.1, 0.9], [0.2, 0.5], [0.3, 0.1]], nodes: " + nodes + " }\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		topo, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, is := range topo.Check() {
			if is.Warning {
				warns += is.Msg + "|"
			} else {
				errs += is.Msg + "|"
			}
		}
		return
	}
	if e, w := check("[{at: 1, type: symmetric, in: [0, 0.05], out: [0, -0.05]}]"); e != "" || strings.Contains(w, "nœud") {
		t.Errorf("valide refusé : %q %q", e, w)
	}
	if e, _ := check("[{at: 7, type: corner}]"); !strings.Contains(e, "nœud 7 hors des points") {
		t.Errorf("hors points : %q", e)
	}
	// les poignées de travers avertissent (la photo de test a des dimensions connues)
	if _, w := check("[{at: 1, type: smooth, in: [0, 0.05], out: [0.05, -0.05]}]"); !strings.Contains(w, "non alignées") {
		t.Errorf("pas d'avertissement d'alignement : %q", w)
	}
}

const nodesSector = `name: A
photos:
  - {id: main, file: ../images/a.jpg}
routes:
  - num: "1"
    name: Un # commentaire
    grade: 6a
    line:
      points: [[0.1, 0.9], [0.2, 0.7], [0.3, 0.5], [0.4, 0.1]]
      nodes: [{at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.1]}, {at: 2, type: corner}] # poignées
      top: moulinette
`

func TestNodesSaveRoundTrip(t *testing.T) {
	p := writeSample(t)
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string { b, _ := os.ReadFile(p); return string(b) }
	save := func(mut func(l *Line)) error {
		t.Helper()
		e := edit(t, p)
		if mut != nil {
			mut(e.Routes[0].Line)
		}
		_, err := SaveSector(p, e, 0)
		return err
	}

	write(nodesSector)
	if err := save(nil); err != nil || read() != nodesSector {
		t.Fatalf("enregistrement à vide : %v\n%s", err, read())
	}
	// valeurs identiques aux arrondis près : nœud non touché, commentaire gardé
	if err := save(func(l *Line) { l.Nodes[0].In = pr(0.010004, 0.079996) }); err != nil || read() != nodesSector {
		t.Fatalf("arrondi : %v\n%s", err, read())
	}
	// modification : réécriture en flux, 4 décimales, triée par indice
	err := save(func(l *Line) {
		l.Nodes = []Node{{At: 2, Type: "symmetric", In: pr(0.123456, -0.05), Out: pr(-0.123456, 0.05)}, {At: 1, Type: "corner", Out: pr(0.02, 0)}}
	})
	if err != nil {
		t.Fatal(err)
	}
	out := read()
	if !strings.Contains(out, "nodes: [{at: 1, type: corner, out: [0.02, 0.0]}, {at: 2, type: symmetric, in: [0.1235, -0.05], out: [-0.1235, 0.05]}]") ||
		!strings.Contains(out, "# commentaire") || !strings.Contains(out, "top: moulinette") {
		t.Errorf("écriture :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Routes[0].Line.Nodes; len(got) != 2 || got[1].Type != "symmetric" || *got[1].In != [2]float64{0.1235, -0.05} || got[0].In != nil {
		t.Errorf("relu : %+v", got)
	}
	// nil : ne touche pas aux nœuds existants (client qui les ignore)
	before := read()
	if err := save(func(l *Line) { l.Nodes = nil }); err != nil || read() != before {
		t.Errorf("nil : %v\n%s", err, read())
	}
	// nil mais un point retiré qui orphelinerait un nœud : refusé, fichier intact
	err = save(func(l *Line) { l.Nodes = nil; l.Points = l.Points[:2] })
	var ie *InvalidError
	if !errors.As(err, &ie) || read() != before {
		t.Errorf("orphelin : %v", err)
	}
	// refusés, fichier intact
	for name, nodes := range map[string][]Node{
		"hors des points": {{At: 9, Type: "corner"}},
		"doublon":         {{At: 1, Type: "corner"}, {At: 1, Type: "corner"}},
		"type inconnu":    {{At: 1, Type: "auto"}},
		"poignée absente": {{At: 1, Type: "smooth", In: pr(0, 0.1)}},
		"hors [-1,1]":     {{At: 1, Type: "corner", In: pr(2, 0)}},
	} {
		err := save(func(l *Line) { l.Nodes = nodes })
		if !errors.As(err, &ie) {
			t.Errorf("%s : %v, InvalidError attendue", name, err)
		}
		if read() != before {
			t.Errorf("%s : fichier modifié", name)
		}
	}
	// liste vide : clé supprimée
	if err := save(func(l *Line) { l.Nodes = []Node{} }); err != nil || strings.Contains(read(), "nodes") {
		t.Errorf("clé non retirée : %v\n%s", err, read())
	}
}
