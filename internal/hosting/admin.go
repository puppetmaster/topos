package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Administration du service (docs/hebergement.md § 11, étape 6) : page /admin réservée
// aux administrateurs du service (espaces, quotas, comptes), /sante pour la
// surveillance, /metrics (format texte de Prometheus, jeton TOPO_HOST_METRICS_TOKEN).

// SpaceRow : un espace vu par l'administrateur du service.
type SpaceRow struct {
	Slug, Name      string
	Members         int
	Used, Quota     int64
	PubState        string
	PubFinished     *time.Time
	UsedPct         int
	QuotaMo         int64
	URL, MembersURL string
}

func (h *Host) spaces(ctx context.Context) ([]SpaceRow, error) {
	rows, err := h.cfg.Pool.Query(ctx, `SELECT w.slug, w.name,
		(SELECT count(DISTINCT user_id) FROM memberships m WHERE m.workspace_id = w.id),
		coalesce((SELECT sum(size) FROM documents d WHERE d.workspace_id = w.id), 0), w.quota_bytes,
		coalesce((SELECT p.state FROM publications p WHERE p.workspace_id = w.id ORDER BY p.started_at DESC LIMIT 1), ''),
		(SELECT max(p.published_at) FROM publications p WHERE p.workspace_id = w.id)
		FROM workspaces w ORDER BY w.name`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SpaceRow, error) {
		var x SpaceRow
		return x, r.Scan(&x.Slug, &x.Name, &x.Members, &x.Used, &x.Quota, &x.PubState, &x.PubFinished)
	})
	for i := range out {
		x := &out[i]
		if x.Quota > 0 {
			x.UsedPct = int(x.Used * 100 / x.Quota)
		}
		x.QuotaMo = x.Quota >> 20
		x.URL, x.MembersURL = h.origin(x.Slug)+"/edit", h.origin(x.Slug)+"/_membres"
	}
	return out, err
}

// admin : /admin et ses formulaires (administrateur du service seulement).
func (h *Host) admin(w http.ResponseWriter, r *http.Request) {
	u, err := h.user(r)
	if err != nil {
		http.Redirect(w, r, h.origin("")+"/connexion?suite="+h.origin("")+"/admin", http.StatusSeeOther)
		return
	}
	if !u.ServiceAdmin {
		h.page(w, r, http.StatusForbidden, i18n.K("Accès refusé"), tplMessage, map[string]any{"Text": i18n.K("Réservé aux administrateurs du service."), "Back": h.origin("") + "/"})
		return
	}
	data := map[string]any{"User": u}
	if r.Method == http.MethodPost {
		ctx := r.Context()
		switch r.URL.Path {
		case "/admin/espace":
			h.adminCreate(ctx, u, r, data)
		case "/admin/quota":
			mo, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("quota")), 10, 64)
			if err != nil || mo < 1 || mo > 1<<20 {
				data["Error"] = i18n.New("quota invalide (en Mo, de 1 à 1048576)")
				break
			}
			if err := pgstore.SetQuota(ctx, h.cfg.Pool, r.PostFormValue("slug"), mo<<20); err != nil {
				data["Error"] = h.userError("quota", err)
				break
			}
			h.auth.Audit(ctx, "", u.ID, "quota", r.PostFormValue("slug")+" "+strconv.FormatInt(mo, 10)+" Mo")
			data["Info"] = i18n.Errorf("Quota de « %s » : %d Mo.", r.PostFormValue("slug"), mo)
		case "/admin/compte":
			id, off := r.PostFormValue("user"), r.PostFormValue("disable") == "1"
			if id == u.ID {
				data["Error"] = i18n.New("vous ne pouvez pas désactiver votre propre compte")
				break
			}
			if err := h.auth.SetDisabled(ctx, id, off, u.ID); err != nil {
				data["Error"] = h.userError("compte", err)
				break
			}
			data["Info"] = map[bool]error{true: i18n.New("Compte désactivé (ses sessions sont fermées)."), false: i18n.New("Compte réactivé.")}[off]
		default:
			http.NotFound(w, r)
			return
		}
	} else if r.URL.Path != "/admin" {
		http.NotFound(w, r)
		return
	}
	sp, err := h.spaces(r.Context())
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	us, err := h.auth.Users(r.Context())
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	data["Spaces"], data["Users"] = sp, us
	code := 200
	if data["Error"] != nil {
		code = http.StatusBadRequest
	}
	h.page(w, r, code, i18n.K("Administration"), tplAdmin, data)
}

