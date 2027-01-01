// Package site génère le site web statique (HTML/CSS/JS sans framework).
package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// CSP est la politique de sécurité du site généré (meta http-equiv). Aucun
// script en ligne ; manifest-src et worker-src nomment, plutôt que de les laisser
// retomber sur default-src, le manifeste et le service worker du mode hors ligne. style-src garde 'unsafe-inline' : les gabarits positionnent
// pastilles, relais et cotations par des attributs style="left:…;--c:…" (des
// dizaines par page) ; les convertir en classes générées alourdirait fortement
// le CSS et casserait les thèmes existants. Le risque est faible : une feuille
// de style en ligne ne peut pas exécuter de script (script-src 'self'), les
// couleurs sont validées au chargement du thème (#rrggbb) et le reste est
// numérique ou échappé par html/template.
const CSP = "default-src 'self'; img-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'"

var headRe = regexp.MustCompile(`(?i)<head[^>]*>`)

// withSecurityMeta insère la CSP et la politique de Referer au début du <head>. weather : la page montre la météo.
func withSecurityMeta(html []byte, weather bool) []byte {
	loc := headRe.FindIndex(html)
	if loc == nil {
		return html
	}
	csp := CSP
	if weather { // la page interroge le service de prévisions (setWeather)
		csp = strings.Replace(csp, "connect-src 'self'", "connect-src 'self' "+WeatherOrigin, 1)
	}
	meta := `<meta http-equiv="Content-Security-Policy" content="` + csp + `">` + "\n" +
		`<meta name="referrer" content="no-referrer">`
	out := make([]byte, 0, len(html)+len(meta)+1)
	out = append(out, html[:loc[1]]...)
	out = append(out, '\n')
	out = append(out, meta...)
	return append(out, html[loc[1]:]...)
}

// withMadeWith garantit la mention « Réalisé avec croquis » sur chaque page : le thème par défaut la
// met dans le pied de page ; une page qui n'a pas de lien vers render.MadeWithURL (gabarit d'un thème
// utilisateur) la reçoit juste avant </body>.
func withMadeWith(html []byte, p *Page) []byte {
	if bytes.Contains(html, []byte(`href="`+render.MadeWithURL+`"`)) {
		return html
	}
	label := p.Labels["made_with"]
	if label == "" {
		label = "Réalisé avec"
	}
	tag := []byte(`<p class="made-with" style="text-align:center;font-size:.75rem;margin:1rem 0">` +
		template.HTMLEscapeString(label) + ` <a href="` + render.MadeWithURL + `">` +
		template.HTMLEscapeString(render.MadeWith()) + "</a></p>\n")
	i := bytes.LastIndex(bytes.ToLower(html), []byte("</body>"))
	if i < 0 {
		return append(html, tag...)
	}
	out := make([]byte, 0, len(html)+len(tag))
	out = append(out, html[:i]...)
	out = append(out, tag...)
	return append(out, html[i:]...)
}

// extensions de fichiers que le thème peut publier dans assets/.
var assetExts = map[string]bool{
	".css": true, ".js": true, ".woff2": true, ".woff": true, ".ttf": true, ".otf": true,
	".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".ico": true,
}

// fontLicense : licence d'une police (web/assets/fonts/OFL*.txt, LICENSE*.txt),
// seul texte publié avec les polices, comme l'exigent l'OFL et la licence Apache.
// Celles des polices ajoutées (fonts/, variante ou thème utilisateur) partent avec elles dans assets/fonts/.
var fontLicense = regexp.MustCompile(`^(web/assets/)?fonts/(OFL|LICENSE)[A-Za-z0-9._-]*\.txt$`)

// multiOnlyAssets : feuilles du thème que seuls les topos à plusieurs sites utilisent ;
// leur contenu est ajouté à assets/theme.css.
var multiOnlyAssets = map[string]bool{"sites.css": true}

// variantCSS : feuille propre à une variante (palette, tailles, dans web/assets/) ; son contenu est ajouté à
// assets/theme.css, après les variables du thème, pour l'emporter sur style.css.
const variantCSS = "variant.css"

// Largeurs du srcset et qualité JPEG du site.
var (
	webWidths = []int{800, 1600, 2400}
	// cutoutWidths : illustrations détourées (PNG, plus lourd que le JPEG) : affichées sur
	// 22 à 28rem, deux largeurs suffisent (écrans standard et haute densité).
	cutoutWidths = []int{700, 1100}
	webQuality   = 80
)

// Largeur de l'image par défaut (src), de celle que le service worker précharge
// (les autres sont mises en cache à la volée) et des vignettes de cartes.
const (
	defaultWidth  = 1600
	precacheWidth = 800
	thumbWidth    = 480
)

