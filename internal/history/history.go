// Package history donne au moteur un historique des topos par Git : état des
// modifications non versionnées, création d'une version (commit) avec son auteur,
// journal d'un fichier, contenu d'un fichier à une version passée et retour à cette
// version. Il pilote la commande git installée (aucune dépendance Go) ; sans git ou
// hors d'un dépôt, l'historique est simplement indisponible (ErrNoGit, ErrNotRepo).
//
// Garde-fous : aucune invite (identifiants, éditeur, signature), aucun crochet
// (hook) ni moniteur de fichiers (fsmonitor) exécuté, chemins toujours passés après
// « -- » et confinés au dépôt. Un dépôt dont la configuration locale (.git/config)
// sort de la liste des réglages permis (filtres, textconv, credential, sshCommand, include…) est refusé
// (ErrUnsafeConfig) : un dossier reçu d'un tiers (zip, archive) ne doit rien exécuter.
package history

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Erreurs.
var (
	ErrNoGit   = i18n.New("git n'est pas installé")
	ErrNotRepo = i18n.New("pas de dépôt Git (historique désactivé)")
	// ErrNothing : rien à versionner (aucune modification).
	ErrNothing = i18n.New("aucune modification à versionner")
	// ErrOutside : chemin hors du dépôt.
	ErrOutside = i18n.New("chemin hors du dépôt")
	// ErrUnsafeConfig : la configuration locale du dépôt sort de la liste des réglages permis.
	ErrUnsafeConfig = i18n.New("configuration Git du dossier refusée")
)

// Timeout d'une commande git.
const timeout = 30 * time.Second

// DefaultIgnore : contenu du .gitignore créé par Init (sorties, sauvegardes, corbeille).
const DefaultIgnore = "build/\n*.bak\n*.bak[0-9]*\n.corbeille/\n"

// Author : auteur d'une version. Vide : l'identité Git configurée sur la machine,
// sinon « topo ».
type Author struct{ Name, Email string }

