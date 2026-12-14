package model

import (
	"errors"
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Version du format des fichiers d'un topo (topo.yaml, site.yaml, secteurs, pages) et
// d'une bibliothèque (library.yaml). Référence complète : docs/format.md.
//
// La clé `format:` se met à la racine de topo.yaml et de library.yaml ; absente, elle
// vaut 1. Les sites et secteurs suivent le fichier racine de leur topo ou de leur
// bibliothèque.
//
// La lecture est stricte : une clé inconnue est une erreur. Un fichier écrit pour un
// format plus récent serait donc refusé par une version de topo plus ancienne avec une
// erreur obscure ; la version le dit clairement (ErrNewerFormat) avant toute lecture.
//
// Quand augmenter FormatVersion : à toute modification qu'une version antérieure de topo
// ne saurait pas lire (clé ou valeur nouvelle, sens changé). Les anciens formats restent
// lus. Il faut alors aussi :
//   - écrire `format: <nouvelle version>` dans topo.yaml ou library.yaml dès qu'un
//     fichier du topo utilise une nouveauté (FormatLine donne la ligne à écrire) ;
//   - décrire le changement dans docs/format.md (« Historique du format »).
const FormatVersion = 1

// ErrNewerFormat : fichier d'un format plus récent que FormatVersion (mettre topo à jour).
var ErrNewerFormat = errors.New("format plus récent que cette version de topo")

// FormatLine : ligne `format:` des fichiers racine écrits par topo.
func FormatLine() string { return "format: " + strconv.Itoa(FormatVersion) + "\n" }

// checkFormat lit la clé `format:` de data (fichier racine nommé file) avant la lecture
// stricte : un format plus récent est refusé avec un message clair, une valeur
// impossible aussi. Une erreur de syntaxe est laissée à la lecture stricte.
func checkFormat(file string, data []byte) error {
	var v struct {
		Format yaml.Node `yaml:"format"`
	}
	if yaml.Unmarshal(data, &v) != nil || v.Format.Kind == 0 {
		return nil
	}
	n, err := strconv.Atoi(v.Format.Value)
	if v.Format.Kind != yaml.ScalarNode || err != nil || n < 1 {
		return fmt.Errorf("%s : format %q invalide (entier, 1 ou plus)", file, v.Format.Value)
	}
	if n > FormatVersion {
		return fmt.Errorf("%s est au format %d, plus récent que celui que lit cette version de topo (format %d) : mettez topo à jour : %w",
			file, n, FormatVersion, ErrNewerFormat)
	}
	return nil
}
