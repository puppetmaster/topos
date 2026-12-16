package cli

import (
	"os/exec"
	"strings"
	"testing"
)

// topo reste 100 % autonome (docs/hebergement.md) : le binaire n'embarque que ces
// modules extérieurs, et aucun paquet du mode hébergé (base de données, stockage
// objet, comptes, tâches). Ajouter un module ici est une décision, pas un détail.
var allowedModules = []string{
	"github.com/yuin/goldmark",
	// chiffrement des secrets d'Actions (nacl/box, exigé par GitHub : publication automatique)
	"golang.org/x/crypto",
	"golang.org/x/image",
	"golang.org/x/sys", // dépendance de golang.org/x/crypto
	"gopkg.in/yaml.v3",
}

// paquets internes réservés au service hébergé (cmd/croquis-host)
var hostedOnly = []string{
	"internal/store/pgstore", "internal/store/blob", "internal/auth", "internal/hosting", "internal/jobs",
}

func TestAutonomousDeps(t *testing.T) {
	if testing.Short() {
		t.Skip("go list -deps")
	}
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Skipf("go list indisponible : %v", err)
	}
	const self = "github.com/puppetmaster/topos/"
	for _, p := range strings.Fields(string(out)) {
		if rel, ok := strings.CutPrefix(p, self); ok {
			for _, h := range hostedOnly {
				if rel == h || strings.HasPrefix(rel, h+"/") {
					t.Errorf("topo importe %s, réservé au service hébergé", p)
				}
			}
			continue
		}
		if p == strings.TrimSuffix(self, "/") || strings.HasPrefix(p, "github.com/puppetmaster/topos") {
			continue
		}
		ok := false
		for _, m := range allowedModules {
			if p == m || strings.HasPrefix(p, m+"/") {
				ok = true
			}
		}
		if !ok {
			t.Errorf("topo importe %s : module non prévu pour le binaire autonome", p)
		}
	}
}