// Renderer est le rendu du site statique.
type Renderer struct {
	// NoOffline : ne publie ni service worker ni manifeste (aperçu de l'éditeur :
	// un cache hors ligne y montrerait des pages périmées).
	NoOffline bool
	// PDF : chemin d'un PDF déjà généré à joindre au site (<slug>.pdf à la racine,
	// lien de téléchargement sur l'accueil) ; vide : aucun. Jamais préchargé hors ligne.
	PDF string
	// PDF1955 : le même topo dans le style « 1955 » (render.Version1955), proposé à côté du premier ; vide : aucun.
	PDF1955 string
	// SitePDFs : PDF de chaque site seul (slug -> chemin, voir model.Topo.ForSite), joints
	// dans le dossier du site avec un lien sur sa page ; topos à plusieurs sites seulement.
	SitePDFs map[string]string
	// Booklets : fascicule des voies choisies de chaque site qui en a (slug -> chemin, voir
	// pdf.BookletTopo), joint à côté du PDF du site, proposé à l'accueil et sur la page du site.
	Booklets map[string]string
	// Posters : affiche de chaque site qui en demande une (slug -> chemin, voir model.Topo.PosterTopo), proposée sur sa page.
	Posters map[string]string
	// Covers : miniatures de couverture des PDF (clé "" : le topo complet, sinon le slug
	// du site, BookletCoverKey(slug) pour son fascicule), proposées dans la fenêtre de choix des PDF de l'accueil.
	Covers map[string]string
	// LangPDFs : les mêmes fichiers dans chaque autre langue (langue -> PDF traduits), joints sous
	// <slug>.<langue>.pdf. Une langue absente ou sans PDF reprend ceux de la langue principale.
	LangPDFs map[string]PDFSet
}

// PDFSet : les PDF d'une langue à joindre au site (voir Renderer.PDF, SitePDFs et Covers).
type PDFSet struct {
	PDF      string
	PDF1955  string
	SitePDFs map[string]string
	Booklets map[string]string
	Posters  map[string]string
	Covers   map[string]string
}

// Cover1955 : clé de Covers de la miniature du PDF « 1955 ».
const Cover1955 = "version:1955"

// BookletCoverKey : clé de Covers de la miniature du fascicule des voies choisies d'un site.
func BookletCoverKey(slug string) string { return "choices:" + slug }

// ---- rendu ----

// Render implémente render.Renderer.
func (r Renderer) Render(ctx context.Context, rc *render.Context) error {
	t := rc.Topo
	out := rc.OutDir
	// images calculées en parallèle d'abord ; le rendu les retrouve dans le cache
	if err := render.WarmImages(ctx, rc, webWidths, webQuality); err != nil {
		return err
	}
	if err := render.WarmImages(ctx, rc, []int{thumbWidth}, webQuality); err != nil { // vignettes des cartes
		return err
	}
	// le site est recréé à chaque génération (aucun lien symbolique n'est suivi),
	// sauf images/ : les images inchangées ne sont pas recopiées, les autres sont
	// supprimées une fois le site construit.
	root, err := safefs.ResetDirKeep(out, "images")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	render.WarnUserTheme(rc)
	render.CheckWarningTemplates(rc, "web/sector.html.tmpl")
	langs := t.PublishedLangs()
	drawn, closeTheme, err := render.Version1955(rc)
	if err != nil {
		return err
	}
	defer closeTheme()
	b := &builder{rc: rc, root: root, written: map[string]bool{}, published: map[string]string{}, drawn: drawn}
	page, err := b.build()
	if err != nil {
		return err
	}
	// les autres langues : mêmes images (déjà publiées), pages sous <langue>/
	pages := []*Page{page}
	for _, lang := range langs[1:] {
		lrc := *rc
		lrc.Topo = t.Localized(lang)
		lb := &builder{rc: &lrc, root: root, written: b.written, published: b.published, imgPrefix: "../"}
		if drawn != nil {
			ld := *drawn
			ld.Topo = lrc.Topo
			lb.drawn = &ld
		}
		lp, err := lb.build()
		if err != nil {
			return err
		}
		lp.Dir = lang + "/"
		pages = append(pages, lp)
	}
	if err := safefs.Prune(root, "images", b.written); err != nil {
		return err
	}
	if err := r.publishPDFs(root, page, pages); err != nil {
		return err
	}
	if err := b.copyAssets(string(page.ThemeCSS), page.Multi, page.Topo.Weather); err != nil {
		return err
	}
	tpl, err := loadTemplates(rc.Theme)
	if err != nil {
		return err
	}
	if page.Multi && tpl.Lookup("site") == nil {
		return fmt.Errorf("le thème ne fournit pas le gabarit web/site.html.tmpl, nécessaire pour un topo à plusieurs sites")
	}
	base := t.SiteURL()
	var sitemap []sitemapEntry
	for _, p := range pages {
		p.Offline = !r.NoOffline
		if len(langs) > 1 {
			p.langs = langs
		}
		if err := writePages(rc, tpl, root, p, base, &sitemap); err != nil {
			return err
		}
	}
	if base != "" {
		if err := writeSitemap(root, base, sitemap); err != nil {
			return err
		}
	}
	if page.Offline {
		if err := b.writeOffline(page); err != nil {
			return err
		}
	}
	if page.Multi {
		rc.Logf("site : %s (%d sites, %d secteurs)", filepath.Join(out, "index.html"), len(page.Sites), len(page.Sectors))
	} else {
		rc.Logf("site : %s (%d secteurs)", filepath.Join(out, "index.html"), len(page.Sectors))
	}
	if len(langs) > 1 {
		rc.Logf("site : langues %s", strings.Join(langs, ", "))
	}
	return nil
}

