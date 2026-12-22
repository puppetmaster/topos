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
	runChromiumWith(t, script, dir, work, Options{})
}

// runChromiumWith : runChromium avec des options de l'éditeur (Dir, Addr et Ready imposés).
// Au retour, l'éditeur est arrêté.
func runChromiumWith(t *testing.T, script, dir, work string, opts Options) {
	t.Helper()
	runChromiumScript(t, script, dir, work, opts, true)
}

// runChromiumScript : runChromiumWith, en parallèle des autres tests ou non (parallel faux : le test tourne seul,
// avant les tests parallèles du paquet, pour les mesures de temps).
func runChromiumScript(t *testing.T, script, dir, work string, opts Options, parallel bool) {
	t.Helper()
	node, chromium := chromiumToolsOpt(t, parallel)

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		opts.Dir, opts.Addr = dir, "127.0.0.1:0"
		opts.Ready = func(editorAddr, _, _ string) { ready <- editorAddr }
		done <- Serve(ctx, opts)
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

	runNodeScript(ctx, t, node, script, "BASE=http://"+addr, "CHROMIUM="+chromium, "TOPO_DIR="+dir, "WORK="+filepath.Join(work, "chromium"))
}

// chromiumTools : node et Chromium (CHROMIUM : chemin du navigateur) ; le test est ignoré sans eux, et avec -short.
// Le test passe en parallèle : navigateur et serveur à soi (port, dossier, cache) ; XDG : TestMain.
func chromiumTools(t *testing.T) (node, chromium string) {
	t.Helper()
	return chromiumToolsOpt(t, true)
}

// chromiumToolsOpt : chromiumTools, en parallèle des autres tests ou non (voir runChromiumScript).
func chromiumToolsOpt(t *testing.T, parallel bool) (node, chromium string) {
	t.Helper()
	if testing.Short() {
		t.Skip("-short : parcours Chromium ignoré")
	}
	if parallel {
		t.Parallel()
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : parcours Chromium ignoré")
	}
	chromium = os.Getenv("CHROMIUM")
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
	return node, chromium
}

// runNodeScript lance le scénario testdata/script avec les variables env ; un échec fait échouer le test.
func runNodeScript(ctx context.Context, t *testing.T, node, script string, env ...string) {
	t.Helper()
	cctx, ccancel := context.WithTimeout(ctx, 5*time.Minute)
	defer ccancel()
	cmd := exec.CommandContext(cctx, node, filepath.Join("testdata", script))
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("parcours Chromium %s : %v", script, err)
	}
}
