package editor

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPerfChromium mesure l'éditeur de secteur en conditions « tablette » (1280×800, DPR 2, tactile, CPU ralenti)
// sur un gros secteur généré : chargement, déplacement au doigt, zoom à deux doigts, choix de voies, stylet. Échoue
// sur un vrai ralentissement (chargement, tâches longues), avec des seuils larges pour rester stable en CI ; voir
// testdata/perf_chromium.mjs. Hors des tests parallèles : il tourne seul dans le paquet, avant eux.
func TestPerfChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	writePerfSector(t, filepath.Join(demo, "sites", "demo"))
	runChromiumScript(t, "perf_chromium.mjs", demo, work, Options{}, false)
}

// Taille du secteur de mesure : de quoi charger l'éditeur bien plus qu'un secteur courant.
const (
	perfRoutes      = 150
	perfRoutePoints = 14
	perfPaths       = 80
	perfTexts       = 40
	perfPictos      = 60
	perfZones       = 20
)

// writePerfSector écrit dans site (dossier d'un site) le secteur « grand-mur » : une photo de 4000×2500,
// perfRoutes voies et 200 annotations de toutes sortes, générées (valeurs fixes, d'une exécution à l'autre).
func writePerfSector(t *testing.T, site string) {
	t.Helper()
	const w, h = 4000, 2500
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Texture de rocher grossière : la photo ne se compresse pas en quelques octets.
			v := uint8(110 + 40*math.Sin(float64(x)/37)*math.Cos(float64(y)/23) + float64((x*7919+y*104729)%31))
			img.SetRGBA(x, y, color.RGBA{v, v - 8, v - 20, 255})
		}
	}
	f, err := os.Create(filepath.Join(site, "images", "grand-mur.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	pt := func(x, y float64) string { return fmt.Sprintf("[%.4f, %.4f]", x, y) }
	b.WriteString("name: Grand mur\ndescription: Secteur généré pour la mesure de l'éditeur.\nphotos:\n  - id: main\n    file: ../images/grand-mur.jpg\n    annotations:\n")
	for i := range perfPaths {
		fmt.Fprintf(&b, "      - kind: path\n        style: %s\n        points: [", []string{"sentier", "fleche", "limite", "double", "rappel"}[i%5])
		for k := range 30 {
			if k > 0 {
				b.WriteString(", ")
			}
			x := 0.05 + 0.9*float64(k)/29
			b.WriteString(pt(x, 0.05+0.9*float64(i)/perfPaths+0.02*math.Sin(float64(k+i))))
		}
		b.WriteString("]\n")
	}
	for i := range perfTexts {
		fmt.Fprintf(&b, "      - kind: text\n        at: %s\n        text: \"Indication %d\\nsur deux lignes\"\n", pt(0.05+0.9*float64(i%8)/7, 0.1+0.8*float64(i/8)/4), i+1)
	}
	pictos := []string{"interdit", "faune", "chute_pierres", "danger", "info", "eau", "parking", "acces", "descente", "instable", "abri", "vue"}
	for i := range perfPictos {
		fmt.Fprintf(&b, "      - kind: picto\n        picto: %s\n        at: %s\n", pictos[i%len(pictos)], pt(0.04+0.92*float64(i%12)/11, 0.06+0.88*float64(i/12)/4))
	}
	for i := range perfZones {
		x, y := 0.08+0.84*float64(i%5)/4, 0.1+0.8*float64(i/5)/3
		b.WriteString("      - kind: zone\n        points: [")
		for k := range 8 {
			if k > 0 {
				b.WriteString(", ")
			}
			a := 2 * math.Pi * float64(k) / 8
			b.WriteString(pt(x+0.04*math.Cos(a), y+0.05*math.Sin(a)))
		}
		b.WriteString("]\n")
	}
	b.WriteString("routes:\n")
	grades := []string{"4c", "5a", "5b", "5c", "6a", "6a+", "6b", "6b+", "6c", "7a", "7b", "8a"}
	for i := range perfRoutes {
		x0 := 0.02 + 0.96*float64(i)/(perfRoutes-1)
		fmt.Fprintf(&b, "  - num: \"%d\"\n    name: Voie %d\n    grade: %s\n    length: %d\n    description: Voie générée numéro %d.\n    line:\n      photo: main\n      points: [",
			i+1, i+1, grades[i%len(grades)], 15+i%25, i+1)
		for k := range perfRoutePoints {
			if k > 0 {
				b.WriteString(", ")
			}
			y := 0.92 - 0.84*float64(k)/(perfRoutePoints-1)
			b.WriteString(pt(x0+0.015*math.Sin(float64(k)+float64(i)/3), y))
		}
		fmt.Fprintf(&b, "]\n      label: %s\n", pt(x0, 0.95))
	}
	if err := os.WriteFile(filepath.Join(site, "sectors", "03-grand-mur.yaml"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