// publishedPDFs : les PDF d'une langue une fois joints au site (liens, tailles, miniatures).
type publishedPDFs struct {
	href     string
	size     int64
	v1955    sitePDF // le PDF « 1955 » (vide : aucun)
	sites    map[string]sitePDF
	booklets map[string]sitePDF
	posters  map[string]sitePDF
	covers   map[string]*Image
}

type sitePDF struct {
	href string
	size int64
}

// publishSet joint au site les PDF d'une langue : suffix est vide pour la langue principale, « .en » pour une
// autre (demo.en.pdf, alpha/demo-alpha.en.pdf, images/pdf-couverture.en.jpg).
func publishSet(root *os.Root, page *Page, set PDFSet, suffix string) (*publishedPDFs, error) {
	t := page.Topo
	out := &publishedPDFs{sites: map[string]sitePDF{}, booklets: map[string]sitePDF{}, posters: map[string]sitePDF{}, covers: map[string]*Image{}}
	var err error
	if set.PDF != "" {
		if out.href, out.size, err = publishPDF(root, set.PDF, t.Slug+suffix+".pdf"); err != nil {
			return nil, err
		}
	}
	if set.PDF1955 != "" {
		if out.v1955.href, out.v1955.size, err = publishPDF(root, set.PDF1955, t.Slug+"-1955"+suffix+".pdf"); err != nil {
			return nil, err
		}
		if out.covers[Cover1955], err = publishCover(root, set.Covers[Cover1955], "pdf-couverture_1955"+suffix); err != nil {
			return nil, err
		}
	}
	if page.Multi {
		for _, sv := range page.Sites {
			if src := set.SitePDFs[sv.Slug]; src != "" {
				h, s, err := publishPDF(root, src, sv.Slug+"/"+t.Slug+"-"+sv.Slug+suffix+".pdf")
				if err != nil {
					return nil, err
				}
				out.sites[sv.Slug] = sitePDF{h, s}
			}
		}
	}
	// fascicules : dans le dossier du site (plusieurs sites), sinon à la racine, sous leur nom de fichier suivi
	// du suffixe de langue (comme les autres PDF : jamais celui d'une langue écrasé par une autre)
	for _, st := range t.Sites {
		src := set.Booklets[st.Slug]
		if src == "" {
			continue
		}
		// le rendu d'une copie traduite porte déjà sa langue (« …-voies-choisies.en.pdf ») : on la retire avant
		// de la remettre, pour ne pas la doubler
		dest := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(src), ".pdf"), suffix) + suffix + ".pdf"
		if page.Multi {
			dest = st.Slug + "/" + dest
		}
		h, s, err := publishPDF(root, src, dest)
		if err != nil {
			return nil, err
		}
		out.booklets[st.Slug] = sitePDF{h, s}
		if out.covers[BookletCoverKey(st.Slug)], err = publishCover(root, set.Covers[BookletCoverKey(st.Slug)], "pdf-couverture_choix_"+st.Slug+suffix); err != nil {
			return nil, err
		}
	}
	// affiches : au même endroit et sous les mêmes règles de nom que les fascicules
	for _, st := range t.Sites {
		src := set.Posters[st.Slug]
		if src == "" {
			continue
		}
		dest := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(src), ".pdf"), suffix) + suffix + ".pdf"
		if page.Multi {
			dest = st.Slug + "/" + dest
		}
		h, s, err := publishPDF(root, src, dest)
		if err != nil {
			return nil, err
		}
		out.posters[st.Slug] = sitePDF{h, s}
	}
	if out.href != "" {
		if out.covers[""], err = publishCover(root, set.Covers[""], "pdf-couverture"+suffix); err != nil {
			return nil, err
		}
		for slug := range out.sites {
			if out.covers[slug], err = publishCover(root, set.Covers[slug], "pdf-couverture-"+slug+suffix); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// publishPDFs joint au site le PDF du topo et ceux de chaque site seul, dans chaque langue, puis prépare la
// fenêtre de choix de l'accueil (le topo complet puis chaque site seul, avec leur couverture). Une langue sans
// PDF traduit propose ceux de la langue principale.
func (r Renderer) publishPDFs(root *os.Root, page *Page, pages []*Page) error {
	main, err := publishSet(root, page, PDFSet{PDF: r.PDF, PDF1955: r.PDF1955, SitePDFs: r.SitePDFs, Booklets: r.Booklets, Posters: r.Posters, Covers: r.Covers}, "")
	if err != nil {
		return err
	}
	byLang := map[string]*publishedPDFs{}
	for _, p := range pages[1:] {
		set, ok := r.LangPDFs[p.Lang]
		if !ok || set.PDF == "" || byLang[p.Lang] != nil {
			continue
		}
		if byLang[p.Lang], err = publishSet(root, page, set, "."+p.Lang); err != nil {
			return err
		}
	}
	for _, p := range pages {
		pub := main
		if l := byLang[p.Lang]; l != nil && p != page {
			pub = l
		}
		up := strings.Repeat("../", strings.Count(p.Dir, "/")) // pages d'une autre langue : un dossier plus bas
		cover := func(key string) *Image {
			c := pub.covers[key]
			if c == nil || up == "" {
				return c
			}
			cc := *c
			cc.Src, cc.Srcset = up+c.Src, up+c.Srcset
			return &cc
		}
		for _, sv := range p.Sites {
			if sp, ok := pub.sites[sv.Slug]; ok {
				sv.PDFHref, sv.PDFSize = up+sp.href, humanSize(sp.size, p.Lang)
			}
			if bp, ok := pub.booklets[sv.Slug]; ok {
				sv.BookletHref, sv.BookletSize = up+bp.href, humanSize(bp.size, p.Lang)
			}
			if pp, ok := pub.posters[sv.Slug]; ok {
				sv.PosterHref, sv.PosterSize = up+pp.href, humanSize(pp.size, p.Lang)
			}
		}
		if pub.href == "" {
			continue
		}
		p.PDFHref, p.PDFSize = up+pub.href, humanSize(pub.size, p.Lang)
		d := &DownloadView{Title: p.Topo.Title, Href: p.PDFHref, Size: p.PDFSize, Caption: p.Labels["pdf_full"], Cover: cover("")}
		if p.Multi {
			d.Caption = fmt.Sprintf("%s · %d %s · %d %s", p.Labels["pdf_full"], len(p.Sites), p.Plural(len(p.Sites), "sites_one", "sites_lc"),
				p.Stats.Routes, p.Plural(p.Stats.Routes, "routes_one", "routes"))
		}
		p.Downloads = append(p.Downloads, d)
		if v := pub.v1955; v.href != "" {
			p.Downloads = append(p.Downloads, &DownloadView{Title: p.Labels["version_1955"], Href: up + v.href, Size: humanSize(v.size, p.Lang),
				Caption: p.Labels["pdf_1955"], Cover: cover(Cover1955)})
		}
		for _, sv := range p.Sites {
			if sv.PDFHref == "" {
				continue
			}
			p.Downloads = append(p.Downloads, &DownloadView{Title: sv.Name, Href: sv.PDFHref, Size: sv.PDFSize, Cover: cover(sv.Slug),
				Caption: fmt.Sprintf("%s · %d %s · %d %s", p.Labels["pdf_site"], sv.NumSectors, p.Plural(sv.NumSectors, "sectors_one", "sectors_lc"),
					sv.NumRoutes, p.Plural(sv.NumRoutes, "routes_one", "routes"))})
		}
		// fascicules des voies choisies, site par site
		for _, st := range p.Topo.Sites {
			bp, ok := pub.booklets[st.Slug]
			if !ok {
				continue
			}
			title := p.Labels["choices"]
			if p.Multi {
				title += " – " + st.Name
			}
			p.Downloads = append(p.Downloads, &DownloadView{Title: title, Href: up + bp.href, Size: humanSize(bp.size, p.Lang), Cover: cover(BookletCoverKey(st.Slug)),
				Caption: fmt.Sprintf("%s · %d %s", p.Labels["pdf_booklet"], st.NumChoices(), p.Labels["choices_lc"])})
		}
	}
	return nil
}

// writePages écrit les pages d'une langue (dans p.Dir) : accueil, index des voies, légende, sites, pages libres
// et secteurs. base : adresse du site (model.Topo.SiteURL), vide si inconnue ; chaque page écrite s'ajoute
// alors au sitemap.
func writePages(rc *render.Context, tpl *template.Template, root *os.Root, page *Page, base string, sitemap *[]sitemapEntry) error {
	t := page.Topo
	if !page.Multi {
		if err := safefs.MkdirAll(root, page.Dir+"secteurs", 0o755); err != nil {
			return err
		}
	}
	write := func(name string, tplName string, p *Page) error {
		p.Alternates = alternates(p, name)
		p.Share = shareView(p, base, page.Dir+name)
		setReports(p)
		setWeather(p)
		if base != "" {
			e := sitemapEntry{Loc: p.Share.URL}
			for i, l := range p.langs {
				href := base + name
				if i > 0 {
					href = base + l + "/" + name
				}
				e.Langs = append(e.Langs, LangLink{Lang: l, Href: href})
			}
			*sitemap = append(*sitemap, e)
		}
		var buf bytes.Buffer
		if err := tpl.ExecuteTemplate(&buf, tplName, p); err != nil {
			return fmt.Errorf("gabarit %s : %w", tplName, err)
		}
		html := buf.Bytes()
		if page.Dir != "" {
			html = sharedFiles(html, p.Root, page.Dir)
		}
		return safefs.WriteFile(root, page.Dir+name, withSecurityMeta(withMadeWith(html, p), p.Weather != nil), 0o644)
	}
	if tpl.Lookup("legende") == nil { // thème personnalisé sans la page Légende : ni page ni liens
		page.Legend = nil
	}
	page.Body = "home"
	if err := write("index.html", "index", page); err != nil {
		return err
	}
	vp := *page
	vp.Body = "routes"
	vp.GradeSteps = gradeSteps(page.Routes)
	vp.Title = page.Labels["route_index"] + " — " + t.Title
	if err := write("voies.html", "voies", &vp); err != nil {
		return err
	}
	if len(page.Legend) > 0 {
		lp := *page
		lp.Body = "legend"
		lp.Title = page.Labels["belay_legend"] + " — " + t.Title
		if err := write("legende.html", "legende", &lp); err != nil {
			return err
		}
	}
	for _, sv := range page.Sites {
		if err := writeGPX(root, page.Dir, t.Site(sv.Slug), page.Multi, page.Labels); err != nil {
			return err
		}
		if page.Multi {
			stp := *page
			stp.Root = "../"
			stp.Body = "site"
			stp.Site = sv
			stp.Title = sv.Name + " — " + t.Title
			if err := write(sv.URL, "site", &stp); err != nil {
				return err
			}
		}
		for _, pv := range sv.Pages {
			if tpl.Lookup("sitepage") == nil {
				rc.Logf("site : le thème ne fournit pas le gabarit « sitepage » (web/site.html.tmpl) : pages du site non publiées")
				break
			}
			pp := *page
			pp.Root = "../"
			pp.Body = "sitepage"
			pp.Site = sv
			pp.SitePage = pv
			pp.Title = pv.Title + " — " + sv.Name + " — " + t.Title
			if !page.Multi {
				pp.Title = pv.Title + " — " + t.Title
			}
			if err := write(pv.URL, "sitepage", &pp); err != nil {
				return err
			}
		}
		for i, s := range sv.Sectors {
			sp := *page
			sp.Root = "../"
			sp.Body = "sector"
			sp.Sector = s
			sp.Site = sv
			sp.Title = s.Name + " — " + t.Title
			if page.Multi {
				sp.Title = s.Name + " — " + sv.Name + " — " + t.Title
			}
			if i > 0 {
				sp.Prev = sv.Sectors[i-1]
			}
			if i < len(sv.Sectors)-1 {
				sp.Next = sv.Sectors[i+1]
			}
			if err := write(s.URL, "sector", &sp); err != nil {
				return err
			}
		}
	}
	return nil
}

// sharedRe : adresse d'un fichier commun à toutes les langues (feuilles, scripts, polices, icônes, manifeste),
// que les gabarits écrivent depuis la racine de la langue.
var sharedRe = regexp.MustCompile(`(href|src)="((?:\.\./)*)(assets/|manifest\.webmanifest")`)

// sharedFiles : dans une page d'une autre langue (dossier dir), les fichiers communs restent ceux de la racine
// du site : leurs adresses, écrites relativement à la racine de la langue (root), remontent d'un dossier de plus.
// Les images, elles, portent déjà ce préfixe (builder.imgPrefix).
func sharedFiles(html []byte, root, dir string) []byte {
	up := strings.Repeat("../", strings.Count(dir, "/"))
	return sharedRe.ReplaceAllFunc(html, func(m []byte) []byte {
		sm := sharedRe.FindSubmatch(m)
		if string(sm[2]) != root {
			return m // adresse d'une autre forme : laissée telle quelle
		}
		return []byte(string(sm[1]) + `="` + root + up + string(sm[3]))
	})
}

type builder struct {
	uids   map[*model.Route]string // voir routeUID
	uidsOf *model.Topo
	rc     *render.Context
	root   *os.Root
	// cached : images (variante précachée, 800 px) que le service worker précharge.
	cached []string
	// published : variante du cache d'images -> fichier déjà publié (dédoublonnage).
	published map[string]string
	// written : fichiers d'images/ de cette génération (les autres sont élagués).
	written map[string]bool
	// imgPrefix : préfixe des adresses d'images (pages d'une autre langue, un dossier plus bas : "../").
	imgPrefix string
	// drawn : le même rendu dans le style « 1955 », proposé en plus (voir version1955.go) ; nil : rien à proposer.
	drawn *render.Context
}

func routeID(num string) string {
	n := strings.ReplaceAll(num, "'", "p")
	n = strings.ReplaceAll(n, "’", "p")
	return "voie-" + model.Slugify(n)
}

var md = goldmark.New(goldmark.WithExtensions(extension.Linkify, AlignExtension), linkPolicy())

func mdBlock(s string) template.HTML {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(s), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(s))
	}
	return template.HTML(buf.String())
}

