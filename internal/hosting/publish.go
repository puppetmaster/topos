package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Publication des sites (docs/hebergement.md § 7 et 8). « Publier » dans l'éditeur
// met une tâche dans la file River (PostgreSQL) ; un worker (croquis-host serve, ou
// croquis-host worker sur une autre machine) synchronise sa copie de l'espace, construit
// le site (et le PDF) comme croquis build, range les fichiers dans le stockage objet par
// empreinte, puis remplace d'un coup la liste des fichiers en ligne. Le site est servi
// sur <sites>/<espace>/<topo>/ et sur les domaines propres du topo.

// PublishArgs : une tâche de publication (une seule en attente ou en cours par topo).
type PublishArgs struct {
	WS   string `json:"ws" river:"unique"`
	Topo string `json:"topo" river:"unique"`
	PDF  bool   `json:"pdf"`
}

// Kind : nom de la tâche dans la file.
func (PublishArgs) Kind() string { return "topo_publish" }

type publishWorker struct {
	river.WorkerDefaults[PublishArgs]
	h *Host
}

func (w *publishWorker) Timeout(*river.Job[PublishArgs]) time.Duration { return 30 * time.Minute }

func (w *publishWorker) Work(ctx context.Context, job *river.Job[PublishArgs]) error {
	err := w.h.runPublish(ctx, job.Args)
	if err != nil {
		w.h.cfg.Logf("publication de %s/%s : %v", job.Args.WS, job.Args.Topo, err)
		return river.JobCancel(err) // une construction qui échoue échouera encore : pas de relance
	}
	return nil
}

// PruneArgs : élagage périodique de l'historique des documents (table revisions) et des
// binaires que plus rien ne désigne. Tâche récurrente, exécutée par un seul worker à la fois.
type PruneArgs struct{}

// Kind : nom de la tâche dans la file.
func (PruneArgs) Kind() string { return "revisions_prune" }

type pruneWorker struct {
	river.WorkerDefaults[PruneArgs]
	h *Host
}

func (w *pruneWorker) Timeout(*river.Job[PruneArgs]) time.Duration { return 30 * time.Minute }

func (w *pruneWorker) Work(ctx context.Context, _ *river.Job[PruneArgs]) error {
	r, err := w.h.PruneRevisions(ctx)
	if err != nil {
		return err // relancée par la file, sinon à la prochaine échéance
	}
	if r.Revisions > 0 || r.Blobs > 0 {
		w.h.cfg.Logf("historique élagué : %d révisions, %d binaires", r.Revisions, r.Blobs)
	}
	return nil
}

// Valeurs par défaut de l'élagage (Config.RevisionsKeep, Config.RevisionsMaxAge).
const (
	defaultRevisionsKeep   = 30
	defaultRevisionsMaxAge = 30 * 24 * time.Hour
	pruneEvery             = 6 * time.Hour
)

// PruneRevisions élague l'historique de tous les espaces : les Config.RevisionsKeep dernières
// révisions de chaque document restent toujours, les plus anciennes partent après
// Config.RevisionsMaxAge ; les binaires orphelins sont supprimés du stockage objet.
func (h *Host) PruneRevisions(ctx context.Context) (pgstore.PruneResult, error) {
	keep, age := h.cfg.RevisionsKeep, h.cfg.RevisionsMaxAge
	if keep <= 0 {
		keep = defaultRevisionsKeep
	}
	if age <= 0 {
		age = defaultRevisionsMaxAge
	}
	return pgstore.PruneRevisions(ctx, h.cfg.Pool, h.cfg.Blobs, keep, age)
}

