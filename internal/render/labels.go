package render

import "github.com/puppetmaster/topos/internal/i18n"

// Labels : les libellés d'une table (clé → texte français, marqué i18n.K) traduits dans
// la langue du topo.
func Labels(table map[string]string, lang string) map[string]string {
	m := make(map[string]string, len(table))
	for k, fr := range table {
		m[k] = i18n.T(lang, fr)
	}
	return m
}
