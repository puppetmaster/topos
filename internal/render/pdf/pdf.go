// Package pdf génère build/pdf/data.json puis appelle typst pour produire le PDF.
package pdf

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/qr"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// DefaultTypstTimeout est la durée maximale d'un appel à typst.
const DefaultTypstTimeout = 5 * time.Minute

func typstTimeout(rc *render.Context) time.Duration {
	if rc.TypstTimeout > 0 {
		return rc.TypstTimeout
	}
	if v := os.Getenv("TOPO_TYPST_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return DefaultTypstTimeout
}

// MaxPreviewPages : nombre maximal de pages rendues par un aperçu.
const MaxPreviewPages = 12

// Scopes de data.json (champ "scope", lu par le gabarit) ; "" = document complet.
const (
	ScopeFront  = "front"
	ScopeSector = "sector"
	ScopeSample = "sample"
	// ScopePage : une page libre d'un site seule (« page:<site>/<page> »), aperçu de l'éditeur de pages.
	ScopePage = "page"
)

// ParseScope décode rc.PDFScope : "" (complet), "front", "sample", "sector:<slug>"
// ou "sector:<site>/<slug>" (identifiants valides ; le site est facultatif tant
// que le slug du secteur est unique dans le topo). Pour ce dernier, slug vaut
// « <site>/<slug> ».
func ParseScope(s string) (kind, slug string, err error) {
	switch {
	case s == "":
		return "", "", nil
	case s == ScopeFront || s == ScopeSample:
		return s, "", nil
	case strings.HasPrefix(s, "sector:"):
		slug = strings.TrimPrefix(s, "sector:")
		for _, part := range strings.Split(slug, "/") {
			if !model.ValidSlug(part) || strings.Count(slug, "/") > 1 {
				return "", "", fmt.Errorf("périmètre : identifiant de secteur invalide %q", slug)
			}
		}
		return ScopeSector, slug, nil
	}
	if rest, ok := strings.CutPrefix(s, "page:"); ok {
		site, pg, ok := strings.Cut(rest, "/")
		if !ok || !model.ValidSlug(site) || !model.ValidSlug(pg) {
			return "", "", fmt.Errorf("périmètre : page invalide %q (page:<site>/<page>)", rest)
		}
		return ScopePage, rest, nil
	}
	return "", "", fmt.Errorf("périmètre inconnu %q (front, sample, sector:<slug>, sector:<site>/<slug> ou page:<site>/<page>)", s)
}

// sampleSector choisit le secteur le plus représentatif du thème : parmi ceux
// qui ont une photo portant au moins un tracé, celui dont les voies couvrent le
// plus de bandes de cotation (le premier en cas d'égalité) ; à défaut, le
// premier qui a une photo, sinon le premier.
// findScopeSector retrouve le secteur d'un périmètre « sector:<slug> » ou
// « sector:<site>/<slug> ».
func findScopeSector(t *model.Topo, slug string) (*model.Sector, error) {
	if site, sec, ok := strings.Cut(slug, "/"); ok {
		if st := t.Site(site); st != nil {
			if s := st.Sector(sec); s != nil {
				return s, nil
			}
		}
		return nil, fmt.Errorf("secteur %q introuvable", slug)
	}
	switch refs := t.FindSectors(slug); len(refs) {
	case 0:
		return nil, fmt.Errorf("secteur %q introuvable", slug)
	case 1:
		return refs[0].Sector, nil
	}
	return nil, fmt.Errorf("plusieurs sites ont un secteur %q : précisez « <site>/%s »", slug, slug)
}

func sampleSector(secs []*model.Sector) *model.Sector {
	var best, withPhoto *model.Sector
	bestN := 0
	for _, s := range secs {
		if len(s.Photos) == 0 {
			continue
		}
		if withPhoto == nil {
			withPhoto = s
		}
		bands := map[string]bool{}
		drawn := false
		for _, r := range s.Routes {
			bands[r.Parsed.Band] = true
			if r.Drawn() {
				drawn = true
			}
		}
		if drawn && len(bands) > bestN {
			best, bestN = s, len(bands)
		}
	}
	switch {
	case best != nil:
		return best
	case withPhoto != nil:
		return withPhoto
	case len(secs) > 0:
		return secs[0]
	}
	return nil
}

// Images du PDF : le plus grand côté borné à pdfMaxSide pixels (une photo pleine largeur
// d'une page A4 paysage garde ≈ 190 dpi ; une photo en hauteur, réduite pour tenir dans
// la page, n'a pas besoin de plus), JPEG qualité pdfQuality. Le PDF de 4 sites passe
// ainsi de 54 Mo à 24 Mo, sans différence visible même en gros plan à 300 dpi.
const (
	pdfMaxSide  = 2000
	pdfQuality  = 78
	previewSide = 1800 // un aperçu n'a pas besoin de la pleine définition
	// imprimé : 300 dpi environ pour une photo pleine largeur d'une page A4 paysage
	printSide    = 3600
	printQuality = 90
)

// imageSize : plus grand côté et qualité JPEG des images du PDF.
func imageSize(rc *render.Context) (side, quality int) {
	switch {
	case rc.PreviewPPI > 0:
		return previewSide, pdfQuality
	case rc.Print != nil:
		return printSide, printQuality
	}
	return pdfMaxSide, pdfQuality
}

// pdfWidth : largeur cible d'une image pour que son plus grand côté fasse au plus
// side pixels (side si ses dimensions sont illisibles : la lecture échouera ensuite).
func pdfWidth(src string, side int) int {
	cfg, _, err := imgproc.ProbeFile(src)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Height <= cfg.Width {
		return side
	}
	return max(1, side*cfg.Width/cfg.Height)
}

// Renderer est le rendu PDF (via Typst).
type Renderer struct {
	// Cover : produit aussi <slug>-cover.png, la première page en petite image
	// (miniature de la couverture, pour le choix des PDF sur le site web).
	Cover bool
	// PhotoWidths : non nul, la mise en page est seulement mesurée (typst query, rien
	// n'est produit) et la largeur de chaque photo dans le PDF, en points, y est écrite
	// (identifiant de photo -> largeur). Un gabarit qui ne la publie pas laisse la table vide.
	PhotoWidths map[string]float64
	// BeforeCompile, s'il est défini, est appelé quand les fichiers de Typst (data.json,
	// topo.typ, images, polices) sont écrits, juste avant la compilation. Renvoyer
	// ErrSkipCompile arrête le rendu sans erreur et sans compiler (un aperçu déjà en cache).
	BeforeCompile func(rc *render.Context) error
}

// PhotoWidthLabel : étiquette des métadonnées (id, w) que draw-photo publie pour chaque photo.
const PhotoWidthLabel = "<topo-photo-w>"

// ErrSkipCompile : valeur que renvoie Renderer.BeforeCompile pour éviter la compilation.
var ErrSkipCompile = errors.New("compilation inutile")

// CoverPPI : résolution de la miniature de couverture (A4 paysage : environ 470 × 330 px).
const CoverPPI = 40

// Name implémente render.Renderer.
func (Renderer) Name() string { return "pdf" }

// Render implémente render.Renderer.
func (r Renderer) Render(ctx context.Context, rc *render.Context) error {
	// build/pdf est recréé à chaque génération (comme build/site) : tout ce qui
	// s'y trouvait, liens symboliques compris, est supprimé sans être suivi.
	// Seul img/ survit : les images inchangées ne sont pas recopiées, les autres
	// sont supprimées une fois les données construites.
	if rc.PDFScope == "" && rc.PreviewPPI == 0 {
		// préchauffage parallèle du cache, à la largeur propre à chaque image
		if rc.Cache != nil {
			var jobs []imgproc.Job
			side, q := imageSize(rc)
			for _, src := range render.ImageSources(rc.Topo) {
				jobs = append(jobs, imgproc.Job{Src: src, Widths: []int{pdfWidth(src, side)}, Quality: q})
			}
			_ = rc.Cache.Warm(ctx, jobs, 0) // erreurs d'image : rapportées par le rendu
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}
	root, err := safefs.ResetDirKeep(rc.OutDir, "img")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	rc.Out = root
	defer func() { rc.Out = nil }()
	render.CheckWarningTemplates(rc, "typst/topo.typ")
	data, err := BuildData(rc)
	if err == nil {
		err = safefs.Prune(root, "img", data.written)
	}
	if err != nil {
		return err
	}
	js, err := json.MarshalIndent(data, "", " ")
	if err != nil {
		return err
	}
	if err := safefs.WriteFile(root, "data.json", js, 0o644); err != nil {
		return err
	}
	// Gabarit(s) Typst du thème, à côté de data.json, avec leurs sous-dossiers (paquets embarqués
	// dans typst/vendor/, importés par chemin relatif : Typst n'a pas accès aux paquets en ligne) ;
	// polices.
	for _, f := range rc.Theme.Files("typst") {
		b, err := rc.Theme.ReadFile(f)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path.Clean(f), "typst/")
		if err := safefs.WriteFile(root, rel, b, 0o644); err != nil {
			return err
		}
	}
	if err := rc.Theme.Export("fonts", root); err != nil {
		return err
	}
	if err := copyCoverFonts(rc, data); err != nil {
		return err
	}
	typst, err := TypstPath()
	if err != nil {
		return fmt.Errorf("typst introuvable (nécessaire pour le PDF ; à côté de croquis, dans le PATH ou TOPO_TYPST) : %w", err)
	}
	// Dossiers de paquets vides : un gabarit de thème ne peut rien importer de local.
	pkgs := ".packages"
	for _, d := range []string{pkgs + "/local", pkgs + "/cache"} {
		if err := safefs.MkdirAll(root, d, 0o755); err != nil {
			return err
		}
	}
	out := rc.Topo.Slug + ".pdf"
	if r.BeforeCompile != nil {
		if err := r.BeforeCompile(rc); errors.Is(err, ErrSkipCompile) {
			return nil
		} else if err != nil {
			return err
		}
	}
	if rc.Print != nil && rc.PreviewPPI == 0 && r.PhotoWidths == nil {
		return renderPrint(ctx, rc, root, data, typst)
	}
	args := append([]string{"compile"}, typstCommon(rc.OutDir)...)
	if rc.PreviewPPI > 0 && r.PhotoWidths == nil {
		// aperçu : une image par page, au plus MaxPreviewPages
		out = "p-{0p}.png"
		args = append(args, "--format", "png", "--ppi", strconv.Itoa(rc.PreviewPPI),
			"--pages", "1-"+strconv.Itoa(MaxPreviewPages))
	}
	if r.PhotoWidths != nil {
		// mesure seule : même mise en page, sans export
		args[0] = "query"
		args = append(args, "--field", "value", "topo.typ", PhotoWidthLabel)
	} else {
		args = append(args, "topo.typ", out)
	}
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	cmd := exec.CommandContext(tctx, typst, args...)
	cmd.Dir = rc.OutDir
	cmd.Env = typstEnv()
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	if err := cmd.Run(); err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("typst compile : délai dépassé (%s) ; TOPO_TYPST_TIMEOUT ou --typst-timeout pour l'allonger", typstTimeout(rc))
		}
		return fmt.Errorf("typst compile : %w\n%s", err, stderr.String())
	}
	if s := strings.TrimSpace(stderr.String()); s != "" {
		rc.Logf("typst : %s", s)
	}
	if r.PhotoWidths != nil {
		var ms []struct {
			ID string  `json:"id"`
			W  float64 `json:"w"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &ms); err != nil {
			return fmt.Errorf("typst query : %w", err)
		}
		for _, m := range ms {
			if _, seen := r.PhotoWidths[m.ID]; !seen && m.ID != "" && m.W > 0 {
				r.PhotoWidths[m.ID] = m.W
			}
		}
		return nil
	}
	if rc.PreviewPPI == 0 {
		rc.Logf("PDF : %s", filepath.Join(rc.OutDir, out))
	}
	if r.Cover && rc.PreviewPPI == 0 {
		// miniature : la première page seulement, en PNG (deuxième passe de Typst)
		cargs := append(append([]string{}, args[:len(args)-2]...), "--format", "png", "--pages", "1",
			"--ppi", strconv.Itoa(CoverPPI), "topo.typ", rc.Topo.Slug+"-cover.png")
		cctx, ccancel := context.WithTimeout(ctx, typstTimeout(rc))
		defer ccancel()
		cc := exec.CommandContext(cctx, typst, cargs...)
		cc.Dir, cc.Env = rc.OutDir, cmd.Env
		var cerr bytes.Buffer
		cc.Stderr = &cerr
		if err := cc.Run(); err != nil {
			return fmt.Errorf("typst (miniature de couverture) : %w\n%s", err, cerr.String())
		}
	}
	return nil
}

// ---- données passées au gabarit Typst ----

// Data est le contenu de data.json.
type Data struct {
	written  map[string]bool // fichiers img/ de cette génération (non sérialisé)
	Title    string          `json:"title"`
	Subtitle string          `json:"subtitle"`
	Date     string          `json:"date"`
	Scope    string          `json:"scope,omitempty"` // aperçu partiel : front | sector | sample ; cover : couverture imprimée (absent : complet)
	// Print : PDF pour une imprimerie (absent : à l'écran).
	Print       *PrintData        `json:"print,omitempty"`
	Lang        string            `json:"lang"`
	License     string            `json:"license"`
	LicenseURL  string            `json:"license_url"`
	Paper       string            `json:"paper"`
	Orientation string            `json:"orientation"`
	Labels      map[string]string `json:"labels"`
	Fonts       theme.Fonts       `json:"fonts"`
	// Style : allure du PDF (échelle, marges, coins des photos, titres, pied de page, pages portrait).
	Style theme.PDFStyle `json:"style"`
	// PitchHalo : halo des grandes voies (absent : aucun).
	PitchHalo  *theme.Halo       `json:"pitch_halo,omitempty"`
	Colors     map[string]string `json:"colors"`
	Bands      []Band            `json:"bands"`
	Cover      string            `json:"cover"`
	CoverTitle bool              `json:"cover_title"`
	// CoverArt : images de la couverture générée (sans image de couverture) : le panorama
	// du topo ou d'un site, sinon jusqu'à quatre photos de secteurs différents ; vide : aplat.
	CoverArt []Panorama `json:"cover_art"`
	// CoverDesign : couverture faite d'une image (sans rien écrit dessus) et des textes composés dans
	// l'éditeur ; absente : couverture générée (CoverArt, titre sur un cartouche).
	CoverDesign *CoverData   `json:"cover_design,omitempty"`
	Panorama    *Panorama    `json:"panorama"`
	Intro       string       `json:"intro"`
	Authors     []Credit     `json:"authors"`
	Openers     []string     `json:"openers"`
	Sectors     []Sector     `json:"sectors"`
	Index       []IndexEntry `json:"index"`
	// Sites : présent seulement pour un topo à plusieurs sites (absent avec un
	// seul : data.json est alors celui d'avant les sites). Chaque secteur et
	// chaque entrée d'index porte le slug de son site ("site").
	Sites []Site `json:"sites,omitempty"`
	// DraftSites : noms des sites en construction (Topo.DraftSites), nommés grisés dans la table des sites.
	DraftSites []string `json:"draft_sites,omitempty"`
	// Pages : topo à un seul site (et PDF d'un site seul) : ses pages libres, après la présentation.
	Pages []Page `json:"pages,omitempty"`
	// Warnings : avertissement du site pour un topo à un seul site (page de
	// présentation) ; absent sans avertissement, comme les autres champs d'avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Access   *Access    `json:"access,omitempty"`
	// Pictos : SVG autonome de chaque pictogramme (internal/picto).
	Pictos map[string]string `json:"pictos"`
}

// CoverData : couverture composée : image (cadrée sur Focus), fond sans image, textes.
type CoverData struct {
	Image string      `json:"image"`
	W     int         `json:"w"`
	H     int         `json:"h"`
	Focus [2]float64  `json:"focus"`
	Color string      `json:"color"` // vide : couleur d'accent
	Texts []CoverText `json:"texts"`
	// Shapes : formes et tracés (model.CoverShape), dans l'ordre du dessin.
	Shapes []model.CoverShape `json:"shapes"`
}

// CoverText : un texte de couverture (model.CoverText, valeurs par défaut appliquées).
type CoverText struct {
	Text    string  `json:"text"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	Size    float64 `json:"size"`
	Font    string  `json:"font"` // vide : police des titres
	Bold    bool    `json:"bold"`
	Italic  bool    `json:"italic"`
	Align   string  `json:"align"`
	Color   string  `json:"color"`
	Outline string  `json:"outline"`
	Shadow  bool    `json:"shadow"`
}

// PrintData : réglages de l'imprimé passés au gabarit (mm).
type PrintData struct {
	Part    string  `json:"part"` // interior | cover
	Bleed   float64 `json:"bleed"`
	Binding float64 `json:"binding"`
	Spine   float64 `json:"spine"`
}

// Access : accès d'un site sur sa page d'ouverture (ou sur la page des secteurs d'un
// topo à un seul site) : parking et pied de la falaise en clair, code QR de l'itinéraire.
// Absent sans aucune coordonnée.
type Access struct {
	// Points : parking et pied de la falaise (la position du site est déjà écrite
	// sur la page d'ouverture).
	Points []AccessPt `json:"points"`
	// RouteLabel : « Itinéraire vers le parking » ; URL : lien codé dans le QR.
	RouteLabel string `json:"route_label"`
	Hint       string `json:"hint"` // « Scannez pour ouvrir l'itinéraire »
	URL        string `json:"url"`
	// QR : lignes de modules, « 1 » sombre, « 0 » clair (sans zone de silence).
	QR []string `json:"qr"`
}

// AccessPt : un point nommé et ses coordonnées.
type AccessPt struct {
	Label  string `json:"label"`
	Coords string `json:"coords"`
}

// buildAccess prépare l'accès d'un site : nil sans coordonnées. Le QR code le lien
// d'itinéraire OpenStreetMap vers le parking, à défaut le pied de la falaise, à
// défaut la position du site.
func buildAccess(st *model.Site, lang string) (*Access, error) {
	target := render.RouteTarget(st)
	if target == nil {
		return nil, nil
	}
	lb := accessLabels(lang)
	a := &Access{Points: []AccessPt{}, RouteLabel: lb["route_"+target.Kind], Hint: lb["qr_hint"]}
	for _, p := range render.AccessPoints(st) {
		if p.Kind != "site" {
			a.Points = append(a.Points, AccessPt{lb[p.Kind], render.Coords(p.Loc)})
		}
	}
	a.URL = render.OSMRoute(target.Loc)
	mat, err := qr.Encode(a.URL)
	if err != nil {
		return nil, fmt.Errorf("code QR du site %s : %w", st.Name, err)
	}
	for _, row := range mat {
		var b strings.Builder
		for _, d := range row {
			if d {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		a.QR = append(a.QR, b.String())
	}
	return a, nil
}

// accessLabels : libellés du bloc d'accès (data.json sans coordonnées : inchangé).
func accessLabels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{
			"parking": "Parking", "foot": "Pied de la falaise", "site": "Site",
			"route_parking": "Itinéraire vers le parking", "route_foot": "Itinéraire vers le pied de la falaise",
			"route_site": "Itinéraire vers le site", "qr_hint": "Scannez pour ouvrir l'itinéraire",
		}
	}
	return map[string]string{
		"parking": "Parking", "foot": "Foot of the cliff", "site": "Site",
		"route_parking": "Directions to the parking", "route_foot": "Directions to the foot of the cliff",
		"route_site": "Directions to the site", "qr_hint": "Scan to open the directions",
	}
}

// WarnItem : une ligne de bandeau d'interdiction. Prefix (« Voies 11, 12 », texte
// brut) est vide pour un site ou un secteur ; Text est du balisage Typst.
type WarnItem struct {
	Scope  string `json:"scope"`
	Prefix string `json:"prefix,omitempty"`
	Text   string `json:"text"`
}

// warnItems convertit les avertissements d'un secteur pour le gabarit.
func warnItems(items []render.WarningItem, lang string) []WarnItem {
	var out []WarnItem
	for _, w := range items {
		out = append(out, WarnItem{Scope: w.Scope, Prefix: w.Prefix(lang), Text: mdtypst.Inline(w.Text)})
	}
	return out
}

// Site : un site d'un topo à plusieurs sites, avec l'ouverture de ses pages.
type Site struct {
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Approach    string    `json:"approach"`
	Panorama    *Panorama `json:"panorama"`
	// Position : « 45.1234, 6.5678 » (texte libre pour la page d'ouverture) ; vide sans location.
	Position  string `json:"position"`
	MapURL    string `json:"map_url"`
	NumRoutes int    `json:"num_routes"`
	// Sectors : slugs des secteurs du site (le détail est dans data.sectors).
	Sectors []string `json:"sectors"`
	// Warnings : avertissement du site ; Warn : un avertissement touche le site
	// (le sien, un secteur ou une voie). Absents sans avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Warn     bool       `json:"warn,omitempty"`
	Access   *Access    `json:"access,omitempty"`
	// Cover : couverture du site (image ou textes composés) ; elle ouvre le site dans le document complet.
	Cover *CoverData `json:"cover,omitempty"`
	// Pages : pages libres du site (histoire, anecdotes), après sa page d'ouverture.
	Pages []Page `json:"pages,omitempty"`
}

// Page : page libre d'un site (model.SitePage) : titre et morceaux (texte ou figure).
type Page struct {
	Title  string      `json:"title"`
	Blocks []PageBlock `json:"blocks"`
}

// PageBlock : texte (balisage Typst ; Parts : le même en morceaux de premier niveau, pour en poser une partie à
// côté d'une image) ou figure (File, dimensions, légende ; Size : small | medium | large, Pos : left | center |
// right, vides sans réglage).
type PageBlock struct {
	Text    string   `json:"text,omitempty"`
	Parts   []string `json:"parts,omitempty"`
	File    string   `json:"file,omitempty"`
	W       int      `json:"w,omitempty"`
	H       int      `json:"h,omitempty"`
	Caption string   `json:"caption,omitempty"`
	Size    string   `json:"size,omitempty"`
	Pos     string   `json:"pos,omitempty"`
}

// Band : couleur d'une bande de cotation.
type Band struct {
	Key   string `json:"key"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

// Panorama image d'ensemble.
type Panorama struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	// Annots, AnnotLegend : annotations libres du panorama (absentes sans).
	Annots      []Annot           `json:"annots,omitempty"`
	AnnotLegend []AnnotLegendItem `json:"annot_legend,omitempty"`
}

// Credit rôle + noms.
type Credit struct {
	Role  string   `json:"role"`
	Names []string `json:"names"`
}

// Sector secteur.
type Sector struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Layout : disposition voulue (model.SectorLayouts), « auto » par défaut.
	Layout string `json:"layout"`
	// PhotoLayout : mise en page des photos (model.SectorPhotoLayouts), « auto » par défaut.
	PhotoLayout string `json:"photo_layout"`
	// PageBreaks : numéros des voies avant lesquelles la liste change de page (toujours une liste).
	PageBreaks []string `json:"page_breaks"`
	// Site : slug du site (topo à plusieurs sites seulement). Key : identifiant
	// unique du secteur dans le document (« <site>-<secteur> », ancre des renvois
	// de page) ; vide avec un seul site, où le slug suffit.
	Site          string         `json:"site,omitempty"`
	Key           string         `json:"key,omitempty"`
	Description   string         `json:"description"`
	Approach      string         `json:"approach"`
	Orientation   string         `json:"orientation"`
	NumRoutes     int            `json:"num_routes"`
	Histogram     []HistBar      `json:"histogram"`
	Photos        []Photo        `json:"photos"`
	Illustrations []Illustration `json:"illustrations"`
	Routes        []Route        `json:"routes"`
	// Warnings : bandeau du secteur (site, secteur, voies regroupées) ; Warn : un
	// avertissement touche le secteur. Absents sans avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Warn     bool       `json:"warn,omitempty"`
}

// HistBar : voies d'une bande.
type HistBar struct {
	Band  string `json:"band"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

// Photo avec ses tracés.
type Photo struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	NoTitle bool   `json:"no_title"`
	// Overlay : full | badges | none (ce que le gabarit dessine sur la photo).
	Overlay string `json:"overlay"`
	// Side : côté de la photo à côté de sa liste (left | right ; vide : au choix de la mise en page).
	Side string `json:"side"`
	// TextScale : facteurs effectifs (thème × photo) de la taille des cotations,
	// des noms et des pastilles ; 1 = taille de base. Le gabarit applique le
	// facteur après les bornes min/max de la taille de base.
	TextScale TextScale `json:"text_scale"`
	Lines     []Line    `json:"lines"`
	// Legend : types de relais à légender sous la photo (vide : aucune légende,
	// toujours le cas hors overlay full).
	Legend []LegendItem `json:"legend"`
	// Annots, AnnotLegend : annotations libres de la photo et leur légende.
	Annots      []Annot           `json:"annots"`
	AnnotLegend []AnnotLegendItem `json:"annot_legend"`
}

// TextScale : facteurs de taille du texte d'une photo.
type TextScale struct {
	Grade float64 `json:"grade"`
	Name  float64 `json:"name"`
	Badge float64 `json:"badge"`
}

// Illustration décorative.
type Illustration struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	// Place : auto | page (model.Illustration.EffPlace) ; Route : numéro de la voie après laquelle
	// l'illustration s'insère dans la liste (vide : aucune) ; Frac : largeur voulue dans le fil de la
	// liste, en fraction de la largeur utile (model.Illustration.EffWidth / 100) ; 0 : largeur d'une
	// colonne de la liste.
	Place string  `json:"place"`
	Route string  `json:"route"`
	Frac  float64 `json:"width"`
	// Side : left | right (model.Illustration.EffSide) : côté de l'image quand la liste l'habille.
	Side string `json:"side"`
}

