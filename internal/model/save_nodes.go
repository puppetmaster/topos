// Utilitaires yaml.Node de l'enregistrement : nombres, paires, listes, clés.

package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"maps"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// fmtNum formate un flottant YAML à 2 décimales (sans zéros inutiles).
func fmtNum(x float64) string {
	s := strconv.FormatFloat(Round2(x), 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// Round4 arrondit à 4 décimales.
func Round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

// Round6 arrondit à 6 décimales (précision des coordonnées renvoyées par l'API).
func Round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// fmtFloat formate un flottant YAML ; les entiers gardent ".0" pour rester
// des !!float (sinon yaml.v3 écrirait une étiquette explicite).
func fmtFloat(x float64) string {
	s := strconv.FormatFloat(Round4(x)+0, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func pairNode(p [2]float64) *yaml.Node {
	return &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		scalarNode(fmtFloat(p[0]), "!!float"), scalarNode(fmtFloat(p[1]), "!!float"),
	}}
}

func readPair(n *yaml.Node) ([2]float64, bool) {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 2 {
		return [2]float64{}, false
	}
	a, e1 := strconv.ParseFloat(n.Content[0].Value, 64)
	b, e2 := strconv.ParseFloat(n.Content[1].Value, 64)
	return [2]float64{a, b}, e1 == nil && e2 == nil
}

func setPair(m *yaml.Node, key string, p [2]float64) {
	if _, cur := mapGet(m, key); cur != nil {
		if q, ok := readPair(cur); ok && Round4(q[0]) == Round4(p[0]) && Round4(q[1]) == Round4(p[1]) {
			return
		}
	}
	mapSet(m, key, pairNode(p), lineKeyOrder)
}

// setLabels écrit labels (étiquettes de rappel, fractions du tracé) en flux, à 2 décimales ; une
// liste inchangée garde son texte d'origine.
func setLabels(ln *yaml.Node, fs []float64) {
	if len(fs) == 0 {
		mapDel(ln, "labels")
		return
	}
	if _, cur := mapGet(ln, "labels"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(fs) {
		same := true
		for i, c := range cur.Content {
			v, err := strconv.ParseFloat(c.Value, 64)
			same = same && err == nil && Round2(v) == Round2(fs[i])
		}
		if same {
			return
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, f := range fs {
		seq.Content = append(seq.Content, scalarNode(fmtNum(f), "!!float"))
	}
	mapSet(ln, "labels", seq, lineKeyOrder)
}

// setPitchPos écrit pitch_pos (positions des étiquettes des longueurs), en flux et
// par numéro de longueur croissant ; une position inchangée garde son texte d'origine.
func setPitchPos(ln *yaml.Node, pos map[int][2]float64) {
	if len(pos) == 0 {
		mapDel(ln, "pitch_pos")
		return
	}
	var cur *yaml.Node
	if _, c := mapGet(ln, "pitch_pos"); c != nil && c.Kind == yaml.MappingNode {
		cur = c
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	for _, n := range slices.Sorted(maps.Keys(pos)) {
		key := strconv.Itoa(n)
		v := pairNode(pos[n])
		if cur != nil {
			if _, old := mapGet(cur, key); old != nil {
				if q, ok := readPair(old); ok && Round4(q[0]) == Round4(pos[n][0]) && Round4(q[1]) == Round4(pos[n][1]) {
					v = old
				}
			}
		}
		m.Content = append(m.Content, scalarNode(key, "!!int"), v)
	}
	mapSet(ln, "pitch_pos", m, lineKeyOrder)
}

// setPoints écrit points en style flux, sauf s'ils sont inchangés (aux
// arrondis près) : le style d'origine est alors conservé.
// setStarts écrit starts (autres départs : { at, points } en flux, 4 décimales) ;
// clé retirée sans autre départ, inchangée (commentaires compris) si la valeur est la
// même aux arrondis près. Erreur pour une jonction hors du tracé de npoints points.
func setStarts(ln *yaml.Node, starts []Start, npoints int) error {
	if len(starts) > MaxStarts {
		return i18n.Errorf("%d autres départs, %d au plus", len(starts), MaxStarts)
	}
	for i, s := range starts {
		if s.At < 1 || s.At >= npoints {
			return i18n.Errorf("autre départ %d : jonction au point %d, hors du tracé", i+1, s.At)
		}
		if len(s.Points) == 0 {
			return i18n.Errorf("autre départ %d : aucun point", i+1)
		}
		for _, p := range s.Points {
			if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
				return i18n.New("point invalide")
			}
		}
	}
	if len(starts) == 0 {
		mapDel(ln, "starts")
		return nil
	}
	if _, cur := mapGet(ln, "starts"); cur != nil {
		var old []Start
		if err := cur.Decode(&old); err == nil && len(old) == len(starts) {
			same := true
			for i := range old {
				same = same && old[i].At == starts[i].At && reflect.DeepEqual(roundPts(old[i].Points), roundPts(starts[i].Points))
			}
			if same {
				return nil
			}
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, s := range starts {
		pts := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, p := range s.Points {
			pts.Content = append(pts.Content, pairNode(p))
		}
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			scalarNode("at", "!!str"), scalarNode(strconv.Itoa(s.At), "!!int"),
			scalarNode("points", "!!str"), pts,
		}})
	}
	mapSet(ln, "starts", seq, lineKeyOrder)
	return nil
}

func setPoints(ln *yaml.Node, pts [][2]float64) {
	if _, cur := mapGet(ln, "points"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(pts) {
		same := true
		for i, c := range cur.Content {
			if q, ok := readPair(c); !ok || Round4(q[0]) != Round4(pts[i][0]) || Round4(q[1]) != Round4(pts[i][1]) {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, p := range pts {
		seq.Content = append(seq.Content, pairNode(p))
	}
	mapSet(ln, "points", seq, lineKeyOrder)
}

// setNodes écrit nodes (style flux, 4 décimales, triés par indice). nil = ne pas
// toucher à la clé existante (client qui ignore les nœuds) ; elle doit alors
// rester cohérente avec les npoints points, sinon erreur : jamais de nœud
// orphelin ni de perte silencieuse. Liste vide : clé retirée. Liste inchangée
// (aux arrondis près) : nœud YAML non touché, commentaires compris.
func setNodes(ln *yaml.Node, nodes []Node, npoints int) error {
	if nodes == nil {
		_, cur := mapGet(ln, "nodes")
		if cur == nil || cur.Kind != yaml.SequenceNode {
			return nil
		}
		for _, c := range cur.Content {
			var old Node
			if err := c.Decode(&old); err != nil {
				return invalidf("nodes illisible : %v", err)
			}
			if old.At < 0 || old.At >= npoints {
				return invalidf("le nœud %d n'a plus de point : envoyez « nodes » avec les points modifiés", old.At)
			}
		}
		return nil
	}
	list := append([]Node(nil), nodes...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].At < list[j].At })
	for _, is := range CheckNodes(list, npoints, 0) {
		if !is.Warning {
			return invalidf("%s", is.Msg)
		}
	}
	if len(list) == 0 {
		mapDel(ln, "nodes")
		return nil
	}
	if _, cur := mapGet(ln, "nodes"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(list) {
		same := true
		for i, c := range cur.Content {
			var old Node
			if err := c.Decode(&old); err != nil || !sameNode(old, list[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, nd := range list {
		seq.Content = append(seq.Content, nodeNode(nd))
	}
	mapSet(ln, "nodes", seq, lineKeyOrder)
	return nil
}

// sameNode compare deux nœuds aux arrondis d'écriture près (4 décimales).
func sameNode(a, b Node) bool {
	same := func(p, q *[2]float64) bool {
		if p == nil || q == nil {
			return p == q
		}
		return Round4(p[0]) == Round4(q[0]) && Round4(p[1]) == Round4(q[1])
	}
	return a.At == b.At && a.Type == b.Type && same(a.In, b.In) && same(a.Out, b.Out)
}

// ---- utilitaires yaml.Node ----

func scalarNode(v, tag string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
}

// mapGet renvoie l'indice de la clé et le nœud valeur (-1, nil si absent).
func mapGet(m *yaml.Node, key string) (int, *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i, m.Content[i+1]
		}
	}
	return -1, nil
}

func mapDel(m *yaml.Node, key string) {
	if i, _ := mapGet(m, key); i >= 0 {
		m.Content = append(m.Content[:i], m.Content[i+2:]...)
	}
}

// mapSet remplace la valeur de key, ou insère la clé à sa place canonique.
func mapSet(m *yaml.Node, key string, v *yaml.Node, order []string) {
	if i, old := mapGet(m, key); i >= 0 {
		v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
		m.Content[i+1] = v
		return
	}
	pos := len(m.Content)
	rank := indexOf(order, key)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if r := indexOf(order, m.Content[i].Value); r > rank && rank >= 0 {
			pos = i
			break
		}
	}
	kn := scalarNode(key, "!!str")
	m.Content = append(m.Content, nil, nil)
	copy(m.Content[pos+2:], m.Content[pos:])
	m.Content[pos], m.Content[pos+1] = kn, v
}

func indexOf(s []string, k string) int {
	for i, x := range s {
		if x == k {
			return i
		}
	}
	return -1
}

func ensureSeq(m *yaml.Node, key string, order []string) *yaml.Node {
	if _, v := mapGet(m, key); v != nil && v.Kind == yaml.SequenceNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.SequenceNode}
	mapSet(m, key, v, order)
	return v
}

// setScalar écrit un scalaire s'il a changé (le style d'origine est gardé).
func setScalar(m *yaml.Node, key, val, tag string, order []string) {
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.ScalarNode {
		if cur.Value == val {
			return
		}
		cur.Value, cur.Tag = val, tag
		return
	}
	mapSet(m, key, scalarNode(val, tag), order)
}

// setStr écrit une chaîne. omitEmpty : une valeur vide supprime la clé.
// tabBlockStart : vrai si un scalaire multiligne en bloc littéral commencerait par une tabulation (son
// indentation ne peut alors plus être déduite : le YAML produit est illisible). Il faut le citer.
func tabBlockStart(val string) bool {
	return strings.Contains(val, "\n") && strings.HasPrefix(strings.TrimLeft(val, "\n"), "\t")
}

func setStr(m *yaml.Node, key, val string, omitEmpty bool, order []string) {
	if val == "" && omitEmpty {
		mapDel(m, key)
		return
	}
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.ScalarNode {
		if cur.Value == val || strings.TrimRight(cur.Value, "\n") == strings.TrimRight(val, "\n") && strings.Contains(val, "\n") == strings.Contains(cur.Value, "\n") {
			return
		}
		cur.Value, cur.Tag = val, "!!str"
		multi := strings.Contains(val, "\n")
		switch {
		case tabBlockStart(val):
			cur.Style = yaml.DoubleQuotedStyle
		case multi && cur.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0:
			cur.Style = yaml.LiteralStyle
		case !multi && cur.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
			cur.Style = 0
		}
		return
	}
	n := scalarNode(val, "!!str")
	if tabBlockStart(val) {
		n.Style = yaml.DoubleQuotedStyle
	} else if strings.Contains(val, "\n") {
		n.Style = yaml.LiteralStyle
	}
	mapSet(m, key, n, order)
}

func setStrList(m *yaml.Node, key string, vals []string, order []string) {
	var clean []string
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			clean = append(clean, v)
		}
	}
	if len(clean) == 0 {
		mapDel(m, key)
		return
	}
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(clean) {
		same := true
		for i, c := range cur.Content {
			if c.Value != clean[i] {
				same = false
			}
		}
		if same {
			return
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, v := range clean {
		seq.Content = append(seq.Content, scalarNode(v, "!!str"))
	}
	mapSet(m, key, seq, order)
}
