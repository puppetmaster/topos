package site

import "strings"

// minifyCSS réduit une feuille de style sans dépendance : retire les commentaires,
// replie les blancs et supprime ceux qui entourent « { } ; » ou suivent « , » et « : ».
// Volontairement prudent : les chaînes ("…", '…') sont recopiées telles quelles, les
// blancs avant « : » (sélecteur descendant « a :hover ») et autour des opérateurs de
// calc() sont conservés, aucune valeur n'est réécrite. Le gain est modeste (le
// serveur compresse déjà) ; un commentaire ou une chaîne non fermés : la feuille
// est renvoyée telle quelle. Le JavaScript n'est pas minifié (littéraux regex,
// insertion automatique de « ; » : trop risqué pour le gain une fois compressé).
func minifyCSS(src string) string {
	var out strings.Builder
	out.Grow(len(src))
	pendingSpace := false
	last := byte(0) // dernier octet écrit hors blanc
	emit := func(c byte) {
		if pendingSpace {
			// pas de blanc après { ; , : ni avant } ; {  ; pas non plus en tête
			if last != 0 && !strings.ContainsRune("{};,:", rune(last)) && !strings.ContainsRune("}{;", rune(c)) {
				out.WriteByte(' ')
			}
			pendingSpace = false
		}
		out.WriteByte(c)
		last = c
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return src // commentaire non fermé : on ne touche à rien
			}
			i += end + 3
			pendingSpace = true // un commentaire sépare deux jetons
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) {
				return src // chaîne non fermée
			}
			if pendingSpace && last != 0 && !strings.ContainsRune("{};,:", rune(last)) {
				out.WriteByte(' ')
			}
			pendingSpace = false
			for k := i; k <= j; k++ {
				out.WriteByte(src[k])
			}
			last = c
			i = j
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			pendingSpace = true
		default:
			emit(c)
		}
	}
	return out.String()
}
