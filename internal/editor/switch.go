package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/recent"
)

// Menu « Mes topos » de l'en-tête : passer d'un dossier (ou d'un espace hébergé) à un
// autre sans quitter l'éditeur. Chaque mode fournit son Switcher (Options.Switcher) :
//   - application de bureau et croquis serve : LocalSwitcher (dossiers récents, ouvrir un
//     dossier, nouvelle bibliothèque, copie depuis GitHub ou Codeberg) ;
//   - service hébergé : les espaces du compte (internal/hosting).
//
//	GET  /api/switch                    -> Places
//	POST /api/switch/open {path}        -> {url}   (path vide : dialogue du système, bureau)
//	POST /api/switch/clone {repo, parent} -> {url}
//	POST /api/switch/new {kind, path, title} -> {url}   (kind : topo | library)
//	POST /api/switch/forget {path}      -> Places
//
// Le changement de dossier est fait APRÈS la réponse (l'éditeur en cours est arrêté :
// la requête ne peut pas l'attendre) ; url est l'adresse où aller ensuite (vide : la
// fenêtre de l'application y va d'elle-même).

// Switcher : voir plus haut.
type Switcher interface {
	Places(r *http.Request) (Places, error)
	Open(ctx context.Context, path string) (string, error)
	Clone(ctx context.Context, repo, parent string) (string, error)
	New(ctx context.Context, kind, path, title string) (string, error)
	Forget(path string)
	// SetRoot règle le dossier des topos (path vide : dialogue du système).
	SetRoot(ctx context.Context, path string) error
	// Home : retour à l'accueil (adresse où aller ; vide : la fenêtre y va d'elle-même).
	Home(ctx context.Context) (string, error)
}

// Places : l'espace ouvert, les autres, et ce que le mode sait faire.
type Places struct {
	Current string  `json:"current"` // chemin ou identifiant de l'espace ouvert
	Items   []Place `json:"items"`
	// Home : page de tous les espaces (service hébergé).
	Home string `json:"home,omitempty"`
	// OpenPath : ouvrir un dossier en donnant son chemin ; Browse : par le dialogue du
	// système ; New : nouveau topo ou nouvelle bibliothèque (dossier à part) ; Clone : copie
	// depuis GitHub ou Codeberg.
	OpenPath bool `json:"open_path"`
	// NewNamed : la création se fait dans Parent, dossier nommé d'après le titre (pas de chemin à donner).
	NewNamed bool `json:"new_named"`
	// HomePage : il y a un accueil (application de bureau, croquis serve sur cette machine).
	HomePage bool `json:"home_page"`
	Browse   bool `json:"browse"`
	New      bool `json:"new"`
	Clone    bool `json:"clone"`
	// Example : l'accueil peut copier le topo d'exemple (LocalSwitcher.Example).
	Example bool `json:"example,omitempty"`
	// Parent : dossier proposé pour ranger une copie ou une nouvelle bibliothèque (vide :
	// dialogue du système).
	Parent string `json:"parent,omitempty"`
	// Root : dossier des topos (affiché) ; RootSet : il peut être changé ici.
	Root    string `json:"root,omitempty"`
	RootSet bool   `json:"root_set"`
}

// Place : un dossier ou un espace.
type Place struct {
	ID      string `json:"id"`            // chemin (local) ou identifiant (hébergé)
	Name    string `json:"name"`          // nom affiché
	Detail  string `json:"detail"`        // chemin, rôle…
	URL     string `json:"url,omitempty"` // hébergé : lien direct
	Missing bool   `json:"missing"`       // dossier disparu
	Current bool   `json:"current"`
}

var errNoSwitch = i18n.New("indisponible ici")

// LocalSwitcher : dossiers de la machine (application de bureau, croquis serve).
type LocalSwitcher struct {
	Recent *recent.List
	// Current : dossier ouvert.
	Current func() string
	// Switch ferme l'éditeur en cours et ouvre dir, après la réponse ; renvoie l'adresse
	// où aller (vide : la fenêtre y va d'elle-même).
	Switch func(dir string) (string, error)
	// Browse : choix d'un dossier par le dialogue du système (vide : annulé) ; nil :
	// pas de dialogue (croquis serve), le chemin est tapé.
	Browse func(title string) (string, error)
	// GoHome : ferme l'éditeur en cours et revient à l'accueil, après la réponse ; nil :
	// pas d'accueil.
	GoHome func() (string, error)
	// PathAllowed : ouvrir un chemin tapé (croquis serve sur cette machine seulement).
	PathAllowed bool
	// Parent : dossier proposé pour les copies et nouvelles bibliothèques (sans Browse ni
	// dossier des topos).
	Parent string
	// RootDir : dossier des topos imposé (croquis serve --root) ; vide : celui de Recent
	// (~/Topos par défaut). Tout ce qu'il contient est listé ; nouveaux topos et copies s'y
	// rangent ; sur le réseau, seuls ses dossiers s'ouvrent.
	RootDir string
	// NoRoot : pas de dossier des topos (tests, anciens appels).
	NoRoot bool
}

