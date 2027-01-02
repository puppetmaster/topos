package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/i18n"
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
	pullFirst = time.Second
	pullIdle  = 10 * time.Minute
)

// pullState : dernière récupération automatique, pour la page (GET /api/github/data,
// /api/publish : data.pull).
type pullState struct {
	At time.Time `json:"at,omitzero"`
	// Phase : ce qui est en cours : "" (rien), pullCheck, history.PhaseDownload, history.PhaseMerge
	Phase string `json:"phase,omitempty"`
	// Version : date de la version du topo affichée (la dernière commune avec le dépôt) ; Latest : date de la plus
	// récente du dépôt, quand elle n'est pas encore ici
	Version  time.Time  `json:"version,omitzero"`
	Latest   time.Time  `json:"latest,omitzero"`
	Behind   int        `json:"behind,omitempty"`    // versions faites ailleurs pas encore fusionnées
	Merged   int        `json:"merged,omitempty"`    // versions fusionnées par la dernière récupération
	By       []string   `json:"by,omitempty"`        // auteurs des versions faites ailleurs (Behind ou Merged)
	MergedAt *time.Time `json:"merged_at,omitempty"` // dernière fusion automatique
	// LastMerged, MergedBy : nombre de versions et auteurs de la dernière fusion automatique (gardés avec MergedAt)
	LastMerged int      `json:"last_merged,omitempty"`
	MergedBy   []string `json:"merged_by,omitempty"`
	Conflict   bool     `json:"conflict,omitempty"` // fusion impossible : « Publier » pour choisir
	Error      string   `json:"error,omitempty"`    // récupération impossible (réseau, accès…)
	// Auth : l'échec vient de la connexion au compte (déconnecté, jeton refusé) : la page propose de se reconnecter
	Auth bool `json:"auth,omitempty"`
	// Retry : coupure passagère (réseau, accès refusé à un compte pourtant valable) : un nouvel essai part tout seul
	// dans quelques secondes, la page n'a rien à demander
	Retry bool `json:"retry,omitempty"`
}

// pullRetry : délais des nouveaux essais après une coupure passagère ; ensuite, l'échec est dit et la récupération
// reprend son rythme (variable : tests).
var pullRetry = []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second}

// errRefusedValid : le dépôt refuse l'accès, mais le compte est bien connecté : se reconnecter n'y changerait rien.
var errRefusedValid = i18n.New("accès au dépôt refusé, alors que votre compte est bien connecté : vérifiez vos droits sur ce dépôt")

// pullCheck : on demande au dépôt s'il a du nouveau. Dit aux pages à l'ouverture du topo ou à la demande seulement :
// les vérifications suivantes, toutes les deux minutes, restent discrètes tant qu'il n'y a rien.
const pullCheck = "check"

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

// setPhase dit aux pages ouvertes ce qui est en cours.
func (s *Server) setPhase(phase string, known history.PullResult) {
	g := &s.gh
	g.mu.Lock()
	g.pull.Phase = phase
	if phase != "" {
		g.pull.Error, g.pull.Conflict = "", false
		g.pull.Behind, g.pull.By, g.pull.Latest = known.Behind, known.Authors, known.Latest
	}
	g.mu.Unlock()
	s.notifyData()
}

