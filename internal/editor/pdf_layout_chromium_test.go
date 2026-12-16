package editor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestPDFLayoutChromium règle l'illustration d'un secteur d'essai dans Chromium headless : panneau Illustrations
// (taille, côté), puis « Mise en page PDF… » (glisser sur « Page à part », retour avec les voies, largeur fine aux
// flèches, à la poignée et au curseur, annuler, une colonne, saut de page, « Hors du PDF ») ; le YAML est vérifié à chaque étape
// (voir testdata/pdf_layout_chromium.mjs).
// Ignoré sans node, Chromium (CHROMIUM : chemin du navigateur) ou typst, et avec -short.
func TestPDFLayoutChromium(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : parcours Chromium ignoré")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : parcours Chromium ignoré")
	}
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent : aperçu PDF impossible")
	}
	chromium := os.Getenv("CHROMIUM")
	if chromium == "" {
		for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
			if p, err := exec.LookPath(name); err == nil {
				chromium = p
				break
			}
		}
	}
	if chromium == "" {
		t.Skip("Chromium absent : parcours ignoré")
	}

	work := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(work, "xdg"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(work, "config")) // compte GitHub : jamais celui de la machine
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	// une illustration (l'image d'une photo du site) à placer
	sector := filepath.Join(demo, "sites", "demo", "sectors", "01-mur-echauffement.yaml")
	b, err := os.ReadFile(sector)
	if err != nil {
		t.Fatal(err)
	}
	extra := "pdf_layout: split\nillustrations:\n  - { file: ../images/pilier-vigie.jpg, caption: Schéma, width: 30 }\n"
	if err := os.WriteFile(sector, append([]byte(extra), b...), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{Dir: demo, Addr: "127.0.0.1:0", Ready: func(editorAddr, _, _ string) { ready <- editorAddr }})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("arrêt du serveur : %v", err)
		}
	}()
	var addr string
	select {
	case addr = <-ready:
	case err := <-done:
		t.Fatalf("le serveur s'est arrêté : %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("serveur non démarré")
	}

	cctx, ccancel := context.WithTimeout(ctx, 5*time.Minute)
	defer ccancel()
	cmd := exec.CommandContext(cctx, node, filepath.Join("testdata", "pdf_layout_chromium.mjs"))
	cmd.Env = append(os.Environ(), "BASE=http://"+addr, "CHROMIUM="+chromium, "TOPO_DIR="+demo, "WORK="+filepath.Join(work, "chromium"))
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("parcours Chromium : %v", err)
	}
}