// Version : une version (commit) du dépôt.
type Version struct {
	Hash    string    `json:"hash"`
	Short   string    `json:"short"`
	Time    time.Time `json:"time"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	Subject string    `json:"subject"`
}

// Change : un fichier modifié depuis la dernière version (chemin relatif au dépôt,
// séparateur « / ») ; State : M (modifié), A (ajouté), D (supprimé), R (renommé), ? (nouveau).
type Change struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

// Repo : un dépôt Git (Root : sa racine, absolue).
type Repo struct {
	Root string
	git  string
}

func gitPath() (string, error) {
	p, err := exec.LookPath("git")
	if err != nil {
		return "", ErrNoGit
	}
	return p, nil
}

// Open ouvre le dépôt qui contient dir (dir peut en être un sous-dossier).
func Open(dir string) (*Repo, error) {
	g, err := gitPath()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	r := &Repo{Root: abs, git: g}
	out, err := r.run(context.Background(), nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, ErrNotRepo
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return nil, ErrNotRepo
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	r.Root = root
	if err := r.checkLocalConfig(); err != nil {
		return nil, err
	}
	return r, nil
}

// Choix : la configuration GLOBALE de l'utilisateur (~/.gitconfig : git-lfs, sshCommand,
// gestionnaire d'identifiants) est la sienne, elle est respectée. La configuration LOCALE
// (.git/config et ses inclusions) voyage avec le dossier : une archive reçue peut y glisser
// une commande, lancée au premier « git status ». Plutôt que d'ignorer ces clés une à une
// (impossible pour les filtres de .gitattributes), le dépôt est refusé avec le nom des
// clés à retirer : l'utilisateur décide en connaissance de cause.

// permitted : réglages locaux que croquis accepte, par section puis par nom de variable
// (en minuscules). Liste blanche : tout le reste est refusé, y compris les clés inconnues
// aujourd'hui et celles que git ajoutera demain. Voulu : ce que git écrit à l'init et au
// clone (core.*, remote.*, branch.*), l'identité et quelques préférences inoffensives.
// Refusés notamment : include.path et includeIf.*.path (ils feraient lire un autre fichier),
// remote.*.vcs (lance git-remote-<vcs> du PATH), filtres, programmes, assistants, extensions.
var permitted = map[string]map[string]bool{
	"core": set("repositoryformatversion", "filemode", "bare", "logallrefupdates", "ignorecase",
		"precomposeunicode", "symlinks", "autocrlf", "eol", "safecrlf", "quotepath", "trustctime",
		"checkstat", "untrackedcache", "protectntfs", "protecthfs", "longpaths", "abbrev", "compression",
		// fichiers lus (motifs d'exclusion, attributs) ou optimisations : rien n'est lancé
		"excludesfile", "sparsecheckout", "sparsecheckoutcone", "whitespace",
		"commentchar", "commentstring", "splitindex", "preloadindex", "fscache", "multipackindex",
		"commitgraph", "packedgitlimit", "packedgitwindowsize", "deltabasecachelimit", "bigfilethreshold",
		"warnambiguousrefs", "fsyncmethod", "fsync", "checkroundtripencoding", "notesref",
		// neutralisés par run (option -c, environnement) : tolérés
		"hookspath", "fsmonitor", "editor", "pager"),
	"remote": set("url", "pushurl", "fetch", "push", "tagopt", "prune", "mirror", "promisor",
		"partialclonefilter", "skipdefaultupdate", "skipfetchall", "prunetags"),
	// branch.<nom>.* : aucune variable de branche ne lance de programme ; des outils en
	// ajoutent (VS Code : vscode-merge-base, GitHub CLI : gh-merge-base…)
	"branch": set("*"),
	"user":   set("name", "email", "signingkey", "useconfigonly"),
	// entretien automatique (gc.auto, maintenance.<tâche>.enabled…) : aucun programme nommé
	"gc":          set("*"),
	"maintenance": set("*"),
	// extensions du format de dépôt ; pas worktreeconfig, qui fait lire un second fichier
	// de configuration (config.worktree) que cette vérification ne voit pas
	"extensions": set("objectformat", "refstorage", "partialclone", "preciousobjects", "noop"),
	// affichage seulement
	"color": set("*"),
	"gui":   set("*"),
	"pull":  set("rebase", "ff"),
	"push":  set("default", "autosetupremote", "followtags"),
	"fetch": set("prune", "prunetags"),
	"merge": set("ff"),
	"diff":  set("renames"),
	"init":  set("defaultbranch"),
	// git-lfs : le filtre lui-même (filter.lfs.*) reste refusé ; ici seulement des constats
	"lfs": set("repositoryformatversion"),
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// subsectioned : sections dont la clé porte un sous-nom (remote.<nom>.url, branch.<nom>.merge).
var subsectioned = map[string]bool{"remote": true, "branch": true}

// optionalSub : sections dont la clé peut porter un sous-nom ou non (maintenance.auto et
// maintenance.gc.enabled, color.ui et color.diff.meta).
var optionalSub = map[string]bool{"maintenance": true, "color": true, "gc": true}

// allowedKey : la clé de configuration (nom tel que git le liste) fait-elle partie des
// réglages permis ?
func allowedKey(k string) bool {
	k = strings.ToLower(k)
	section, rest, ok := strings.Cut(k, ".")
	if !ok || rest == "" {
		return false
	}
	names, known := permitted[section]
	if !known {
		return false
	}
	name := rest
	if i := strings.LastIndexByte(rest, '.'); i >= 0 {
		if (!subsectioned[section] && !optionalSub[section]) || i == 0 {
			return false // sous-nom là où il n'y en a pas : inconnu
		}
		name = rest[i+1:]
	} else if subsectioned[section] {
		return false
	}
	return names[name] || names["*"]
}

// checkLocalConfig refuse un dépôt dont la configuration locale sort de la liste blanche.
func (r *Repo) checkLocalConfig() error {
	out, err := r.run(context.Background(), nil, "config", "--local", "--includes", "--name-only", "--list")
	if err != nil {
		return nil // pas de configuration locale lisible : rien à craindre d'elle
	}
	var bad []string
	for _, k := range strings.Split(string(out), "\n") {
		if k = strings.TrimSpace(k); k != "" && !allowedKey(k) && !slices.Contains(bad, k) {
			bad = append(bad, k)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return i18n.Errorf("%w : %s contient des réglages non permis (%s) ; si vous faites confiance à ce dossier, retirez-les (git config --local --unset <clé>)",
		ErrUnsafeConfig, filepath.Join(r.Root, ".git", "config"), strings.Join(bad, ", "))
}

// Init crée un dépôt dans dir (s'il n'y en a pas déjà un), avec un .gitignore par
// défaut s'il n'existe pas, puis l'ouvre.
func Init(dir string) (*Repo, error) {
	if r, err := Open(dir); err == nil {
		return r, nil
	} else if errors.Is(err, ErrNoGit) || errors.Is(err, ErrUnsafeConfig) {
		return nil, err
	}
	g, err := gitPath()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	r := &Repo{Root: abs, git: g}
	if _, err := r.run(context.Background(), nil, "init", "-q", "-b", "main"); err != nil {
		return nil, err
	}
	ign := filepath.Join(abs, ".gitignore")
	if _, err := os.Stat(ign); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(ign, []byte(DefaultIgnore), 0o644); err != nil {
			return nil, err
		}
	}
	return Open(abs)
}

// rel : chemin relatif au dépôt (séparateur « / ») ; refuse tout chemin hors du dépôt.
func (r *Repo) rel(p string) (string, error) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Root, p)
	}
	abs := filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(real, filepath.Base(abs))
	}
	rel, err := filepath.Rel(r.Root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrOutside
	}
	return filepath.ToSlash(rel), nil
}

func (r *Repo) rels(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		rp, err := r.rel(p)
		if err != nil {
			return nil, err
		}
		out = append(out, rp)
	}
	return out, nil
}

// run lance git dans le dépôt, sans invite ni crochet, et renvoie sa sortie standard.
func (r *Repo) run(ctx context.Context, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return r.runT(ctx, env, args...)
}

// runT : comme run, borné par ctx seul (commandes réseau, voir remote.go).
func (r *Repo) runT(ctx context.Context, env []string, args ...string) ([]byte, error) {
	full := append([]string{"-C", r.Root, "-c", "core.quotepath=off", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
		"-c", "commit.gpgsign=false", "-c", "log.showSignature=false",
		// aucune signature vérifiée : git lancerait gpg.program, ou un exécutable du dossier reçu
		"-c", "merge.verifySignatures=false", "-c", "gpg.program=false", "-c", "gpg.ssh.program=false",
		"-c", "gpg.x509.program=false", "-c", "gpg.openpgp.program=false"}, args...)
	// r.git : chemin trouvé par LookPath ; les arguments sont des options fixes, des
	// identifiants contrôlés (validHash) et des chemins confinés passés après « -- ».
	cmd := exec.CommandContext(ctx, r.git, full...) //nolint:gosec // voir ci-dessus
	// GIT_OPTIONAL_LOCKS=0 : les lectures (status, diff) ne prennent pas le verrou de l'index pour le
	// rafraîchir au passage ; sans quoi un « git commit » lancé au même moment (publication pendant que la
	// page interroge l'état) échoue sur « index.lock: File exists »
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_PAGER=cat", "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0")
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.Bytes(), i18n.Errorf("git %s : %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

// Changes liste les fichiers modifiés depuis la dernière version, limités à paths
// (tout le dépôt si vide). Les fichiers ignorés (.gitignore) n'apparaissent pas.
func (r *Repo) Changes(paths ...string) ([]Change, error) {
	rels, err := r.rels(paths)
	if err != nil {
		return nil, err
	}
	out, err := r.run(context.Background(), nil, append([]string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--"}, rels...)...)
	if err != nil {
		return nil, err
	}
	var res []Change
	parts := strings.Split(string(out), "\x00")
	for i := 0; i < len(parts); i++ {
		e := parts[i]
		if len(e) < 4 {
			continue
		}
		xy, p := e[:2], e[3:]
		var st string
		switch {
		case xy == "??":
			st = "?"
		case strings.ContainsRune(xy, 'R'):
			st = "R"
			i++ // ancien nom du renommage, élément suivant
		case strings.ContainsRune(xy, 'D'):
			st = "D"
		case strings.ContainsRune(xy, 'A'):
			st = "A"
		default:
			st = "M"
		}
		res = append(res, Change{Path: p, State: st})
	}
	return res, nil
}

// Commit crée une version des modifications de paths (tout le dépôt si vide) avec
// le message et l'auteur donnés ; renvoie son identifiant. ErrNothing s'il n'y a
// rien à versionner. Seules les modifications de paths entrent dans la version.
func (r *Repo) Commit(msg string, a Author, paths ...string) (string, error) {
	rels, err := r.rels(paths)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(msg) == "" {
		return "", i18n.New("message de version vide")
	}
	ctx := context.Background()
	if len(rels) == 0 {
		rels = []string{"."}
	}
	if _, err := r.run(ctx, nil, append([]string{"add", "-A", "--"}, rels...)...); err != nil {
		return "", err
	}
	// rien d'indexé pour ces chemins : rien à versionner
	if _, err := r.run(ctx, nil, append([]string{"diff", "--cached", "--quiet", "--"}, rels...)...); err == nil {
		return "", ErrNothing
	}
	var env []string
	if a.Name != "" {
		email := a.Email
		if email == "" {
			email = "topo@localhost"
		}
		env = append(env, "GIT_AUTHOR_NAME="+a.Name, "GIT_AUTHOR_EMAIL="+email)
	}
	if !r.hasIdentity() { // aucune identité configurée : celle de l'auteur, sinon « topo »
		name, email := a.Name, a.Email
		if name == "" {
			name = "topo"
		}
		if email == "" {
			email = "topo@localhost"
		}
		env = append(env, "GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
	}
	if _, err := r.run(ctx, env, append([]string{"commit", "-q", "--no-verify", "-m", msg, "--"}, rels...)...); err != nil {
		return "", err
	}
	out, err := r.run(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) hasIdentity() bool {
	ctx := context.Background()
	n, err1 := r.run(ctx, nil, "config", "user.name")
	e, err2 := r.run(ctx, nil, "config", "user.email")
	return err1 == nil && err2 == nil && strings.TrimSpace(string(n)) != "" && strings.TrimSpace(string(e)) != ""
}

const logFormat = "%H%x1f%h%x1f%aI%x1f%an%x1f%ae%x1f%s%x1e"

// Log renvoie les versions qui ont touché path (tout le dépôt si vide), de la plus
// récente à la plus ancienne, au plus limit (0 : 50). Suit les renommages d'un fichier.
func (r *Repo) Log(path string, limit int) ([]Version, error) {
	if limit <= 0 {
		limit = 50
	}
	args := []string{"log", fmt.Sprintf("-n%d", limit), "--format=" + logFormat}
	if path != "" {
		rp, err := r.rel(path)
		if err != nil {
			return nil, err
		}
		args = append(args, "--follow", "--", rp)
	}
	out, err := r.run(context.Background(), nil, args...)
	if err != nil {
		if strings.Contains(err.Error(), "does not have any commits") || strings.Contains(err.Error(), "bad default revision") {
			return nil, nil // dépôt sans version
		}
		return nil, err
	}
	var res []Version
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) < 6 {
			continue
		}
		t, _ := time.Parse(time.RFC3339, f[2])
		res = append(res, Version{Hash: f[0], Short: f[1], Time: t, Author: f[3], Email: f[4], Subject: f[5]})
	}
	return res, nil
}

// validHash : identifiant de version plausible (hexadécimal, 4 à 64 caractères).
func validHash(h string) bool {
	if len(h) < 4 || len(h) > 64 {
		return false
	}
	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Show renvoie le contenu de path à la version hash (os.ErrNotExist s'il n'y
// existait pas).
func (r *Repo) Show(hash, path string) ([]byte, error) {
	if !validHash(hash) {
		return nil, i18n.Errorf("version invalide %q", hash)
	}
	rp, err := r.rel(path)
	if err != nil {
		return nil, err
	}
	out, err := r.run(context.Background(), nil, "show", hash+":"+rp)
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "exists on disk, but not in") {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return out, nil
}

// Files liste les fichiers touchés par la version hash.
func (r *Repo) Files(hash string) ([]string, error) {
	if !validHash(hash) {
		return nil, i18n.Errorf("version invalide %q", hash)
	}
	out, err := r.run(context.Background(), nil, "show", "--format=", "--name-only", "-z", hash)
	if err != nil {
		return nil, err
	}
	var res []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return res, nil
}

// Restore remet path dans l'état de la version hash (dans les fichiers de travail ;
// une nouvelle version est à créer ensuite pour garder la trace du retour).
func (r *Repo) Restore(hash, path string) error {
	if !validHash(hash) {
		return i18n.Errorf("version invalide %q", hash)
	}
	rp, err := r.rel(path)
	if err != nil {
		return err
	}
	_, err = r.run(context.Background(), nil, "checkout", hash, "--", rp)
	return err
}

// Parent renvoie la version précédant hash ("" pour la première version du dépôt).
func (r *Repo) Parent(hash string) (string, error) {
	if !validHash(hash) {
		return "", i18n.Errorf("version invalide %q", hash)
	}
	out, err := r.run(context.Background(), nil, "rev-parse", "--verify", "-q", hash+"^")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}
