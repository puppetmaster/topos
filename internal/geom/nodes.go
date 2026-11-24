package geom

// NodeKind est le type d'un nœud à poignées. Le calcul de la courbe n'impose
// pas l'alignement des poignées : les valeurs données sont appliquées telles
// quelles (le type sert aux éditeurs et à la validation, et à décider quoi faire
// d'une poignée absente).
type NodeKind int

const (
	KindSmooth    NodeKind = iota // poignées alignées, longueurs libres
	KindSymmetric                 // alignées et de même longueur
	KindCorner                    // indépendantes ; poignée absente = nulle
)

// Node impose les poignées d'un point du tracé. In et Out sont des décalages
// RELATIFS au point, en coordonnées normalisées (x fraction de la largeur, y
// fraction de la hauteur) ; In côté point précédent, Out côté point suivant.
// Une poignée absente (Has* faux) vaut : tangente automatique (KindSmooth,
// Symmetric) ou poignée nulle (Corner). Un point sans Node est auto.
type Node struct {
	At            int // indice du point, avant fusion des doublons
	Kind          NodeKind
	In, Out       Point
	HasIn, HasOut bool
}
