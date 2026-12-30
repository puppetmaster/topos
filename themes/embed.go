// Package themes embarque les thèmes fournis avec topo.
package themes

import "embed"

// FS contient themes/<nom>/… : le thème "default" est complet, les autres sont des variantes
// (un theme.yaml posé sur lui, voir theme.Variants).
//
//go:embed all:default all:sobre all:compact all:balisage all:relief all:affiche all:schema
var FS embed.FS
