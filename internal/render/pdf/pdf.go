// Package pdf génère build/pdf/data.json puis appelle typst pour produire le PDF.
package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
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

// madeWithTypst : mention « Réalisé avec croquis », ajoutée à la fin du gabarit d'un thème utilisateur
// (les gabarits embarqués la placent dans les crédits) : tout document complet ou fascicule la porte.
// std.json : la fonction d'origine, même si le gabarit a défini un « json » à lui.
const madeWithTypst = `// ---- ajouté par croquis : mention de l'outil, obligatoire ----
#{
  let d = std.json("data.json")
  if d.at("scope", default: "") in ("", "choices") {
    std.v(4mm)
    std.align(std.center, std.text(size: 7pt, fill: std.luma(100))[#d.labels.at("made_with", default: "Réalisé avec") #std.link(d.at("made_with_url", default: "` + render.MadeWithURL + `"), d.at("made_with", default: "croquis"))])
  }
}
`

// ParseScope décode rc.PDFScope : "" (complet), "front", "sample", "choices", "sector:<slug>"
// ou "sector:<site>/<slug>" (identifiants valides ; le site est facultatif tant
// que le slug du secteur est unique dans le topo). Pour ce dernier, slug vaut
// « <site>/<slug> ».
func ParseScope(s string) (kind, slug string, err error) {
	switch {
	case s == "":
		return "", "", nil
	case s == ScopeFront || s == ScopeSample || s == ScopeChoices:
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
	return "", "", fmt.Errorf("périmètre inconnu %q (front, sample, choices, sector:<slug>, sector:<site>/<slug> ou page:<site>/<page>)", s)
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

// typstReady : le chemin de typst, et les dossiers de paquets vides de root (un gabarit ne peut rien importer de local).
func typstReady(root *os.Root) (string, error) {
	typst, err := TypstPath()
	if err != nil {
		return "", fmt.Errorf("typst introuvable (nécessaire pour le PDF ; à côté de croquis, dans le PATH ou TOPO_TYPST) : %w", err)
	}
	for _, d := range []string{".packages/local", ".packages/cache"} {
		if err := safefs.MkdirAll(root, d, 0o755); err != nil {
			return "", err
		}
	}
	return typst, nil
}

// ErrSkipCompile : valeur que renvoie Renderer.BeforeCompile pour éviter la compilation.
var ErrSkipCompile = errors.New("compilation inutile")

// CoverPPI : résolution de la miniature de couverture (A4 paysage : environ 470 × 330 px).
const CoverPPI = 40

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
	if rc.PDFScope == ScopePoster { // une page à part, avec son propre gabarit
		return r.renderPoster(ctx, rc, root)
	}
	render.WarnUserTheme(rc)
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
		if rel == "topo.typ" && !rc.Theme.Builtin(f) {
			b = append(append(b, '\n'), madeWithTypst...)
		}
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
	typst, err := typstReady(root)
	if err != nil {
		return err
	}
	out := rc.Topo.FileBase() + ".pdf"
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
	release, err := acquireTypst(ctx)
	if err != nil {
		return err
	}
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	cmd := exec.CommandContext(tctx, typst, args...)
	cmd.Dir = rc.OutDir
	cmd.Env = typstEnv()
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	err = cmd.Run()
	release()
	if err != nil {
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
			"--ppi", strconv.Itoa(CoverPPI), "topo.typ", rc.Topo.FileBase()+"-cover.png")
		crelease, err := acquireTypst(ctx)
		if err != nil {
			return err
		}
		cctx, ccancel := context.WithTimeout(ctx, typstTimeout(rc))
		defer ccancel()
		cc := exec.CommandContext(cctx, typst, cargs...)
		cc.Dir, cc.Env = rc.OutDir, cmd.Env
		var cerr bytes.Buffer
		cc.Stderr = &cerr
		err = cc.Run()
		crelease()
		if err != nil {
			return fmt.Errorf("typst (miniature de couverture) : %w\n%s", err, cerr.String())
		}
	}
	return nil
}