// mdInline convertit du Markdown en HTML sans le <p> englobant.
func mdInline(s string) template.HTML {
	h := strings.TrimSpace(string(mdBlock(s)))
	h = strings.TrimPrefix(h, "<p>")
	h = strings.TrimSuffix(h, "</p>")
	return template.HTML(h)
}

// publish copie la variante v dans images/ sous <name>-<largeur>.jpg et renvoie
// ce chemin. Une variante déjà publiée (même contenu : deux photos qui partagent
// une source, comme les côtés gauche et droit d'une dalle) n'est copiée qu'une
// fois : les images suivantes pointent vers la première copie.
func (b *builder) publish(name string, v imgproc.Variant) (string, error) {
	key := filepath.Base(v.Path) // nom dans le cache : empreinte de la source, largeur et qualité
	if p, ok := b.published[key]; ok {
		return b.imgPrefix + p, nil
	}
	rel := fmt.Sprintf("images/%s-%d%s", name, v.Width, filepath.Ext(key)) // .jpg, ou .png détouré
	if err := b.rc.Cache.CopyTo(b.root, rel, v); err != nil {
		return "", err
	}
	if b.published == nil {
		b.published = map[string]string{}
	}
	b.published[key] = rel
	b.written[rel] = true
	return b.imgPrefix + rel, nil
}

