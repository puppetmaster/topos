package model

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/puppetmaster/topos/internal/i18n"
)

// FormatReport : premier format qui connaît `report:` (topo.yaml).
const FormatReport = 9

// MaxReport borne la valeur de `report:`.
const MaxReport = 500

// Report : où arrivent les erreurs que signalent les visiteurs du site (`report:` de topo.yaml). Une seule des
// trois formes est remplie ; toutes vides : pas de lien « Signaler ».
type Report struct {
	Email  string // adresse e-mail : le lien ouvre un message déjà rempli
	Issues string // page « nouveau ticket » d'un dépôt GitHub ou Codeberg, remplie elle aussi
	Form   string // autre adresse (formulaire en ligne) : ouverte telle quelle
}

// emailRe : adresse simple. Ni « ? », ni « & », ni « % » : elle part telle quelle dans un lien mailto:.
var emailRe = regexp.MustCompile(`^[A-Za-z0-9._+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}$`)

// repoPathRe : dépôt (/compte/dépôt), avec ou sans sa page de tickets.
var repoPathRe = regexp.MustCompile(`^/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+?)(\.git)?(/issues(/new)?)?/?$`)

// ParseReport lit la valeur de `report:` : adresse e-mail, dépôt GitHub ou Codeberg, ou adresse d'un formulaire.
func ParseReport(s string) (Report, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return Report{}, nil
	case len(s) > MaxReport:
		return Report{}, i18n.Errorf("signalement : %d caractères au plus", MaxReport)
	case emailRe.MatchString(s):
		return Report{Email: s}, nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(s, " \t\r\n") {
		return Report{}, i18n.Errorf("signalement %q : adresse e-mail ou adresse complète (https://…) attendue", s)
	}
	if h := strings.TrimPrefix(strings.ToLower(u.Host), "www."); h == "github.com" || h == "codeberg.org" {
		if m := repoPathRe.FindStringSubmatch(u.Path); m != nil {
			return Report{Issues: "https://" + h + "/" + m[1] + "/" + m[2] + "/issues/new"}, nil
		}
	}
	return Report{Form: s}, nil
}

// Link : adresse du lien de signalement, avec l'objet et le texte du message quand la destination les accepte ;
// vide sans destination.
func (r Report) Link(subject, body string) string {
	// « + » vaut une espace dans une requête web, pas dans un lien mailto: : %20 convient aux deux
	esc := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	switch {
	case r.Email != "":
		return "mailto:" + r.Email + "?subject=" + esc(subject) + "&body=" + esc(strings.ReplaceAll(body, "\n", "\r\n"))
	case r.Issues != "":
		return r.Issues + "?title=" + esc(subject) + "&body=" + esc(body)
	}
	return r.Form
}
