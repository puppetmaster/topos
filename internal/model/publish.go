package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Publish : où publier le site du topo depuis l'éditeur (bouton « Publier »).
// Le site est poussé sur une branche dédiée du dépôt (GitHub Pages) : le contenu de la
// branche est remplacé, son historique et ses fichiers non générés (CNAME) conservés.
// L'accès au dépôt est celui du compte GitHub connecté dans l'éditeur (internal/github)
// ou celui de git sur la machine (clé SSH, gestionnaire d'identifiants) : jamais dans
// topo.yaml, et une adresse qui contient un mot de passe ou un jeton est refusée.
type Publish struct {
	// Git : adresse du dépôt (https://github.com/moi/mon-topo.git ou git@github.com:moi/mon-topo.git).
	Git string `yaml:"git"`
	// Branch : branche du site (défaut gh-pages ; jamais main, master ni HEAD).
	Branch string `yaml:"branch,omitempty"`
	// PDF : joindre le PDF au site (lien de téléchargement sur l'accueil).
	PDF bool `yaml:"pdf,omitempty"`
}

// DefaultPagesBranch : branche de publication par défaut.
const DefaultPagesBranch = "gh-pages"

// BranchName : la branche, ou la branche par défaut.
func (p *Publish) BranchName() string {
	if p == nil || p.Branch == "" {
		return DefaultPagesBranch
	}
	return p.Branch
}

