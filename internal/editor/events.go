package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Flux d'événements de l'éditeur (GET /api/events, SSE) :
//
//   - {"type":"change"} : un fichier de l'espace a changé (autre onglet, autre
//     personne, autre instance du service : le miroir vient d'être resynchronisé) ;
//     la page relit ce qu'elle affiche, sans attendre le prochain sondage ;
//   - {"type":"hello","you":"<id>"} puis {"type":"presence","where":…,"people":[…]} :
//     qui d'autre a la même page ouverte (?where=sector:<site>/<secteur>), quand
//     Options.Identify dit qui fait la requête (service hébergé). Sans Identify
//     (croquis serve), pas de présence.
//
// Entre instances, la présence passe par Options.Presence (croquis-host : NOTIFY).

// Person : une personne présente.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PresenceUpdate : les personnes présentes sur une page, vues par une instance.
type PresenceUpdate struct {
	Instance string   `json:"instance"`
	Where    string   `json:"where"`
	People   []Person `json:"people"`
	// Ask : l'instance vient d'accueillir quelqu'un sur cette page ; les autres y
	// répondent par leur propre état (sans attendre le rappel périodique).
	Ask bool `json:"ask,omitempty"`
}

// PresenceBus : partage de la présence entre les instances d'un même espace.
// Publish diffuse l'état local d'une page (et périodiquement tout l'état local) ;
// la fonction donnée à Subscribe reçoit celui des autres instances.
type PresenceBus interface {
	Publish(u PresenceUpdate)
	Subscribe(fn func(PresenceUpdate))
}

// presence : clients du flux et présence connue.
type presence struct {
	mu       sync.Mutex
	instance string
	clients  map[*evClient]struct{}
	remote   map[string]map[string]remoteSet // instance -> where -> personnes
}

type remoteSet struct {
	people []Person
	seen   time.Time
}

type evClient struct {
	ch    chan string
	where string
	who   Person // ID vide : anonyme (pas de présence)
}

// remoteTTL : une présence d'une autre instance non rafraîchie est oubliée.
const remoteTTL = 70 * time.Second

func newPresence() *presence {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &presence{instance: hex.EncodeToString(b), clients: map[*evClient]struct{}{}, remote: map[string]map[string]remoteSet{}}
}

// people : personnes présentes sur where (toutes instances), sans doublon, par nom.
func (p *presence) people(where string) []Person {
	seen := map[string]Person{}
	for c := range p.clients {
		if c.where == where && c.who.ID != "" {
			seen[c.who.ID] = c.who
		}
	}
	now := time.Now()
	for inst, m := range p.remote {
		for w, rs := range m {
			if now.Sub(rs.seen) > remoteTTL {
				delete(m, w)
				continue
			}
			if w == where {
				for _, pp := range rs.people {
					seen[pp.ID] = pp
				}
			}
		}
		if len(m) == 0 {
			delete(p.remote, inst)
		}
	}
	out := make([]Person, 0, len(seen))
	for _, pp := range seen {
		out = append(out, pp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name+out[i].ID < out[j].Name+out[j].ID })
	return out
}

// local : personnes présentes sur where par cette instance seulement.
func (p *presence) local(where string) []Person {
	seen := map[string]Person{}
	for c := range p.clients {
		if c.where == where && c.who.ID != "" {
			seen[c.who.ID] = c.who
		}
	}
	out := make([]Person, 0, len(seen))
	for _, pp := range seen {
		out = append(out, pp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// maxSubscribersPerAccount : flux simultanés d'un même compte (onglets, appareils) : un
// membre ne peut pas occuper toutes les places (maxSubscribers) d'un espace.
const maxSubscribersPerAccount = 16

// count : flux ouverts par le compte id (verrou tenu).
func (p *presence) count(id string) int {
	n := 0
	for c := range p.clients {
		if c.who.ID == id {
			n++
		}
	}
	return n
}

func send(c *evClient, v any) {
	b, _ := json.Marshal(v)
	select {
	case c.ch <- string(b):
	default: // client lent : l'événement suivant le rattrapera
	}
}

// pushWhere envoie la présence de where à ses clients (verrou tenu).
func (p *presence) pushWhere(where string) {
	if where == "" {
		return
	}
	msg := map[string]any{"type": "presence", "where": where, "people": p.people(where)}
	for c := range p.clients {
		if c.where == where {
			send(c, msg)
		}
	}
}

// eventsBus : bus de présence de l'éditeur (nil : une seule instance).
func (s *Server) presenceChanged(where string, ask bool) {
	if where == "" {
		return
	}
	s.pres.pushWhere(where)
	if b := s.opts.Presence; b != nil {
		u := PresenceUpdate{Instance: s.pres.instance, Where: where, People: s.pres.local(where), Ask: ask}
		go func() { defer s.recoverTask("présence"); b.Publish(u) }()
	}
}

// startPresence branche le bus (réception des autres instances, rappel périodique).
func (s *Server) startPresence() {
	b := s.opts.Presence
	if b == nil {
		return
	}
	b.Subscribe(func(u PresenceUpdate) {
		if u.Instance == s.pres.instance || u.Where == "" {
			return
		}
		s.pres.mu.Lock()
		m := s.pres.remote[u.Instance]
		if m == nil {
			m = map[string]remoteSet{}
			s.pres.remote[u.Instance] = m
		}
		m[u.Where] = remoteSet{people: u.People, seen: time.Now()}
		if u.Ask && len(s.pres.local(u.Where)) > 0 {
			s.presenceChanged(u.Where, false) // notre état, pour le nouvel arrivant
		} else {
			s.pres.pushWhere(u.Where)
		}
		s.pres.mu.Unlock()
	})
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.recoverTask("rappel de présence")
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.bg.Done():
				return
			case <-t.C:
			}
			s.pres.mu.Lock()
			wheres := map[string]bool{}
			for c := range s.pres.clients {
				if c.where != "" && c.who.ID != "" {
					wheres[c.where] = true
				}
			}
			var ups []PresenceUpdate
			for w := range wheres {
				ups = append(ups, PresenceUpdate{Instance: s.pres.instance, Where: w, People: s.pres.local(w)})
			}
			s.pres.mu.Unlock()
			for _, u := range ups {
				b.Publish(u)
			}
		}
	}()
}

