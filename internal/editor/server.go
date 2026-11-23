// Package editor implémente `topo serve` : aperçu du site avec rechargement
// automatique et éditeur de tracés (/edit).
package editor

import (
	"context"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

//go:embed web
var webFS embed.FS

// Options configure le serveur.
type Options struct {
	Dir  string // dossier du topo
	Addr string // adresse d'écoute (défaut 127.0.0.1:8080)
	PDF  bool   // reconstruire aussi le PDF (servi sur /topo.pdf)
	Logf func(format string, a ...any)
	// Ready est appelé avec l'adresse effective une fois l'écoute démarrée.
	Ready func(addr string)
}

// Server est le serveur d'édition.
type Server struct {
	dir      string // dossier du topo (absolu)
	opts     Options
	cacheDir string
	logf     func(string, ...any)

	mu       sync.RWMutex
	siteDir  string
	gen      int
	buildErr string

	trigger chan struct{}
	done    chan struct{}

	subMu sync.Mutex
	subs  map[chan string]struct{}

	pdfMu   sync.Mutex
	pdfPath string

	allowedHosts map[string]bool // nil : pas de contrôle
}

// New prépare un serveur (sans écouter) ; Handler expose les routes.
func New(opts Options) (*Server, error) {
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(filepath.Join(dir, "topo.yaml")); err != nil || st.IsDir() {
		return nil, fmt.Errorf("%s ne contient pas de topo.yaml", dir)
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	h := sha1.Sum([]byte(dir))
	s := &Server{
		dir:      dir,
		opts:     opts,
		logf:     logf,
		cacheDir: filepath.Join(base, "topo", "serve-"+hex.EncodeToString(h[:6])),
		trigger:  make(chan struct{}, 1),
		done:     make(chan struct{}),
		subs:     map[chan string]struct{}{},
	}
	if err := os.MkdirAll(s.cacheDir, 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

// Serve construit le site, écoute et surveille le dossier jusqu'à l'annulation de ctx.
func Serve(ctx context.Context, opts Options) error {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:8080"
	}
	s, err := New(opts)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return err
	}
	s.setAllowedHosts(ln.Addr().String())
	s.trigger <- struct{}{} // construction initiale, en arrière-plan
	go s.watch(ctx)
	go s.buildLoop(ctx)

	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	if opts.Ready != nil {
		opts.Ready(ln.Addr().String())
	}
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	close(s.done)
	sh, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(sh); err != nil {
		_ = srv.Close()
	}
	return nil
}

// setAllowedHosts limite les en-têtes Host acceptés (anti DNS-rebinding) quand
// l'écoute est locale.
func (s *Server) setAllowedHosts(listen string) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		s.logf("attention : écoute sur %s, accessible hors de cette machine ; l'éditeur n'a aucune authentification", listen)
		return
	}
	s.allowedHosts = map[string]bool{}
	for _, h := range []string{"localhost", "127.0.0.1", "[::1]"} {
		s.allowedHosts[h+":"+port] = true
		if port == "80" {
			s.allowedHosts[h] = true
		}
	}
}