// Relay : un relais (position normalisée) et son type (internal/belay).
type Relay struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Type string  `json:"type"`
}

// LegendItem : un type de relais utilisé sur la photo, avec son libellé.
type LegendItem struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

// Line : tracé d'une voie (coordonnées normalisées ; segments = c1x c1y c2x c2y x y).
type Line struct {
	Num    string       `json:"num"`
	Color  string       `json:"color"`
	Text   string       `json:"text"`
	Dotted bool         `json:"dotted"`
	Start  [2]float64   `json:"start"`
	Segs   [][6]float64 `json:"segs"`
	Relays []Relay      `json:"relays"`
	Label  [2]float64   `json:"label"`
	// LeaderFrom : la pastille est écartée de son pied ; un trait de rappel part de ce point.
	LeaderFrom *[2]float64 `json:"leader_from,omitempty"`
	Grade      string      `json:"grade"`
	GradePos   [2]float64  `json:"grade_pos"`
	// Nom écrit le long du tracé : texte, ligne de base (polyligne normalisée,
	// dans le sens de lecture) et corps en fraction de la largeur de la photo.
	// Absents : pas de nom. name_size est le corps de base (réduction automatique
	// comprise, sans le facteur utilisateur), name_factor le facteur thème ×
	// photo × voie à appliquer ensuite.
	NameText   string       `json:"name_text,omitempty"`
	NamePath   [][2]float64 `json:"name_path,omitempty"`
	NameSize   float64      `json:"name_size,omitempty"`
	NameFactor float64      `json:"name_factor,omitempty"`
	// Warn : la voie est concernée par un avertissement (le sien, celui du secteur
	// ou du site) ; WarnSide : côté de la pastille où poser le sens interdit.
	Warn     bool   `json:"warn,omitempty"`
	WarnSide string `json:"warn_side,omitempty"`
	// WarnOwn : la voie porte son propre avertissement (liseré rouge du tracé).
	WarnOwn bool `json:"warn_own,omitempty"`
	// PitchLabels : étiquettes des longueurs d'une grande voie (absentes sinon).
	PitchLabels []PitchLabel `json:"pitch_labels,omitempty"`
	// Pieces : une grande voie dessinée en morceaux entre relais, chacun à la
	// couleur de sa cotation (absents : trait d'une seule couleur, Color) ; la voie
	// reçoit alors le halo (PitchHalo).
	Pieces []Piece `json:"pieces,omitempty"`
}

