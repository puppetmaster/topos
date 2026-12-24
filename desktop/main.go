// Application de bureau de topo : l'éditeur dans une fenêtre native (Wails), sans
// `croquis serve` à lancer. Au démarrage, le dernier dossier ouvert (ou celui donné en
// argument) s'ouvre directement ; sinon une page d'accueil propose d'ouvrir un dossier,
// de créer une bibliothèque ou de reprendre un dossier récent.
//
// L'éditeur écoute sur 127.0.0.1 (port libre) et exige un jeton d'accès, que seule la
// fenêtre connaît : aucun autre programme de la machine ne peut écrire par lui. Les
// liens « nouvel onglet » (page web, PDF) s'ouvrent dans le navigateur du système.
//
// Module Go à part (cgo, WebKitGTK sous Linux) : le module principal et sa CI n'en
// dépendent pas. Voir desktop/README.md.
package main

import (
	"context"
	_ "embed"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/render"
)

// version est injectée à la compilation : -ldflags "-X main.version=v1.2.3".
var version = "dev"

//go:embed build/appicon.png
var icon []byte

// desk : l'application, sa fenêtre et l'éditeur en cours (un dossier à la fois).
type desk struct {
	app     *application.App
	win     *application.WebviewWindow
	menuBar *application.Menu // barre de menu de la fenêtre (retirée puis remise : showMenuBar)
	cfg     *config
	mu      sync.Mutex
	cur     *session
	stuck   *session        // éditeur arrêté trop lentement (voir stop)
	open    sync.Mutex      // une ouverture à la fois (dialogues, démarrage de l'éditeur)
	jsReady atomic.Bool     // runtime de Wails annoncé (écran de chargement) : ExecJS atteint les pages
	execJS  func(js string) // win.ExecJS (remplacé dans les tests)
	flushed chan bool       // flushPage attend la réponse de la page (sous mu)
}

// session : l'éditeur d'un dossier ; stop l'arrête et attend la fin (dernière version
// automatique de l'historique comprise).
type session struct {
	dir    string
	cancel context.CancelFunc
	done   chan error
}

func main() {
	render.Version = version
	log.SetFlags(log.Ltime)
	i18n.SetLang(systemLang())
	d := &desk{cfg: loadConfig()}
	d.app = application.New(application.Options{
		Name:        "Croquis",
		Description: i18n.S("Topos d'escalade : édition, PDF et site web"),
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: d.home()},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		OnShutdown:  func() { _ = d.stop() },
	})
	d.menuBar = d.menu()
	d.app.Menu.Set(d.menuBar)
	start := ""
	if len(os.Args) > 1 {
		start = os.Args[1]
	} else if rec := d.cfg.recent(); len(rec) > 0 {
		start = rec[0]
	}
	first := "/" // accueil ; avec un dossier à rouvrir, l'écran de chargement (pas d'accueil entrevu)
	if start != "" {
		first = loadingURL(start)
	}
	d.win = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Croquis",
		Width:     1400,
		Height:    900,
		MinWidth:  800,
		MinHeight: 560,
		URL:       first,
	})
	// l'écran de chargement charge le runtime de Wails ; une fois annoncé, ExecJS exécute le
	// script dans la page affichée, quelle qu'elle soit (sinon il le garde en attente)
	d.execJS = d.win.ExecJS
	d.win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { d.jsReady.Store(true) })
	// barre de menu masquée au dernier lancement : retirée une fois la fenêtre construite
	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if d.cfg.menuHidden() {
			d.showMenuBar(false)
		}
	})
	if start != "" {
		d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			go func() {
				if err := d.openDir(start); err != nil {
					log.Printf("%s : %v", start, err)
					d.goHome() // accueil : le dossier n'est plus là, ou n'est pas un topo
				}
			}()
		})
	}
	if err := d.app.Run(); err != nil {
		log.Fatal(err)
	}
}

