package editor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestScreensChromium ouvre les écrans principaux de l'éditeur au format téléphone (sans débordement de côté, en-tête
// sur une ligne), puis, sur ordinateur, règle l'Apparence (thème du topo), ouvre Publier et l'assistant « Ouvrir depuis
// GitHub ou Codeberg » (voir testdata/screens_chromium.mjs). Ignoré sans node ou Chromium, et avec -short.
func TestScreensChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "screens_chromium.mjs", demo, work)
}

// runChromium lance le scénario script (testdata/) contre un éditeur servi sur dir, dans Chromium headless.
// Ignoré sans node ou Chromium (CHROMIUM : chemin du navigateur), et avec -short.
func runChromium(t *testing.T, script, dir, work string) {
	t.Helper()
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
	t.Setenv("XDG_CACHE_HOME", filepath.Join(work, "xdg"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(work, "config")) // compte GitHub : jamais celui de la machine

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{Dir: dir, Addr: "127.0.0.1:0", Ready: func(editorAddr, _, _ string) { ready <- editorAddr }})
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
	cmd := exec.CommandContext(cctx, node, filepath.Join("testdata", script))
	cmd.Env = append(os.Environ(), "BASE=http://"+addr, "CHROMIUM="+chromium, "TOPO_DIR="+dir, "WORK="+filepath.Join(work, "chromium"))
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("parcours Chromium %s : %v", script, err)
	}
}
