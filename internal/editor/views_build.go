// Construction du site et du PDF d'aperçu : demandes, regroupement, boucle de construction.

package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
)

// requestBuild demande la reconstruction (page web, PDF) de la vue ; elle sera aussi
// reconstruite quand les fichiers qui la concernent changeront.
func (s *Server) requestBuild(v *topoView) {
	if s.opts.Remote {
		return
	}
	v.mu.Lock()
	v.wanted = true
	v.mu.Unlock()
	s.markDirty(v.key)
}

// markDirty demande une reconstruction sans attendre (première demande de la page web ou du PDF).
func (s *Server) markDirty(keys ...string) {
	s.dirtyMu.Lock()
	for _, k := range keys {
		s.dirty[k] = true
		s.urgent[k] = true
	}
	s.dirtyMu.Unlock()
	s.poke()
}

// markDirtySoft demande une reconstruction après un changement de fichier : elle attend
// que les écritures se calment (Options.BuildQuiet), pour ne pas être relancée à chaque
// enregistrement automatique.
func (s *Server) markDirtySoft(keys ...string) {
	s.dirtyMu.Lock()
	for _, k := range keys {
		s.dirty[k] = true
	}
	s.lastSoft = time.Now()
	s.dirtyMu.Unlock()
	s.poke()
}

func (s *Server) poke() {
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

// quietWait renvoie le temps qu'il reste à attendre avant de reconstruire (0 : maintenant).
func (s *Server) quietWait() time.Duration {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	if len(s.urgent) > 0 || s.opts.BuildQuiet <= 0 {
		return 0
	}
	return max(0, s.opts.BuildQuiet-time.Since(s.lastSoft))
}

func (s *Server) takeDirty() []string {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	var keys []string
	for k := range s.dirty {
		keys = append(keys, k)
	}
	s.dirty = map[string]bool{}
	s.urgent = map[string]bool{}
	return keys
}

// previewIssues renvoie les erreurs bloquantes pour l'aperçu. Un tracé de
// moins de 2 points (brouillon en cours d'édition) n'en est pas une : le
// rendu l'ignore. Les images de référence ne servent qu'à l'éditeur : un
// problème à leur sujet ne bloque pas l'aperçu.
func previewIssues(t *model.Topo) []model.Issue { return blockingIssues(t.Check()) }

// previewIssuesMeta : previewIssues limité à topo.yaml (aperçu de l'introduction).
func previewIssuesMeta(t *model.Topo) []model.Issue { return blockingIssues(t.CheckMeta()) }

func blockingIssues(all []model.Issue) []model.Issue {
	var out []model.Issue
	for _, is := range all {
		if is.Warning || is.Code == model.IssueCodeLinePoints || is.Code == model.IssueCodeReference {
			continue
		}
		out = append(out, is)
	}
	return out
}

func (s *Server) rebuild(ctx context.Context, v *topoView) error {
	err := s.rebuildSite(ctx, v)
	if err != nil && ctx.Err() != nil {
		return ctx.Err() // construction abandonnée (un changement plus récent la remplace) : pas une erreur du topo
	}
	v.mu.Lock()
	if err != nil {
		v.buildErr = err.Error()
	} else {
		v.buildErr = ""
	}
	v.mu.Unlock()
	if err != nil {
		s.broadcast("error:" + v.key)
		return err
	}
	s.broadcast("reload:" + v.key)
	return nil
}

func (s *Server) rebuildSite(ctx context.Context, v *topoView) error {
	t, th, err := s.loadView(v)
	if err != nil {
		return err
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	v.setThemeText(th.Text) // le thème a pu changer : on rafraîchit le cache
	if issues := previewIssues(t); len(issues) > 0 {
		return i18n.Errorf("topo invalide : %s", issues[0])
	}
	v.mu.Lock()
	v.gen++
	out := filepath.Join(s.cacheDir, fmt.Sprintf("site-%s-%d", v.key, v.gen))
	v.mu.Unlock()
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: t, Theme: th, OutDir: out,
		Cache: s.cache,
		Logf:  func(string, ...any) {},
	}
	start := time.Now()
	// le cache d'aperçu appartient à topo (anciennes versions : sans marqueur)
	if err := safefs.Adopt(out); err != nil {
		return err
	}
	if err := (site.Renderer{NoOffline: true}).Render(ctx, rc); err != nil { // aperçu : pas de cache hors ligne
		_ = safefs.RemoveOutput(out)
		return err
	}
	v.mu.Lock()
	old := v.siteDir
	v.siteDir = out
	v.mu.Unlock()
	if old != "" {
		// laisse le temps aux requêtes en cours (une minuterie par reconstruction)
		time.AfterFunc(5*time.Second, func() { _ = safefs.RemoveOutput(old) })
	}
	s.logf("page web de %s reconstruite en %s", v.key, time.Since(start).Round(time.Millisecond))
	return nil
}

func (s *Server) rebuildPDF(ctx context.Context, v *topoView) error {
	v.pdfMu.Lock()
	defer v.pdfMu.Unlock()
	gen := v.invGen.Load() // avant le chargement : une écriture survenue ensuite rend ce PDF obsolète
	t, th, err := s.loadView(v)
	if err != nil {
		return err
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	if issues := previewIssues(t); len(issues) > 0 {
		return i18n.Errorf("topo invalide : %s", issues[0])
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: t, Theme: th, OutDir: filepath.Join(s.cacheDir, "pdf-"+v.key),
		Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		Logf: func(string, ...any) {},
	}
	start := time.Now()
	if err := safefs.Adopt(rc.OutDir); err != nil {
		s.logf("PDF : %v", err)
		return err
	}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(ctx, rc); err != nil {
		s.logf("PDF de %s : %v", v.key, err)
		return err
	}
	v.mu.Lock()
	v.pdfPath = filepath.Join(rc.OutDir, t.Slug+".pdf")
	v.pdfFor = gen
	v.mu.Unlock()
	s.logf("PDF de %s reconstruit en %s", v.key, time.Since(start).Round(time.Millisecond))
	return nil
}

// recoverTask : à différer en tête d'une goroutine de fond. Une panique (un rendu qui échoue sur
// une donnée inattendue) est journalisée : sans cela, elle ferait tomber tout le processus, donc
// tous les espaces du service hébergé.
func (s *Server) recoverTask(task string) {
	if r := recover(); r != nil {
		s.logf("panique dans la tâche « %s » : %v\n%s", task, r, debug.Stack())
	}
}

// loopRestartDelay : l'attente avant de relancer une boucle de fond tombée sur une panique.
var loopRestartDelay = 5 * time.Second

// supervise fait tourner la boucle de fond fn jusqu'à l'arrêt du serveur (ctx) : une panique est
// journalisée et la boucle relancée après loopRestartDelay, au lieu de s'arrêter pour de bon
// (surveillance des fichiers, versions et récupérations automatiques).
func (s *Server) supervise(ctx context.Context, task string, fn func(context.Context)) {
	for {
		ended := func() bool {
			defer s.recoverTask(task)
			fn(ctx)
			return true
		}()
		if ended || ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(loopRestartDelay):
		}
	}
}

// safely exécute fn et transforme une panique en erreur (construction d'un aperçu ou d'un PDF).
func (s *Server) safely(task string, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			s.logf("panique dans la tâche « %s » : %v\n%s", task, r, debug.Stack())
			err = fmt.Errorf("panique pendant %s : %v", task, r)
		}
	}()
	return fn()
}

