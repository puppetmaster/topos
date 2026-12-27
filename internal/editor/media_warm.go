package editor

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"github.com/puppetmaster/topos/internal/model"
)

// Préparation des photos en arrière-plan. La première ouverture d'une photo de secteur la réduit à la largeur de
// l'écran (décodage du JPEG d'origine : une seconde ou deux sur téléphone) ; la suivante la sert du cache. Quand une
// photo est demandée à une largeur d'affichage (warmWidths), les autres images de son dossier sont réduites à la
// même largeur, une à la fois : le secteur suivant s'ouvre sans attendre. La largeur vient de l'appareil (palier de
// mediaAt, common.js) : un téléphone et une tablette préparent chacun la leur.

// warmWidths : largeurs qui déclenchent la préparation, celles d'une photo de secteur affichée (téléphone : 1024,
// tablette : 2048). Les vignettes (listes), l'aperçu de couverture (1600) et le zoom d'un ordinateur (4096) n'en
// déclenchent pas : décoder chaque photo du dossier pour eux serait du travail perdu.
var warmWidths = map[int]bool{1024: true, 2048: true}

// warmMax : images préparées au plus par dossier et par largeur.
const warmMax = 300

type mediaWarm struct {
	mu   sync.Mutex
	seen map[string]bool // dossier + largeur : déjà préparé ou en cours, pour la vie du serveur
	one  sync.Mutex      // une seule réduction d'arrière-plan à la fois : les requêtes de la page passent avant
}

// warmDir réduit en arrière-plan les images du dossier de full à la largeur w. Sans effet en mode hébergé (une
// requête ne doit pas y déclencher des centaines de décodages), hors de Serve (tests) ou si c'est déjà fait.
func (s *Server) warmDir(full string, w int) {
	if !warmWidths[w] || s.opts.Hosted != nil || s.bg == nil || s.cache == nil {
		return
	}
	dir := filepath.Dir(full)
	k := dir + "\x00" + strconv.Itoa(w)
	s.warm.mu.Lock()
	if s.warm.seen == nil {
		s.warm.seen = map[string]bool{}
	}
	if s.warm.seen[k] {
		s.warm.mu.Unlock()
		return
	}
	s.warm.seen[k] = true
	s.warm.mu.Unlock()
	go s.warmFiles(s.bg, dir, filepath.Base(full), w)
}

func (s *Server) warmFiles(ctx context.Context, dir, skip string, w int) {
	defer s.recoverTask("warmDir")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range ents {
		if n := e.Name(); e.Type().IsRegular() && n != skip && model.IsRaster(n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for i, n := range names {
		if i >= warmMax || ctx.Err() != nil {
			return
		}
		s.warm.one.Lock()
		if ctx.Err() == nil {
			_, _ = s.cache.Resize(filepath.Join(dir, n), w, 75) // meilleur effort : une image illisible sera signalée à son affichage
		}
		s.warm.one.Unlock()
	}
}