func (b *builder) images(src, name string) (*Image, error) {
	return b.imagesWith(src, name, false)
}

// photoImages : images d'une photo de secteur, en deux tons si le style le demande (theme.Look.Duotone) ; son schéma
// (un seul SVG) avec le style « 1955 », si la falaise est dessinée. rc : celui de la vue (b.rc ou b.drawn).
func (b *builder) photoImages(rc *render.Context, ph *model.Photo, name string) (*Image, error) {
	if !render.HasDrawing(rc, ph) {
		return b.imagesWith(ph.Abs, name, len(rc.Theme.Look.Duotone) == 2)
	}
	svg, w, h := render.Drawing(rc, ph)
	sum := sha256.Sum256([]byte(svg))
	key := "schema-" + hex.EncodeToString(sum[:])
	rel, ok := b.published[key] // deux secteurs sur la même photo : un seul fichier
	if !ok {
		rel = "images/" + name + "-schema.svg"
		if err := safefs.WriteFile(b.root, rel, []byte(svg), 0o644); err != nil {
			return nil, err
		}
		if b.published == nil {
			b.published = map[string]string{}
		}
		b.published[key], b.written[rel] = rel, true
	}
	rel = b.imgPrefix + rel
	b.cached = append(b.cached, rel)
	return &Image{Src: rel, Srcset: fmt.Sprintf("%s %dw", rel, w), W: w, H: h}, nil
}