// MigrateJobs crée ou met à jour les tables de la file de tâches (River).
func MigrateJobs(ctx context.Context, cfg Config) error {
	m, err := rivermigrate.New(riverpgxv5.New(cfg.Pool), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// StartJobs branche la file de tâches : workers > 0 exécute aussi des publications
// (autant en parallèle), 0 ne fait que les demander. Arrêt avec ctx.
func (h *Host) StartJobs(ctx context.Context, workers int) error {
	ws := river.NewWorkers()
	river.AddWorker(ws, &publishWorker{h: h})
	river.AddWorker(ws, &pruneWorker{h: h})
	conf := &river.Config{Workers: ws, Logger: nil}
	if workers > 0 {
		conf.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: workers}}
		conf.PeriodicJobs = []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(pruneEvery),
			func() (river.JobArgs, *river.InsertOpts) { return PruneArgs{}, nil }, &river.PeriodicJobOpts{ID: "revisions_prune"})}
	}
	c, err := river.NewClient(riverpgxv5.New(h.cfg.Pool), conf)
	if err != nil {
		return err
	}
	h.jobs = c
	if workers > 0 {
		if err := c.Start(ctx); err != nil {
			return err
		}
		// arrêt : Close (une publication en cours a 10 s pour finir, sinon elle sera reprise… ou refaite)
		h.stopJobs = func() {
			sh, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = c.Stop(sh)
		}
	}
	return nil
}

// sitesBase : adresse publique des sites (TOPO_HOST_SITES_URL, sinon celle du service).
func (h *Host) sitesBase() string {
	if h.sites != nil {
		return h.sites.Scheme + "://" + h.sites.Host
	}
	return h.origin("")
}

// siteURL : adresse du site d'un topo.
func (h *Host) siteURL(wsSlug, topo string) string {
	return h.sitesBase() + "/" + wsSlug + "/" + topo + "/"
}

// ---- editor.Publisher ----

type publisher struct{ h *Host }

func (p publisher) Status(ctx context.Context, r *http.Request, topo string) (editor.HostedPublication, error) {
	v, ok := viewerOf(r)
	if !ok {
		return editor.HostedPublication{}, i18n.New("session absente")
	}
	return p.h.publication(ctx, v.ws, topo)
}

func (h *Host) publication(ctx context.Context, sp *space, topo string) (editor.HostedPublication, error) {
	st := editor.HostedPublication{URL: h.siteURL(sp.slug, topo)}
	var started time.Time
	var finished, published *time.Time
	err := h.cfg.Pool.QueryRow(ctx, `SELECT state, step, pdf, started_at, finished_at, error, files, bytes, published_at
		FROM publications WHERE workspace_id = $1 AND topo = $2`, sp.id, topo).
		Scan(&st.State, &st.Step, &st.PDF, &started, &finished, &st.Error, &st.Files, &st.Bytes, &published)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if err == nil {
		st.Started, st.Finished, st.Published = &started, finished, published
	}
	rows, err := h.cfg.Pool.Query(ctx, `SELECT domain FROM domains WHERE workspace_id = $1 AND topo = $2 ORDER BY domain`, sp.id, topo)
	if err != nil {
		return st, err
	}
	st.Domains, err = pgx.CollectRows(rows, pgx.RowTo[string])
	return st, err
}

func (p publisher) Publish(ctx context.Context, r *http.Request, topo string, pdf bool) error {
	v, ok := viewerOf(r)
	if !ok {
		return i18n.New("session absente")
	}
	h := p.h
	if h.jobs == nil {
		return i18n.New("file de tâches indisponible")
	}
	return pgx.BeginFunc(ctx, h.cfg.Pool, func(tx pgx.Tx) error {
		res, err := h.jobs.InsertTx(ctx, tx, PublishArgs{WS: v.ws.id, Topo: topo, PDF: pdf}, &river.InsertOpts{
			MaxAttempts: 1,
			UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
				rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
				rivertype.JobStateRetryable, rivertype.JobStateScheduled}},
		})
		if err != nil {
			return err
		}
		if res.UniqueSkippedAsDuplicate {
			return editor.ErrPublishBusy
		}
		_, err = tx.Exec(ctx, `INSERT INTO publications (workspace_id, topo, state, pdf, requested_by, started_at)
			VALUES ($1, $2, 'queued', $3, $4, now())
			ON CONFLICT (workspace_id, topo) DO UPDATE SET state = 'queued', step = '', pdf = $3, requested_by = $4,
			  started_at = now(), finished_at = NULL, error = ''`, v.ws.id, topo, pdf, v.user.ID)
		if err == nil {
			h.auth.Audit(ctx, v.ws.id, v.user.ID, "publish", topo)
		}
		return err
	})
}

