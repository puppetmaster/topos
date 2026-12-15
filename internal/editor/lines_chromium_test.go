package editor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLinesChromium trace la voie 1 du secteur d'essai aussi sur une seconde photo, dans Chromium headless, et vérifie
// le YAML (line et lines), la liste et l'annulation, puis les photos dans le PDF (pdf_photos, pdf_side ; avec typst,
// la fenêtre « Mise en page PDF ») (voir testdata/lines_chromium.mjs).
// Ignoré sans node ou Chromium (CHROMIUM : chemin du navigateur), et avec -short.
func TestLinesChromium(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : parcours Chromium ignoré")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : parcours Chromium ignoré")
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
	// une seconde photo (l'image d'un autre secteur du site)
	sector := filepath.Join(demo, "sites", "demo", "sectors", "01-mur-echauffement.yaml")
	b, err := os.ReadFile(sector)
	if err != nil {
		t.Fatal(err)
	}
	b = []byte(strings.Replace(string(b), "photos:\n", "photos:\n  - { id: autre, file: ../images/pilier-vigie.jpg }\n", 1))
	if err := os.WriteFile(sector, b, 0o644); err != nil {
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
	cmd := exec.CommandContext(cctx, node, filepath.Join("testdata", "lines_chromium.mjs"))
	cmd.Env = append(os.Environ(), "BASE=http://"+addr, "CHROMIUM="+chromium, "TOPO_DIR="+demo, "WORK="+filepath.Join(work, "chromium"))
	if _, err := exec.LookPath("typst"); err == nil {
		cmd.Env = append(cmd.Env, "TYPST=1") // fenêtre « Mise en page PDF » : aperçu rendu par Typst
	}
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("parcours Chromium : %v", err)
	}
}
