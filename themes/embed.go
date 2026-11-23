// Package themes embarque les thèmes fournis avec topo.
package themes

import "embed"

// FS contient themes/<nom>/… (le thème "default" est complet).
//
//go:embed all:default
var FS embed.FS
