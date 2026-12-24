package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ThemeOverrides : valeurs d'un theme.yaml local à écrire (page « Apparence »
// de l'éditeur). Une clé absente n'est pas touchée ; une valeur nulle (null en
// JSON) retire la surcharge (retour à la valeur du thème embarqué).
type ThemeOverrides struct {
	Colors map[string]*string    `json:"colors"` // text, muted, background, accent, badge
	Bands  map[string]*ThemeBand `json:"bands"`  // une entrée par bande de cotation
	Text   map[string]*float64   `json:"text"`   // grade, name, badge
	Fonts  map[string]*string    `json:"fonts"`  // title, body
	Belay  map[string]*string    `json:"belay"`  // default : type de relais par défaut
	Routes map[string]*string    `json:"routes"` // layout : disposition de la liste des voies
	// Pitches : réglages des grandes voies ; labels : étiquettes « L1 », « L2 »… sur les tracés.
	Pitches map[string]*bool `json:"pitches"`
	// PDF : allure du PDF ; scale, margin, corners (nombres), titles, footer (chaînes).
	PDF map[string]any `json:"pdf"`
	// Lines : style des tracés ; width (nombre), dash, halo (chaînes).
	Lines map[string]any `json:"lines"`
	// Base : variante embarquée de départ ; nil = ne pas toucher, "" = retirer (thème par défaut).
	Base *string `json:"base"`
}

// ThemeBand : couleurs d'une bande. Text vide : texte automatique (contraste).
type ThemeBand struct {
	BG   string `json:"bg"`
	Text string `json:"text"`
}