// Piece : un morceau du tracé d'une grande voie (même forme que Line.Start/Segs).
type Piece struct {
	Color string       `json:"color"`
	Start [2]float64   `json:"start"`
	Segs  [][6]float64 `json:"segs"`
}

// Route voie ; Desc est du balisage Typst (Markdown converti), le reste du texte brut.
type Route struct {
	Num     string `json:"num"`
	Name    string `json:"name"`
	Grade   string `json:"grade"`
	Band    string `json:"band"`
	Color   string `json:"color"`
	Text    string `json:"text"`
	Desc    string `json:"desc"`
	Openers string `json:"openers"`
	Meta    string `json:"meta"`
	Status  string `json:"status"`
	// Warn : voie concernée par un avertissement (le sien, celui du secteur ou du
	// site) ; WarnText : son avertissement propre (balisage Typst). Absents sinon.
	Warn     bool   `json:"warn,omitempty"`
	WarnText string `json:"warn_text,omitempty"`
	// Pitches : tableau des longueurs d'une grande voie (au moins deux), absent
	// sinon.
	Pitches []PitchRow `json:"pitches,omitempty"`
	// Photos : photos du secteur sur lesquelles la voie est tracée (2 points au moins), dans
	// l'ordre de ses tracés ; toujours une liste (mise en page « each »).
	Photos []string `json:"photos"`
}

