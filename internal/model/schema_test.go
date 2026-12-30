package model

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSchemaValidate(t *testing.T) {
	at := &[2]float64{0.5, 0.5}
	two, three := [][2]float64{{0, 0}, {1, 1}}, [][2]float64{{0, 0}, {1, 0}, {1, 1}}
	for name, c := range map[string]struct {
		it SchemaItem
		ok bool
	}{
		"dièdre":            {SchemaItem{Kind: SchemaCorner, Points: two, Flip: true}, true},
		"forêt":             {SchemaItem{Kind: SchemaForest, Points: three}, true},
		"mot":               {SchemaItem{Kind: SchemaWord, At: at, Text: "vire", Size: 1.5, Rotate: -10}, true},
		"type inconnu":      {SchemaItem{Kind: "arbre", Points: two}, false},
		"forêt ouverte":     {SchemaItem{Kind: SchemaForest, Points: two}, false},
		"un seul point":     {SchemaItem{Kind: SchemaLine, Points: two[:1]}, false},
		"côté d'une crête":  {SchemaItem{Kind: SchemaCrest, Points: two, Flip: true}, false},
		"hors de la photo":  {SchemaItem{Kind: SchemaLine, Points: [][2]float64{{0, 0}, {2, 0}}}, false},
		"pas un nombre":     {SchemaItem{Kind: SchemaLine, Points: [][2]float64{{0, 0}, {math.NaN(), 0}}}, false},
		"mot vide":          {SchemaItem{Kind: SchemaWord, At: at, Text: "  "}, false},
		"mot sans position": {SchemaItem{Kind: SchemaWord, Text: "vire"}, false},
		"texte d'un trait":  {SchemaItem{Kind: SchemaLine, Points: two, Text: "x"}, false},
		"trop de points":    {SchemaItem{Kind: SchemaLine, Points: make([][2]float64, MaxSchemaPoints+1)}, false},
	} {
		if err := c.it.Validate(); (err == nil) != c.ok {
			t.Errorf("%s : %v", name, err)
		}
	}
	if ValidateSchema(make([]SchemaItem, MaxSchemaItems+1)) == nil {
		t.Error("schéma trop long accepté")
	}
}

// Le schéma s'écrit dans le secteur, se relit à l'identique, garde les commentaires quand il n'a pas changé et disparaît
// quand il est vide. Un autre secteur sur la même image le reprend ; le sien, s'il en a un, l'emporte.
func TestSchemaSaveAndShare(t *testing.T) {
	dir := t.TempDir()
	sec := "name: %\nphotos:\n  - id: main\n    file: ../images/p.jpg\nroutes: []\n"
	for n, c := range map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": strings.Replace(sec, "%", "A", 1), "sectors/02-b.yaml": strings.Replace(sec, "%", "B", 1), "images/p.jpg": ""} {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "sectors", "01-a.yaml")
	items := []SchemaItem{
		{Kind: SchemaForest, Points: [][2]float64{{0, 0.80004}, {1, 0.8}, {1, 1}, {0, 1}}},
		{Kind: SchemaCorner, Points: [][2]float64{{0.5, 0.1}, {0.5, 0.6}}, Flip: true},
		{Kind: SchemaWord, At: &[2]float64{0.3, 0.3}, Text: " vire ", Size: 1},
	}
	save := func(list []SchemaItem) string {
		t.Helper()
		s, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		e := SectorEdit{Name: s.Sites[0].Sectors[0].Name, Photos: []PhotoEdit{{ID: "main", Schema: &list}}}
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	got := save(items)
	for _, want := range []string{"schema:", "- {kind: forest, points: [[0.0, 0.8], ", "- {kind: corner, flip: true, points: ", "- {kind: word, at: [0.3, 0.3], text: vire}"} {
		if !strings.Contains(strings.ReplaceAll(got, "[0, 0.8]", "[0.0, 0.8]"), want) {
			t.Errorf("YAML sans %q :\n%s", want, got)
		}
	}
	got = strings.Replace(got, "- {kind: corner", "# le grand dièdre\n      - {kind: corner", 1)
	if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if again := save(items); !strings.Contains(again, "# le grand dièdre") {
		t.Errorf("commentaire perdu :\n%s", again)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, b := &topo.Sites[0].Sectors[0].Photos[0], &topo.Sites[0].Sectors[1].Photos[0]
	if len(a.EffSchema()) != 3 || a.SchemaFrom != nil {
		t.Errorf("A : %d éléments, %+v", len(a.EffSchema()), a.SchemaFrom)
	}
	if len(b.EffSchema()) != 3 || b.SchemaFrom == nil || b.SchemaFrom.Sector != topo.Sites[0].Sectors[0].Slug || len(b.Schema) != 0 {
		t.Errorf("B ne reprend pas le dessin de A : %+v", b)
	}
	if f := topo.Sites[0].Sectors[0].FormatNeeded(); f != FormatSchema {
		t.Errorf("format demandé par A : %d", f)
	}
	if f := topo.Sites[0].Sectors[1].FormatNeeded(); f >= FormatSchema {
		t.Errorf("format demandé par B, sans dessin à lui : %d", f)
	}
	en := topo.Sites[0].Sectors[1].localized(func(s string) string { return strings.Replace(s, "vire", "ledge", 1) })
	if w := en.Photos[0].EffSchema()[2].Text; w != "ledge" {
		t.Errorf("mot traduit : %q", w)
	}
	if w := b.EffSchema()[2].Text; w != "vire" {
		t.Errorf("la traduction a changé l'original : %q", w)
	}
	if got = save([]SchemaItem{}); strings.Contains(got, "schema:") {
		t.Errorf("schéma vide encore écrit :\n%s", got)
	}
	if _, err := SaveSector(p, SectorEdit{Name: "A", Photos: []PhotoEdit{{ID: "main", Schema: &[]SchemaItem{{Kind: "x"}}}}}, 0); err == nil {
		t.Error("schéma invalide enregistré")
	}
}
