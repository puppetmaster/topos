package main

import (
	"net/http"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/i18n"
)

// home : page d'accueil servie dans la fenêtre (assets Wails) : l'accueil commun de topo
// (editor.HomeHandler : dossiers récents, nouveau topo, nouvelle bibliothèque, ouvrir un
// dossier, ouvrir depuis GitHub ou Codeberg), avec les dialogues du système ; la fenêtre
// passe ensuite à l'éditeur. Ctrl+Maj+M : barre de menu (voir showMenuBar).
func (d *desk) home() http.Handler {
	sw := d.switcher()
	return editor.HomeHandler(editor.HomeOptions{Switcher: sw, Version: version, OpenURL: d.openURL, Extra: map[string]http.HandlerFunc{
		"GET /loading": editor.LoadingHandler, // écran de chargement : l'éditeur d'un dossier démarre
		"POST /action/menubar": func(w http.ResponseWriter, r *http.Request) {
			d.showMenuBar(d.cfg.menuHidden())
			w.WriteHeader(http.StatusNoContent)
		},
	}})
}

// openURL : une adresse dans le navigateur du système (liens de l'accueil : connexion à
// GitHub ou Codeberg, sites publiés).
func (d *desk) openURL(u string) error {
	if d.app == nil {
		return i18n.New("application pas encore prête")
	}
	return d.app.Browser.OpenURL(u)
}
