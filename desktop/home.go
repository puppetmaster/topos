package main

import (
	"net/http"

	"github.com/puppetmaster/topos/internal/editor"
)

// home : page d'accueil servie dans la fenêtre (assets Wails) : l'accueil commun de topo
// (editor.HomeHandler : dossiers récents, nouveau topo, nouvelle bibliothèque, ouvrir un
// dossier, ouvrir depuis GitHub ou Codeberg), avec les dialogues du système ; la fenêtre
// passe ensuite à l'éditeur. Ctrl+Maj+M : barre de menu (voir showMenuBar).
func (d *desk) home() http.Handler {
	sw := d.switcher()
	return editor.HomeHandler(editor.HomeOptions{Switcher: sw, Version: version, Extra: map[string]http.HandlerFunc{
		"POST /action/menubar": func(w http.ResponseWriter, r *http.Request) {
			d.showMenuBar(d.cfg.menuHidden())
			w.WriteHeader(http.StatusNoContent)
		},
	}})
}