// root : dossier des topos (vide : aucun).
func (l *LocalSwitcher) root() string {
	switch {
	case l.NoRoot:
		return ""
	case l.RootDir != "":
		return l.RootDir
	case l.Recent != nil:
		return l.Recent.Root()
	}
	return ""
}

// inRoot : dir est dans le dossier des topos.
func (l *LocalSwitcher) inRoot(dir string) bool {
	r := l.root()
	if r == "" {
		return false
	}
	rel, err := filepath.Rel(r, dir)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

// rootDirs : topos et bibliothèques du dossier des topos (un niveau), par nom.
func (l *LocalSwitcher) rootDirs() []string {
	r := l.root()
	if r == "" {
		return nil
	}
	ents, err := os.ReadDir(r)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			if d := filepath.Join(r, e.Name()); isWorkspaceDir(d) {
				out = append(out, d)
			}
		}
	}
	return out
}

func (l *LocalSwitcher) Places(*http.Request) (Places, error) {
	cur := l.Current()
	// sur le réseau (ni chemin tapé ni dialogue) : nouveau topo ou bibliothèque seulement à côté du dossier
	// ouvert, nommé d'après le titre (NewNamed)
	root := l.root()
	p := Places{Current: cur, OpenPath: l.PathAllowed, Browse: l.Browse != nil, New: l.PathAllowed || l.Browse != nil || l.Parent != "" || root != "",
		Clone: (l.PathAllowed || l.Browse != nil || root != "") && hasGit(), Items: []Place{}}
	// avec un dossier des topos, on crée d'après le titre, dedans ; sur le réseau, à côté du dossier ouvert
	p.NewNamed = root != "" || (!l.PathAllowed && l.Browse == nil)
	if root != "" {
		p.Root, p.Parent, p.RootSet = shortPath(root), root, l.PathAllowed || l.Browse != nil
	} else if l.Browse == nil {
		p.Parent = l.Parent
	}
	p.HomePage = l.GoHome != nil
	p.Example = l.exampleBase() != ""
	seen := map[string]bool{}
	add := func(dir string) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		p.Items = append(p.Items, Place{ID: dir, Name: placeName(dir), Detail: shortPath(dir), Missing: !isWorkspaceDir(dir), Current: dir == cur})
	}
	if cur != "" {
		add(cur)
	}
	for _, d := range l.rootDirs() {
		add(d)
	}
	for _, d := range l.Recent.Paths() {
		add(d)
	}
	// noms en double (un topo et sa copie) : le dossier les distingue
	n := map[string]int{}
	for _, it := range p.Items {
		n[it.Name]++
	}
	for i, it := range p.Items {
		if n[it.Name] > 1 {
			p.Items[i].Name += " (" + filepath.Base(it.ID) + ")"
		}
	}
	return p, nil
}

func (l *LocalSwitcher) Open(_ context.Context, path string) (string, error) {
	dir, err := l.pick(path, "Ouvrir un topo ou une bibliothèque")
	if err != nil || dir == "" {
		return "", err
	}
	if !isWorkspaceDir(dir) {
		return "", errors.New(dir + " n'est ni un topo (topo.yaml) ni une bibliothèque (library.yaml)")
	}
	return l.Switch(dir)
}

func (l *LocalSwitcher) Clone(ctx context.Context, repo, parent string) (string, error) {
	var err error
	if strings.TrimSpace(parent) == "" && l.root() != "" {
		parent = l.root() // dans le dossier des topos, créé au besoin
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return "", err
		}
	} else if parent, err = l.pick(parent, "Où ranger la copie ? (un dossier « "+CloneName(repo)+" » y sera créé)"); err != nil || parent == "" {
		return "", err
	}
	dir, err := Clone(ctx, CloneOptions{Repo: repo, Dest: filepath.Join(parent, CloneName(repo))})
	if err != nil {
		return "", err
	}
	return l.Switch(dir)
}

func (l *LocalSwitcher) New(_ context.Context, kind, path, title string) (string, error) {
	what := map[string]string{"topo": "du nouveau topo", "library": "de la nouvelle bibliothèque"}[kind]
	if what == "" {
		return "", i18n.New("création inconnue : topo ou library")
	}
	var dir string
	var err error
	if base := l.root(); strings.TrimSpace(path) == "" && (base != "" || (l.Browse == nil && !l.PathAllowed)) {
		// d'après le titre, dans le dossier des topos (sinon, sur le réseau, à côté du dossier
		// ouvert) ; jamais un dossier existant
		if base == "" {
			base = l.Parent
		}
		slug := model.Slugify(title)
		if base == "" || slug == "" {
			return "", i18n.New("titre manquant")
		}
		if err := os.MkdirAll(base, 0o755); err != nil {
			return "", err
		}
		dir = filepath.Join(base, slug)
		if _, err := os.Stat(dir); err == nil {
			return "", errors.New("un dossier « " + slug + " » existe déjà : choisissez un autre titre")
		}
	} else if dir, err = l.pick(path, "Dossier "+what+" (vide)"); err != nil || dir == "" {
		return "", err
	}
	if kind == "topo" {
		if _, err := model.CreateTopo(dir, title, false); err != nil {
			return "", err
		}
		return l.Switch(dir)
	}
	name := strings.TrimSpace(title)
	if name == "" {
		name = strings.TrimSpace(strings.ReplaceAll(filepath.Base(dir), "-", " "))
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "Topos"
	}
	if err := model.CreateLibrary(dir, name); err != nil {
		return "", err
	}
	return l.Switch(dir)
}

