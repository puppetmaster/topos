// Package auth : comptes, sessions, invitations et rôles du service hébergé
// (docs/hebergement.md § 5). Réservé à cmd/croquis-host : topo (autonome) n'a ni compte
// ni rôle, son éditeur reste protégé par son jeton d'accès.
package auth

import "github.com/puppetmaster/topos/internal/i18n"

// Role : rôle d'un membre, du plus fort au plus faible.
type Role string

const (
	Owner  Role = "owner"  // tout, dont les propriétaires et la suppression de l'espace
	Admin  Role = "admin"  // structure (topos, sites, thème, publication) et membres (sauf propriétaires)
	Editor Role = "editor" // contenu : secteurs, photos, tracés, pages
	Viewer Role = "viewer" // lecture, aperçus
)

// Roles : rôles valides, du plus fort au plus faible.
var Roles = []Role{Owner, Admin, Editor, Viewer}

func (r Role) rank() int {
	switch r {
	case Owner:
		return 4
	case Admin:
		return 3
	case Editor:
		return 2
	case Viewer:
		return 1
	}
	return 0
}

// Valid : rôle connu.
func (r Role) Valid() bool { return r.rank() > 0 }

// AtLeast : r vaut au moins min.
func (r Role) AtLeast(min Role) bool { return r.rank() >= min.rank() && min.rank() > 0 }

// LabelIn : le nom du rôle dans lang.
func (r Role) LabelIn(lang string) string { return i18n.T(lang, r.Label()) }

// Label : le nom du rôle en français (clé de traduction : LabelIn).
func (r Role) Label() string {
	switch r {
	case Owner:
		return i18n.K("propriétaire")
	case Admin:
		return i18n.K("administrateur")
	case Editor:
		return i18n.K("éditeur")
	case Viewer:
		return i18n.K("lecteur")
	}
	return string(r)
}

// Portée d'un rôle.
const (
	ScopeWorkspace = "workspace"
	ScopeTopo      = "topo"
	ScopeSite      = "site"
)

// Grant : un rôle d'un membre, sur l'espace entier ou restreint à un topo ou un site.
type Grant struct {
	Role      Role
	ScopeKind string // workspace | topo | site
	ScopeSlug string // vide pour workspace
}

// Action : ce qu'une requête demande.
type Action int

const (
	// Read : lire, prévisualiser (aperçu PDF, page web, calculs sans écriture).
	Read Action = iota
	// Edit : modifier le contenu (secteurs, photos, tracés, pages, informations d'un topo).
	Edit
	// Manage : modifier la structure (créer, renommer, supprimer topos et sites), le
	// thème, publier, l'historique.
	Manage
	// Members : gérer les membres et les invitations.
	Members
)

// Access : une demande d'accès ; Topo et Site désignent la ressource quand la route
// les nomme (vides sinon).
type Access struct {
	Action Action
	Topo   string
	Site   string
	// Shared : le site visé est utilisé par plusieurs topos ; un droit limité à un topo
	// ne le modifie pas (il faut un droit sur le site, ou sur l'espace entier).
	Shared bool
}

// Allow décide d'un accès. serviceAdmin : administrateur du service (tout est permis).
//
// Règles :
//   - Read : tout membre de l'espace, quelle que soit la portée de son rôle ;
//   - Edit : éditeur ou plus, sur l'espace entier, ou sur le topo ou le site visés (un site
//     partagé entre plusieurs topos : l'espace entier ou le site, pas un seul topo) ;
//   - Manage : administrateur ou plus, sur l'espace entier ;
//   - Members : administrateur ou plus, sur l'espace entier (seul un propriétaire
//     nomme ou retire un propriétaire : voir CanGrant).
func Allow(serviceAdmin bool, grants []Grant, a Access) bool {
	if serviceAdmin {
		return true
	}
	for _, g := range grants {
		switch a.Action {
		case Read:
			if g.Role.Valid() {
				return true
			}
		case Edit:
			if !g.Role.AtLeast(Editor) {
				continue
			}
			switch g.ScopeKind {
			case ScopeWorkspace:
				return true
			case ScopeTopo:
				if a.Topo != "" && g.ScopeSlug == a.Topo && !a.Shared {
					return true
				}
			case ScopeSite:
				if a.Site != "" && g.ScopeSlug == a.Site {
					return true
				}
			}
		case Manage, Members:
			if g.ScopeKind == ScopeWorkspace && g.Role.AtLeast(Admin) {
				return true
			}
		}
	}
	return false
}

// CanGrant : un membre aux droits grants peut-il donner (ou retirer) le rôle r ?
// Administrateur : jusqu'à administrateur ; propriétaire : tout.
func CanGrant(serviceAdmin bool, grants []Grant, r Role) bool {
	if serviceAdmin {
		return true
	}
	for _, g := range grants {
		if g.ScopeKind != ScopeWorkspace {
			continue
		}
		if g.Role == Owner || (g.Role == Admin && r != Owner) {
			return true
		}
	}
	return false
}