// adminCreate : nouvel espace et son premier propriétaire (compte existant : rôle
// donné tout de suite ; sinon invitation, envoyée ou affichée).
func (h *Host) adminCreate(ctx context.Context, u auth.User, r *http.Request, data map[string]any) {
	slug, name := strings.TrimSpace(r.PostFormValue("slug")), strings.TrimSpace(r.PostFormValue("name"))
	email, err := auth.NormEmail(r.PostFormValue("owner"))
	if err != nil {
		data["Error"] = h.userError("nouvel espace", err)
		return
	}
	if name == "" {
		data["Error"] = i18n.New("nom de l'espace manquant")
		return
	}
	// dépôt de données à importer (facultatif) : copié avant de créer l'espace (une adresse
	// refusée ou un dépôt qui n'est pas un topo ne laisse rien derrière)
	var src string
	if repo := strings.TrimSpace(r.PostFormValue("repo")); repo != "" {
		tmp, err := os.MkdirTemp(h.cfg.CacheDir, "import-")
		if err != nil {
			data["Error"] = i18n.Errorf("import : %w", h.userError("import", err))
			return
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		src, err = editor.Clone(cctx, editor.CloneOptions{Repo: repo, Dest: filepath.Join(tmp, "depot"), Server: true, Token: strings.TrimSpace(r.PostFormValue("repo_token"))})
		cancel()
		if err != nil {
			data["Error"] = i18n.Errorf("import du dépôt : %w", err)
			return
		}
	}
	if err := pgstore.CreateWorkspace(ctx, h.cfg.Pool, slug, name); err != nil {
		if errors.Is(err, store.ErrExists) {
			data["Error"] = i18n.Errorf("un espace « %s » existe déjà", slug)
		} else {
			data["Error"] = i18n.New("nom d'espace invalide (minuscules, chiffres, tirets ; pas de « -- » ni de nom réservé)")
		}
		return
	}
	// un espace vide doit contenir un topo pour que l'éditeur s'ouvre : squelette d'un topo
	// autonome, ou le contenu du dépôt importé
	st, err := pgstore.Open(ctx, h.cfg.Pool, slug, h.cfg.Blobs)
	switch {
	case err != nil:
	case src != "":
		var n int
		if n, err = mirror.Seed(ctx, st, src); err == nil {
			data["Imported"] = n
		}
	default:
		_, err = st.Write(ctx, "topo.yaml", []byte("title: "+yamlString(name)+"\n"), store.Absent)
	}
	if err != nil {
		data["Error"] = i18n.Errorf("espace créé, mais pas son topo : %w", h.userError("nouvel espace", err))
		return
	}
	wsID, _, _ := h.auth.WorkspaceID(ctx, slug)
	h.auth.Audit(ctx, wsID, u.ID, "create-workspace", slug)
	// Toujours une invitation, même si un compte existe pour cette adresse : sans SMTP,
	// ce compte a pu être créé par quelqu'un d'autre (lien d'invitation affiché à
	// l'invitant) ; l'invitation n'est acceptée que par une session de ce compte, avec
	// le lien transmis au vrai titulaire.
	owner := auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}
	t, err := h.auth.Invite(ctx, wsID, email, owner, u.ID)
	if err != nil {
		data["Error"] = h.userError("invitation", err)
		return
	}
	link := h.origin("") + "/invitation?t=" + t
	lang := i18n.ReqLang(r)
	var info string
	if h.cfg.Mailer != nil {
		h.mail(email, i18n.T(lang, "Votre espace %s sur Croquis", name),
			i18n.T(lang, "Bonjour,\n\nL'espace « %s » vient d'être créé pour vous sur Croquis.\n\nPour en devenir propriétaire (lien valable 7 jours) :\n%s\n", name, link))
		info = i18n.T(lang, "Espace « %s » créé ; invitation envoyée à %s.", name, email)
	} else {
		info = i18n.T(lang, "Espace « %s » créé. Transmettez ce lien à %s (valable 7 jours) : %s", name, email, link)
	}
	if n, ok := data["Imported"].(int); ok {
		info += " " + i18n.T(lang, "%d fichiers importés du dépôt.", n)
	}
	data["Info"] = info
}

