package model

import (
	"crypto/sha256"
	"encoding/base32"
	"regexp"
	"strconv"
	"strings"
)

// FormatRouteID : premier format qui connaît `id:` (voies).
const FormatRouteID = 9

var routeIDRe = regexp.MustCompile(`^[a-z][a-z0-9]{3,31}$`)

// ValidRouteID : identifiant caché d'une voie : une lettre, puis lettres et chiffres (4 à 32 caractères).
func ValidRouteID(id string) bool { return routeIDRe.MatchString(id) }

// RouteIDs donne à chaque voie du topo son identifiant, unique dans le topo : celui du fichier (Route.ID), sinon un
// identifiant calculé de son secteur et de son nom. L'éditeur écrit ce dernier au premier enregistrement du secteur :
// ce que des lecteurs ont noté avant (carnet de la page web) reste rattaché à la voie, renommée ou renumérotée ensuite.
// Une voie dont l'identifiant est invalide ou déjà pris (fichier de secteur copié) en reçoit un calculé.
func (t *Topo) RouteIDs() map[*Route]string {
	out, used := map[*Route]string{}, map[string]bool{}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			if ValidRouteID(r.ID) && !used[r.ID] {
				out[r], used[r.ID] = r.ID, true
			}
		}
	}
	for st, s := range t.AllSectors() {
		for _, r := range s.Routes {
			if out[r] != "" {
				continue
			}
			// de plus en plus précis : le numéro ne compte que pour deux voies de même nom, le site que pour deux
			// secteurs de même nom
			key := s.Slug + "|" + Slugify(r.Name)
			id := routeHash(key)
			if used[id] || Slugify(r.Name) == "" {
				key += "|" + r.Num
				id = routeHash(key)
			}
			if used[id] {
				key += "|" + st.Slug
				id = routeHash(key)
			}
			for n := 2; used[id]; n++ {
				id = routeHash(key + "|" + strconv.Itoa(n))
			}
			out[r], used[id] = id, true
		}
	}
	return out
}

func routeHash(key string) string {
	h := sha256.Sum256([]byte(key))
	return "v" + strings.ToLower(base32.StdEncoding.EncodeToString(h[:]))[:11]
}
