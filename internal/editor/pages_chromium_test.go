package editor

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestEditorPagesChromium charge chaque page de l'éditeur (accueil, sites, topo, apparence, site, secteurs, anciennes
// adresses, pages d'erreur) dans Chromium headless et exige zéro erreur dans la console, puis rejoue un parcours
// scripté sur un secteur de examples/demo (sélection, relais, départ commun, point déplacé, longueur ajoutée,
// annuler / rétablir, enregistrement automatique : voir testdata/pages_chromium.mjs). Ignoré sans node ni Chromium
// (CHROMIUM : chemin du navigateur) ou avec -short. C'est le filet du découpage de edit.js en plusieurs scripts :
// un script manquant dans edit.html, un ordre de chargement faux ou une déclaration en double y apparaissent.
func TestEditorPagesChromium(t *testing.T) {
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

	cctx, ccancel := context.WithTimeout(ctx, 3*time.Minute)
	defer ccancel()
	cmd := exec.CommandContext(cctx, node, filepath.Join("testdata", "pages_chromium.mjs"))
	cmd.Env = append(os.Environ(), "BASE=http://"+addr, "CHROMIUM="+chromium, "TOPO_DIR="+demo, "WORK="+filepath.Join(work, "chromium"))
	if _, err := exec.LookPath("typst"); err == nil {
		cmd.Env = append(cmd.Env, "TYPST=1") // aperçu PDF d'une page de site, rendu par Typst
	}
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("parcours Chromium : %v", err)
	}
}

// copyTree copie le dossier src dans dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