// yamlString : chaîne YAML entre guillemets (échappement JSON, compatible YAML).
func yamlString(s string) string { return strconv.Quote(strings.Join(strings.Fields(s), " ")) }

// ---- santé et métriques ----

// health : /sante (200 si la base répond).
func (h *Host) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := h.cfg.Pool.Ping(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ok":false,"db":"injoignable"}`))
		return
	}
	_, _ = fmt.Fprintf(w, `{"ok":true,"version":%q}`, h.cfg.Version)
}

// metrics : /metrics, format texte de Prometheus, protégé par un jeton (absent : désactivé).
func (h *Host) metrics(w http.ResponseWriter, r *http.Request) {
	tok := h.cfg.MetricsToken
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if tok == "" || subtle.ConstantTimeCompare([]byte(got), []byte(tok)) != 1 {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	var b strings.Builder
	gauge := func(name, help string, v any, labels ...string) {
		if !strings.Contains(b.String(), "# HELP "+name+" ") {
			fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		}
		l := ""
		if len(labels) == 2 {
			l = `{` + labels[0] + `="` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(labels[1]) + `"}`
		}
		fmt.Fprintf(&b, "%s%s %v\n", name, l, v)
	}
	var n int64
	if h.cfg.Pool.QueryRow(ctx, `SELECT count(*) FROM workspaces`).Scan(&n) == nil {
		gauge("topo_workspaces", "Espaces.", n)
	}
	if h.cfg.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE disabled_at IS NULL`).Scan(&n) == nil {
		gauge("topo_users", "Comptes actifs.", n)
	}
	if h.cfg.Pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE expires_at > now()`).Scan(&n) == nil {
		gauge("topo_sessions", "Sessions ouvertes.", n)
	}
	if h.cfg.Pool.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM documents`).Scan(&n) == nil {
		gauge("topo_documents_bytes", "Taille des documents de tous les espaces.", n)
	}
	if rows, err := h.cfg.Pool.Query(ctx, `SELECT state, count(*) FROM publications GROUP BY state`); err == nil {
		m := map[string]int64{}
		for rows.Next() {
			var s string
			var c int64
			if rows.Scan(&s, &c) == nil {
				m[s] = c
			}
		}
		rows.Close()
		for _, s := range []string{"queued", "running", "done", "error"} {
			gauge("topo_publications", "Dernière publication de chaque topo, par état.", m[s], "state", s)
		}
	}
	if rows, err := h.cfg.Pool.Query(ctx, `SELECT state::text, count(*) FROM river_job WHERE kind = 'topo_publish' GROUP BY state`); err == nil {
		var states []string
		m := map[string]int64{}
		for rows.Next() {
			var s string
			var c int64
			if rows.Scan(&s, &c) == nil {
				m[s] = c
				states = append(states, s)
			}
		}
		rows.Close()
		sort.Strings(states)
		for _, s := range states {
			gauge("topo_jobs", "Tâches de publication dans la file, par état.", m[s], "state", s)
		}
	}
	h.mu.Lock()
	open := len(h.wss)
	h.mu.Unlock()
	gauge("topo_open_workspaces", "Espaces ouverts sur cette instance.", open)
	gauge("go_goroutines", "Goroutines de cette instance.", runtime.NumGoroutine())
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}
