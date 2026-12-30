package editor

import (
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/puppetmaster/topos/internal/i18n"
)

// Thème de l'interface (web/ui-theme.js, web/ui-topo.css) : clair, sombre, Topo 1955, ou celui
// du système (vide). Il ne concerne que l'éditeur : ni le PDF ni le site du topo ne changent.
//
// Il est propre à l'appareil. Sur la machine même, il est rangé avec les dossiers récents : le
// port de l'éditeur change à chaque ouverture et l'accueil de l'application a une autre origine,
// un cookie ou le stockage du navigateur s'y perdraient. Un autre appareil du réseau, ou le
// service hébergé, garde le sien dans un cookie. Le serveur le pose sur <html data-ui> : la page
// a ses couleurs dès le premier affichage.

// UIThemes : thèmes connus, en plus de celui du système (vide).
var UIThemes = []string{"light", "dark", "topo"}

const uiCookie = "croquis-ui"

func knownUITheme(t string) string {
	if slices.Contains(UIThemes, t) {
		return t
	}
	return ""
}

// uiStore : où l'appareil garde son thème (LocalSwitcher ; le service hébergé n'en a pas).
type uiStore interface {
	UITheme() string
	SetUITheme(string)
}

// UITheme : le thème gardé sur cette machine.
func (l *LocalSwitcher) UITheme() string {
	if l == nil || l.Recent == nil {
		return ""
	}
	return knownUITheme(l.Recent.UITheme())
}

// SetUITheme garde le thème sur cette machine (inconnu : celui du système).
func (l *LocalSwitcher) SetUITheme(t string) {
	if l != nil && l.Recent != nil {
		l.Recent.SetUITheme(knownUITheme(t))
	}
}

// fromThisMachine : la requête vient de la machine même (pas d'un téléphone sur le réseau).
func fromThisMachine(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// stampUI pose le thème sur la balise <html> de page. store : où cet appareil range son choix
// (nil : cookie) ; url : la route qui l'enregistre, lue par ui-theme.js.
func stampUI(page string, r *http.Request, store uiStore, url string) string {
	var attrs string
	theme := ""
	if store != nil {
		theme = store.UITheme()
		attrs = ` data-ui-store="` + url + `"`
	} else if c, err := r.Cookie(uiCookie); err == nil {
		theme = knownUITheme(c.Value)
	}
	if theme != "" {
		attrs += ` data-ui="` + theme + `"`
	}
	return strings.Replace(page, "<html ", "<html"+attrs+" ", 1)
}

// uiStoreFor : le rangement de l'appareil qui fait la requête (nil : cookie). window : page de
// l'application de bureau, servie par sa fenêtre et non par le réseau.
func uiStoreFor(r *http.Request, sw Switcher, window bool) uiStore {
	st, ok := sw.(uiStore)
	if !ok || (!window && !fromThisMachine(r)) {
		return nil
	}
	return st
}

// handleUITheme : POST {theme} ; range le choix de cette machine.
func handleUITheme(sw Switcher, window bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Theme string `json:"theme"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			apiError(w, 400, "requête invalide")
			return
		}
		st := uiStoreFor(r, sw, window)
		if st == nil {
			http.Error(w, i18n.T(i18n.WriterLang(w), "requête refusée"), http.StatusForbidden)
			return
		}
		st.SetUITheme(req.Theme)
		w.WriteHeader(http.StatusNoContent)
	}
}
