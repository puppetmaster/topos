// Commande croquis-host : topo en service hébergé (docs/hebergement.md). Les topos sont
// rangés dans PostgreSQL (et les photos dans un stockage objet S3) ; chaque instance
// édite une copie locale (miroir) synchronisée. Étape 2 : un seul utilisateur, accès
// par jeton comme `croquis serve` ; comptes et rôles viendront ensuite.
//
// Ce binaire est distinct de topo, qui reste 100 % autonome et n'embarque rien d'ici.
package main

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/hosting"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/blob/s3blob"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

var version = "dev"

var usage = i18n.K(`croquis-host — topo en service hébergé (PostgreSQL + S3)

Usage :
  croquis-host migrate-db                      crée ou met à jour le schéma de la base
  croquis-host create <espace> <nom>           crée un espace vide (minuscules, chiffres, tirets)
  croquis-host import <espace> <dossier>       importe un topo ou une bibliothèque dans un espace (créé au besoin)
  croquis-host export <espace> <dossier>       écrit l'espace dans un dossier neuf (que croquis serve ouvre tel quel)
  croquis-host serve [--addr a] [--cache d] [--workers n] [--typst-max n]
                                            le service : comptes sur TOPO_HOST_URL, chaque espace sur son
                                            sous-domaine, sites publiés ; n publications en parallèle (défaut 1)
  croquis-host worker [--cache d] [--workers n] [--typst-max n]
                                            constructions et publications seulement (autre machine possible)
  croquis-host domain add <domaine> <espace> <topo> | domain remove <domaine>
                                            domaine propre d'un site publié (TLS : Caddy, on_demand_tls)
  croquis-host user add <adresse> <nom> [--admin]
                                            crée un compte (--admin : administrateur du service) et affiche
                                            le lien pour choisir son mot de passe
  croquis-host user reset <adresse>            nouveau lien de mot de passe
  croquis-host user password <adresse>         fixe le mot de passe, lu sur l'entrée standard
  croquis-host member add <espace> <adresse> <rôle> [--topo t | --site s]
                                            donne un rôle (owner, admin, editor, viewer) à un compte existant,
                                            sans acceptation : vérifiez que le compte est bien à cette personne
                                            (sinon : invite)
  croquis-host invite <espace> <adresse> <rôle> [--topo t | --site s]
                                            invitation (lien à usage unique, 7 jours)
  croquis-host backup <dossier>                copie de chaque espace en dossier (<dossier>/<espace>/, ouvrable par
                                            croquis serve) ; la base entière se sauvegarde avec pg_dump
  croquis-host version

Configuration (variables d'environnement) :
  TOPO_HOST_DB          base PostgreSQL (postgres://utilisateur:motdepasse@hôte:5432/base) — obligatoire
  TOPO_HOST_S3          stockage objet des photos (http(s)://hôte:port) ; absent : photos en base
  TOPO_HOST_S3_BUCKET   seau (défaut : topo)
  TOPO_HOST_S3_KEY, TOPO_HOST_S3_SECRET   identifiants S3 (vides : anonyme)
  TOPO_HOST_URL         adresse publique du service (https://topos.example) : les espaces sont ses
                        sous-domaines (https://club.topos.example, aperçu : club--pages.topos.example)
                        défaut : http://topos.localhost:8080 (essai local)
  TOPO_HOST_SITES_URL   adresse des sites publiés (https://sites.topos.example) ; absente : les sites sont
                        servis sur TOPO_HOST_URL/<espace>/<topo>/, dans un bac à sable (sans mode hors ligne)
  TOPO_HOST_METRICS_TOKEN  jeton de /metrics (Authorization: Bearer …) ; absent : métriques désactivées
  TOPO_HOST_SMTP        envoi d'e-mails (smtp://utilisateur:motdepasse@hôte:587 ou smtps://…:465) ;
                        absent : les liens d'invitation s'affichent pour être transmis à la main
  TOPO_HOST_MAIL_FROM   expéditeur (« Topo <topo@exemple.org> »)
  TOPO_TYPST_MAX        typst simultanés pour tout le processus, tous espaces confondus (défaut : nombre de
                        processeurs ; aussi --typst-max de serve et worker)
`)