func (b *builder) imagesWith(src, name string, duo bool) (*Image, error) {
	vs, err := b.rc.Cache.Variants(src, webWidths, webQuality)
	if err != nil {
		return nil, err
	}
	if duo {
		d := b.rc.Theme.Look.Duotone
		for i := range vs {
			if vs[i], err = b.rc.Cache.Duotone(vs[i], d[0], d[1], webQuality); err != nil {
				return nil, err
			}
		}
	}
	var parts []string
	var def imgproc.Variant
	var defPath, prePath string
	for i, v := range vs {
		rel, err := b.publish(name, v)
		if err != nil {
			return nil, err
		}
		parts = append(parts, fmt.Sprintf("%s %dw", rel, v.Width))
		// image par défaut : la variante 1600 (ou la plus proche) ; précache hors
		// ligne : la variante 800 (ou la plus petite)
		if i == 0 || v.Width <= defaultWidth {
			def, defPath = v, rel
		}
		if i == 0 || v.Width <= precacheWidth {
			prePath = rel
		}
	}
	b.cached = append(b.cached, prePath)
	return &Image{Src: defPath, Srcset: strings.Join(parts, ", "), W: def.Width, H: def.Height}, nil
}

// cutout : variantes détourées (PNG transparent) d'une illustration dessinée sur fond
// blanc, pour le mode sombre ; nil si l'image ne se détoure pas (photo, dessin pleine page).
func (b *builder) cutout(src, name string) (*Image, error) {
	vs, ok, err := b.rc.Cache.Cutout(src, cutoutWidths)
	if err != nil || !ok {
		return nil, err
	}
	var parts []string
	var img Image
	for i, v := range vs {
		rel, err := b.publish(name+"-dark", v)
		if err != nil {
			return nil, err
		}
		parts = append(parts, fmt.Sprintf("%s %dw", rel, v.Width))
		if i == 0 {
			img = Image{Src: rel, W: v.Width, H: v.Height}
			b.cached = append(b.cached, rel) // hors ligne : la plus petite (mode sombre)
		}
	}
	img.Srcset = strings.Join(parts, ", ")
	return &img, nil
}