func (d *desk) menu() *application.Menu {
	m := d.app.NewMenu()
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	f := m.AddSubmenu(i18n.S("Fichier"))
	f.Add(i18n.S("Ouvrir un dossier…")).SetAccelerator("CmdOrCtrl+O").OnClick(func(*application.Context) { go d.chooseAndOpen() })
	f.Add(i18n.S("Nouvelle bibliothèque…")).SetAccelerator("CmdOrCtrl+N").OnClick(func(*application.Context) { go d.createAndOpen() })
	f.Add(i18n.S("Ouvrir depuis GitHub ou Codeberg…")).OnClick(func(*application.Context) { go d.goHomeTo("/?clone=1") })
	f.Add(i18n.S("Accueil (dossiers récents)")).OnClick(func(*application.Context) { go d.goHome() })
	f.AddSeparator()
	f.Add(i18n.S("Ouvrir le dossier dans le gestionnaire de fichiers")).OnClick(func(*application.Context) {
		if s := d.current(); s != nil {
			_ = d.app.Browser.OpenFile(s.dir)
		}
	})
	f.AddSeparator()
	f.Add(i18n.S("Quitter")).SetAccelerator("CmdOrCtrl+Q").OnClick(func(*application.Context) { d.app.Quit() })
	// Menu Édition : macOS seulement, où il fait marcher Cmd+C, Cmd+V… dans la page. Sous Linux et Windows, celui de
	// Wails prend Retour arrière, Ctrl+Z, Ctrl+X, Ctrl+C, Ctrl+V et Ctrl+A comme raccourcis de menu, avant la page :
	// Retour arrière n'effaçait plus rien dans les champs et Ctrl+Z n'atteignait pas l'annulation de l'éditeur. Sans
	// lui, la page reçoit ces touches directement (le moteur web les gère, l'éditeur aussi).
	if runtime.GOOS == "darwin" {
		m.AddRole(application.EditMenu)
	}
	v := m.AddSubmenu(i18n.S("Affichage"))
	v.Add(i18n.S("Recharger")).SetAccelerator("CmdOrCtrl+R").OnClick(func(*application.Context) { d.win.Reload() })
	if menuBarHideable() {
		// sans raccourci de menu : la barre masquée n'en a plus ; Ctrl+Maj+M est lu par la page (les deux basculeraient)
		v.Add(i18n.S("Masquer la barre de menu (Ctrl+Maj+M)")).OnClick(func(*application.Context) { go d.showMenuBar(false) })
	}
	m.AddRole(application.WindowMenu)
	h := m.AddSubmenu(i18n.S("Aide"))
	h.Add(i18n.S("Code source et licence (AGPL v3)")).OnClick(func(*application.Context) { _ = d.app.Browser.OpenURL(editor.SourceURL) })
	h.Add(i18n.S("Version %s", version)).SetEnabled(false)
	return m
}

// menuBarHideable : la barre de menu appartient à la fenêtre (Linux, Windows) ; sous
// macOS, elle est celle du système, en haut de l'écran.
func menuBarHideable() bool { return runtime.GOOS != "darwin" }

// menuBarFunc : réglage passé à l'éditeur (nil sous macOS : rien à masquer).
func (d *desk) menuBarFunc() func(*bool) bool {
	if !menuBarHideable() {
		return nil
	}
	return d.menuBarAPI
}

// showMenuBar affiche ou masque la barre de menu de la fenêtre et retient le choix. Wails
// n'a pas de « masquer » sous Linux : la fenêtre perd son menu (et ses raccourcis), puis
// le retrouve. Renvoie l'état obtenu.
func (d *desk) showMenuBar(show bool) bool {
	if !menuBarHideable() {
		return true
	}
	if show {
		d.win.SetMenu(d.menuBar)
	} else {
		d.win.SetMenu(nil)
	}
	d.cfg.setMenuHidden(!show)
	return show
}

// menuBarAPI : réglage de la barre de menu depuis la page (editor.Options.MenuBar, accueil).
func (d *desk) menuBarAPI(show *bool) bool {
	if show != nil {
		return d.showMenuBar(*show)
	}
	return !d.cfg.menuHidden()
}

func (d *desk) current() *session {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cur
}

