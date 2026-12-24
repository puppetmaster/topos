package editor

import (
	"path/filepath"
	"testing"
)

// Serveur injoignable : le lissage ne boucle pas, un seul bandeau, la cotation saisie pendant la coupure est
// enregistrée au retour (voir testdata/network_chromium.mjs).
func TestNetworkChromium(t *testing.T) {
	work := t.TempDir()
	demo := filepath.Join(work, "demo")
	copyTree(t, filepath.Join("..", "..", "examples", "demo"), demo)
	runChromium(t, "network_chromium.mjs", demo, work)
}