func (l *LocalSwitcher) SetRoot(_ context.Context, path string) error {
	if !l.PathAllowed && l.Browse == nil {
		return errNoSwitch
	}
	dir, err := l.pick(path, "Dossier des topos")
	if err != nil || dir == "" {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return errors.New(dir + " n'est pas un dossier")
	}
	if isWorkspaceDir(dir) {
		return errors.New(dir + " est un topo ou une bibliothèque : choisissez le dossier qui les contient")
	}
	l.RootDir = ""
	l.Recent.SetRoot(dir)
	return nil
}

func (l *LocalSwitcher) Home(context.Context) (string, error) {
	if l.GoHome == nil {
		return "", errNoSwitch
	}
	return l.GoHome()
}

func (l *LocalSwitcher) Forget(path string) {
	if path != "" && path != l.Current() {
		l.Recent.Forget(path)
	}
}

// pick : chemin tapé (s'il est permis, ou s'il vient de la liste des récents) ou choisi
// par le dialogue du système ; vide : annulé.
func (l *LocalSwitcher) pick(path, title string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		if l.Browse == nil {
			return "", i18n.New("chemin du dossier manquant")
		}
		return l.Browse(title)
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if !l.PathAllowed && !l.known(abs) && !l.inRoot(abs) {
		return "", errNoSwitch
	}
	return abs, nil
}

func (l *LocalSwitcher) known(dir string) bool {
	for _, d := range l.Recent.Paths() {
		if d == dir {
			return true
		}
	}
	return false
}

// shortPath : chemin affiché, « ~ » pour le dossier personnel.
func shortPath(dir string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, dir); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.Join("~", rel)
		}
	}
	return dir
}

// hasGit : git est installé (copie d'un dépôt ; absent de l'application Android).
func hasGit() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// isWorkspaceDir : dossier que l'éditeur sait ouvrir.
func isWorkspaceDir(dir string) bool {
	kind, _, err := model.Classify(dir)
	return err == nil && kind != model.KindUnknown
}

// placeName : nom de la bibliothèque, titre du topo autonome, sinon nom du dossier.
func placeName(dir string) string {
	if b, err := os.ReadFile(filepath.Join(dir, model.LibraryFile)); err == nil {
		if n := yamlKey(b, "name"); n != "" {
			return n
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "topo.yaml")); err == nil {
		if n := yamlKey(b, "title"); n != "" {
			return n
		}
	}
	return filepath.Base(dir)
}

// yamlKey : valeur d'une clé de premier niveau (lecture indulgente, pour un nom affiché).
func yamlKey(b []byte, key string) string {
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			v = strings.TrimSpace(v)
			if i := strings.Index(v, " #"); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// --- API ---

func (s *Server) handleSwitchGet(w http.ResponseWriter, r *http.Request) {
	p, err := s.opts.Switcher.Places(r)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) handleSwitchAct(act string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path   string `json:"path"`
			Repo   string `json:"repo"`
			Parent string `json:"parent"`
			Kind   string `json:"kind"`
			Title  string `json:"title"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			apiError(w, 400, "requête invalide : %v", err)
			return
		}
		sw := s.opts.Switcher
		var url string
		var err error
		switch act {
		case "open":
			url, err = sw.Open(r.Context(), req.Path)
		case "new":
			url, err = sw.New(r.Context(), req.Kind, req.Path, req.Title)
		case "clone":
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
			defer cancel()
			url, err = sw.Clone(ctx, req.Repo, req.Parent)
		case "home":
			url, err = sw.Home(r.Context())
		case "root":
			if err = sw.SetRoot(r.Context(), req.Path); err == nil {
				s.handleSwitchGet(w, r)
				return
			}
		case "forget":
			sw.Forget(req.Path)
			s.handleSwitchGet(w, r)
			return
		}
		switch {
		case errors.Is(err, errNoSwitch):
			apiError(w, 403, "ouvrir un dossier par son chemin n'est permis que sur cette machine")
		case err != nil:
			apiError(w, 400, "%v", err)
		default:
			writeJSON(w, 200, map[string]any{"url": url})
		}
	}
}