// stop arrête l'éditeur en cours et attend qu'il ait fini (versions, caches). Au-delà de
// 20 s, il renvoie le dossier de l'éditeur qui tourne encore : rouvrir ce dossier tout de
// suite ferait écrire deux éditeurs dans les mêmes fichiers.
func (d *desk) stop() (stillRunning string) {
	d.mu.Lock()
	s := d.cur
	d.cur = nil
	d.mu.Unlock()
	if s == nil {
		return ""
	}
	s.cancel()
	select {
	case <-s.done:
		return ""
	case <-time.After(20 * time.Second):
		log.Print(i18n.S("%s : arrêt de l'éditeur trop long", s.dir))
		d.mu.Lock()
		d.stuck = s
		d.mu.Unlock()
		return s.dir
	}
}

// busy : le dossier dir est encore tenu par un éditeur qui ne s'est pas arrêté à temps.
func (d *desk) busy(dir string) bool {
	d.mu.Lock()
	s := d.stuck
	d.mu.Unlock()
	if s == nil || s.dir != dir {
		return false
	}
	select {
	case <-s.done:
		d.mu.Lock()
		d.stuck = nil
		d.mu.Unlock()
		return false
	default:
		return true
	}
}

// leaveGrace : délai laissé à la requête de départ de la page quand elle n'a pas pu vider
// ses enregistrements (flushPage).
const leaveGrace = 500 * time.Millisecond

// flushTimeout : attente maximale de la page qui vide ses enregistrements (variable : tests).
var flushTimeout = 8 * time.Second

// flushPage demande à la page de l'éditeur affiché d'enregistrer tout ce qui attend
// (croquisFlush, voir internal/editor/desktop_api.go) et attend sa réponse, flushTimeout au
// plus. Faux : pas de réponse (runtime de Wails pas encore là, page sans le script, délai).
func (d *desk) flushPage() bool {
	if !d.jsReady.Load() {
		return false
	}
	ch := make(chan bool, 1)
	d.mu.Lock()
	d.flushed = ch
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.flushed = nil
		d.mu.Unlock()
	}()
	d.execJS("window.croquisFlush && window.croquisFlush()")
	select {
	case ok := <-ch:
		if !ok {
			log.Print(i18n.S("changement de dossier : une partie des modifications n'a pas pu être enregistrée"))
		}
		return true
	case <-time.After(flushTimeout):
		log.Print(i18n.S("changement de dossier : la page n'a pas confirmé ses enregistrements"))
		return false
	}
}

// pageFlushed : réponse de la page à flushPage (Options.Flushed de l'éditeur).
func (d *desk) pageFlushed(ok bool) {
	d.mu.Lock()
	ch := d.flushed
	d.mu.Unlock()
	if ch != nil {
		select {
		case ch <- ok:
		default:
		}
	}
}

// leave quitte l'éditeur affiché pour l'adresse u (accueil, écran de chargement) : sa page
// enregistre d'abord ce qui attend (flushPage), puis u s'affiche tout de suite, pendant que
// l'éditeur s'arrête (dernière version de l'historique, caches : jusqu'à 20 s). Afficher u
// avant le vidage confierait la dernière modification à la requête de départ de la page,
// qui pourrait n'arriver qu'après l'arrêt. Renvoie ce que renvoie stop.
func (d *desk) leave(u, title string) (stillRunning string) {
	running := d.current() != nil
	flushed := running && d.flushPage()
	d.win.SetTitle(title)
	d.win.SetURL(u)
	if running && !flushed {
		time.Sleep(leaveGrace) // sans réponse de la page : sa requête de départ (keepalive) a le temps de partir
	}
	return d.stop()
}

func (d *desk) goHome() { d.goHomeTo("/") }

// goHomeTo : l'accueil (u : son adresse, « /?clone=1 » ouvre le choix d'un dépôt). Une
// ouverture de dossier depuis l'accueil attend la fin de l'arrêt de l'éditeur (open).
func (d *desk) goHomeTo(u string) {
	d.open.Lock()
	defer d.open.Unlock()
	_ = d.leave(u, "Croquis")
}

