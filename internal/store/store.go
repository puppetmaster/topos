// Package store définit le stockage des documents texte d'un espace (bibliothèque
// ou topo autonome) : YAML et Markdown, adressés par un chemin logique relatif à la
// racine de l'espace (« sites/demo/sectors/01-a.yaml »), chacun avec une version.
//
// Deux implémentations sont prévues (voir docs/hebergement.md) : fsstore, le
// dossier sur disque (le fonctionnement autonome de topo, seul utilisé par
// cmd/croquis), et plus tard une base PostgreSQL pour le service hébergé. Le paquet
// ne dépend d'aucune bibliothèque extérieure.
package store

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"strings"
)

// Version : jeton opaque de la version d'un document. Disque : date de
// modification en nanosecondes, en décimal (le champ mtime de l'éditeur) ; base :
// numéro de version. Deux versions ne se comparent que par égalité.
type Version string

const (
	// Absent : version de base d'une création (Write échoue avec ErrExists si le
	// document existe déjà).
	Absent Version = ""
	// Any : écriture sans contrôle (crée ou remplace, quelle que soit la version).
	Any Version = "*"
)

// Erreurs communes à toutes les implémentations.
var (
	ErrNotFound = i18n.New("document introuvable")
	// ErrConflict : le document a changé depuis la version donnée (ou change pendant la lecture).
	ErrConflict = i18n.New("le fichier a été modifié en dehors de l'éditeur")
	ErrExists   = i18n.New("le document existe déjà")
	ErrBadPath  = i18n.New("chemin de document invalide")
	// ErrQuota : l'écriture dépasserait l'espace alloué (service hébergé).
	ErrQuota = i18n.New("espace de stockage plein : supprimez des photos ou demandez plus de place à l'administrateur du service")
)

// Entry : une entrée d'un dossier logique.
type Entry struct {
	Name    string // nom seul (dernier élément du chemin)
	Dir     bool
	Size    int64
	Version Version // vide pour un dossier
}

// Store : documents texte d'un espace.
type Store interface {
	// Read renvoie le contenu et sa version ; ErrNotFound si le document n'existe pas.
	Read(ctx context.Context, path string) ([]byte, Version, error)
	// Write remplace le document si sa version est encore base (ErrConflict sinon) ;
	// base Absent : création seulement (ErrExists) ; base Any : sans contrôle.
	// Contenu identique à l'actuel : rien n'est écrit et la version lue est renvoyée.
	Write(ctx context.Context, path string, data []byte, base Version) (Version, error)
	// Delete supprime le document s'il a encore la version base (Any : sans contrôle) ;
	// ErrNotFound s'il n'existe pas.
	Delete(ctx context.Context, path string, base Version) error
	// Rename déplace un document ou un dossier (et son contenu) ; ErrNotFound si from
	// n'existe pas, ErrExists si to existe déjà, ErrBadPath si to est from ou dessous.
	// Les dossiers parents de to doivent exister.
	// Les versions des documents déplacés ne changent pas.
	Rename(ctx context.Context, from, to string) error
	// RemoveAll supprime un dossier et tout son contenu (ou un document) ; absent : sans erreur.
	RemoveAll(ctx context.Context, dir string) error
	// Mkdir crée le dossier dir et ses parents ; existant : sans erreur. Sans effet là
	// où les dossiers sont implicites (base de données), mais List les montre ensuite.
	Mkdir(ctx context.Context, dir string) error
	// List renvoie les entrées directes du dossier logique dir ("" : la racine),
	// triées par nom ; ErrNotFound si le dossier n'existe pas.
	List(ctx context.Context, dir string) ([]Entry, error)
	// Tx exécute fn avec un accès exclusif à l'espace pour les écritures enchaînées.
	// Une implémentation transactionnelle annule tout si fn échoue ; le disque ne le
	// peut pas (l'appelant défait lui-même ce qu'il a fait, comme aujourd'hui).
	Tx(ctx context.Context, fn func(Store) error) error
}

// CleanPath vérifie un chemin logique : relatif, séparateur « / », sans élément
// vide, « . » ou « .. », sans barre inverse ni caractère de contrôle. dir autorise
// le chemin vide (la racine).
func CleanPath(p string, dir bool) (string, error) {
	if p == "" {
		if dir {
			return "", nil
		}
		return "", ErrBadPath
	}
	if len(p) > 1024 || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") {
		return "", ErrBadPath
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return "", ErrBadPath
		}
		for _, c := range part {
			if c < 0x20 || c == 0x7f {
				return "", ErrBadPath
			}
		}
	}
	return p, nil
}

// Within indique si p est dir lui-même ou se trouve dessous (chemins logiques nettoyés).
// Rename refuse de déplacer un dossier dans lui-même (ErrBadPath), comme le disque.
func Within(dir, p string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }
