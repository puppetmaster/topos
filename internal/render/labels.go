package render

// Label : un libellé des documents, {français, anglais}. Les deux langues sont écrites côte à côte : un libellé
// ajouté ne peut pas manquer dans l'une d'elles. Tableau plutôt que structure : littéraux courts sans clés
// (govet refuse les structures d'un autre paquet sans clés).
type Label [2]string

// Labels : les libellés de la table dans la langue du topo (français pour "fr", anglais sinon).
func Labels(table map[string]Label, lang string) map[string]string {
	m := make(map[string]string, len(table))
	for k, l := range table {
		if lang == "fr" {
			m[k] = l[0]
		} else {
			m[k] = l[1]
		}
	}
	return m
}
