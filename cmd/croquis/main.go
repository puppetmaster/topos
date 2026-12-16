// Commande croquis : topos d'escalade en données (internal/cli).
package main

import "github.com/puppetmaster/topos/internal/cli"

// version est injectée à la compilation : -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() { cli.Main(version) }