// notifyChange : un fichier de l'espace a changé (appelé par watch).
func (s *Server) notifyChange() {
	s.pres.mu.Lock()
	defer s.pres.mu.Unlock()
	for c := range s.pres.clients {
		send(c, map[string]string{"type": "change"})
	}
}

// notifyData : l'état du dépôt des données a changé (récupération, envoi) : les pages de l'éditeur relisent /api/publish.
func (s *Server) notifyData() {
	s.pres.mu.Lock()
	defer s.pres.mu.Unlock()
	for c := range s.pres.clients {
		send(c, map[string]string{"type": "data"})
	}
}

// validWhere : identifiant de page, court et sans caractère spécial.
func validWhere(w string) bool {
	if len(w) > 200 {
		return false
	}
	for _, c := range w {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(":/-_.", c)
		if !ok {
			return false
		}
	}
	return true
}

// requester : le compte de la requête (Options.Identify) ; « » sans identification
// (croquis serve : une seule personne).
func (s *Server) requester(r *http.Request) string {
	if s.opts.Identify != nil {
		if id, _, ok := s.opts.Identify(r); ok {
			return id
		}
	}
	return ""
}

// handleAPIEvents : GET /api/events?where=… (flux SSE de l'éditeur).
func (s *Server) handleAPIEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, i18n.T(i18n.WriterLang(w), "flux non supporté"), http.StatusInternalServerError)
		return
	}
	where := r.URL.Query().Get("where")
	if !validWhere(where) {
		http.Error(w, i18n.T(i18n.WriterLang(w), "page invalide"), http.StatusBadRequest)
		return
	}
	c := &evClient{ch: make(chan string, 8), where: where}
	if s.opts.Identify != nil {
		if id, name, ok := s.opts.Identify(r); ok {
			c.who = Person{ID: id, Name: name}
		}
	}
	s.pres.mu.Lock()
	if len(s.pres.clients) >= maxSubscribers || (c.who.ID != "" && s.pres.count(c.who.ID) >= maxSubscribersPerAccount) {
		s.pres.mu.Unlock()
		http.Error(w, i18n.T(i18n.WriterLang(w), "trop de connexions"), http.StatusServiceUnavailable)
		return
	}
	s.pres.clients[c] = struct{}{}
	s.pres.mu.Unlock()
	defer func() {
		s.pres.mu.Lock()
		delete(s.pres.clients, c)
		s.pres.mu.Unlock()
		if c.who.ID != "" {
			s.pres.mu.Lock()
			s.presenceChanged(where, false)
			s.pres.mu.Unlock()
		}
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // frontal : pas de mise en tampon
	hello, _ := json.Marshal(map[string]any{"type": "hello", "you": c.who.ID})
	if _, err := fmt.Fprintf(w, "retry: 2000\n\ndata: %s\n\n", hello); err != nil {
		return
	}
	fl.Flush()
	if c.who.ID != "" && where != "" {
		s.pres.mu.Lock()
		s.presenceChanged(where, true)
		s.pres.mu.Unlock()
	}
	ka := time.NewTicker(20 * time.Second)
	defer ka.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case m := <-c.ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", m); err != nil {
				return
			}
			fl.Flush()
		case <-ka.C:
			if _, err := fmt.Fprint(w, ": ka\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}