// ensurePDF garantit un PDF à jour pour la vue : le renvoie tel quel s'il l'est, sinon le
// construit (rebuildPDF, le même moteur que --pdf) ou attend la construction déjà en cours
// (une seule par topo). La construction ne dépend pas de la requête : un client qui se
// déconnecte n'interrompt pas ceux qui attendent le même PDF.
func (s *Server) ensurePDF(ctx context.Context, v *topoView) error {
	for range 3 { // une écriture pendant la construction la rend obsolète : on recommence
		if v.pdfFresh() {
			return nil
		}
		v.mu.Lock()
		f := v.flight
		if f == nil {
			f = &pdfFlight{done: make(chan struct{})}
			v.flight = f
			bg := s.bg
			if bg == nil {
				bg = context.Background()
			}
			go func() {
				f.err = s.safely("la construction du PDF", func() error { return s.rebuildPDF(bg, v) })
				v.mu.Lock()
				v.flight = nil
				v.mu.Unlock()
				close(f.done)
			}()
		}
		v.mu.Unlock()
		select {
		case <-f.done:
		case <-ctx.Done():
			return ctx.Err()
		}
		if f.err != nil {
			return f.err
		}
	}
	return errPDFChanging
}

var errPDFChanging = i18n.New("les fichiers ont changé pendant la construction du PDF : réessayez")

func (s *Server) buildLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.trigger:
		}
		// attend que les écritures se calment (enregistrement automatique : une rafale d'écritures = une construction)
		for {
			w := s.quietWait()
			if w <= 0 {
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-s.trigger:
			case <-time.After(w):
			}
		}
		select { // regroupe les écritures successives
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
		select {
		case <-s.trigger:
		default:
		}
		keys := s.takeDirty()
		// un changement de fichier survenu pendant la construction l'abandonne : elle repart après le calme
		bctx, cancel := context.WithCancel(ctx)
		stop := make(chan struct{})
		if s.opts.BuildQuiet > 0 {
			go func() {
				select {
				case <-s.trigger:
					cancel()
				case <-stop:
				case <-bctx.Done():
				}
			}()
		}
		for i, key := range keys {
			if bctx.Err() != nil {
				s.markDirtySoft(keys[i:]...)
				break
			}
			if !s.topoKeyExists(key) {
				continue
			}
			v := s.view(key)
			if err := s.safely("la construction de l'aperçu", func() error { return s.rebuild(bctx, v) }); err != nil {
				if bctx.Err() != nil {
					s.markDirtySoft(keys[i:]...)
					break
				}
				s.logf("construction de %s : %v", key, err)
			}
			if s.opts.PDF && bctx.Err() == nil {
				_ = s.safely("la construction du PDF", func() error { return s.rebuildPDF(bctx, v) })
			}
		}
		close(stop)
		cancel()
		if ctx.Err() != nil {
			return
		}
	}
}
