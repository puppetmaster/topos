// Surveillance des fichiers et événements (rechargement automatique des pages ouvertes).

package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/model"
)

// signature décrit l'état des fichiers surveillés.
func (s *Server) signature() map[string]string {
	sig := map[string]string{}
	_ = filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != s.dir && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// build/ du topo (autonome : à la racine ; bibliothèque : topos/<topo>/build)
			if name == "build" {
				if rel, err := filepath.Rel(s.dir, p); err == nil {
					parts := strings.Split(filepath.ToSlash(rel), "/")
					if (s.standalone && len(parts) == 1) || (!s.standalone && len(parts) == 3 && parts[0] == model.ToposDir) {
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		if strings.HasSuffix(name, ".bak") || strings.HasSuffix(name, ".tmp") {
			return nil
		}
		if info, err := d.Info(); err == nil {
			sig[p] = fmt.Sprintf("%d/%d", info.ModTime().UnixNano(), info.Size())
		}
		return nil
	})
	return sig
}

// changedKeys renvoie les clés des vues touchées par les fichiers qui ont changé :
// un fichier de sites/<site>/ touche les topos qui utilisent ce site (et son aperçu
// provisoire), un fichier de topos/<topo>/ ce topo, tout autre fichier (library.yaml…)
// tous les topos.
func (s *Server) changedKeys(prev, cur map[string]string) []string {
	changed := map[string]bool{}
	for k, v := range cur {
		if prev[k] != v {
			changed[k] = true
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			changed[k] = true
		}
	}
	if s.standalone {
		return []string{s.soleKey}
	}
	keys := map[string]bool{}
	all := false
	for p := range changed {
		rel, err := filepath.Rel(s.dir, p)
		if err != nil {
			all = true
			continue
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		switch {
		case len(parts) >= 3 && parts[0] == model.SitesDir:
			keys["site:"+parts[1]] = true
		case len(parts) >= 3 && parts[0] == model.ToposDir:
			keys[parts[1]] = true
		default:
			all = true
		}
	}
	var out []string
	for _, v := range s.allViews() {
		hit := all || keys[v.key]
		if !hit {
			for k := range keys {
				if site, ok := strings.CutPrefix(k, "site:"); ok && v.usesSite(site) {
					hit = true
					break
				}
			}
		}
		if hit {
			out = append(out, v.key)
		}
	}
	return out
}

// Surveillance des fichiers : le dossier est relu (un stat par fichier) toutes les watchActive tant que
// l'éditeur sert des requêtes (une page visible en envoie au moins toutes les 4 s), toutes les watchIdle
// sinon : application Android en arrière-plan, onglet masqué. Sur le stockage partagé d'Android (FUSE),
// une passe coûte bien plus que sur un disque (18 ms pour 130 fichiers, contre 1 ms) : la relire deux
// fois par seconde sans personne pour en profiter use la batterie. La première requête après le calme
// réveille la surveillance aussitôt : rien n'est vu plus tard qu'avant par une page qui revient.
const (
	watchActive = 500 * time.Millisecond
	watchIdle   = 5 * time.Second
	idleAfter   = 15 * time.Second
)

// active note l'heure de chaque requête et réveille la surveillance si elle était ralentie.
func (s *Server) active(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UnixNano()
		if prev := s.lastReq.Swap(now); time.Duration(now-prev) > idleAfter {
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
		h.ServeHTTP(w, r)
	})
}

// watch suit les changements à partir de prev, signature relevée par l'appelant avant de lancer la goroutine :
// relevée ici, elle manquerait un fichier écrit entre le démarrage du serveur et la première exécution de la
// goroutine (tardive sur une machine chargée), qui ne serait alors jamais signalé.
func (s *Server) watch(ctx context.Context, prev map[string]string) {
	s.lastReq.CompareAndSwap(0, time.Now().UnixNano()) // démarrage : rythme actif
	t := time.NewTimer(watchActive)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		next := watchActive
		if time.Since(time.Unix(0, s.lastReq.Load())) > idleAfter {
			next = watchIdle
		}
		cur := s.signature()
		t.Reset(next)
		if sameSig(prev, cur) {
			continue
		}
		keys := s.changedKeys(prev, cur)
		prev = cur
		s.invalidateWorkspace()
		var rebuild []string
		for _, k := range keys {
			v := s.view(k)
			v.invalidate()
			v.mu.RLock()
			wanted := v.wanted
			v.mu.RUnlock()
			if wanted {
				rebuild = append(rebuild, k)
			}
		}
		if len(rebuild) > 0 {
			s.markDirtySoft(rebuild...)
		}
		// la liste des topos ou des sites a pu changer : les pages d'accueil le demandent
		s.broadcast("workspace")
		s.notifyChange() // pages de l'éditeur ouvertes : relire sans attendre le sondage
	}
}

func sameSig(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// ---- événements (rechargement automatique) ----

func (s *Server) broadcast(msg string) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for c := range s.subs {
		select {
		case c <- msg:
		default:
		}
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, i18n.T(i18n.WriterLang(w), "flux non supporté"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan string, 4)
	// un compte ne prend pas toutes les places (onglets d'aperçu ouverts en nombre) : plafond par compte
	var acct string
	if s.opts.Identify != nil {
		acct, _, _ = s.opts.Identify(r)
	}
	s.subMu.Lock()
	n := 0
	for _, a := range s.subs {
		if acct != "" && a == acct {
			n++
		}
	}
	if len(s.subs) >= maxSubscribers || n >= maxSubscribersPerAccount {
		s.subMu.Unlock()
		http.Error(w, i18n.T(i18n.WriterLang(w), "trop de connexions"), http.StatusServiceUnavailable)
		return
	}
	s.subs[ch] = acct
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()
	if _, err := fmt.Fprint(w, "retry: 1000\n\n"); err != nil {
		return
	}
	fl.Flush()
	ka := time.NewTicker(20 * time.Second)
	defer ka.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case m := <-ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", m); err != nil {
				return // client déconnecté
			}
			fl.Flush()
		case <-ka.C:
			if _, err := fmt.Fprint(w, ": ka\n\n"); err != nil {
				return // client déconnecté
			}
			fl.Flush()
		}
	}
}