func (s *Server) autoPullLoop(ctx context.Context) {
	every := s.opts.AutoPull
	if every == 0 {
		every = DefaultAutoPull
	}
	if every < 0 || s.gh.cfg == nil {
		return
	}
	if repo, err := s.repo(); err == nil && repo.Remote() != "" && gitAvailable() {
		// une page ouverte avant la première vérification sait déjà qu'elle vient
		s.gh.setPull(pullState{Phase: pullCheck, Version: repo.SyncedAt(ctx)})
	}
	t := time.NewTimer(min(pullFirst, every))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-s.pullSoon: // coupure passagère, quel que soit celui qui avait demandé la récupération
			t.Reset(min(d, every))
			continue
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
func (s *Server) autoPull(ctx context.Context) { s.pullNow(ctx, false, false) }

// pullNow : show, la vérification elle-même est dite aux pages ; wait, une opération en cours sur le dépôt distant est
// attendue (sinon la récupération passe son tour).
func (s *Server) pullNow(ctx context.Context, show, wait bool) {
	repo, err := s.repo()
	ok := err == nil && repo.Remote() != "" && gitAvailable()
	switch {
	case ok && wait:
		s.gh.smu.Lock()
	case ok:
		ok = !s.dataRunning() && s.gh.smu.TryLock()
	}
	if !ok {
		if s.gh.getPull().Phase == pullCheck { // annoncée, mais impossible ou remplacée par un envoi en cours
			s.setPhase("", history.PullResult{})
		}
		return
	}
	defer s.gh.smu.Unlock() // après setPull : une récupération qui attendait n'est pas recouverte par ce résultat
	prev := s.gh.getPull()
	if show {
		s.setPhase(pullCheck, history.PullResult{})
	}
	o := s.syncOptions(repo, nil)
	o.Phase = s.setPhase
	res, err := repo.Pull(ctx, o)
	if ctx.Err() != nil {
		return
	}
	fails := 0
	st := pullState{At: time.Now(), Behind: res.Behind, Merged: res.Merged, By: res.Authors, Latest: res.Latest, Version: repo.SyncedAt(ctx)}
	switch {
	case errors.Is(err, history.ErrConflict), errors.Is(err, history.ErrUnrelated):
		st.Conflict = true
	case err != nil:
		st.Auth = s.pullAuth(ctx, repo, err)
		if ctx.Err() != nil {
			return
		}
		if !st.Auth && errors.Is(err, history.ErrAccess) {
			err = errRefusedValid
		}
		st.Error = scrubPaths(err.Error())
		if !st.Auth && (errors.Is(err, errRefusedValid) || errors.Is(err, history.ErrOffline)) {
			fails = s.gh.pullFails + 1
			st.Retry = s.opts.AutoPull >= 0 && fails <= len(pullRetry)
		}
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
	s.gh.pullFails = fails
	s.gh.setPull(st)
	if st.Retry {
		select { // un essai déjà demandé suffit
		case s.pullSoon <- pullRetry[fails-1]:
		default:
		}
	}
	s.notifyData()
	s.broadcast("history")
}

// accountConnected : un compte vient d'être connecté. Les pages l'apprennent, et la récupération repart tout de suite :
// sans cela, « reconnectez votre compte » restait affiché jusqu'à la suivante, deux minutes plus tard. Elle attend celle
// qui tournerait encore : partie sans le nouveau compte (la page en demande une au retour du navigateur), elle va échouer.
func (s *Server) accountConnected() {
	s.broadcast("github")
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); defer s.recoverTask("pullNow"); s.pullNow(bg, true, true) }()
}

// pullAuth : l'échec d'une récupération vient-il de la connexion au compte ? Aucun compte connecté pour un dépôt d'une
// forge connue (un dépôt privé y passe pour introuvable), ou compte que l'hébergeur ne reconnaît plus. Un refus ne
// suffit pas : il peut être passager, l'hébergeur est donc interrogé. Le réseau coupé n'en est pas un.
func (s *Server) pullAuth(ctx context.Context, repo *history.Repo, err error) bool {
	if errors.Is(err, history.ErrOffline) {
		return false
	}
	refused := errors.Is(err, history.ErrAccess)
	if _, _, ok := s.gh.repoOf(repo.Remote()); !ok {
		return refused // autre hébergeur, clé SSH : rien à vérifier ici
	}
	a := s.gh.account()
	return a == nil || refused && s.gh.dead(ctx, a)
}

// dead : l'hébergeur ne reconnaît plus le compte a. Faux s'il ne répond pas : on ne sait pas, un essai suivra.
func (g *ghState) dead(ctx context.Context, a *github.Account) bool {
	if a.Refresh != "" && a.Expires != 0 && time.Now().Unix() >= a.Expires {
		// jeton périmé faute d'avoir pu être renouvelé : seul un refus du renouvellement est définitif
		g.rmu.Lock()
		defer g.rmu.Unlock()
		return errors.Is(g.refreshErr, forge.ErrAuth)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := g.forge(a).User(ctx, a.Token)
	return errors.Is(err, forge.ErrAuth)
}

// POST /api/github/data/pull {save?} -> 202 : récupère tout de suite ce qui a été fait ailleurs, sans rien envoyer.
// save : enregistre d'abord une version des modifications en cours, qui sinon font attendre la fusion.
func (s *Server) handleDataPull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Save bool `json:"save"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if repo, err := s.repo(); err != nil || repo.Remote() == "" || !gitAvailable() {
		apiError(w, 400, "réglez d'abord le dépôt des données")
		return
	}
	if req.Save {
		s.migMu.RLock()
		_, err := s.versionAll("")
		s.migMu.RUnlock()
		if err != nil {
			apiError(w, 500, "%v", err)
			return
		}
	}
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); defer s.recoverTask("pullNow"); s.pullNow(bg, true, false) }()
	writeJSON(w, 202, map[string]any{})
}
