package editor

import (
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Outil Schéma, côté serveur : dessin, ébauche d'après la photo, enregistrement avec le secteur (format relevé), dessin
// commun à deux secteurs qui montrent la même image.
func TestSchemaAPI(t *testing.T) {
	s, dir := newTestServer(t)
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := range 300 {
		for x := range 400 {
			g := uint8((x*7 + y*13) % 23)
			c := color.RGBA{170 + g, 165 + g, 155 + g, 255}
			if y < 60 {
				c = color.RGBA{120, 170, 230, 255}
			} else if y > 220 {
				c = color.RGBA{40 + g, 90 + g, 35 + g, 255}
			}
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(filepath.Join(dir, "images", "falaise.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	for n, name := range map[string]string{"01-a.yaml": "A", "02-b.yaml": "B"} {
		if err := os.WriteFile(filepath.Join(dir, "sectors", n), []byte("name: "+name+"\nphotos:\n  - {id: main, file: ../images/falaise.jpg}\nroutes: []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := do(s, "POST", "/api/schema", nil, `{"w":400,"h":300,"items":[{"kind":"corner","points":[[0.5,0.1],[0.5,0.6]]}],"trails":[[[0,0.9],[1,0.9]]]}`)
	var svg struct{ SVG string }
	if err := json.Unmarshal(w.Body.Bytes(), &svg); err != nil || w.Code != 200 || !strings.HasPrefix(svg.SVG, "<svg") {
		t.Errorf("dessin : %d %.200s", w.Code, w.Body)
	}
	for _, b := range []string{`{"w":0,"h":300}`, `{"w":400,"h":300,"items":[{"kind":"x"}]}`, `{"w":400,"h":300,"trails":[[[0,0]]]}`, `{`} {
		if w := do(s, "POST", "/api/schema", nil, b); w.Code != 400 {
			t.Errorf("%s : %d", b, w.Code)
		}
	}

	w = do(s, "POST", "/api/sector/a/schema/propose", nil, `{"photo":"main"}`)
	var pr struct{ Items []model.SchemaItem }
	if err := json.Unmarshal(w.Body.Bytes(), &pr); err != nil || w.Code != 200 || len(pr.Items) != 2 {
		t.Fatalf("ébauche : %d %.300s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/sector/a/schema/propose", nil, `{"photo":"nope"}`); w.Code != 400 {
		t.Errorf("photo inconnue : %d", w.Code)
	}

	get := func(slug string) sectorJSON {
		t.Helper()
		var v sectorJSON
		w := do(s, "GET", "/api/sector/"+slug, nil, "")
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
			t.Fatalf("%s : %d %v", slug, w.Code, err)
		}
		return v
	}
	items, _ := json.Marshal(pr.Items)
	save := func(slug, schema string) int {
		return do(s, "POST", "/api/sector/"+slug, nil, `{"mtime":"`+itoa(get(slug).MTime)+`","name":"X","routes":[],"photos":[{"id":"main"`+schema+`}]}`).Code
	}
	if c := save("a", `,"schema":[{"kind":"crest","points":[[0,0]]}]`); c != 400 {
		t.Errorf("schéma invalide : %d", c)
	}
	if c := save("a", `,"schema":`+string(items)); c != 200 {
		t.Fatalf("enregistrement : %d", c)
	}
	tp, err := model.Load(dir)
	if err != nil || tp.Format != model.FormatSchema {
		t.Errorf("format du topo : %d (%v)", tp.Format, err)
	}
	if p := get("a").Photos[0]; len(p.Schema) != 2 || p.SchemaFrom != nil {
		t.Errorf("A : %+v", p)
	}
	if p := get("b").Photos[0]; len(p.Schema) != 2 || p.SchemaFrom == nil || p.SchemaFrom.Sector != "a" {
		t.Errorf("B ne montre pas le dessin de A : %+v", p)
	}
	// enregistrer B (l'éditeur n'envoie pas un dessin qui n'est pas le sien) n'en fait pas une copie, ni A sans la clé ne l'efface
	if c := save("b", ""); c != 200 {
		t.Fatalf("B : %d", c)
	}
	if c := save("a", ""); c != 200 {
		t.Fatalf("A : %d", c)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sectors", "02-b.yaml")); strings.Contains(string(b), "schema") {
		t.Errorf("dessin recopié dans B :\n%s", b)
	}
	if len(get("a").Photos[0].Schema) != 2 {
		t.Error("dessin de A perdu")
	}
}