// ---- le worker ----

func (h *Host) setStep(ctx context.Context, a PublishArgs, state, step string) {
	_, _ = h.cfg.Pool.Exec(ctx, `UPDATE publications SET state = $3, step = $4 WHERE workspace_id = $1 AND topo = $2`, a.WS, a.Topo, state, step)
}

// runPublish : une publication (appelée par le worker).
func (h *Host) runPublish(ctx context.Context, a PublishArgs) (err error) {
	defer func() {
		if err != nil {
			_, _ = h.cfg.Pool.Exec(context.WithoutCancel(ctx), `UPDATE publications SET state = 'error', step = '', error = $3, finished_at = now()
				WHERE workspace_id = $1 AND topo = $2`, a.WS, a.Topo, err.Error())
		}
	}()
	defer func() { // un rendu qui panique échoue la publication, il ne fait pas tomber le service
		if r := recover(); r != nil {
			h.cfg.Logf("panique dans la publication de %s/%s : %v\n%s", a.WS, a.Topo, r, debug.Stack())
			err = fmt.Errorf("panique pendant la construction : %v", r)
		}
	}()
	h.setStep(ctx, a, "running", "Copie de l'espace")
	var slug string
	if err := h.cfg.Pool.QueryRow(ctx, `SELECT slug FROM workspaces WHERE id = $1`, a.WS).Scan(&slug); err != nil {
		return i18n.Errorf("espace %s : %w", a.WS, err)
	}
	st, err := pgstore.Open(ctx, h.cfg.Pool, slug, h.cfg.Blobs)
	if err != nil {
		return err
	}
	// copie propre au worker (jamais celle qu'un éditeur de cette instance écrit)
	m, err := mirror.New(st, filepath.Join(h.cfg.CacheDir, "build", slug))
	if err != nil {
		return err
	}
	if _, err := m.Sync(ctx); err != nil {
		return i18n.Errorf("copie de l'espace : %w", err)
	}
	ws, err := model.OpenWorkspace(m.Dir)
	if err != nil {
		return err
	}
	ts := ws.Library.Topo(a.Topo)
	if ws.Standalone && len(ws.Library.Topos) == 1 {
		ts = ws.Library.Topos[0] // espace autonome : son unique topo (la clé de l'éditeur vient du dossier)
	}
	if ts == nil {
		return i18n.Errorf("topo %q introuvable", a.Topo)
	}
	tmp := filepath.Join(h.cfg.CacheDir, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	out, cleanup, err := editor.BuildSite(ctx, editor.BuildOptions{Dir: ts.Dir, PDF: a.PDF, Cache: h.images, TmpDir: tmp,
		TypstTimeout: 15 * time.Minute, EmbeddedThemeOnly: true, Step: func(s string) { h.setStep(ctx, a, "running", s) }})
	if err != nil {
		return err
	}
	defer cleanup()
	h.setStep(ctx, a, "running", "Mise en ligne")
	type file struct {
		path, key, ct string
		size          int64
	}
	var files []file
	var total int64
	root, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		ct := mime.TypeByExtension(path.Ext(p))
		if ct == "" {
			ct = "application/octet-stream"
		}
		f := file{path: p, key: "site/" + hex.EncodeToString(sum[:]), ct: ct, size: int64(len(data))}
		if err := h.cfg.Blobs.Put(ctx, f.key, data, ct); err != nil {
			return err
		}
		files = append(files, f)
		total += f.size
		return nil
	})
	if err != nil {
		return err
	}
	// la nouvelle version remplace l'ancienne d'un coup (aucun visiteur ne voit un mélange)
	return pgx.BeginFunc(ctx, h.cfg.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM published_files WHERE workspace_id = $1 AND topo = $2`, a.WS, a.Topo); err != nil {
			return err
		}
		rows := make([][]any, len(files))
		for i, f := range files {
			rows[i] = []any{a.WS, a.Topo, f.path, f.key, f.ct, f.size}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"published_files"}, []string{"workspace_id", "topo", "path", "blob_key", "content_type", "size"},
			pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE publications SET state = 'done', step = '', error = '', finished_at = now(), published_at = now(),
			files = $3, bytes = $4 WHERE workspace_id = $1 AND topo = $2`, a.WS, a.Topo, len(files), total)
		return err
	})
}

