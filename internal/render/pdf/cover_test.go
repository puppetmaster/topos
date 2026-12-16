package pdf_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// renderTopo rend le topo de dir (document complet) ; renvoie data.json, le nombre de pages et les messages.
func renderTopo(t *testing.T, dir string, noSys bool) (map[string]any, int, []string) {
	t.Helper()
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	out := filepath.Join(t.TempDir(), "pdf")
	var logs []string
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, TypstTimeout: 60 * time.Second, NoSystemFonts: noSys,
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	p, err := os.ReadFile(filepath.Join(out, topo.Slug+".pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return d, len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(p, -1)), logs
}

// Couvertures composées : celle du topo (image sans texte ajouté, textes avec leurs valeurs par défaut), celle
// d'un site qui l'ouvre dans le document complet (une page de plus) ; une police introuvable est signalée.
func TestCoverDesignAndSiteCover(t *testing.T) {
	files := map[string]string{
		"topo.yaml": "title: Topo\ncover: images/c.jpg\ncover_design:\n  focus: [0.2, 0.8]\n  shapes:\n" +
			"    - {kind: rect, x: 0.05, \"y\": 0.2, w: 0.9, h: 0.3, fill: '#000000', opacity: 0.4, radius: 2}\n" +
			"    - {kind: ellipse, x: 0.7, \"y\": -0.05, w: 0.4, h: 0.3, stroke: '#ffffff', width: 0.5, front: true}\n" +
			"    - {kind: line, points: [[0.1, 0.9], [0.6, 0.8]], stroke: '#f1d750', width: 0.6, arrow: true}\n" +
			"    - {kind: line, points: [[0.1, 0.1], [0.1, 0.1]], stroke: '#f1d750', width: 0.6, arrow: true}\n" +
			"    - {kind: path, points: [[0.1, 0.6], [0.2, 0.7], [0.3, 0.6], [0.5, 0.65]], stroke: '#ffffff', width: 0.4}\n" +
			"    - {kind: image, file: images/c.jpg, x: 0.3, \"y\": 0.3, w: 0.4, h: 0.2}\n" +
			"  texts:\n" +
			"    - {text: \"Titre\", x: 0.5, \"y\": 0.1, size: 10, font: Kalam}\n    - {text: \"Autre\", x: 0.1, \"y\": 0.9, size: 3, font: \"Police Absente Xyz\", align: left}\n",
		"images/c.jpg":                "",
		"sites/a/site.yaml":           "name: A\n",
		"sites/a/sectors/01-mur.yaml": "name: Mur\nroutes:\n  - { num: \"1\", name: Un, grade: 6a }\n",
		"sites/b/site.yaml":           "name: B\n",
		"sites/b/sectors/01-dal.yaml": "name: Dalle\nroutes:\n  - { num: \"1\", name: Deux, grade: 5c }\n",
	}
	d, n0, logs := renderTopo(t, writeSites(t, files), true)
	cv, _ := d["cover_design"].(map[string]any)
	if cv == nil || cv["image"] == "" || fmt.Sprint(cv["focus"]) != "[0.2 0.8]" {
		t.Fatalf("cover_design : %v", d["cover_design"])
	}
	tx := cv["texts"].([]any)
	t0, t1 := tx[0].(map[string]any), tx[1].(map[string]any)
	if t0["align"] != "center" || t0["color"] != "#ffffff" || t0["w"] != 0.9 || t1["align"] != "left" {
		t.Errorf("valeurs par défaut : %v", tx)
	}
	if sh, _ := cv["shapes"].([]any); len(sh) != 6 || sh[2].(map[string]any)["arrow"] != true || !strings.HasPrefix(fmt.Sprint(sh[5].(map[string]any)["file"]), "img/") {
		t.Errorf("formes : %v", cv["shapes"])
	}
	if d["cover_title"] != false {
		t.Error("titre superposé à l'image de couverture")
	}
	if !strings.Contains(strings.Join(logs, "\n"), `police "Police Absente Xyz" introuvable`) {
		t.Errorf("police absente non signalée : %v", logs)
	}
	for _, s := range d["sites"].([]any) {
		if s.(map[string]any)["cover"] != nil {
			t.Errorf("site sans couverture : %v", s)
		}
	}
	// le site b reçoit une couverture : elle l'ouvre dans le document complet
	files["sites/b/site.yaml"] = "name: B\ncover_design: {color: \"#224466\", texts: [{text: B, x: 0.5, \"y\": 0.4, size: 20}]}\n"
	d, n1, _ := renderTopo(t, writeSites(t, files), true)
	if n1 != n0+1 {
		t.Errorf("pages : %d puis %d, une page de couverture de site attendue", n0, n1)
	}
	if b := d["sites"].([]any)[1].(map[string]any); b["cover"] == nil {
		t.Errorf("couverture du site b absente : %v", b)
	}
}
