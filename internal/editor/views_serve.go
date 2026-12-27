// Pages web, PDF et médias servis par l'éditeur.

package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
)

// reloadSnippet charge le script de rechargement automatique ; il est servi sur
// /_reload.js (pas de script en ligne : les pages web ont une CSP stricte).
const reloadSnippet = `<script src="/_reload.js"></script>`

func reloadSnippetFor(prefix string) string {
	return `<script src="` + prefix + `/_reload.js"></script>`
}

// reloadScriptFor : EventSource vers l'aperçu (même origine) et lien « ✎ Éditer » vers
// l'éditeur, qui est sur un autre port. Le lien ouvre ce qu'affiche la page :
//   - <topo>/<site>/<secteur>.html (plusieurs sites) -> /edit/site/<site>/<secteur> ;
//   - <topo>/<site>/index.html (page d'un site)       -> /edit/site/<site> ;
//   - <topo>/secteurs/<secteur>.html (un seul site)   -> /edit/site/<l'unique site>/<secteur> ;
//   - la page d'accueil du topo                       -> /edit/topo/<topo> ;
//
// avec ?topo=<topo> pour que l'éditeur prévisualise avec ce topo. Topo autonome : les
// pages sont à la racine ; bibliothèque : sous /<topo>/.
func (s *Server) reloadScriptFor(key string) string {
	prefix := ""
	if !s.standalone && key != "" {
		prefix = "/" + key
	}
	sole := ""
	if key != "" && s.topoKeyExists(key) {
		if t, _, err := s.loadView(s.view(key)); err == nil && len(t.Sites) == 1 {
			sole = t.Sites[0].Slug
		}
	}
	q := "?topo=" + urlEscape(key)
	// lien « Éditer » : l'éditeur est sur le port voisin, ou (hébergé) sur son origine publique
	editorBase := `location.protocol+'//'+location.hostname+':` + s.editorPort + `'`
	if s.opts.Hosted != nil {
		editorBase = jsStr(s.opts.Hosted.EditorOrigin)
	}
	if s.standalone {
		q = "" // un seul topo : rien à préciser
	}
	home := "/edit/topo/" + urlEscape(key)
	return `(function(){try{var K=` + jsStr(key) + `,P=` + jsStr(prefix) + `,S=` + jsStr(urlEscape(sole)) + `;` +
		`var es=new EventSource(P+'/_events');es.onmessage=function(e){if(e.data==='reload'||e.data==='reload:'+K)location.reload()};` +
		`var p=location.pathname,e=` + jsStr(home) + `,m,u=` + jsStr(q) + `;` +
		`if(P&&p.indexOf(P+'/')===0)p=p.slice(P.length);` +
		`if(m=p.match(/^\/secteurs\/([^\/]+)\.html$/)){if(S)e='/edit/site/'+S+'/'+m[1]+u;else e='/edit/'+m[1]}` +
		`else if(m=p.match(/^\/([^\/]+)\/index\.html$/))e='/edit/site/'+m[1]+u;` +
		`else if(m=p.match(/^\/([^\/]+)\/([^\/]+)\.html$/))e='/edit/site/'+m[1]+'/'+m[2]+u;` +
		`var a=document.createElement('a');` +
		`a.href=` + editorBase + `+e;a.textContent='✎ Éditer';a.rel='noopener';` +
		`a.style.cssText='position:fixed;right:12px;bottom:12px;z-index:99;background:#1f6fb5;color:#fff;padding:6px 12px;border-radius:999px;font:600 13px system-ui,sans-serif;text-decoration:none;box-shadow:0 2px 8px rgba(0,0,0,.3)';` +
		`document.addEventListener('DOMContentLoaded',function(){document.body.appendChild(a)})}catch(e){}})()`
}

