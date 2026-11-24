package editor

import "github.com/puppetmaster/topos/internal/safefs"

// ErrEscape : le chemin demandé sort du dossier du topo.
var ErrEscape = safefs.ErrEscape

// SafeJoin joint rel à root et refuse tout chemin qui en sortirait (voir
// safefs.Join : absolu, "..", octet nul, lien symbolique sortant).
func SafeJoin(root, rel string) (string, error) { return safefs.Join(root, rel) }