// ---- service des sites publiés ----

// serveSite sert le fichier rel du site publié de (wsSlug, topo).
// Le site garde sa propre politique de sécurité (balise meta : scripts du site seulement,
// aucun script en ligne) ; il n'est construit qu'avec le thème intégré (EmbeddedThemeOnly).
func (h *Host) serveSite(w http.ResponseWriter, r *http.Request, wsSlug, topo, rel string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, i18n.R(r, "méthode non autorisée"), http.StatusMethodNotAllowed)
		return
	}
	if rel == "" || strings.HasSuffix(rel, "/") {
		rel += "index.html"
	}
	if strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") {
		http.NotFound(w, r)
		return
	}
	var key, ct string
	err := h.cfg.Pool.QueryRow(r.Context(), `SELECT f.blob_key, f.content_type FROM published_files f JOIN workspaces w ON w.id = f.workspace_id
		WHERE w.slug = $1 AND f.topo = $2 AND f.path = $3`, wsSlug, topo, rel).Scan(&key, &ct)
	if errors.Is(err, pgx.ErrNoRows) && path.Ext(rel) == "" {
		// dossier sans barre finale : rediriger (les liens relatifs du site en dépendent)
		var n int
		if h.cfg.Pool.QueryRow(r.Context(), `SELECT count(*) FROM published_files f JOIN workspaces w ON w.id = f.workspace_id
			WHERE w.slug = $1 AND f.topo = $2 AND f.path = $3`, wsSlug, topo, rel+"/index.html").Scan(&n) == nil && n > 0 {
			http.Redirect(w, r, localPath(r.URL.Path)+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : chemin local (localPath), même hôte
			return
		}
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	hd := w.Header()
	etag := `"` + strings.TrimPrefix(key, "site/") + `"`
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", "public, max-age=60")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	hd.Set("Content-Security-Policy", h.siteCSP(r))
	if h.sandboxed(r) {
		// document en bac à sable : origine opaque, ses polices sont des requêtes CORS
		// (« Origin: null ») ; un site publié est public, sans cookie : « * » ne livre rien.
		hd.Set("Access-Control-Allow-Origin", "*")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	f, _, err := h.cfg.Blobs.Open(r.Context(), key)
	if err != nil {
		http.Error(w, i18n.R(r, "fichier indisponible"), http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = f.Close() }()
	hd.Set("Content-Type", ct)
	http.ServeContent(w, r, "", time.Time{}, f)
}

// sandboxed : le site est servi sur l'hôte de base (pas d'hôte des sites) : même origine que
// les comptes. Il y tourne en bac à sable (origine opaque) : ses scripts ne lisent ni
// n'envoient rien au nom du compte connecté. Hors ligne (service worker) indisponible alors.
func (h *Host) sandboxed(r *http.Request) bool { return r.Host == h.base.Host }

// siteCSP : en-tête Content-Security-Policy d'un fichier de site publié.
func (h *Host) siteCSP(r *http.Request) string {
	if h.sandboxed(r) {
		return "frame-ancestors 'none'; sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads"
	}
	return "frame-ancestors 'none'"
}

// localPath : chemin de redirection resté sur le même hôte (jamais « //autre-hôte »).
func localPath(p string) string { return "/" + strings.TrimLeft(p, "/") }

// sitePath : /<espace>/<topo>/<reste> → ses morceaux (ok faux sinon).
func sitePath(p string) (ws, topo, rel string, ok bool) {
	parts := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	if len(parts) == 3 {
		rel = parts[2]
	}
	return parts[0], parts[1], rel, true
}

// servePublishedPath : /<espace>/<topo>/… sur l'hôte des sites (ou de base).
func (h *Host) servePublishedPath(w http.ResponseWriter, r *http.Request) {
	ws, topo, rel, ok := sitePath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if rel == "" && !strings.HasSuffix(r.URL.Path, "/") {
		http.Redirect(w, r, localPath(r.URL.Path)+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : chemin local (localPath), même hôte
		return
	}
	h.serveSite(w, r, ws, topo, rel)
}

// domainSite : le topo publié sur un domaine propre (ok faux : domaine inconnu).
func (h *Host) domainSite(ctx context.Context, host string) (ws, topo string, ok bool) {
	d := strings.ToLower(host)
	if i := strings.LastIndexByte(d, ':'); i >= 0 && !strings.Contains(d[i:], "]") {
		d = d[:i]
	}
	err := h.cfg.Pool.QueryRow(ctx, `SELECT w.slug, d.topo FROM domains d JOIN workspaces w ON w.id = d.workspace_id WHERE d.domain = $1`, d).Scan(&ws, &topo)
	return ws, topo, err == nil
}

// tlsAllowed : Caddy (« on-demand TLS ») demande s'il peut obtenir un certificat pour
// domain : la base, l'hôte des sites, les hôtes des espaces et les domaines propres.
func (h *Host) tlsAllowed(ctx context.Context, domain string) bool {
	d := strings.ToLower(domain)
	if d == h.base.Hostname() || (h.sites != nil && d == h.sites.Hostname()) {
		return true
	}
	if sub, ok := strings.CutSuffix(d, "."+h.base.Hostname()); ok && sub != "" && !strings.Contains(sub, ".") {
		slug, _ := strings.CutSuffix(sub, "--pages")
		var n int
		return h.cfg.Pool.QueryRow(ctx, `SELECT count(*) FROM workspaces WHERE slug = $1`, slug).Scan(&n) == nil && n > 0
	}
	_, _, ok := h.domainSite(ctx, d)
	return ok
}

// tlsAsk : Caddy, avant de demander un certificat (on_demand_tls ask) : 200 = autorisé.
func (h *Host) tlsAsk(w http.ResponseWriter, r *http.Request) {
	if h.tlsAllowed(r.Context(), r.URL.Query().Get("domain")) {
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Error(w, i18n.R(r, "domaine inconnu"), http.StatusNotFound)
}

// ---- domaines propres (ligne de commande) ----

// AddDomain associe un domaine propre au site d'un topo.
func (h *Host) AddDomain(ctx context.Context, domain, wsSlug, topo string) error {
	id, _, err := h.auth.WorkspaceID(ctx, wsSlug)
	if err != nil {
		return i18n.Errorf("espace %q : %w", wsSlug, err)
	}
	_, err = h.cfg.Pool.Exec(ctx, `INSERT INTO domains (domain, workspace_id, topo) VALUES ($1, $2, $3)`, strings.ToLower(domain), id, topo)
	return err
}

// RemoveDomain retire un domaine propre.
func (h *Host) RemoveDomain(ctx context.Context, domain string) error {
	ct, err := h.cfg.Pool.Exec(ctx, `DELETE FROM domains WHERE domain = $1`, strings.ToLower(domain))
	if err == nil && ct.RowsAffected() == 0 {
		return i18n.New("domaine inconnu")
	}
	return err
}

var _ editor.Publisher = publisher{}
