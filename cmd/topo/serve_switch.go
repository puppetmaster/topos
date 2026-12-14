package main

import (
	"context"
	"errors"
	"fmt"
	"net"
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
// réseau, seuls les dossiers récents sont proposés.
func serveLoop(ctx context.Context, base editor.Options) error {
	dir, err := filepath.Abs(base.Dir)
	if err != nil {
		return err
	}
	recents := recent.Default()
	next := make(chan string, 1)
	var mu sync.Mutex
	cur, token := dir, ""
	sw := &editor.LocalSwitcher{
		Recent:      recents,
		Current:     func() string { mu.Lock(); defer mu.Unlock(); return cur },
		PathAllowed: loopbackAddr(base.Addr),
		Parent:      filepath.Dir(dir),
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
	ready := base.Ready
	for {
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
			sw.Parent = filepath.Dir(d)
			fmt.Println("topo serve : ouverture de", d)
		}
	}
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
