package editor

import (
	"context"
	"errors"
	"time"

	"github.com/puppetmaster/topos/internal/history"
)

// Récupération automatique : quand un dépôt des données est relié (« Publier »), les
// versions faites ailleurs (une autre machine, un autre membre de l'équipe) sont
// récupérées et fusionnées régulièrement, sans rien envoyer. La fusion attend qu'aucun
// fichier suivi n'ait de modification non versionnée (la version automatique, ou
// « Publier », s'en charge) ; les pages ouvertes se mettent à jour comme pour toute
// modification faite ailleurs. Un conflit ne change rien : « Publier » le règle.
// Seulement pendant qu'une page de l'éditeur est ouverte (requêtes récentes).

// DefaultAutoPull : intervalle de la récupération automatique.
const DefaultAutoPull = 2 * time.Minute

// pullFirst : première récupération après le démarrage ; pullIdle : sans requête depuis
// ce délai, plus de récupération (aucune page ouverte).
const (
	pullFirst = 5 * time.Second
	pullIdle  = 10 * time.Minute
)

// pullState : dernière récupération automatique, pour la page (GET /api/github/data,
// /api/publish : data.pull).
type pullState struct {
	At       time.Time  `json:"at"`
	Behind   int        `json:"behind,omitempty"`    // versions faites ailleurs pas encore fusionnées
	Merged   int        `json:"merged,omitempty"`    // versions fusionnées par la dernière récupération
	By       []string   `json:"by,omitempty"`        // auteurs des versions faites ailleurs (Behind ou Merged)
	MergedAt *time.Time `json:"merged_at,omitempty"` // dernière fusion automatique
	// LastMerged, MergedBy : nombre de versions et auteurs de la dernière fusion automatique (gardés avec MergedAt)
	LastMerged int      `json:"last_merged,omitempty"`
	MergedBy   []string `json:"merged_by,omitempty"`
	Conflict   bool     `json:"conflict,omitempty"` // fusion impossible : « Publier » pour choisir
	Error      string   `json:"error,omitempty"`    // récupération impossible (réseau, accès…)
}

func (g *ghState) getPull() pullState {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pull
}

// setPull remplace l'état ; la dernière fusion (date, nombre, auteurs) est gardée si p n'en a pas.
func (g *ghState) setPull(p pullState) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if p.MergedAt == nil {
		p.MergedAt, p.LastMerged, p.MergedBy = g.pull.MergedAt, g.pull.LastMerged, g.pull.MergedBy
	}
	g.pull = p
}

func (s *Server) autoPullLoop(ctx context.Context) {
	every := s.opts.AutoPull
	if every == 0 {
		every = DefaultAutoPull
	}
	if every < 0 || s.gh.cfg == nil {
		return
	}
	t := time.NewTimer(min(pullFirst, every))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if time.Since(time.Unix(0, s.lastReq.Load())) < pullIdle {
			s.autoPull(ctx)
		}
		t.Reset(every)
	}
}

// autoPull : une récupération, si un dépôt des données est relié et qu'aucune autre
// opération sur le dépôt distant n'est en cours.
func (s *Server) autoPull(ctx context.Context) {
	if !gitAvailable() || s.dataRunning() {
		return
	}
	repo, err := s.repo()
	if err != nil || repo.Remote() == "" {
		return
	}
	if !s.gh.smu.TryLock() {
		return
	}
	res, err := repo.Pull(ctx, s.syncOptions(repo, nil))
	s.gh.smu.Unlock()
	if ctx.Err() != nil {
		return
	}
	prev := s.gh.getPull()
	st := pullState{At: time.Now(), Behind: res.Behind, Merged: res.Merged, By: res.Authors}
	switch {
	case errors.Is(err, history.ErrConflict), errors.Is(err, history.ErrUnrelated):
		st.Conflict = true
	case err != nil:
		st.Error = scrubPaths(err.Error())
		if st.Error != prev.Error {
			s.logf("récupération automatique : %s", st.Error)
		}
	}
	if res.Merged > 0 {
		now := st.At
		st.MergedAt, st.LastMerged, st.MergedBy = &now, res.Merged, res.Authors
		s.logf("récupération automatique : %d version(s) faite(s) ailleurs fusionnée(s)", res.Merged)
		select { // les pages ouvertes relisent sans attendre la surveillance des fichiers
		case s.wake <- struct{}{}:
		default:
		}
	}
	s.gh.setPull(st)
	s.broadcast("github:data")
	s.broadcast("history")
}