// sitePage prépare une page libre : texte Markdown et figures (images publiées comme
// les autres, en variantes). Adresse : <site>/page-<nom>.html (topo à un seul site :
// pages/<nom>.html) ; nil pour une page dont le fichier manque (signalé par Check).
func (b *builder) sitePage(st *model.Site, pg *model.SitePage, multi bool) (*PageView, error) {
	if pg.Text == "" && pg.MTime == 0 {
		return nil, nil
	}
	pv := &PageView{Slug: pg.Slug, Title: pg.Title, URL: "pages/" + pg.Slug + ".html"}
	prefix := "page-" + pg.Slug
	if multi {
		pv.URL = st.Slug + "/page-" + pg.Slug + ".html"
		prefix = st.Slug + "-page-" + pg.Slug
	}
	var body strings.Builder
	for i, bl := range pg.Blocks() {
		if bl.Image == "" {
			body.WriteString(string(mdBlock(bl.Text)))
			continue
		}
		img, err := b.images(bl.Image, fmt.Sprintf("%s-%d", prefix, i))
		if err != nil {
			return nil, err
		}
		var parts []string
		for _, s := range strings.Split(img.Srcset, ", ") {
			parts = append(parts, "../"+s) // la page est dans un sous-dossier
		}
		esc := template.HTMLEscapeString
		// taille et position ({moyenne droite}) : classes fig-<taille> fig-<position> (voir style.css) ; une image
		// petite ou moyenne à gauche ou à droite flotte, le texte qui suit l'entoure
		cls, sizes := "page-figure", "(min-width: 900px) 46rem, 100vw"
		if bl.Size != "" {
			cls += " fig-" + bl.Size
			sizes = map[string]string{"small": "(min-width: 900px) 16rem, 33vw", "medium": "(min-width: 900px) 23rem, 50vw", "large": sizes}[bl.Size]
		}
		if bl.Pos != "" {
			cls += " fig-" + bl.Pos
		}
		fmt.Fprintf(&body, `<figure class="%s"><img src="%s" srcset="%s" sizes="%s" width="%d" height="%d" alt="%s" loading="lazy">`,
			cls, esc("../"+img.Src), esc(strings.Join(parts, ", ")), sizes, img.W, img.H, esc(bl.Caption))
		if bl.Caption != "" {
			fmt.Fprintf(&body, "<figcaption>%s</figcaption>", mdInline(bl.Caption))
		}
		body.WriteString("</figure>\n")
	}
	pv.Body = template.HTML(body.String()) //nolint:gosec // HTML produit ici : Markdown filtré (mdBlock) et attributs échappés
	return pv, nil
}

// thumb ajoute au srcset d'une image la variante des vignettes de cartes
// (thumbWidth, sizes ≈ 360 px) ; les largeurs existantes restent toutes.
func (b *builder) thumb(src, name string, img *Image) (*Image, error) {
	vs, err := b.rc.Cache.Variants(src, []int{thumbWidth}, webQuality)
	if err != nil {
		return nil, err
	}
	th := *img
	if len(vs) == 1 && vs[0].Width == thumbWidth { // source plus étroite : sa seule variante est déjà dans le srcset
		rel, err := b.publish(name, vs[0])
		if err != nil {
			return nil, err
		}
		th.Srcset = fmt.Sprintf("%s %dw, %s", rel, vs[0].Width, img.Srcset)
	}
	return &th, nil
}

// copyAssets publie les ressources du thème (web/assets, fonts) dont
// l'extension est autorisée, plus theme.css (variables du thème).
func (b *builder) copyAssets(css string, multi, weather bool) error {
	th := b.rc.Theme
	// theme.css : variables du thème + feuille des topos à plusieurs sites, en un seul
	// fichier (une requête bloquante de moins). Un gabarit de thème utilisateur qui
	// référence encore assets/sites.css continue de la recevoir à part.
	legacySites := false
	if base, err := th.ReadFile("web/base.html.tmpl"); err == nil {
		legacySites = bytes.Contains(base, []byte("assets/sites.css"))
	}
	if multi {
		for name := range multiOnlyAssets {
			if data, err := th.ReadFile("web/assets/" + name); err == nil && strings.HasSuffix(name, ".css") {
				css += "\n" + string(data)
			}
		}
	}
	if weather {
		if data, err := th.ReadFile("web/assets/" + weatherCSS); err == nil {
			css += "\n" + string(data)
		}
	}
	if data, err := th.ReadFile("web/assets/" + variantCSS); err == nil {
		css += "\n" + string(data)
	}
	if err := safefs.WriteFile(b.root, "assets/theme.css", []byte(minifyCSS(css)), 0o644); err != nil {
		return err
	}
	copyOne := func(f, dst string) error {
		ext := strings.ToLower(path.Ext(f))
		if !assetExts[ext] && !fontLicense.MatchString(f) {
			return nil // extension non autorisée : jamais publiée
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return err
		}
		if ext == ".css" {
			data = []byte(minifyCSS(string(data)))
		}
		return safefs.WriteFile(b.root, dst, data, 0o644)
	}
	for _, f := range th.Files("web/assets") {
		if f == "web/assets/"+variantCSS || f == "web/assets/"+weatherCSS {
			continue // fusionnée dans theme.css
		}
		if f == "web/assets/"+weatherAsset && !weather {
			continue // topo sans météo : aucun script de plus
		}
		if multiOnlyAssets[path.Base(f)] && (!multi || !legacySites) {
			continue // fusionnée dans theme.css (topos à plusieurs sites seulement)
		}
		if err := copyOne(f, path.Join("assets", strings.TrimPrefix(f, "web/assets/"))); err != nil {
			return err
		}
	}
	// Les polices du thème embarqué (déclarées par style.css) sont publiées en WOFF2
	// sous-ensemble (web/assets/fonts/) : leurs TTF complets restent pour Typst et
	// l'éditeur, jamais dans le site. Les polices ajoutées par un thème utilisateur
	// sont publiées telles quelles (FontFaceCSS les déclare).
	builtin := map[string]bool{}
	for _, ff := range th.FontFaces() {
		if ff.Builtin {
			builtin[ff.File] = true
		}
	}
	for _, f := range th.Files("fonts") {
		if fontLicense.MatchString(f) {
			// licence d'une police ajoutée ; celles du thème embarqué sont déjà dans web/assets/fonts/
			if _, err := th.ReadFile("web/assets/" + f); err != nil {
				if err := copyOne(f, path.Join("assets", f)); err != nil {
					return err
				}
			}
			continue
		}
		if ext := strings.ToLower(path.Ext(f)); ext != ".ttf" && ext != ".woff2" && ext != ".woff" && ext != ".otf" {
			continue
		}
		if builtin[f] {
			continue
		}
		if err := copyOne(f, path.Join("assets", f)); err != nil {
			return err
		}
	}
	return nil
}