// Handler renvoie le routeur HTTP.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_events", s.handleEvents)
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /_edit/", http.StripPrefix("/_edit/", noCache(http.FileServerFS(web))))
	page := func(w http.ResponseWriter, r *http.Request) {
		b, _ := fs.ReadFile(web, "edit.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	}
	mux.HandleFunc("GET /edit", page)
	mux.HandleFunc("GET /edit/{slug}", page)
	mux.HandleFunc("GET /api/topo", s.handleTopo)
	mux.HandleFunc("GET /api/sector/{slug}", s.handleSectorGet)
	mux.HandleFunc("POST /api/sector/{slug}", s.handleSectorSave)
	mux.HandleFunc("POST /api/sector/{slug}/photo", s.handlePhotoUpload)
	mux.HandleFunc("POST /api/smooth", s.handleSmooth)
	mux.HandleFunc("GET /api/grade", s.handleGrade)
	mux.HandleFunc("GET /media/{path...}", s.handleMedia)
	mux.HandleFunc("GET /topo.pdf", s.handlePDF)
	mux.HandleFunc("/", s.handleSite)
	return s.guard(mux)
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// guard refuse les Host inattendus et les requêtes d'écriture venant d'une autre origine.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.allowedHosts != nil && !s.allowedHosts[r.Host] {
			http.Error(w, "hôte non autorisé", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && !strings.HasSuffix(o, "//"+r.Host) {
				http.Error(w, "origine non autorisée", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---- construction et surveillance ----

// loadTopo charge le topo et son thème.
func (s *Server) loadTopo() (*model.Topo, *theme.Theme, error) {
	t, err := model.Load(s.dir)
	if err != nil {
		return nil, nil, err
	}
	th, err := theme.Load(t.Dir, t.Theme)
	if err != nil {
		return nil, nil, err
	}
	return t, th, nil
}

// previewIssues renvoie les erreurs bloquantes pour l'aperçu. Un tracé de
// moins de 2 points (brouillon en cours d'édition) n'en est pas une : le
// rendu l'ignore.
func previewIssues(t *model.Topo) []model.Issue {
	var out []model.Issue
	for _, is := range t.Check() {
		if is.Warning || strings.HasPrefix(is.Msg, "line.points doit contenir") {
			continue
		}
		out = append(out, is)
	}
	return out
}

func (s *Server) rebuild() error {
	err := s.rebuildSite()
	s.mu.Lock()
	if err != nil {
		s.buildErr = err.Error()
	} else {
		s.buildErr = ""
	}
	s.mu.Unlock()
	if err != nil {
		s.broadcast("error")
		return err
	}
	s.broadcast("reload")
	return nil
}

func (s *Server) rebuildSite() error {
	t, th, err := s.loadTopo()
	if err != nil {
		return err
	}
	if issues := previewIssues(t); len(issues) > 0 {
		return fmt.Errorf("topo invalide : %s", issues[0])
	}
	s.mu.Lock()
	s.gen++
	out := filepath.Join(s.cacheDir, fmt.Sprintf("site-%d", s.gen))
	s.mu.Unlock()
	rc := &render.Context{
		Topo: t, Theme: th, OutDir: out,
		Cache: &imgproc.Cache{Dir: filepath.Join(s.cacheDir, "img")},
		Logf:  func(string, ...any) {},
	}
	start := time.Now()
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		_ = os.RemoveAll(out)
		return err
	}
	s.mu.Lock()
	old := s.siteDir
	s.siteDir = out
	s.mu.Unlock()
	if old != "" {
		// laisse le temps aux requêtes en cours
		go func() { time.Sleep(5 * time.Second); _ = os.RemoveAll(old) }()
	}
	s.logf("site reconstruit en %s", time.Since(start).Round(time.Millisecond))
	return nil
}

func (s *Server) rebuildPDF() {
	s.pdfMu.Lock()
	defer s.pdfMu.Unlock()
	t, th, err := s.loadTopo()
	if err != nil {
		return
	}
	if issues := previewIssues(t); len(issues) > 0 {
		return
	}
	rc := &render.Context{
		Topo: t, Theme: th, OutDir: filepath.Join(s.cacheDir, "pdf"),
		Cache: &imgproc.Cache{Dir: filepath.Join(s.cacheDir, "img")},
		Logf:  func(string, ...any) {},
	}
	start := time.Now()
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		s.logf("PDF : %v", err)
		return
	}
	s.mu.Lock()
	s.pdfPath = filepath.Join(rc.OutDir, t.Slug+".pdf")
	s.mu.Unlock()
	s.logf("PDF reconstruit en %s", time.Since(start).Round(time.Millisecond))
}

func (s *Server) buildLoop(ctx context.Context) {
	if s.opts.PDF {
		go s.rebuildPDF()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.trigger:
		}
		time.Sleep(150 * time.Millisecond) // regroupe les écritures successives
		select {
		case <-s.trigger:
		default:
		}
		if err := s.rebuild(); err != nil {
			s.logf("construction : %v", err)
		}
		if s.opts.PDF {
			s.rebuildPDF()
		}
	}
}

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
			if p == filepath.Join(s.dir, "build") {
				return filepath.SkipDir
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

func (s *Server) watch(ctx context.Context) {
	prev := s.signature()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		cur := s.signature()
		if !sameSig(prev, cur) {
			prev = cur
			select {
			case s.trigger <- struct{}{}:
			default:
			}
		}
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
		http.Error(w, "flux non supporté", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan string, 4)
	s.subMu.Lock()
	s.subs[ch] = struct{}{}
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

// ---- site, PDF, médias ----

const reloadSnippet = `<script>(function(){try{var es=new EventSource('/_events');es.onmessage=function(e){if(e.data==='reload')location.reload()};` +
	`var m=location.pathname.match(/\/secteurs\/([^\/]+)\.html$/);var a=document.createElement('a');a.href='/edit'+(m?'/'+m[1]:'');a.textContent='✎ Éditer';` +
	`a.style.cssText='position:fixed;right:12px;bottom:12px;z-index:99;background:#1f6fb5;color:#fff;padding:6px 12px;border-radius:999px;font:600 13px system-ui,sans-serif;text-decoration:none;box-shadow:0 2px 8px rgba(0,0,0,.3)';` +
	`document.addEventListener('DOMContentLoaded',function(){document.body.appendChild(a)})}catch(e){}})()</script>`

func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	root, berr := s.siteDir, s.buildErr
	s.mu.RUnlock()
	if root == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if berr != "" {
			_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Erreur</title><body style=\"font-family:system-ui\"><h1>Le site n'a pas pu être construit</h1><pre>%s</pre>%s</body>", html.EscapeString(berr), reloadSnippet)
		} else {
			_, _ = fmt.Fprint(w, "<!doctype html><meta charset=utf-8><meta http-equiv=refresh content=1><title>Construction…</title><body style=\"font-family:system-ui\">Construction du site en cours…</body>")
		}
		return
	}
	p := r.URL.Path
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	full, err := SafeJoin(root, strings.TrimPrefix(p, "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if st, err := os.Stat(full); err == nil && st.IsDir() {
		http.Redirect(w, r, strings.TrimSuffix(r.URL.Path, "/")+"/", http.StatusMovedPermanently)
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
			doc = doc[:i] + reloadSnippet + doc[i:]
		} else {
			doc += reloadSnippet
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(doc))
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

func (s *Server) handlePDF(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	p := s.pdfPath
	s.mu.RUnlock()
	if p == "" {
		msg := "PDF non disponible (lancez `topo serve --pdf`, typst requis)."
		http.Error(w, msg, http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

var imageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}

// handleMedia sert une image du topo (chemin relatif au dossier du topo).
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if !imageExts[strings.ToLower(filepath.Ext(rel))] {
		http.NotFound(w, r)
		return
	}
	full, err := SafeJoin(s.dir, rel)
	if err != nil {
		http.Error(w, "chemin refusé", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

var errNotFound = errors.New("introuvable")