func main() {
	render.Version = version
	i18n.SetLang(i18n.FromEnv())
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, i18n.S("croquis-host :"), i18n.Localize(err, i18n.Lang()))
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(i18n.S(usage))
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "version":
		fmt.Println("croquis-host", version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(i18n.S(usage))
		return nil
	}
	pool, err := connect(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	switch args[0] {
	case "migrate-db":
		if err := pgstore.Migrate(ctx, pool); err != nil {
			return err
		}
		if err := hosting.MigrateJobs(ctx, hosting.Config{Pool: pool}); err != nil {
			return i18n.Errorf("file de tâches : %w", err)
		}
		if _, err := pgstore.Reindex(ctx, pool); err != nil {
			return i18n.Errorf("résumés des documents : %w", err)
		}
		fmt.Println(i18n.S("schéma à jour"))
		return nil
	case "create":
		if len(args) != 3 {
			return i18n.New("usage : croquis-host create <espace> <nom>")
		}
		return pgstore.CreateWorkspace(ctx, pool, args[1], args[2])
	case "import":
		if len(args) != 3 {
			return i18n.New("usage : croquis-host import <espace> <dossier>")
		}
		return cmdImport(ctx, pool, args[1], args[2])
	case "export":
		if len(args) != 3 {
			return i18n.New("usage : croquis-host export <espace> <dossier>")
		}
		return cmdExport(ctx, pool, args[1], args[2])
	case "serve":
		return cmdServe(ctx, pool, args[1:], true)
	case "worker":
		return cmdServe(ctx, pool, args[1:], false)
	case "domain":
		return cmdDomain(ctx, pool, args[1:])
	case "backup":
		if len(args) != 2 {
			return i18n.New("usage : croquis-host backup <dossier>")
		}
		return cmdBackup(ctx, pool, args[1])
	case "user":
		return cmdUser(ctx, pool, args[1:])
	case "member", "invite":
		return cmdMember(ctx, pool, args[0], args[1:])
	}
	return i18n.Errorf("commande inconnue %q\n\n%s", args[0], usage)
}

func connect(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("TOPO_HOST_DB")
	if dsn == "" {
		return nil, i18n.New("TOPO_HOST_DB absent (adresse de la base PostgreSQL)")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, i18n.Errorf("base PostgreSQL : %w", err)
	}
	return pool, nil
}

func blobs(ctx context.Context) (blob.Store, error) {
	ep := os.Getenv("TOPO_HOST_S3")
	if ep == "" {
		return nil, nil // photos en base
	}
	bucket := os.Getenv("TOPO_HOST_S3_BUCKET")
	if bucket == "" {
		bucket = "topo"
	}
	return s3blob.New(ctx, s3blob.Config{Endpoint: ep, Bucket: bucket, AccessKey: os.Getenv("TOPO_HOST_S3_KEY"), SecretKey: os.Getenv("TOPO_HOST_S3_SECRET")})
}

func open(ctx context.Context, pool *pgxpool.Pool, slug string) (*pgstore.Store, error) {
	bs, err := blobs(ctx)
	if err != nil {
		return nil, err
	}
	return pgstore.Open(ctx, pool, slug, bs)
}

func cmdImport(ctx context.Context, pool *pgxpool.Pool, slug, dir string) error {
	if _, _, err := model.Classify(dir); err != nil {
		return err
	}
	ws, err := model.OpenWorkspace(dir)
	if err != nil {
		return fmt.Errorf("%s : %w", dir, err)
	}
	// nom de l'espace : celui de la bibliothèque, ou le titre du topo autonome
	name := ws.Library.Name
	if ws.Standalone && len(ws.Library.Topos) == 1 && ws.Library.Topos[0].Title != "" {
		name = ws.Library.Topos[0].Title
	}
	if name == "" {
		name = filepath.Base(dir)
	}
	if err := pgstore.CreateWorkspace(ctx, pool, slug, name); err != nil && !errors.Is(err, store.ErrExists) {
		return err
	}
	st, err := open(ctx, pool, slug)
	if err != nil {
		return err
	}
	n, err := mirror.Seed(ctx, st, dir)
	if err != nil {
		return err
	}
	fmt.Print(i18n.S("%d fichiers importés dans l'espace %s\n", n, slug))
	return nil
}

func cmdExport(ctx context.Context, pool *pgxpool.Pool, slug, dir string) error {
	if es, err := os.ReadDir(dir); err == nil && len(es) > 0 {
		return i18n.Errorf("%s n'est pas vide : rien n'est écrasé", dir)
	}
	st, err := open(ctx, pool, slug)
	if err != nil {
		return err
	}
	m, err := mirror.New(st, dir)
	if err != nil {
		return err
	}
	n, err := m.Sync(ctx)
	if err != nil {
		return err
	}
	fmt.Print(i18n.S("%d fichiers écrits dans %s\n", n, dir))
	return nil
}