// openDir ouvre un dossier (topo, bibliothèque, ou topo et site d'une bibliothèque)
// dans l'éditeur, à la place du précédent.
func (d *desk) openDir(dir string) error {
	d.open.Lock()
	defer d.open.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if !isTopoDir(abs) {
		return i18n.Errorf("%s n'est ni un topo (topo.yaml) ni une bibliothèque (library.yaml)", abs)
	}
	if prev := d.leave(loadingURL(abs), "Croquis — "+filepath.Base(abs)); prev == abs || d.busy(abs) {
		_ = d.leave("/", "Croquis") // accueil à la place de l'écran de chargement
		return i18n.New("l'éditeur précédent de ce dossier n'a pas fini de s'arrêter : réessayez dans un instant")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{dir: abs, cancel: cancel, done: make(chan error, 1)}
	ready := make(chan string, 1)
	go func() {
		s.done <- editor.Serve(ctx, editor.Options{
			Dir:          abs,
			Addr:         "127.0.0.1:0",
			Version:      version,
			RequireToken: true,
			OpenURL:      d.app.Browser.OpenURL,
			MenuBar:      d.menuBarFunc(),
			Flushed:      d.pageFlushed,
			Switcher:     d.switcher(),
			BuildQuiet:   time.Second,
			Logf:         log.Printf,
			Ready: func(editorAddr, _, token string) {
				ready <- "http://" + editorAddr + editor.EditPath(abs) + "?token=" + token
			},
		})
		close(s.done)
	}()
	select {
	case u := <-ready:
		d.mu.Lock()
		d.cur = s
		d.mu.Unlock()
		d.cfg.remember(abs)
		d.win.SetURL(u)
		return nil
	case err := <-s.done:
		cancel()
		_ = d.leave("/", "Croquis") // aucun éditeur en cours : l'accueil tout de suite
		if err == nil {
			err = i18n.New("l'éditeur s'est arrêté au démarrage")
		}
		return err
	}
}

// loadingURL : l'écran de chargement (editor.LoadingHandler) pendant l'ouverture de dir.
func loadingURL(dir string) string {
	return "/loading?n=" + url.QueryEscape(filepath.Base(filepath.Clean(dir)))
}

func (d *desk) chooseAndOpen() {
	dir, err := d.app.Dialog.OpenFile().
		CanChooseDirectories(true).CanChooseFiles(false).
		SetTitle(i18n.S("Ouvrir un topo ou une bibliothèque")).
		SetButtonText(i18n.S("Ouvrir")).
		AttachToWindow(d.win).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return
	}
	if err := d.openDir(dir); err != nil {
		d.errorBox("Impossible d'ouvrir ce dossier", err)
	}
}

func (d *desk) createAndOpen() {
	dir, err := d.app.Dialog.OpenFile().
		CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
		SetTitle(i18n.S("Dossier de la nouvelle bibliothèque (vide)")).
		SetButtonText(i18n.S("Créer ici")).
		AttachToWindow(d.win).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return
	}
	if err := createLibrary(dir); err != nil {
		d.errorBox("Impossible de créer la bibliothèque", err)
		return
	}
	if err := d.openDir(dir); err != nil {
		d.errorBox("Impossible d'ouvrir la bibliothèque", err)
	}
}

// switcher : menu « Mes topos » de l'éditeur : dossiers récents, dialogues du système ; le
// changement de dossier est fait après la réponse (l'éditeur en cours est arrêté), la
// fenêtre va d'elle-même au nouvel éditeur.
func (d *desk) switcher() *editor.LocalSwitcher {
	return &editor.LocalSwitcher{
		Recent: d.cfg.rec,
		Current: func() string {
			if s := d.current(); s != nil {
				return s.dir
			}
			return ""
		},
		Browse: func(title string) (string, error) {
			return d.app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
				SetTitle(title).SetButtonText(i18n.S("Choisir")).AttachToWindow(d.win).PromptForSingleSelection()
		},
		Switch: func(dir string) (string, error) {
			go func() {
				time.Sleep(300 * time.Millisecond) // la réponse part avant l'arrêt de l'éditeur
				if err := d.openDir(dir); err != nil {
					d.errorBox("Impossible d'ouvrir ce dossier", err)
				}
			}()
			return "", nil
		},
		GoHome: func() (string, error) {
			go func() { time.Sleep(300 * time.Millisecond); d.goHome() }()
			return "", nil
		},
	}
}

func (d *desk) errorBox(title string, err error) {
	d.app.Dialog.Error().SetTitle(i18n.S(title)).SetMessage(i18n.Localize(err, i18n.Lang())).AttachToWindow(d.win).Show()
}