// jsStr écrit s comme chaîne JavaScript entre apostrophes (seuls [A-Za-z0-9_-/%.~] et
// le vide sont attendus ici ; le reste est échappé par sécurité).
func jsStr(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_/%.~?=", r) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "\\u%04x", r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// handleSite sert la page web d'un topo : à la racine (topo autonome) ou sous
// /<topo>/ (bibliothèque ; la racine liste les topos). Elle est générée à la demande.
func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	var v *topoView
	snippet := reloadSnippet
	if s.standalone {
		v = s.soleView()
	} else {
		if p == "/" {
			s.handleLibraryIndex(w, r)
			return
		}
		seg, rest, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
		if !s.topoKeyExists(seg) {
			http.NotFound(w, r)
			return
		}
		if !strings.Contains(strings.TrimPrefix(p, "/"), "/") {
			http.Redirect(w, r, "/"+seg+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : seg est une clé de topo existante (topoKeyExists), chemin relatif au site
			return
		}
		v = s.view(seg)
		p = "/" + rest
		snippet = reloadSnippetFor("/" + seg)
	}
	v.mu.RLock()
	root, berr, wanted := v.siteDir, v.buildErr, v.wanted
	v.mu.RUnlock()
	if s.opts.Remote {
		http.Error(w, i18n.T(i18n.WriterLang(w), "La page web ne se construit pas sur cet appareil."), http.StatusNotImplemented)
		return
	}
	if root == "" {
		if !wanted {
			s.requestBuild(v) // génération à la demande
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if berr != "" {
			_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Erreur</title><body style=\"font-family:system-ui\"><h1>La page web n'a pas pu être construite</h1><pre>%s</pre>%s</body>", html.EscapeString(berr), snippet) //nolint:gosec // G705 : berr échappé ; snippet est un script interne
		} else {
			_, _ = fmt.Fprint(w, "<!doctype html><meta charset=utf-8><meta http-equiv=refresh content=1><title>Construction…</title><body style=\"font-family:system-ui\">Construction de la page web en cours…</body>")
		}
		return
	}
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	full, err := SafeJoin(root, strings.TrimPrefix(p, "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if st, err := os.Stat(full); err == nil && st.IsDir() {
		http.Redirect(w, r, strings.TrimSuffix(r.URL.Path, "/")+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : chemin déjà résolu par SafeJoin, jamais d'hôte
		return
	}
	if strings.HasSuffix(full, ".html") {
		b, err := os.ReadFile(full)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		doc := string(b)
		if i := strings.LastIndex(doc, "</body>"); i >= 0 {
			doc = doc[:i] + snippet + doc[i:]
		} else {
			doc += snippet
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(doc)) //nolint:gosec // G705 : page produite par le serveur, pas par la requête
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

// handleLibraryIndex : racine de l'aperçu d'une bibliothèque, la liste des topos.
func (s *Server) handleLibraryIndex(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspace()
	if err != nil {
		http.Error(w, scrubPaths(err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=utf-8><meta name=viewport content=\"width=device-width,initial-scale=1\"><title>")
	b.WriteString(html.EscapeString(ws.Library.Name))
	b.WriteString(" · Croquis</title><body style=\"font-family:system-ui;max-width:40rem;margin:2rem auto;padding:0 1rem\"><h1>")
	b.WriteString(html.EscapeString(ws.Library.Name))
	b.WriteString("</h1><p>Pages web des topos de cette bibliothèque :</p><ul>")
	for _, ts := range ws.Library.Topos {
		b.WriteString("<li><a href=\"/" + html.EscapeString(ts.Slug) + "/\">" + html.EscapeString(ts.Title) + "</a></li>")
	}
	b.WriteString("</ul></body>")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handlePDF(w http.ResponseWriter, r *http.Request) {
	key := s.soleKey
	if !s.standalone {
		key = r.PathValue("topo")
		if !s.topoKeyExists(key) {
			http.NotFound(w, r)
			return
		}
	}
	v := s.view(key)
	v.mu.RLock()
	p, wanted := v.pdfPath, v.wanted
	v.mu.RUnlock()
	// sans --pdf, rien ne tient le PDF à jour : un PDF obsolète n'est jamais servi comme à jour
	if p == "" || (!s.opts.PDF && !v.pdfFresh()) {
		if s.opts.PDF && !wanted {
			s.requestBuild(v)
		}
		msg := "PDF absent ou obsolète : demandez-le depuis l'éditeur (Aperçu ▾, « PDF complet »)."
		if s.opts.PDF {
			msg = "PDF en cours de construction : rechargez dans un instant."
		}
		http.Error(w, msg, http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

// mediaURL donne l'adresse d'une image à partir de son chemin absolu : confinée à son
// dossier de site (/media/site/<site>/…) ou de topo (/media/topo/<topo>/…) dans une
// bibliothèque, au dossier du topo (/media/…) pour un topo autonome. Chaîne vide si
// l'image est ailleurs.
func (s *Server) mediaURL(abs string) string {
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	prefix := "/media/"
	if !s.standalone {
		if len(parts) < 3 || (parts[0] != model.SitesDir && parts[0] != model.ToposDir) {
			return ""
		}
		kind := "site"
		if parts[0] == model.ToposDir {
			kind = "topo"
		}
		prefix = "/media/" + kind + "/" + urlEscape(parts[1]) + "/"
		parts = parts[2:]
	}
	for i, p := range parts {
		parts[i] = urlEscape(p)
	}
	return prefix + strings.Join(parts, "/")
}

// handleMedia sert une image du topo autonome (chemin relatif à son dossier).
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if !s.standalone {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, s.dir, r.PathValue("path"))
}

// handleMediaSite sert une image d'un site (confinée à son dossier).
func (s *Server) handleMediaSite(w http.ResponseWriter, r *http.Request) {
	site, rel := r.PathValue("site"), r.PathValue("path")
	if s.standalone { // un dossier « site/ » du topo autonome
		s.serveMedia(w, r, s.dir, "site/"+site+"/"+rel)
		return
	}
	if !model.ValidSlug(site) || !isFile(filepath.Join(s.dir, model.SitesDir, site, model.SiteFile)) {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, filepath.Join(s.dir, model.SitesDir, site), rel)
}

// handleMediaTopo sert une image d'un topo (confinée à son dossier).
func (s *Server) handleMediaTopo(w http.ResponseWriter, r *http.Request) {
	topo, rel := r.PathValue("topo"), r.PathValue("path")
	if s.standalone {
		s.serveMedia(w, r, s.dir, "topo/"+topo+"/"+rel)
		return
	}
	if !model.ValidSlug(topo) || !isFile(filepath.Join(s.dir, model.ToposDir, topo, "topo.yaml")) {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, filepath.Join(s.dir, model.ToposDir, topo), rel)
}

// mediaWidths : réductions servies par /media/…?w=N : les paliers de MEDIA_TIERS (common.js, jusqu'à 4096 : la
// photo d'un secteur zoomée), les vignettes (240, 480) et les aperçus de couverture (1600). Une largeur
// demandée est arrondie au palier supérieur : une largeur libre laisserait un lecteur remplir le cache d'images.
var mediaWidths = []int{240, 320, 480, 640, 1024, 1600, 2048, 4096}

// mediaWidth : plus petit palier d'au moins n (n est déjà borné à 4096).
func mediaWidth(n int) int {
	for _, t := range mediaWidths {
		if t >= n {
			return t
		}
	}
	return mediaWidths[len(mediaWidths)-1]
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request, root, rel string) {
	if !model.IsRaster(rel) {
		http.NotFound(w, r)
		return
	}
	full, err := SafeJoin(root, rel)
	if err != nil {
		http.Error(w, i18n.T(i18n.WriterLang(w), "chemin refusé"), http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	// ?w=N : réduction JPEG (cache d'images, plafonds de pixels vérifiés avant décodage) :
	// l'éditeur n'affiche jamais un original (mediaAt, common.js), trop lourd pour un téléphone.
	if ws := r.URL.Query().Get("w"); ws != "" {
		n, err := strconv.Atoi(ws)
		if err != nil || n < 32 || n > mediaWidths[len(mediaWidths)-1] {
			http.Error(w, i18n.T(i18n.WriterLang(w), "largeur invalide"), http.StatusBadRequest)
			return
		}
		v, err := s.cache.Resize(full, mediaWidth(n), 75)
		if err != nil {
			http.Error(w, i18n.T(i18n.WriterLang(w), "vignette impossible"), http.StatusUnprocessableEntity)
			return
		}
		s.warmDir(full, mediaWidth(n)) // les autres photos du dossier, à la même largeur, en arrière-plan
		http.ServeFile(w, r, v.Path)
		return
	}
	http.ServeFile(w, r, full)
}
