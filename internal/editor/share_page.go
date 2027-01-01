package editor

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Image à partager depuis l'éditeur : la page web d'un seul secteur, construite à la demande (y compris par
// l'application Android, qui ne construit pas le site), sur l'écouteur de l'aperçu. Le script du site (partage.js) y
// ouvre aussitôt l'image, d'après l'ancre « #partager=… ».
//
//	GET [/{topo}]/_partage/{site}/{sector}/<chemin dans le site>[?ui=light|dark|topo]
//
// ui : thème de l'interface ; la page du site reste cachée derrière l'image, et la fenêtre prend ce thème (web/partage.css).

const (
	sharePath = "_partage"
	shareUI   = "_ui/" // feuille et police de l'interface, servies à côté de la page
	shareKeep = 4      // pages gardées : chacune porte les images de son secteur
)

// sharePages : les dernières pages de secteur construites, la plus récente à la fin.
type sharePages struct {
	build sync.Mutex // une construction à la fois
	mu    sync.Mutex // protège list et n
	list  []sharePage
	n     int
}

type sharePage struct {
	key, dir string
	topo     *model.Topo // chargement dont vient la page : un autre (écriture, fichier changé) la périme
}

func (p *sharePages) find(key string) (sharePage, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.list {
		if x.key == key {
			return x, true
		}
	}
	return sharePage{}, false
}

// put range une page construite ; renvoie les dossiers qui ne servent plus.
func (p *sharePages) put(n sharePage) (old []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var keep []sharePage
	for _, x := range p.list {
		if x.key == n.key {
			old = append(old, x.dir)
		} else {
			keep = append(keep, x)
		}
	}
	keep = append(keep, n)
	for len(keep) > shareKeep {
		old = append(old, keep[0].dir)
		keep = keep[1:]
	}
	p.list = keep
	return old
}

// handleSharePage sert un fichier de la page d'un secteur ; une page (.html) est d'abord remise à jour.
func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	v := s.view(s.soleKey)
	if !s.standalone {
		topo := r.PathValue("topo")
		if !s.topoKeyExists(topo) {
			http.NotFound(w, r)
			return
		}
		v = s.view(topo)
	}
	siteSlug, sector, rel := r.PathValue("site"), r.PathValue("sector"), r.PathValue("path")
	if name, ok := strings.CutPrefix(rel, shareUI); ok {
		serveShareUI(w, r, name)
		return
	}
	key := v.key + "/" + siteSlug + "/" + sector
	if strings.HasSuffix(rel, ".html") {
		found, err := s.buildSharePage(r.Context(), v, key, siteSlug, sector)
		if err != nil {
			s.logf("page web de %s : %v", key, err)
			http.Error(w, i18n.T(i18n.WriterLang(w), "La page du secteur n'a pas pu être construite : ")+err.Error(), http.StatusInternalServerError)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
	}
	p, ok := s.share.find(key)
	if !ok {
		http.NotFound(w, r)
		return
	}
	full, err := SafeJoin(p.dir, rel)
	if err != nil || !isFile(full) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	ui := knownUITheme(r.URL.Query().Get("ui"))
	if ui == "" || !strings.HasSuffix(rel, ".html") {
		http.ServeFile(w, r, full)
		return
	}
	b, err := os.ReadFile(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	up := strings.Repeat("../", strings.Count(rel, "/"))
	page := strings.Replace(string(b), "<html ", `<html data-partage="`+ui+`" `, 1)
	page = strings.Replace(page, "</head>", `<link rel="stylesheet" href="`+up+shareUI+`partage.css"></head>`, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page)) //nolint:gosec // G705 : page produite par le serveur ; ui est l'un des thèmes connus
}

// serveShareUI : l'habillage de la fenêtre, pris dans les fichiers embarqués de l'éditeur.
func serveShareUI(w http.ResponseWriter, r *http.Request, name string) {
	file, kind := map[string]string{"partage.css": "web/partage.css", "Besley.woff2": "web/fonts-ui/Besley.woff2"}[name], "font/woff2"
	b, err := webFS.ReadFile(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, ".css") {
		kind = "text/css; charset=utf-8"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

// buildSharePage construit la page du secteur si elle manque ou ne correspond plus au topo ; faux : pas de tel secteur.
func (s *Server) buildSharePage(ctx context.Context, v *topoView, key, siteSlug, sector string) (bool, error) {
	s.share.build.Lock()
	defer s.share.build.Unlock()
	t, th, err := s.loadView(v)
	if err != nil {
		return false, err
	}
	if p, ok := s.share.find(key); ok && p.topo == t {
		return true, nil
	}
	one := t.SectorTopo(siteSlug, sector)
	if one == nil {
		return false, nil
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	s.share.mu.Lock()
	s.share.n++
	out := filepath.Join(s.cacheDir, "partage-"+strconv.Itoa(s.share.n))
	s.share.mu.Unlock()
	if err := safefs.Adopt(out); err != nil {
		return false, err
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: one, Theme: th, OutDir: out, Cache: s.cache, Logf: func(string, ...any) {}}
	if err := (site.Renderer{NoOffline: true}).Render(ctx, rc); err != nil {
		_ = safefs.RemoveOutput(out)
		return false, err
	}
	if old := s.share.put(sharePage{key: key, dir: out, topo: t}); len(old) > 0 {
		time.AfterFunc(5*time.Second, func() { // le temps des requêtes en cours
			for _, d := range old {
				_ = safefs.RemoveOutput(d)
			}
		})
	}
	return true, nil
}
