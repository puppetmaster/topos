package model

import "github.com/puppetmaster/topos/internal/i18n"

// CreditedAuthors : les crédits à publier, sans nom vide ni « Votre nom » (l'auteur à remplir du
// squelette d'un nouveau topo, dans l'une des langues) ; un rôle sans nom disparaît.
func (t *Topo) CreditedAuthors() []Credit {
	var out []Credit
	for _, c := range t.Authors {
		var names []string
		for _, n := range c.Names {
			if n != "" && !placeholderName(n) {
				names = append(names, n)
			}
		}
		if len(names) > 0 {
			c.Names = names
			out = append(out, c)
		}
	}
	return out
}

func placeholderName(n string) bool {
	for _, l := range i18n.Langs() {
		if n == i18n.T(l, "Votre nom") {
			return true
		}
	}
	return false
}