// HasValues indique si au moins une surcharge est à écrire (et pas seulement à retirer).
func (o ThemeOverrides) HasValues() bool {
	for _, v := range o.Colors {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Bands {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Text {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Fonts {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Belay {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Routes {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Pitches {
		if v != nil {
			return true
		}
	}
	for _, v := range o.PDF {
		if v != nil {
			return true
		}
	}
	for _, v := range o.Lines {
		if v != nil {
			return true
		}
	}
	return o.Base != nil && *o.Base != ""
}

var (
	themeKeyOrder   = []string{"name", "base", "fonts", "text", "lines", "belay", "routes", "pitches", "pdf", "colors"}
	themeLinesOrder = []string{"width", "dash", "halo"}
	themePDFOrder   = []string{"scale", "margin", "corners", "illustration_corners", "titles", "footer", "portrait"}
	themeColorOrder = []string{"text", "muted", "background", "accent", "badge", "bands"}
	themeFontOrder  = []string{"title", "body"}
	themeTextOrder  = []string{"grade", "name", "badge"}
	themeBelayOrder = []string{"default"}
	themeRouteOrder = []string{"layout"}
	themePitchOrder = []string{"labels"}
	themeBandOrder  = []string{"2", "3", "4", "5", "6", "7", "8", "9", "?"}
)

func quotedNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v, Style: yaml.DoubleQuotedStyle}
}

// setQuoted écrit une chaîne entre guillemets doubles (les couleurs commencent par « # »).
func setQuoted(m *yaml.Node, key, val string, order []string) {
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.ScalarNode {
		if cur.Value == val {
			return
		}
		cur.Value, cur.Tag, cur.Style = val, "!!str", yaml.DoubleQuotedStyle
		return
	}
	mapSet(m, key, quotedNode(val), order)
}

// themeSection renvoie le sous-dictionnaire key de m ; create=false : nil si absent.
func themeSection(m *yaml.Node, key string, order []string, create bool) *yaml.Node {
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.MappingNode {
		return n
	}
	if !create {
		return nil
	}
	return subMap(m, key, order)
}

func dropIfEmpty(m *yaml.Node, key string) {
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.MappingNode && len(n.Content) == 0 {
		mapDel(m, key)
	}
}

func floatNode(v float64) *yaml.Node {
	v = math.Round(v*1e6) / 1e6
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !containsDot(s) {
		s += ".0"
	}
	return scalarNode(s, "!!float")
}

func containsDot(s string) bool {
	for _, c := range s {
		if c == '.' {
			return true
		}
	}
	return false
}

// ApplyThemeOverrides écrit ov dans l'arbre d'un theme.yaml : les autres clés,
// leur ordre et les commentaires sont conservés. Les valeurs sont déjà
// validées et normalisées par l'appelant.
func ApplyThemeOverrides(root *yaml.Node, ov ThemeOverrides) {
	for k, v := range ov.Fonts {
		if v == nil {
			if s := themeSection(root, "fonts", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		setStr(themeSection(root, "fonts", themeKeyOrder, true), k, *v, false, themeFontOrder)
	}
	for k, v := range ov.Belay {
		if v == nil {
			if s := themeSection(root, "belay", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		setStr(themeSection(root, "belay", themeKeyOrder, true), k, *v, false, themeBelayOrder)
	}
	for k, v := range ov.Routes {
		if v == nil {
			if s := themeSection(root, "routes", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		setStr(themeSection(root, "routes", themeKeyOrder, true), k, *v, false, themeRouteOrder)
	}
	for k, v := range ov.Pitches {
		if v == nil {
			if s := themeSection(root, "pitches", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		s := themeSection(root, "pitches", themeKeyOrder, true)
		if _, cur := mapGet(s, k); cur != nil && cur.Kind == yaml.ScalarNode && cur.Value == strconv.FormatBool(*v) {
			continue
		}
		mapSet(s, k, scalarNode(strconv.FormatBool(*v), "!!bool"), themePitchOrder)
	}
	for k, v := range ov.Text {
		if v == nil {
			if s := themeSection(root, "text", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		s := themeSection(root, "text", themeKeyOrder, true)
		n := floatNode(*v)
		if _, cur := mapGet(s, k); cur != nil && cur.Kind == yaml.ScalarNode {
			if f, err := strconv.ParseFloat(cur.Value, 64); err == nil && f == *v {
				continue
			}
		}
		mapSet(s, k, n, themeTextOrder)
	}
	for k, v := range ov.Colors {
		if v == nil {
			if s := themeSection(root, "colors", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		setQuoted(themeSection(root, "colors", themeKeyOrder, true), k, *v, themeColorOrder)
	}
	for k, v := range ov.Bands {
		if v == nil {
			if c := themeSection(root, "colors", themeKeyOrder, false); c != nil {
				if b := themeSection(c, "bands", themeColorOrder, false); b != nil {
					mapDel(b, k)
				}
			}
			continue
		}
		c := themeSection(root, "colors", themeKeyOrder, true)
		b := themeSection(c, "bands", themeColorOrder, true)
		setBand(b, k, *v)
	}
	if c := themeSection(root, "colors", themeKeyOrder, false); c != nil {
		dropIfEmpty(c, "bands")
	}
	if ov.Base != nil {
		if *ov.Base == "" {
			mapDel(root, "base")
		} else {
			setStr(root, "base", *ov.Base, false, themeKeyOrder)
		}
	}
	for k, v := range ov.PDF {
		if v == nil {
			if s := themeSection(root, "pdf", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		s := themeSection(root, "pdf", themeKeyOrder, true)
		switch x := v.(type) {
		case float64:
			if _, cur := mapGet(s, k); cur != nil && cur.Kind == yaml.ScalarNode {
				if f, err := strconv.ParseFloat(cur.Value, 64); err == nil && f == x {
					continue
				}
			}
			mapSet(s, k, floatNode(x), themePDFOrder)
		case string:
			setStr(s, k, x, false, themePDFOrder)
		case []string: // liste (portrait) : [cover, stats] ; vide : écrite [] (le défaut peut ne pas l'être)
			seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, it := range x {
				seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: it})
			}
			mapSet(s, k, seq, themePDFOrder)
		}
	}
	for k, v := range ov.Lines {
		if v == nil {
			if s := themeSection(root, "lines", themeKeyOrder, false); s != nil {
				mapDel(s, k)
			}
			continue
		}
		s := themeSection(root, "lines", themeKeyOrder, true)
		switch x := v.(type) {
		case float64:
			if _, cur := mapGet(s, k); cur != nil && cur.Kind == yaml.ScalarNode {
				if f, err := strconv.ParseFloat(cur.Value, 64); err == nil && f == x {
					continue
				}
			}
			mapSet(s, k, floatNode(x), themeLinesOrder)
		case string:
			if strings.HasPrefix(x, "#") {
				setQuoted(s, k, x, themeLinesOrder)
			} else {
				setStr(s, k, x, false, themeLinesOrder)
			}
		}
	}
	for _, k := range []string{"fonts", "text", "lines", "belay", "routes", "pitches", "pdf", "colors"} {
		dropIfEmpty(root, k)
	}
}

// setBand écrit une bande : forme courte (fond seul, texte automatique) ou
// { bg, text } ; une valeur déjà équivalente laisse le nœud intact.
func setBand(bands *yaml.Node, key string, v ThemeBand) {
	if _, cur := mapGet(bands, key); cur != nil {
		switch {
		case cur.Kind == yaml.ScalarNode && v.Text == "" && cur.Value == v.BG:
			return
		case cur.Kind == yaml.MappingNode:
			_, bg := mapGet(cur, "bg")
			_, tx := mapGet(cur, "text")
			if bg != nil && bg.Value == v.BG && ((tx == nil && v.Text == "") || (tx != nil && tx.Value == v.Text)) {
				return
			}
		}
	}
	var n *yaml.Node
	if v.Text == "" {
		n = quotedNode(v.BG)
	} else {
		n = &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		n.Content = []*yaml.Node{scalarNode("bg", "!!str"), quotedNode(v.BG), scalarNode("text", "!!str"), quotedNode(v.Text)}
	}
	_, old := mapGet(bands, key)
	if old != nil && old.Kind == yaml.MappingNode && n.Kind == yaml.MappingNode {
		n.Style = old.Style
	}
	mapSet(bands, key, n, themeBandOrder)
	if i, _ := mapGet(bands, key); i >= 0 && old == nil {
		bands.Content[i].Style = yaml.DoubleQuotedStyle // clé « "6" », comme dans le thème embarqué
	}
}

// NewThemeDoc renvoie un document theme.yaml vide, avec son commentaire d'en-tête.
func NewThemeDoc(header string) *yaml.Node {
	root := &yaml.Node{Kind: yaml.MappingNode, HeadComment: header}
	return &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
}

// EncodeDoc sérialise doc (indentation de 2) après contrôle par valid.
func EncodeDoc(doc *yaml.Node, valid func([]byte) error) ([]byte, error) {
	return encodeDoc(doc, valid)
}

// ErrSymlinkTarget : le fichier à modifier est un lien symbolique.
var ErrSymlinkTarget = i18n.New("le fichier est un lien symbolique : modification refusée")

// EditYAMLFile modifie un fichier YAML existant (table) avec edit : commentaires
// et ordre conservés, ancienne version dans .bak, écriture atomique. modTime doit
// être la date de modification connue du fichier (conflit sinon). valid contrôle
// le YAML produit avant toute écriture. Renvoie la date de modification
// (inchangée si le résultat est identique).
func EditYAMLFile(path string, modTime int64, edit func(root *yaml.Node), valid func([]byte) error) (int64, error) {
	defer LockSector(path)()
	st, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, ErrConflict
		}
		return 0, err
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return 0, invalid(fmt.Errorf("%s : %w", st.Name(), ErrSymlinkTarget))
	}
	if modTime == 0 {
		return 0, ErrConflict
	}
	doc, base, err := readDoc(path, modTime)
	if err != nil {
		return 0, err
	}
	before, err := encodeDoc(doc, func([]byte) error { return nil })
	if err != nil {
		return 0, err
	}
	edit(doc.Content[0])
	after, err := encodeDoc(doc, valid)
	if err != nil {
		return 0, err
	}
	if string(before) == string(after) {
		return base, nil // date du contenu lu
	}
	return writeBytes(path, after, base)
}

// SetTopoTheme règle la clé `theme:` de topo.yaml (commentaires conservés,
// contrôle de conflit sur modTime, .bak). prepare est appelée une fois le
// résultat validé et avant l'écriture : elle crée le dossier du thème et renvoie
// de quoi l'annuler si l'écriture de topo.yaml échoue.
func SetTopoTheme(topoDir, value string, modTime int64, prepare func() (undo func(), err error)) (int64, error) {
	p := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(p)()
	if modTime == 0 {
		return 0, ErrConflict
	}
	doc, base, err := readDoc(p, modTime)
	if err != nil {
		return 0, err
	}
	setStr(doc.Content[0], "theme", value, false, topoKeyOrder)
	after, err := encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
	if err != nil {
		return 0, err
	}
	undo, err := prepare()
	if err != nil {
		return 0, err
	}
	mt, err := writeBytes(p, after, base)
	if err != nil {
		if undo != nil {
			undo()
		}
		return 0, err
	}
	return mt, nil
}