// PitchRow : une longueur d'une grande voie. N : « L1 » ; Length en mètres et
// Bolts en dégaines (0 : non renseigné) ; Name texte brut, Desc balisage Typst.
type PitchRow struct {
	N      string `json:"n"`
	Grade  string `json:"grade"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Length int    `json:"length,omitempty"`
	Bolts  int    `json:"bolts,omitempty"`
	Name   string `json:"name,omitempty"`
	Desc   string `json:"desc,omitempty"`
}

// PitchLabel : étiquette « L1 » + cotation de la longueur posée sur la photo
// (centre normalisé), à la couleur de cette cotation (Color ; celle de la voie si
// la longueur n'a pas de cotation, Grade vide).
type PitchLabel struct {
	Text  string  `json:"text"`
	Grade string  `json:"grade,omitempty"`
	Color string  `json:"color"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// IndexEntry : ligne de l'index alphabétique.
type IndexEntry struct {
	Name   string `json:"name"`
	Num    string `json:"num"`
	Grade  string `json:"grade"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Sector string `json:"sector"`
	Slug   string `json:"slug"`
	// Site, Key : voir Sector (topo à plusieurs sites seulement).
	Site string `json:"site,omitempty"`
	Key  string `json:"key,omitempty"`
	// Warn : voie concernée par un avertissement.
	Warn bool `json:"warn,omitempty"`
}

// BuildData prépare les images et le modèle résolu pour Typst.
func BuildData(rc *render.Context) (*Data, error) {
	t := rc.Topo
	kind, slug, err := ParseScope(rc.PDFScope)
	if err != nil {
		return nil, err
	}
	var chosen *model.Sector // secteur rendu par les périmètres sector et sample
	switch kind {
	case ScopeSector:
		var err error
		if chosen, err = findScopeSector(t, slug); err != nil {
			return nil, err
		}
	case ScopeSample:
		var all []*model.Sector
		for _, s := range t.AllSectors() {
			all = append(all, s)
		}
		if chosen = sampleSector(all); chosen == nil {
			return nil, errors.New("aucun secteur à montrer")
		}
	}
	multi := t.MultiSite()
	front := kind == "" || kind == ScopeFront // couverture, présentation, crédits
	root := rc.Out
	if root == nil {
		var err error
		if root, err = safefs.OpenDir(rc.OutDir); err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }() // rien en attente d'écriture
	}
	written := map[string]bool{}
	if rc.Out == nil { // appel direct : pas de Render pour élaguer img/
		if err := safefs.RemoveAll(root, "img"); err != nil {
			return nil, err
		}
	}
	// fichier PDF-prêt : plus grand côté ≤ pdfMaxSide, JPEG pdfQuality. name ne contient
	// que des identifiants validés (slug de secteur, id de photo).
	side, quality := imageSize(rc)
	prep := func(src, name string) (string, int, int, error) {
		v, err := rc.Cache.Resize(src, pdfWidth(src, side), quality)
		if err != nil {
			return "", 0, 0, err
		}
		if err := rc.Cache.CopyTo(root, "img/"+name+".jpg", v); err != nil {
			return "", 0, 0, err
		}
		written["img/"+name+".jpg"] = true
		return "img/" + name + ".jpg", v.Width, v.Height, nil
	}

	haloOn := rc.Theme.Pitches.Halo.Visible()
	d := &Data{
		written: written,
		Scope:   kind,
		Title:   t.Title, Subtitle: t.Subtitle, Lang: t.Lang, License: t.License,
		LicenseURL: licenseURL(t.License), Paper: t.PDF.Paper, Orientation: t.PDF.Orientation,
		Date: formatDate(t.Date, t.Lang), Labels: labels(t.Lang), Fonts: rc.Theme.Fonts, Style: rc.Theme.PDF,
		CoverTitle: false, CoverArt: []Panorama{}, Pictos: pictoSVGs(), Authors: []Credit{}, Openers: []string{}, Sectors: []Sector{}, Index: []IndexEntry{},
		Colors: map[string]string{
			"text": rc.Theme.Colors.Text, "muted": rc.Theme.Colors.Muted,
			"background": rc.Theme.Colors.Background, "accent": rc.Theme.Colors.Accent, "badge": rc.Theme.Colors.Badge,
		},
	}
	if multi && (kind == "" || kind == ScopeFront) {
		for _, st := range t.DraftSites {
			d.DraftSites = append(d.DraftSites, st.Name)
		}
	}
	if haloOn {
		h := rc.Theme.Pitches.Halo
		d.PitchHalo = &h
	}
	if anyWarning(t) { // rien n'est ajouté à data.json sans avertissement
		d.Colors["warning"] = rc.Theme.WarningColor()
		d.Labels["warning"] = render.WarningLabels(t.Lang)["warning"]
		if !multi {
			d.Warnings = warnItems(render.SiteWarnings(t.Sites[0]), t.Lang)
		}
	}
	if !multi && front { // topo à un seul site : accès sur la page des secteurs
		if d.Access, err = buildAccess(t.Sites[0], t.Lang); err != nil {
			return nil, err
		}
	}
	if multi { // libellés propres aux topos à plusieurs sites (data.json d'un seul site : inchangé)
		for k, v := range multiLabels(t.Lang) {
			d.Labels[k] = v
		}
	}
	keys := append(t.System.Bands(), "?")
	for _, k := range keys {
		d.Bands = append(d.Bands, Band{k, rc.Theme.BandColor(k), rc.Theme.BandText(k)})
	}
	if front {
		if d.CoverDesign, err = coverData(t.CoverAbs, t.CoverDesign, "cover", prep); err != nil {
			return nil, err
		}
		if d.CoverDesign != nil {
			d.Cover = d.CoverDesign.Image
		}
	}
	// panorama du document : celui du topo ; avec un seul site, celui du site s'il
	// en a un (topo hérité : celui de topo.yaml, le même).
	pano := t.Panorama
	if !multi && t.Sites[0].Panorama != nil {
		pano = t.Sites[0].Panorama
	}
	if pano != nil && front {
		f, w, h, err := prep(pano.Abs, "panorama")
		if err != nil {
			return nil, err
		}
		d.Panorama = &Panorama{File: f, Width: w, Height: h, Caption: mdtypst.Inline(pano.Caption)}
		d.Panorama.Annots, d.Panorama.AnnotLegend = annots(pano.Annotations, float64(w)/float64(h), t.Lang)
	}
	if front && d.CoverDesign == nil {
		art, err := coverArt(t, pano, prep)
		if err != nil {
			return nil, err
		}
		if len(art) > 0 {
			d.CoverArt = art
		}
	}
	if front {
		d.Intro = mdtypst.Blocks(t.Intro)
	}
	if !multi && kind == "" {
		if d.Pages, err = sitePages(t.Sites[0], prep); err != nil {
			return nil, err
		}
	}
	for _, a := range t.Authors {
		d.Authors = append(d.Authors, Credit{Role: a.Role, Names: append([]string{}, a.Names...)})
	}
	d.Openers = append(d.Openers, t.OpenerCredits()...)

	unknownOpener := labels(t.Lang)["unknown"]
	siteRank := map[string]int{}
	for si, st := range t.Sites {
		siteRank[st.Slug] = si
		if kind == ScopePage { // une page libre seule : ni site, ni secteur
			pageSite, pageSlug, _ := strings.Cut(slug, "/")
			if st.Slug != pageSite {
				continue
			}
			for pi := range st.Pages {
				if st.Pages[pi].Slug == pageSlug {
					one := *st
					one.Pages = st.Pages[pi : pi+1]
					if d.Pages, err = sitePages(&one, prep); err != nil {
						return nil, err
					}
				}
			}
			continue
		}
		var ds0 *Site
		if multi {
			if !model.ValidSlug(st.Slug) {
				return nil, fmt.Errorf("identifiant de site invalide %q", st.Slug)
			}
			ds0 = &Site{
				Name: st.Name, Slug: st.Slug, Description: mdtypst.Blocks(st.Description), Approach: mdtypst.Inline(st.Approach),
				NumRoutes: st.NumRoutes(), Sectors: []string{},
			}
			ds0.Warnings = warnItems(render.SiteWarnings(st), t.Lang)
			ds0.Warn = render.SiteHasWarning(st)
			if loc := st.Location; loc != nil {
				ds0.Position = fmt.Sprintf("%.5f, %.5f", loc.Lat, loc.Lon)
				ds0.MapURL = fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.5f&mlon=%.5f#map=14/%.5f/%.5f", loc.Lat, loc.Lon, loc.Lat, loc.Lon)
			}
			if ds0.Access, err = buildAccess(st, t.Lang); err != nil {
				return nil, err
			}
			if st.Panorama != nil && front {
				f, w, h, err := prep(st.Panorama.Abs, st.Slug+"-panorama")
				if err != nil {
					return nil, err
				}
				ds0.Panorama = &Panorama{File: f, Width: w, Height: h, Caption: mdtypst.Inline(st.Panorama.Caption)}
				ds0.Panorama.Annots, ds0.Panorama.AnnotLegend = annots(st.Panorama.Annotations, float64(w)/float64(h), t.Lang)
			}
			if kind == "" { // document complet seulement (pas les aperçus partiels)
				if ds0.Pages, err = sitePages(st, prep); err != nil {
					return nil, err
				}
				if ds0.Cover, err = coverData(st.CoverAbs, st.CoverDesign, st.Slug+"-cover", prep); err != nil {
					return nil, err
				}
			}
			d.Sites = append(d.Sites, *ds0)
		}
		for _, s := range st.Sectors {
			if !model.ValidSlug(s.Slug) {
				return nil, fmt.Errorf("identifiant de secteur invalide %q", s.Slug)
			}
			layout := s.PDFLayout
			if layout == "" {
				layout = "auto"
			}
			ds := Sector{
				Name: s.Name, Slug: s.Slug, Layout: layout, PhotoLayout: cmp.Or(s.PDFPhotos, "auto"), PageBreaks: append([]string{}, s.PageBreaks...), Description: mdtypst.Blocks(s.Description),
				Approach: mdtypst.Inline(s.Approach), Orientation: s.Orientation, NumRoutes: len(s.Routes),
				Histogram: []HistBar{}, Photos: []Photo{}, Illustrations: []Illustration{}, Routes: []Route{},
			}
			ds.Warnings = warnItems(render.SectorWarnings(st, s), t.Lang)
			ds.Warn = render.SectorHasWarning(st, s)
			imgPrefix := s.Slug // nom des images : unique dans le document
			if multi {
				ds.Site, ds.Key = st.Slug, st.Slug+"-"+s.Slug
				imgPrefix = ds.Key
			}
			for _, h := range t.Histogram(s) {
				ds.Histogram = append(ds.Histogram, HistBar{h.Band, rc.Theme.BandColor(h.Band), h.Count})
			}
			if kind == ScopeFront {
				d.Sectors = append(d.Sectors, ds) // la table des secteurs seule : ni photos ni voies
				continue
			}
			if chosen != nil && s != chosen {
				continue
			}
			for i := range s.Photos {
				p := &s.Photos[i]
				if !model.ValidID(p.ID) {
					return nil, fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, p.ID)
				}
				f, w, h, err := prep(p.Abs, fmt.Sprintf("%s-%s", imgPrefix, p.ID))
				if err != nil {
					return nil, err
				}
				dp := Photo{ID: p.ID, File: f, Width: w, Height: h, Caption: mdtypst.Inline(p.Caption), Credit: p.Credit, NoTitle: p.NoTitle, Overlay: p.EffOverlay(), Side: p.PDFSide, Lines: []Line{}, Legend: []LegendItem{}}
				dp.Annots, dp.AnnotLegend = annots(p.Annotations, p.Aspect(), t.Lang)
				sc := render.PhotoScales(rc.Theme, p)
				dp.TextScale = TextScale{Grade: sc.Grade, Name: sc.Name, Badge: sc.Badge}
				lvs := render.Lines(rc, s, p)
				if dp.Overlay == model.OverlayFull {
					for _, id := range render.LegendTypes(lvs) {
						dp.Legend = append(dp.Legend, LegendItem{Type: id, Label: belay.Label(id, t.Lang)})
					}
					if haloOn && render.HasPitchHalo(lvs) {
						dp.Legend = append(dp.Legend, LegendItem{Type: render.HaloLegendType, Label: render.HaloLegendLabel(t.Lang)})
					}
				}
				for _, lv := range lvs {
					l := Line{Num: lv.Route.Num, Color: lv.Color, Text: lv.TextColor, Dotted: lv.Dotted,
						Label: [2]float64{lv.Label.X, lv.Label.Y}, Segs: [][6]float64{}, Relays: []Relay{},
						Grade: lv.Grade, GradePos: [2]float64{lv.GradePos.X, lv.GradePos.Y}}
					l.Start = [2]float64{lv.Segs[0].P0.X, lv.Segs[0].P0.Y}
					if lv.Leader {
						l.LeaderFrom = &[2]float64{lv.Foot.X, lv.Foot.Y}
					}
					for _, sg := range lv.Segs {
						l.Segs = append(l.Segs, [6]float64{sg.C1.X, sg.C1.Y, sg.C2.X, sg.C2.Y, sg.P1.X, sg.P1.Y})
					}
					for _, r := range lv.Relays {
						l.Relays = append(l.Relays, Relay{X: r.Pos.X, Y: r.Pos.Y, Type: r.Type})
					}
					l.Warn, l.WarnSide, l.WarnOwn = lv.Warned, lv.WarnSide, lv.WarnOwn
					for _, pc := range lv.PitchPieces {
						sg := lv.Segs[pc.Seg0:pc.Seg1]
						p := Piece{Color: pc.Color, Start: [2]float64{sg[0].P0.X, sg[0].P0.Y}}
						for _, b := range sg {
							p.Segs = append(p.Segs, [6]float64{b.C1.X, b.C1.Y, b.C2.X, b.C2.Y, b.P1.X, b.P1.Y})
						}
						l.Pieces = append(l.Pieces, p)
					}
					for _, pl := range lv.PitchLabels {
						l.PitchLabels = append(l.PitchLabels, PitchLabel{Text: pl.Text, Grade: pl.Grade, Color: pl.Color, X: pl.Pos.X, Y: pl.Pos.Y})
					}
					if lv.NameText != "" && len(lv.NamePath) >= 2 {
						l.NameText, l.NameFactor = lv.NameText, lv.NameFactor
						l.NameSize = render.NameFontSize * lv.NameScale / lv.NameFactor
						for _, q := range lv.NamePath {
							l.NamePath = append(l.NamePath, [2]float64{q.X, q.Y})
						}
					}
					dp.Lines = append(dp.Lines, l)
				}
				ds.Photos = append(ds.Photos, dp)
			}
			for i, il := range s.Illustrations {
				place := il.EffPlace()
				if place == "none" {
					continue // absente du PDF
				}
				f, w, h, err := prep(il.Abs, fmt.Sprintf("%s-illus%d", imgPrefix, i))
				if err != nil {
					return nil, err
				}
				ds.Illustrations = append(ds.Illustrations, Illustration{f, w, h, mdtypst.Inline(il.Caption), il.Credit, place, il.Route, il.EffWidth() / 100, il.EffSide()})
			}
			for _, r := range s.Routes {
				color := rc.Theme.BandColor(r.Parsed.Band)
				g := r.EffGrade()
				if g == "" {
					g = "?"
				}
				op := unknownOpener
				if len(r.Openers) > 0 {
					op = strings.Join(r.Openers, ", ")
				}
				dr := Route{
					Num: r.Num, Name: r.Name, Grade: g,
					Band: r.Parsed.Band, Color: color, Text: rc.Theme.BandText(r.Parsed.Band),
					Desc: mdtypst.Inline(r.Description), Openers: op, Meta: meta(r), Status: r.Status, Photos: []string{},
				}
				for _, l := range r.AllLines() {
					if len(l.Points) >= 2 && !slices.Contains(dr.Photos, l.Photo) && slices.ContainsFunc(s.Photos, func(p model.Photo) bool { return p.ID == l.Photo }) {
						dr.Photos = append(dr.Photos, l.Photo)
					}
				}
				dr.Warn = render.RouteWarned(st, s, r)
				if w := render.WarningText(r.Warning); w != "" {
					dr.WarnText = mdtypst.Inline(w)
				}
				if r.MultiPitch() {
					for i, p := range r.Pitches {
						pg, _ := t.System.Parse(p.Grade)
						dr.Pitches = append(dr.Pitches, PitchRow{
							N: fmt.Sprintf("L%d", i+1), Grade: p.Grade, Color: rc.Theme.BandColor(pg.Band), Text: rc.Theme.BandText(pg.Band),
							Length: p.Length, Bolts: p.Bolts, Name: p.Name, Desc: mdtypst.Inline(p.Description),
						})
					}
				}
				ds.Routes = append(ds.Routes, dr)
				d.Index = append(d.Index, IndexEntry{dr.Name, dr.Num, dr.Grade, color, dr.Text, ds.Name, s.Slug, ds.Site, ds.Key, dr.Warn})
			}
			d.Sectors = append(d.Sectors, ds)
		}
	}
	// l'index est alphabétique ; avec plusieurs sites, site par site
	sort.SliceStable(d.Index, func(i, j int) bool {
		a, b := d.Index[i], d.Index[j]
		if si, sj := siteRank[a.Site], siteRank[b.Site]; si != sj {
			return si < sj
		}
		return model.Slugify(a.Name) < model.Slugify(b.Name)
	})
	for i := range d.Sites {
		for _, ds := range d.Sectors {
			if ds.Site == d.Sites[i].Slug {
				d.Sites[i].Sectors = append(d.Sites[i].Sectors, ds.Key)
			}
		}
	}
	if kind == ScopePage && len(d.Pages) == 0 {
		return nil, errors.New("page vide ou introuvable : rien à montrer")
	}
	return d, nil
}

// anyWarning indique qu'un site, un secteur ou une voie du topo porte un avertissement.
func anyWarning(t *model.Topo) bool {
	for _, st := range t.Sites {
		if render.SiteHasWarning(st) {
			return true
		}
	}
	return false
}

func meta(r *model.Route) string {
	var parts []string
	if n := r.EffLength(); n > 0 {
		parts = append(parts, fmt.Sprintf("%d m", n))
	}
	if r.Status == "closed" {
		parts = append(parts, "fermée")
	}
	return strings.Join(parts, " · ")
}

func licenseURL(l string) string { return model.LicenseURL(l) }

var monthsFR = []string{"Janvier", "Février", "Mars", "Avril", "Mai", "Juin", "Juillet", "Août", "Septembre", "Octobre", "Novembre", "Décembre"}
var monthsEN = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

func formatDate(s, lang string) string {
	var y, m int
	if _, err := fmt.Sscanf(s, "%d-%d", &y, &m); err != nil || m < 1 || m > 12 {
		return s
	}
	names := monthsEN
	if lang == "fr" {
		names = monthsFR
	}
	return fmt.Sprintf("%s %d", names[m-1], y)
}

// multiLabels : libellés des pages d'ouverture de site et de l'index par site.
func multiLabels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{"sites": "Sites", "access": "Accès", "position": "Position", "sector_table": "Secteurs du site"}
	}
	return map[string]string{"sites": "Sites", "access": "Access", "position": "Position", "sector_table": "Sectors of the site"}
}

func labels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{
			"unknown": "Inconnu", "openers": "Les voies ont été ouvertes par :", "credits": "Crédits",
			"published": "Parution", "license": "Document sous licence", "sectors": "Secteurs",
			"index": "Index des voies", "routes": "voies", "bolts": "dég.", "page": "p.", "topo_of": "Topo de", "photo": "Photo", "preview": "aperçu", "continued": "(suite)", "draft": "En construction",
		}
	}
	return map[string]string{
		"unknown": "Unknown", "openers": "Routes opened by:", "credits": "Credits",
		"published": "Published", "license": "Licensed under", "sectors": "Sectors",
		"index": "Route index", "routes": "routes", "bolts": "bolts", "page": "p.", "topo_of": "Topo of", "photo": "Photo", "preview": "preview", "continued": "(continued)", "draft": "Under construction",
	}
}

// coverArt choisit les images de la couverture générée : une mosaïque de photos prises
// dans des secteurs différents (la première photo de chacun, quatre au plus, trois au
// moins), sinon un panorama (celui du document, sinon celui du premier site qui en a un),
// sinon les photos disponibles ; rien : aplat de couleur.
func coverArt(t *model.Topo, pano *model.Panorama, prep func(src, name string) (string, int, int, error)) ([]Panorama, error) {
	if pano == nil {
		for _, st := range t.Sites {
			if st.Panorama != nil {
				pano = st.Panorama
				break
			}
		}
	}
	var srcs []string
	for _, st := range t.Sites {
		for _, sec := range st.Sectors {
			if len(sec.Photos) > 0 && len(srcs) < 4 {
				srcs = append(srcs, sec.Photos[0].Abs)
			}
		}
	}
	if len(srcs) < 3 && pano != nil {
		srcs = []string{pano.Abs}
	}
	var out []Panorama
	for i, src := range srcs {
		f, w, h, err := prep(src, "cover-art-"+strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		out = append(out, Panorama{File: f, Width: w, Height: h})
	}
	return out, nil
}

// sitePages prépare les pages libres d'un site : texte Markdown converti en balisage
// Typst, figures redimensionnées comme les autres images du PDF.
func sitePages(st *model.Site, prep func(src, name string) (string, int, int, error)) ([]Page, error) {
	var out []Page
	for pi := range st.Pages {
		pg := &st.Pages[pi]
		if pg.Text == "" {
			continue
		}
		p := Page{Title: pg.Title, Blocks: []PageBlock{}}
		for bi, bl := range pg.Blocks() {
			if bl.Image == "" {
				p.Blocks = append(p.Blocks, PageBlock{Text: mdtypst.Blocks(bl.Text), Parts: mdtypst.Units(bl.Text)})
				continue
			}
			f, w, h, err := prep(bl.Image, fmt.Sprintf("%s-page-%s-%d", st.Slug, pg.Slug, bi))
			if err != nil {
				return nil, err
			}
			p.Blocks = append(p.Blocks, PageBlock{File: f, W: w, H: h, Caption: mdtypst.Inline(bl.Caption), Size: bl.Size, Pos: bl.Pos})
		}
		out = append(out, p)
	}
	return out, nil
}

// CoverPath : miniature de couverture produite à côté du PDF (Renderer.Cover).
func CoverPath(outDir, slug string) string { return filepath.Join(outDir, slug+"-cover.png") }