// cmdServe : le service (web = vrai) ou un worker seul (constructions et publications).
func cmdServe(ctx context.Context, pool *pgxpool.Pool, args []string, web bool) error {
	name := map[bool]string{true: "serve", false: "worker"}[web]
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "adresse d'écoute (derrière un frontal TLS : Caddy…)")
	cache := fs.String("cache", "", "dossier des miroirs (défaut : cache utilisateur/croquis-host)")
	defWorkers := 1
	if !web {
		defWorkers = 2
	}
	workers := fs.Int("workers", defWorkers, "publications construites en parallèle par cette instance (0 : aucune)")
	typstMax := fs.Int("typst-max", 0, "typst simultanés pour tout le processus, tous espaces confondus (défaut : TOPO_TYPST_MAX ou le nombre de processeurs)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *typstMax < 0 {
		return i18n.Errorf("--typst-max doit être positif")
	}
	pdf.SetTypstMax(*typstMax)
	if fs.NArg() > 0 || *workers < 0 || (!web && *workers == 0) {
		return i18n.Errorf("usage : croquis-host %s [--addr a] [--cache d] [--workers n] [--typst-max n]", name)
	}
	if *cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		*cache = filepath.Join(base, "croquis-host")
	}
	bs, err := blobs(ctx)
	if err != nil {
		return err
	}
	var mailer hosting.Mailer
	if u := os.Getenv("TOPO_HOST_SMTP"); u != "" {
		m, err := hosting.NewSMTP(u, os.Getenv("TOPO_HOST_MAIL_FROM"))
		if err != nil {
			return err
		}
		mailer = m
	}
	logf := func(f string, a ...any) { fmt.Println(strings.TrimRight(fmt.Sprintf(f, a...), "\n")) }
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, Blobs: bs, BaseURL: publicURL(), SitesURL: os.Getenv("TOPO_HOST_SITES_URL"),
		CacheDir: *cache, Mailer: mailer, Version: version, Logf: logf, MetricsToken: os.Getenv("TOPO_HOST_METRICS_TOKEN")})
	if err != nil {
		return err
	}
	defer h.Close()
	if err := h.StartJobs(ctx, *workers); err != nil {
		return i18n.Errorf("file de tâches (croquis-host migrate-db ?) : %w", err)
	}
	if !web {
		logf("croquis-host worker : %d publication(s) en parallèle (Ctrl+C pour arrêter)", *workers)
		<-ctx.Done()
		return nil
	}
	go h.Follow(ctx)
	srv := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	mail := "liens affichés (pas d'envoi d'e-mails)"
	if mailer != nil {
		mail = "e-mails par SMTP"
	}
	logf("croquis-host : %s (écoute %s) · chaque espace sur son sous-domaine · %s", publicURL(), *addr, mail)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(sh)
}

// publicURL : adresse publique du service (liens) ; défaut pour l'essai en local.
func publicURL() string {
	if u := strings.TrimRight(os.Getenv("TOPO_HOST_URL"), "/"); u != "" {
		return u
	}
	return "http://topos.localhost:8080" // essai local : les navigateurs résolvent *.localhost
}

func cmdUser(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	a := auth.New(pool)
	switch {
	case len(args) >= 3 && args[0] == "add":
		admin := len(args) == 4 && args[3] == "--admin"
		if len(args) > 4 || (len(args) == 4 && !admin) {
			return i18n.New("usage : croquis-host user add <adresse> <nom> [--admin]")
		}
		u, err := a.CreateUser(ctx, args[1], args[2], admin)
		if err != nil {
			return err
		}
		return printReset(ctx, a, u)
	case len(args) == 2 && args[0] == "password":
		// mot de passe lu sur l'entrée standard (première ligne) : jamais dans les arguments
		u, err := a.UserByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return i18n.New("mot de passe attendu sur l'entrée standard")
		}
		if err := a.SetPassword(ctx, u.ID, strings.TrimRight(line, "\r\n")); err != nil {
			return err
		}
		fmt.Print(i18n.S("mot de passe de %s changé\n", u.Email))
		return nil
	case len(args) == 2 && args[0] == "reset":
		u, err := a.UserByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		return printReset(ctx, a, u)
	}
	return i18n.New("usage : croquis-host user add <adresse> <nom> [--admin] | user reset <adresse> | user password <adresse> (mot de passe sur l'entrée standard)")
}

func printReset(ctx context.Context, a *auth.Service, u auth.User) error {
	t, err := a.ResetToken(ctx, u.ID)
	if err != nil {
		return err
	}
	fmt.Print(i18n.S("compte %s <%s> : choisir le mot de passe (valable %s) :\n%s/compte/mot-de-passe?t=%s\n", u.Name, u.Email, human(auth.ResetTTL), publicURL(), t))
	return nil
}

func cmdMember(ctx context.Context, pool *pgxpool.Pool, cmd string, args []string) error {
	use := i18n.Errorf("usage : croquis-host %s <espace> <adresse> <rôle> [--topo t | --site s]", map[string]string{"member": "member add", "invite": "invite"}[cmd])
	if cmd == "member" {
		if len(args) == 0 || args[0] != "add" { //nolint:gosec // G602
			return use
		}
		args = args[1:] //nolint:gosec // G602
	}
	if len(args) != 3 && len(args) != 5 {
		return use
	}
	g := auth.Grant{Role: auth.Role(args[2]), ScopeKind: auth.ScopeWorkspace}
	if len(args) == 5 {
		switch args[3] {
		case "--topo":
			g.ScopeKind = auth.ScopeTopo
		case "--site":
			g.ScopeKind = auth.ScopeSite
		default:
			return use
		}
		g.ScopeSlug = args[4]
	}
	a := auth.New(pool)
	wsID, _, err := a.WorkspaceID(ctx, args[0])
	if err != nil {
		return i18n.Errorf("espace %q : %w", args[0], err)
	}
	if cmd == "member" {
		u, err := a.UserByEmail(ctx, args[1])
		if err != nil {
			return i18n.Errorf("compte %q : %w (créez-le : croquis-host user add, ou invitez-le)", args[1], err)
		}
		if err := a.Grant(ctx, wsID, u.ID, g, ""); err != nil {
			return err
		}
		fmt.Print(i18n.S("%s : %s de %s\n", u.Email, g.Role.LabelIn(i18n.Lang()), args[0]))
		return nil
	}
	t, err := a.Invite(ctx, wsID, args[1], g, "")
	if err != nil {
		return err
	}
	fmt.Print(i18n.S("invitation de %s (%s, valable %s) :\n%s/invitation?t=%s\n", args[1], g.Role.LabelIn(i18n.Lang()), human(auth.InvitationTTL), publicURL(), t))
	return nil
}

// human : durée lisible (« 2 h », « 7 jours »).
func human(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%d jours", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d h", int(d.Hours()))
}

func cmdDomain(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	h, err := hosting.New(ctx, hosting.Config{Pool: pool, BaseURL: publicURL(), CacheDir: os.TempDir()})
	if err != nil {
		return err
	}
	defer h.Close()
	// G602 (gosec) : faux positifs, la longueur de args est vérifiée dans la même condition
	if len(args) == 4 && args[0] == "add" { //nolint:gosec // G602
		dom, ws, topo := args[1], args[2], args[3] //nolint:gosec // G602
		if err := h.AddDomain(ctx, dom, ws, topo); err != nil {
			return err
		}
		fmt.Print(i18n.S("%s sert le site de %s/%s (DNS : %s doit pointer vers ce service ; certificat obtenu à la première visite)\n", dom, ws, topo, dom))
		return nil
	}
	if len(args) == 2 && args[0] == "remove" { //nolint:gosec // G602
		return h.RemoveDomain(ctx, args[1]) //nolint:gosec // G602
	}
	return i18n.New("usage : croquis-host domain add <domaine> <espace> <topo> | domain remove <domaine>")
}

// cmdBackup : chaque espace écrit dans <dossier>/<espace>/ (dossier neuf ou vide).
func cmdBackup(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	if es, err := os.ReadDir(dir); err == nil && len(es) > 0 {
		return i18n.Errorf("%s n'est pas vide : rien n'est écrasé", dir)
	}
	rows, err := pool.Query(ctx, `SELECT slug FROM workspaces ORDER BY slug`)
	if err != nil {
		return err
	}
	slugs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	total, failed := 0, 0
	for _, slug := range slugs {
		n, err := backupOne(ctx, pool, slug, filepath.Join(dir, slug))
		if err != nil { // un espace abîmé n'empêche pas de sauver les autres
			fmt.Fprint(os.Stderr, i18n.S("%s : ÉCHEC : %v\n", slug, err))
			failed++
			continue
		}
		fmt.Print(i18n.S("%s : %d fichiers\n", slug, n))
		total += n
	}
	fmt.Print(i18n.S("%d espaces, %d fichiers dans %s\n", len(slugs)-failed, total, dir))
	if failed > 0 {
		return i18n.Errorf("%d espace(s) non sauvegardé(s)", failed)
	}
	return nil
}

func backupOne(ctx context.Context, pool *pgxpool.Pool, slug, dir string) (int, error) {
	st, err := open(ctx, pool, slug)
	if err != nil {
		return 0, err
	}
	m, err := mirror.New(st, dir)
	if err != nil {
		return 0, err
	}
	return m.Sync(ctx)
}
