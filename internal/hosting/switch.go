package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"net/http"

	"github.com/puppetmaster/topos/internal/editor"
)

// switcher : menu « Mes topos » de l'éditeur d'un espace : les espaces du compte connecté
// (liens vers leur éditeur) et la page de tous les espaces. Rien ne s'ouvre sur le disque
// du serveur : les autres actions sont refusées (et leurs routes, fermées par l'éditeur).
type switcher struct {
	h    *Host
	slug string
}

var errHostedSwitch = i18n.New("indisponible dans le service hébergé")

func (s switcher) Places(r *http.Request) (editor.Places, error) {
	p := editor.Places{Current: s.slug, Home: s.h.origin("") + "/", Items: []editor.Place{}}
	u, err := s.h.user(r)
	if err != nil {
		return p, nil // session expirée : le lien vers la page du compte suffit
	}
	ws, err := s.h.auth.Workspaces(r.Context(), u)
	if err != nil {
		return p, err
	}
	for _, w := range ws {
		p.Items = append(p.Items, editor.Place{ID: w.Slug, Name: w.Name, Detail: w.Slug,
			URL: s.h.origin(w.Slug) + "/edit", Current: w.Slug == s.slug})
	}
	return p, nil
}

func (switcher) Open(context.Context, string) (string, error)          { return "", errHostedSwitch }
func (switcher) Clone(context.Context, string, string) (string, error) { return "", errHostedSwitch }
func (switcher) New(context.Context, string, string, string) (string, error) {
	return "", errHostedSwitch
}
func (switcher) Forget(string) {}

// Home : la page de tous les espaces du compte.
func (s switcher) Home(context.Context) (string, error) { return s.h.origin("") + "/", nil }

// SetRoot : rien sur le disque du serveur.
func (switcher) SetRoot(context.Context, string) error { return errHostedSwitch }
