// Package urlpolicy définit les liens acceptés dans le contenu d'un topo
// (Markdown) pour le PDF comme pour le site.
//
// Deux politiques :
//   - Allowed (PDF) : URL absolue http, https ou mailto seulement ; un lien
//     relatif n'a pas de sens dans un PDF imprimé, il reste du texte simple ;
//   - AllowedSite (site) : en plus, liens relatifs (« secteurs/x.html »,
//     « ../x », « x.html »), ancres (« #id ») et chemins nus. Une URL qui porte
//     un schéma doit être http, https ou mailto ; les URL relatives au
//     protocole (« //hôte ») et les antislashs sont refusés.
package urlpolicy

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// Allowed indique si u est un lien absolu à conserver : http, https ou mailto.
// Tout autre schéma (file:, smb:, javascript:, data:…) ou lien sans schéma est
// refusé : le texte du lien reste affiché, sans lien.
func Allowed(u string) bool {
	u = strings.TrimSpace(u)
	if u == "" || strings.ContainsAny(u, "\x00\r\n\t") {
		return false
	}
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch strings.ToLower(p.Scheme) {
	case "http", "https":
		return p.Host != ""
	case "mailto":
		return true
	}
	return false
}

// AllowedSite indique si la destination d'un lien Markdown peut devenir un
// href du site. La destination est d'abord ramenée à ce que verra le
// navigateur : références d'entités HTML (« &colon; », « &#106; ») et échappements
// Markdown résolus, caractères de contrôle et espaces intérieurs refusés.
func AllowedSite(u string) bool {
	u = strings.TrimSpace(u)
	for range 3 { // « &amp;#106; » : décode jusqu'à stabilité
		d := html.UnescapeString(u)
		if d == u {
			break
		}
		u = d
	}
	u = unescapePunct(u)
	u = strings.TrimSpace(u)
	if u == "" {
		return false
	}
	for _, r := range u {
		if r <= 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == ' ' || r == ' ' {
			return false
		}
	}
	if strings.HasPrefix(u, "//") || strings.HasPrefix(u, "\\") || strings.Contains(u, "\\") {
		return false
	}
	if schemeRe.MatchString(u) {
		return Allowed(u)
	}
	// Sans schéma : un « : » avant le premier « / », « ? » ou « # » est un schéma
	// déguisé (« java%53cript: », « %6Aavascript: ») : refusé.
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		if strings.Contains(u[:i], ":") {
			return false
		}
	} else if strings.Contains(u, ":") {
		return false
	}
	_, err := url.Parse(u)
	return err == nil
}

// unescapePunct retire l'antislash devant une ponctuation ASCII (échappement Markdown).
func unescapePunct(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