var (
	pagesBranchRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,100}$`)
	scpLikeRe     = regexp.MustCompile(`^([A-Za-z0-9._-]+@)?[A-Za-z0-9][A-Za-z0-9.-]*:[A-Za-z0-9._~][A-Za-z0-9._~/-]*$`)
)

// ValidPagesBranch : branche dédiée au site, nom git valide, jamais celle du code.
func ValidPagesBranch(b string) error {
	l := strings.ToLower(b)
	switch {
	case !pagesBranchRe.MatchString(b):
		return i18n.Errorf("branche %q : lettres, chiffres, . _ / - seulement", b)
	case l == "main" || l == "master" || l == "head" || strings.HasPrefix(l, "refs/") || strings.HasPrefix(l, "heads/"):
		return i18n.Errorf("branche %q interdite : choisissez une branche dédiée au site (gh-pages)", b)
	case strings.HasPrefix(b, "-") || strings.HasPrefix(b, "/") || strings.HasPrefix(b, ".") ||
		strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") ||
		strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "/.") || strings.Contains(b, "@{"):
		return i18n.Errorf("branche %q : nom refusé par git", b)
	}
	return nil
}

// ValidPagesRemote : adresse de dépôt sans identifiant secret. Formes acceptées :
// https://hôte/chemin (http aussi), ssh://[utilisateur@]hôte[:port]/chemin,
// utilisateur@hôte:chemin (forme courte de ssh) et un chemin absolu local (dépôt nu).
func ValidPagesRemote(raw string) error {
	if raw == "" {
		return i18n.New("adresse du dépôt vide")
	}
	if len(raw) > 500 || strings.ContainsAny(raw, " \t\r\n\x00\\") || strings.HasPrefix(raw, "-") {
		return i18n.New("adresse du dépôt invalide")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.Path == "" || u.Path == "/" {
			return i18n.New("adresse du dépôt invalide (ex. https://github.com/moi/mon-topo.git)")
		}
		switch u.Scheme {
		case "https", "http":
			if u.User != nil {
				return i18n.New("l'adresse du dépôt ne doit contenir ni identifiant ni jeton : git utilise ceux de la machine")
			}
		case "ssh":
			if _, hasPw := u.User.Password(); hasPw {
				return i18n.New("l'adresse du dépôt ne doit pas contenir de mot de passe")
			}
		default:
			return i18n.Errorf("adresse du dépôt : protocole %q non pris en charge (https ou ssh)", u.Scheme)
		}
		if u.RawQuery != "" || u.Fragment != "" {
			return i18n.New("adresse du dépôt invalide")
		}
		return nil
	}
	if filepath.IsAbs(raw) {
		return nil
	}
	if scpLikeRe.MatchString(raw) {
		return nil
	}
	return i18n.New("adresse du dépôt invalide (ex. https://github.com/moi/mon-topo.git ou git@github.com:moi/mon-topo.git)")
}

// Validate contrôle les réglages de publication.
func (p *Publish) Validate() error {
	if err := ValidPagesRemote(p.Git); err != nil {
		return err
	}
	return ValidPagesBranch(p.BranchName())
}

// FormatURL : premier format qui connaît `url:` (topo.yaml).
const FormatURL = 6

// ValidSiteURL : adresse complète d'un site (http ou https, sans identifiant, requête ni ancre).
func ValidSiteURL(s string) error {
	u, err := url.Parse(s)
	switch {
	case len(s) > 500 || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return i18n.Errorf("adresse du site %q : adresse complète attendue (https://…)", s)
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(s, " \t\n"):
		return i18n.Errorf("adresse du site %q : ni identifiant, ni « ? », ni « # »", s)
	}
	return nil
}

// SiteURL : adresse du site publié, terminée par « / » : `url:` de topo.yaml, sinon celle que devine
// Publish (GitHub Pages) ; vide si elle est inconnue ou invalide. Les aperçus de partage (image, lien) et le
// sitemap en ont besoin : sans elle, le site n'a que des liens relatifs.
func (t *Topo) SiteURL() string {
	u := strings.TrimSpace(t.URL)
	if u == "" {
		u = t.Publish.PagesURL()
	}
	if u == "" || ValidSiteURL(u) != nil {
		return ""
	}
	if !strings.HasSuffix(u, "/") {
		u += "/"
	}
	return u
}

// PagesURL devine l'adresse du site publié pour un dépôt GitHub
// (https://<compte>.github.io/<dépôt>/) ; vide sinon (autre hébergeur, domaine
// personnalisé : l'adresse se règle dans le dépôt).
func (p *Publish) PagesURL() string {
	if p == nil {
		return ""
	}
	var path string
	switch r := p.Git; {
	case strings.Contains(r, "://"):
		u, err := url.Parse(r)
		if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
			return ""
		}
		path = u.Path
	case strings.HasPrefix(r, "git@github.com:"):
		path = strings.TrimPrefix(r, "git@github.com:")
	default:
		return ""
	}
	parts := strings.Split(strings.Trim(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	owner, repo := strings.ToLower(parts[0]), parts[1]
	if strings.EqualFold(repo, owner+".github.io") {
		return "https://" + owner + ".github.io/"
	}
	return "https://" + owner + ".github.io/" + repo + "/"
}

// SaveTopoPublish écrit (p non nil) ou retire (p nil) la clé `publish:` de topo.yaml,
// en gardant le reste du fichier et ses commentaires. modTimeNano : date du fichier
// lu par le client (0 : sans contrôle) ; renvoie la nouvelle date.
func SaveTopoPublish(topoDir string, p *Publish, modTimeNano int64) (int64, error) {
	if p != nil {
		if err := p.Validate(); err != nil {
			return 0, invalid(err)
		}
	}
	path := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if p == nil {
		mapDel(root, "publish")
	} else {
		m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		m.Content = append(m.Content, scalarNode("git", "!!str"), scalarNode(p.Git, "!!str"))
		if p.Branch != "" && p.Branch != DefaultPagesBranch {
			m.Content = append(m.Content, scalarNode("branch", "!!str"), scalarNode(p.Branch, "!!str"))
		}
		if p.PDF {
			m.Content = append(m.Content, scalarNode("pdf", "!!str"), scalarNode("true", "!!bool"))
		}
		mapSet(root, "publish", m, topoKeyOrder)
	}
	return writeDocValid(path, doc, base, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}
