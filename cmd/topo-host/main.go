// Commande topo-host : topo en service hébergé (docs/hebergement.md). Les topos sont
// rangés dans PostgreSQL (et les photos dans un stockage objet S3) ; chaque instance
// édite une copie locale (miroir) synchronisée. Étape 2 : un seul utilisateur, accès
// par jeton comme `topo serve` ; comptes et rôles viendront ensuite.
//
// Ce binaire est distinct de topo, qui reste 100 % autonome et n'embarque rien d'ici.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/blob/s3blob"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/mount"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

var version = "dev"

const usage = `topo-host — topo en service hébergé (PostgreSQL + S3)

Usage :
  topo-host migrate-db                      crée ou met à jour le schéma de la base
  topo-host create <espace> <nom>           crée un espace vide (minuscules, chiffres, tirets)
  topo-host import <espace> <dossier>       importe un topo ou une bibliothèque dans un espace (créé au besoin)
  topo-host export <espace> <dossier>       écrit l'espace dans un dossier neuf (que topo serve ouvre tel quel)
  topo-host serve <espace> [--addr a] [--cache d] [--allow-host h,…]
                                            éditeur sur l'espace (miroir local synchronisé)
  topo-host user add <adresse> <nom> [--admin]
                                            crée un compte (--admin : administrateur du service) et affiche
                                            le lien pour choisir son mot de passe
  topo-host user reset <adresse>            nouveau lien de mot de passe
  topo-host member add <espace> <adresse> <rôle> [--topo t | --site s]
                                            donne un rôle (owner, admin, editor, viewer) à un compte existant
  topo-host invite <espace> <adresse> <rôle> [--topo t | --site s]
                                            invitation (lien à usage unique, 7 jours)
  topo-host version

Configuration (variables d'environnement) :
  TOPO_HOST_DB          base PostgreSQL (postgres://utilisateur:motdepasse@hôte:5432/base) — obligatoire
  TOPO_HOST_S3          stockage objet des photos (http(s)://hôte:port) ; absent : photos en base
  TOPO_HOST_S3_BUCKET   seau (défaut : topo)
  TOPO_HOST_S3_KEY, TOPO_HOST_S3_SECRET   identifiants S3 (vides : anonyme)
  TOPO_HOST_URL         adresse publique du service (https://topos.example) : les espaces sont ses
                        sous-domaines (https://club.topos.example) ; sert aux liens d'invitation
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "topo-host :", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "version":
		fmt.Println("topo-host", version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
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
		fmt.Println("schéma à jour")
		return nil
	case "create":
		if len(args) != 3 {
			return errors.New("usage : topo-host create <espace> <nom>")
		}
		return pgstore.CreateWorkspace(ctx, pool, args[1], args[2])
	case "import":
		if len(args) != 3 {
			return errors.New("usage : topo-host import <espace> <dossier>")
		}
		return cmdImport(ctx, pool, args[1], args[2])
	case "export":
		if len(args) != 3 {
			return errors.New("usage : topo-host export <espace> <dossier>")
		}
		return cmdExport(ctx, pool, args[1], args[2])
	case "serve":
		return cmdServe(ctx, pool, args[1:])
	case "user":
		return cmdUser(ctx, pool, args[1:])
	case "member", "invite":
		return cmdMember(ctx, pool, args[0], args[1:])
	}
	return fmt.Errorf("commande inconnue %q\n\n%s", args[0], usage)
}

func connect(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("TOPO_HOST_DB")
	if dsn == "" {
		return nil, errors.New("TOPO_HOST_DB absent (adresse de la base PostgreSQL)")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("base PostgreSQL : %w", err)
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
	if _, err := model.OpenWorkspace(dir); err != nil {
		return fmt.Errorf("%s : %w", dir, err)
	}
	if err := pgstore.CreateWorkspace(ctx, pool, slug, filepath.Base(dir)); err != nil && !errors.Is(err, store.ErrExists) {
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
	fmt.Printf("%d fichiers importés dans l'espace %s\n", n, slug)
	return nil
}

func cmdExport(ctx context.Context, pool *pgxpool.Pool, slug, dir string) error {
	if es, err := os.ReadDir(dir); err == nil && len(es) > 0 {
		return fmt.Errorf("%s n'est pas vide : rien n'est écrasé", dir)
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
	fmt.Printf("%d fichiers écrits dans %s\n", n, dir)
	return nil
}

func cmdServe(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "adresse d'écoute")
	cache := fs.String("cache", "", "dossier des miroirs (défaut : cache utilisateur/topo-host)")
	allowHost := fs.String("allow-host", "", "noms d'hôte supplémentaires acceptés (séparés par des virgules)")
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage : topo-host serve <espace> [--addr a] [--cache d]")
	}
	slug := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		*cache = filepath.Join(base, "topo-host")
	}
	st, err := open(ctx, pool, slug)
	if err != nil {
		return err
	}
	m, err := mirror.New(st, filepath.Join(*cache, "workspaces", slug))
	if err != nil {
		return err
	}
	n, err := m.Sync(ctx)
	if err != nil {
		return fmt.Errorf("synchronisation du miroir : %w", err)
	}
	fmt.Printf("miroir %s : %d fichiers mis à jour\n", m.Dir, n)
	unmount, err := mount.Mount(m.Dir, m)
	if err != nil {
		return err
	}
	defer unmount()
	go follow(ctx, pool, st.ID(), m)

	var hosts []string
	for _, h := range strings.Split(*allowHost, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return editor.Serve(ctx, editor.Options{
		Dir: m.Dir, Addr: *addr, Version: "host-" + version, BuildQuiet: 5 * time.Second,
		AutoVersion: -1, // historique : les révisions en base, pas Git
		AllowedHosts: hosts, RequireToken: true,
		Logf: func(f string, a ...any) { fmt.Println(strings.TrimRight(fmt.Sprintf(f, a...), "\n")) },
		Ready: func(editorAddr, previewAddr, token string) {
			fix := strings.NewReplacer("0.0.0.0:", "localhost:", "[::]:", "localhost:").Replace
			fmt.Printf("topo-host : espace %s · éditeur http://%s%s?token=%s  ·  pages web http://%s/?token=%s\n",
				slug, fix(editorAddr), editor.EditPath(m.Dir), token, fix(previewAddr), token)
		},
	})
}

// follow : les écritures des autres instances (NOTIFY) remettent le miroir à jour,
// regroupées (une synchro au plus toutes les 200 ms) ; reconnexion après une coupure.
func follow(ctx context.Context, pool *pgxpool.Pool, ws string, m *mirror.Mirror) {
	var mu sync.Mutex
	var timer *time.Timer
	resync := func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			return
		}
		timer = time.AfterFunc(200*time.Millisecond, func() {
			mu.Lock()
			timer = nil
			mu.Unlock()
			if _, err := m.Sync(ctx); err != nil && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "topo-host : synchronisation :", err)
			}
		})
	}
	for ctx.Err() == nil {
		err := pgstore.Listen(ctx, pool, func(n pgstore.Notice) {
			if n.Workspace == ws {
				resync()
			}
		})
		if ctx.Err() != nil {
			return
		}
		fmt.Fprintln(os.Stderr, "topo-host : écoute des modifications interrompue, reprise :", err)
		resync() // ce qui a pu être manqué pendant la coupure
		time.Sleep(2 * time.Second)
	}
}

// publicURL : adresse publique du service (liens) ; défaut pour l'essai en local.
func publicURL() string {
	if u := strings.TrimRight(os.Getenv("TOPO_HOST_URL"), "/"); u != "" {
		return u
	}
	return "http://localhost:8080"
}

func cmdUser(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	a := auth.New(pool)
	switch {
	case len(args) >= 3 && args[0] == "add":
		admin := len(args) == 4 && args[3] == "--admin"
		if len(args) > 4 || (len(args) == 4 && !admin) {
			return errors.New("usage : topo-host user add <adresse> <nom> [--admin]")
		}
		u, err := a.CreateUser(ctx, args[1], args[2], admin)
		if err != nil {
			return err
		}
		return printReset(ctx, a, u)
	case len(args) == 2 && args[0] == "reset":
		u, err := a.UserByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		return printReset(ctx, a, u)
	}
	return errors.New("usage : topo-host user add <adresse> <nom> [--admin] | user reset <adresse>")
}

func printReset(ctx context.Context, a *auth.Service, u auth.User) error {
	t, err := a.ResetToken(ctx, u.ID)
	if err != nil {
		return err
	}
	fmt.Printf("compte %s <%s> : choisir le mot de passe (valable %s) :\n%s/compte/mot-de-passe?t=%s\n", u.Name, u.Email, human(auth.ResetTTL), publicURL(), t)
	return nil
}

func cmdMember(ctx context.Context, pool *pgxpool.Pool, cmd string, args []string) error {
	use := fmt.Errorf("usage : topo-host %s <espace> <adresse> <rôle> [--topo t | --site s]", map[string]string{"member": "member add", "invite": "invite"}[cmd])
	if cmd == "member" {
		if len(args) == 0 || args[0] != "add" {
			return use
		}
		args = args[1:]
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
		return fmt.Errorf("espace %q : %w", args[0], err)
	}
	if cmd == "member" {
		u, err := a.UserByEmail(ctx, args[1])
		if err != nil {
			return fmt.Errorf("compte %q : %w (créez-le : topo-host user add, ou invitez-le)", args[1], err)
		}
		if err := a.Grant(ctx, wsID, u.ID, g, ""); err != nil {
			return err
		}
		fmt.Printf("%s : %s de %s\n", u.Email, g.Role.Label(), args[0])
		return nil
	}
	t, err := a.Invite(ctx, wsID, args[1], g, "")
	if err != nil {
		return err
	}
	fmt.Printf("invitation de %s (%s, valable %s) :\n%s/invitation?t=%s\n", args[1], g.Role.Label(), human(auth.InvitationTTL), publicURL(), t)
	return nil
}

// human : durée lisible (« 2 h », « 7 jours »).
func human(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%d jours", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d h", int(d.Hours()))
}
