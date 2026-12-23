// Package examples embarque les topos d'exemple : l'accueil de croquis en copie un pour
// « Explorer l'exemple » (internal/editor, LocalSwitcher.Example).
package examples

import (
	"embed"
	"io/fs"
)

// Fichiers listés un à un : pas le dossier build/ qu'une construction locale laisse dans demo/.
//
//go:embed demo/topo.yaml demo/intro.md demo/intro.en.md demo/i18n demo/sites
var files embed.FS

// Demo : le topo de démonstration (examples/demo), à la racine du système de fichiers.
func Demo() fs.FS {
	sub, err := fs.Sub(files, "demo")
	if err != nil {
		panic(err) // chemin fixe, embarqué
	}
	return sub
}
