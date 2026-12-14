package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/recent"
)

// serveLoop : topo serve qui change de dossier sans redémarrer (menu « Mes topos » de
// l'éditeur) : l'éditeur en cours est arrêté, puis relancé sur l'autre dossier, sur la même
// adresse et avec le même jeton (la page ouverte garde son accès). Ouvrir un dossier par
// son chemin, en créer un ou copier un dépôt n'est permis qu'en écoute loopback : sur le
// réseau, seuls les dossiers récents sont proposés. base.Dir vide : l'accueil (dossiers
// récents, nouveau topo…), sur cette machine seulement.
func serveLoop(ctx context.Context, base editor.Options, root string) error {
	dir := ""
	if base.Dir != "" {
		var err error
		if dir, err = filepath.Abs(base.Dir); err != nil {
			return err
		}
	} else if !loopbackAddr(base.Addr) {
		return errors.New("l'accueil (topo serve sans dossier) n'est servi que sur cette machine : donnez un dossier, ou --addr 127.0.0.1:…")
	}
	recents := recent.Default()
	next := make(chan string, 1)
	var mu sync.Mutex
	cur, token := dir, ""
	sw := &editor.LocalSwitcher{
		Recent:      recents,
		Current:     func() string { mu.Lock(); defer mu.Unlock(); return cur },
		PathAllowed: loopbackAddr(base.Addr),
		Parent:      parentOf(dir),
		RootDir:     root,
		Switch: func(d string) (string, error) {
			select {
			case next <- d:
			default:
				return "", errors.New("un changement de dossier est déjà en cours")
			}
			mu.Lock()
			q := ""
			if token != "" {
				q = "?token=" + token
			}
			mu.Unlock()
			return editor.EditPath(d) + q, nil // même adresse : l'éditeur y revient
		},
	}
	if loopbackAddr(base.Addr) {
		sw.GoHome = func() (string, error) {
			select {
			case next <- "":
			default:
				return "", errors.New("un changement de dossier est déjà en cours")
			}
			return "/", nil
		}
	}
	ready := base.Ready
	for {
		if cur == "" {
			d, err := serveHome(ctx, base.Addr, sw, base.Version, next)
			if err != nil || d == "" {
				return err
			}
			mu.Lock()
			cur = d
			mu.Unlock()
			sw.Parent = parentOf(d)
			continue
		}
		recents.Add(cur)
		o := base
		o.Dir, o.Switcher = cur, sw
		mu.Lock()
		o.Token = token
		mu.Unlock()
		o.Ready = func(e, p, t string) {
			mu.Lock()
			token = t
			mu.Unlock()
			if ready != nil {
				ready(e, p, t)
			}
		}
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- editor.Serve(runCtx, o) }()
		select {
		case err := <-done:
			cancel()
			return err
		case d := <-next:
			time.Sleep(300 * time.Millisecond) // la réponse part avant l'arrêt
			cancel()
			if err := <-done; err != nil {
				fmt.Println("topo serve :", err)
			}
			mu.Lock()
			cur = d
			mu.Unlock()
			if d != "" {
				sw.Parent = parentOf(d)
				fmt.Println("topo serve : ouverture de", d)
			}
		}
	}
}

// serveHome sert l'accueil sur addr jusqu'au choix d'un dossier (renvoyé) ou l'arrêt
// (« », nil).
func serveHome(ctx context.Context, addr string, sw *editor.LocalSwitcher, version string, next chan string) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	hosts := []string{ln.Addr().String(), "localhost:" + port, "127.0.0.1:" + port, "[::1]:" + port}
	srv := &http.Server{Handler: editor.HomeHandler(editor.HomeOptions{Switcher: sw, Version: version, Hosts: hosts}), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	fmt.Printf("topo serve : accueil http://%s/  (Ctrl+C pour arrêter)\n", ln.Addr())
	stop := func() {
		sh, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if srv.Shutdown(sh) != nil {
			_ = srv.Close()
		}
	}
	select {
	case <-ctx.Done():
		stop()
		return "", nil
	case err := <-errc:
		return "", err
	case d := <-next:
		time.Sleep(300 * time.Millisecond) // la réponse part avant l'arrêt
		stop()
		if d == "" { // déjà à l'accueil
			return serveHome(ctx, addr, sw, version, next)
		}
		return d, nil
	}
}

// parentOf : dossier proposé pour ranger les nouveaux dossiers (celui du dossier ouvert, sinon
// le dossier personnel).
func parentOf(dir string) string {
	if dir != "" {
		return filepath.Dir(dir)
	}
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
