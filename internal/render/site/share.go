package site

import (
	"bytes"
	"encoding/xml"
	"html"
	"html/template"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/safefs"
)

// ShareView : aperçu d'une page quand on partage son lien (balises Open Graph : messageries, réseaux).
// URL et Image sont des adresses complètes, vides quand l'adresse du site est inconnue
// (model.Topo.SiteURL) : les aperçus n'acceptent pas d'adresse relative.
type ShareView struct {
	Title, Description, SiteName, Locale string
	URL                                  string
	Image, ImageAlt                      string
	ImageW, ImageH                       int
}

// shareDescLen : longueur au plus de la description d'un aperçu (les aperçus coupent vers 200 caractères).
const shareDescLen = 200

var tagRe = regexp.MustCompile(`<[^>]*>`)

// shareText : texte d'un fragment HTML, espaces resserrés, coupé à n caractères (« … » en fin).
func shareText(h template.HTML, n int) string {
	return clipText(html.UnescapeString(tagRe.ReplaceAllString(string(h), " ")), n)
}

// clipText : texte brut, espaces resserrés, coupé à n caractères (« … » en fin, après un mot si possible).
func clipText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n-1]
	if i := strings.LastIndexByte(string(r), ' '); i > n/2 {
		return strings.TrimRight(string(r)[:i], " ,;:.") + "…"
	}
	return string(r) + "…"
}

// shareImage : image de l'aperçu d'une page : photo du secteur, panorama ou vignette du site, sinon
// bannière, couverture, panorama ou première image de l'en-tête de l'accueil.
func shareImage(p *Page) *Image {
	if s := p.Sector; s != nil {
		for _, list := range [][]*PhotoView{s.Overview, s.Photos} {
			if len(list) > 0 {
				return &list[0].Image
			}
		}
		if s.Thumb != nil {
			return s.Thumb
		}
	}
	if st := p.Site; st != nil && p.Sector == nil {
		if st.Panorama != nil {
			return st.Panorama
		}
		if st.Thumb != nil {
			return st.Thumb
		}
	}
	for _, im := range []*Image{p.Banner, p.Cover, p.Panorama} {
		if im != nil {
			return im
		}
	}
	if len(p.HeroArt) > 0 {
		return p.HeroArt[0]
	}
	return nil
}

// shareView : aperçu de la page p, écrite sous path (relatif à la racine du site, dossier de la langue
// compris) ; base : adresse du site terminée par « / », vide si inconnue.
func shareView(p *Page, base, path string) ShareView {
	sv := ShareView{Title: p.Title, SiteName: p.Topo.Title, Locale: ogLocale(p.Lang)}
	switch {
	case p.Sector != nil && p.Sector.Description != "":
		sv.Description = shareText(p.Sector.Description, shareDescLen)
	case p.Site != nil && p.Site.Description != "":
		sv.Description = shareText(p.Site.Description, shareDescLen)
	case p.Topo.Subtitle != "":
		sv.Description = clipText(p.Topo.Subtitle, shareDescLen)
	}
	b, err := url.Parse(base)
	if base == "" || err != nil {
		return sv
	}
	sv.URL = b.ResolveReference(&url.URL{Path: path}).String()
	if im := shareImage(p); im != nil {
		// Src est relative au dossier de la langue (les autres langues remontent d'un dossier)
		dir := b.ResolveReference(&url.URL{Path: p.Dir})
		if u, err := url.Parse(im.Src); err == nil {
			sv.Image, sv.ImageAlt, sv.ImageW, sv.ImageH = dir.ResolveReference(u).String(), im.Alt, im.W, im.H
		}
	}
	return sv
}

// ogLocale : langue au format des aperçus (fr_FR, en_GB) ; vide pour une langue sans pays connu.
func ogLocale(lang string) string {
	switch lang {
	case "fr":
		return "fr_FR"
	case "en":
		return "en_GB"
	}
	return ""
}

// sitemapEntry : une page du sitemap et ses équivalents dans les autres langues (hreflang).
type sitemapEntry struct {
	Loc   string
	Langs []LangLink // adresses complètes ; vide pour un site dans une seule langue
}

// writeSitemap écrit sitemap.xml (toutes les pages, avec leurs équivalents dans les autres langues) et,
// pour un site à la racine de son domaine, robots.txt qui l'indique aux moteurs de recherche.
func writeSitemap(root *os.Root, base string, entries []sitemapEntry) error {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	esc := func(s string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(s)) // n'échoue pas sur un bytes.Buffer
		return e.String()
	}
	for _, e := range entries {
		b.WriteString("  <url><loc>" + esc(e.Loc) + "</loc>")
		for _, l := range e.Langs {
			b.WriteString(`<xhtml:link rel="alternate" hreflang="` + esc(l.Lang) + `" href="` + esc(l.Href) + `"/>`)
		}
		b.WriteString("</url>\n")
	}
	b.WriteString("</urlset>\n")
	if err := safefs.WriteFile(root, "sitemap.xml", b.Bytes(), 0o644); err != nil {
		return err
	}
	// robots.txt n'est lu qu'à la racine du domaine : inutile pour un site dans un sous-dossier (GitHub Pages
	// d'un dépôt), dont le sitemap se déclare dans la console du moteur de recherche
	if u, err := url.Parse(base); err == nil && u.Path == "/" {
		return safefs.WriteFile(root, "robots.txt", []byte("User-agent: *\nAllow: /\n\nSitemap: "+base+"sitemap.xml\n"), 0o644)
	}
	return nil
}
