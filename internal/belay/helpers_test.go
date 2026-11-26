package belay

import "slices"

// Index renvoie le rang canonique de id (-1 si inconnu) : utile aux seuls tests.
func Index(id string) int {
	return slices.IndexFunc(types, func(t Type) bool { return t.ID == id })
}
