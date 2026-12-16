// Commande topo : ancien nom de croquis, gardé pour les scripts et les workflows de publication
// déjà installés, qui compilent ./cmd/topo (internal/cli).
package main

import "github.com/puppetmaster/topos/internal/cli"

// version est injectée à la compilation : -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() { cli.Main(version) }