// readMoreView : liste des pages libres d'un site (gabarit « readmore »).
type readMoreView struct {
	Root  string
	Pages []*PageView
	Label string
}

// photoCtx, routeCtx : une photo ou une voie de la page de secteur, avec la page (gabarits
// sector-photo et sector-route). Dup : voie déjà listée dans un sous-secteur précédent (sans id).
type photoCtx struct {
	Page any
	P    *PhotoView
	I    int
}

type routeCtx struct {
	Page any
	R    *RouteView
	Dup  bool
}

func loadTemplates(th *theme.Theme) (*template.Template, error) {
	root := template.New("").Funcs(template.FuncMap{
		"pct":        func(f float64) string { return fmt.Sprintf("%.3f", f) },
		"legendFill": LegendFill,
		"halo":       theme.HaloOn,
		"pano": func(root string, img *Image, caption template.HTML, annots *AnnotSet, sprite template.HTML) panoView {
			return panoView{Root: root, Img: img, Caption: caption, Annots: annots, Sprite: sprite}
		},
		"readmore": func(root string, pages []*PageView, label string) readMoreView {
			return readMoreView{Root: root, Pages: pages, Label: label}
		},
		"photoctx": func(page any, p *PhotoView, i int) photoCtx { return photoCtx{page, p, i} },
		"routectx": func(page any, r *RouteView, dup bool) routeCtx { return routeCtx{page, r, dup} },
		"join":     strings.Join,
		"rel":      func(root, p string) string { return root + p },
		"relset": func(root, set string) string {
			parts := strings.Split(set, ", ")
			for i := range parts {
				parts[i] = root + parts[i]
			}
			return strings.Join(parts, ", ")
		},
	})
	n := 0
	for _, f := range th.Files("web") {
		if !strings.HasSuffix(f, ".tmpl") {
			continue
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if _, err := root.New(filepath.Base(f)).Parse(string(data)); err != nil {
			return nil, fmt.Errorf("%s : %w", f, err)
		}
		n++
	}
	if n == 0 {
		return nil, fmt.Errorf("aucun gabarit web/*.tmpl dans le thème")
	}
	return root, nil
}

// accessView prépare la section « Accès » d'un site : nil sans parking, pied de falaise, sentier ni départ de secteur.
func accessView(st *model.Site, lang string, labels map[string]string) *AccessView {
	if !hasGPX(st) {
		return nil
	}
	av := &AccessView{Labels: labels, GPX: gpxFile}
	for _, ap := range render.AccessPoints(st) {
		av.Points = append(av.Points, pointView(ap.Loc, ap.Kind, labels[pointTitleKey(ap.Kind)], labels["route_"+ap.Kind]))
	}
	if len(st.Trail) > 0 {
		av.Trail = trailLength(st.Trail, lang)
	}
	return av
}

// sectorAccess : départ d'un secteur (page du secteur) ; nil sans `foot:`. gpx : fichier du site, vu de cette page.
func sectorAccess(s *model.Sector, gpx string, labels map[string]string) *AccessView {
	if s.Foot == nil {
		return nil
	}
	return &AccessView{Labels: labels, GPX: gpx, Folded: true,
		Points: []PointView{pointView(s.Foot, "sector", labels["sector_foot"], labels["route_sector"])}}
}

func pointView(l *model.Location, kind, title, route string) PointView {
	return PointView{Kind: kind, Title: title, RouteLabel: route,
		Coords: render.Coords(l), Geo: template.URL(render.GeoURI(l)), //nolint:gosec // URI geo: faite de deux nombres
		Place: render.OSMPlace(l), OSM: render.OSMRoute(l), Google: render.GoogleRoute(l)}
}

func pointTitleKey(kind string) string {
	if kind == "site" {
		return "site_point"
	}
	return kind
}
