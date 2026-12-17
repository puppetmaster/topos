package render

// Version : version de croquis qui produit les documents (« Réalisé avec croquis v1.2.3 » dans le PDF
// et le site). Chaque exécutable la renseigne au démarrage depuis sa version injectée à la compilation.
var Version = "dev"

// MadeWith : nom de l'outil et sa version, pour la mention des documents (« croquis v1.2.3 »).
func MadeWith() string {
	if Version == "" || Version == "dev" {
		return "croquis"
	}
	return "croquis " + Version
}
