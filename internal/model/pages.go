package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Pages libres d'un site (site.yaml : `pages:`) : une histoire, des anecdotes, une
// présentation de la falaise… Chacune est un fichier Markdown du dossier du site,
// publié comme page du site web (lien depuis la page du site) et comme chapitre du
// PDF (dans celui du topo, avant les secteurs du site, et dans celui du site seul).
//
// Une image se place seule sur sa ligne : ![légende](images/photo.jpg) (chemin relatif
// au dossier du site) ; elle devient une figure, avec sa légende. Un réglage facultatif suit :
// ![légende](images/photo.jpg){moyenne droite} : taille (petite, moyenne, grande) et position
// (gauche, centre, milieu, droite ; dans le PDF, une image petite ou moyenne à gauche ou à droite est habillée
// par le texte qui suit, puis le texte reprend toute la largeur ; au milieu, le texte l'entoure : quelques lignes
// au-dessus, une colonne de chaque côté, puis toute la largeur dessous). Sans réglage : rendu habituel. Le reste
// est le Markdown habituel.

// MaxPageBytes : taille maximale du texte d'une page.
const MaxPageBytes = 256 << 10

// SitePage est une page libre d'un site.
type SitePage struct {
	Title string `yaml:"title"`
	File  string `yaml:"file"` // Markdown, relatif au dossier du site (pages/histoire.md)

	// Champs résolus.
	Slug  string `yaml:"-"` // identifiant (nom du fichier) : adresse de la page web
	Abs   string `yaml:"-"`
	Text  string `yaml:"-"`
	MTime int64  `yaml:"-"`
	// Images : chemin écrit dans le texte -> chemin résolu (confiné au site).
	Images map[string]string `yaml:"-"`
	// Tr : la page traduite, par langue (pages/<nom>.<langue>.md). Voir translate.go.
	Tr map[string]TranslatedFile `yaml:"-"`
}

// PageBlock : morceau d'une page, du texte Markdown ou une image (Image : chemin résolu ;
// Size : small | medium | large, Pos : left | center | middle | right, vides sans réglage).
type PageBlock struct {
	Text    string
	Image   string
	Caption string
	Size    string
	Pos     string
}

// ImageOpts lit le réglage d'une image de page ({moyenne droite}) : taille et position (mots
// français ou anglais, dans n'importe quel ordre ; un mot inconnu est ignoré).
func ImageOpts(s string) (size, pos string) {
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == ',' || r == '.' || r == '\t' }) {
		switch w {
		case "petite", "petit", "small":
			size = "small"
		case "moyenne", "moyen", "medium":
			size = "medium"
		case "grande", "grand", "large":
			size = "large"
		case "gauche", "left":
			pos = "left"
		case "centre", "centrée", "centree", "center":
			pos = "center"
		case "droite", "right":
			pos = "right"
		case "milieu", "middle":
			pos = "middle"
		}
	}
	return size, pos
}

// imageLineRe : une image seule sur sa ligne, avec une légende facultative en titre
// (![texte](chemin "légende")) ; sinon la légende est le texte entre crochets.
var imageLineRe = regexp.MustCompile(`^!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)(?:\{([^{}]*)\})?$`)

// inlineImageRe : image au milieu du texte (non prise en charge) : remplacée par son texte.
var inlineImageRe = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)

// pageImageRefs : chemins des images d'un texte (lignes d'image seules), dans l'ordre.
func pageImageRefs(text string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if m := imageLineRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			out = append(out, m[2])
		}
	}
	return out
}

// Blocks découpe le texte en morceaux : texte Markdown et images (lignes seules). Une
// image dont le chemin n'a pas été résolu au chargement est omise.
func (p *SitePage) Blocks() []PageBlock {
	var out []PageBlock
	var cur []string
	flush := func() {
		if t := strings.TrimSpace(strings.Join(cur, "\n")); t != "" {
			out = append(out, PageBlock{Text: inlineImageRe.ReplaceAllString(t, "$1")})
		}
		cur = nil
	}
	for _, l := range strings.Split(strings.ReplaceAll(p.Text, "\r\n", "\n"), "\n") {
		m := imageLineRe.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			cur = append(cur, l)
			continue
		}
		flush()
		if abs := p.Images[m[2]]; abs != "" {
			cp := m[3]
			if cp == "" {
				cp = m[1]
			}
			size, pos := ImageOpts(m[4])
			out = append(out, PageBlock{Image: abs, Caption: strings.TrimSpace(cp), Size: size, Pos: pos})
		}
	}
	flush()
	return out
}

// pageSlug : identifiant d'une page tiré de son fichier (pages/01-histoire.md -> histoire).
func pageSlug(file string) string {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	base = numPrefixRe.ReplaceAllString(base, "")
	return Slugify(base)
}

// loadPages lit les pages du site (après le chargement de site.yaml) ; draft : textes de brouillon par
// chemin de fichier (aperçu de l'éditeur), à la place de ceux du disque.
func (st *Site) loadPages(root, where, scope string, draft map[string]string) error {
	seen := map[string]bool{}
	for i := range st.Pages {
		p := &st.Pages[i]
		field := fmt.Sprintf("pages[%d].file", i)
		if strings.TrimSpace(p.Title) == "" {
			return i18n.Errorf("%s : pages[%d] : titre manquant", where, i)
		}
		if !strings.EqualFold(filepath.Ext(p.File), ".md") {
			return i18n.Errorf("%s : %s %q : fichier Markdown (.md) attendu", where, field, p.File)
		}
		abs, err := safefs.Resolve(root, st.Dir, p.File)
		if err != nil {
			return refErrScope(scope, where, field, p.File, err)
		}
		p.Abs = abs
		p.Slug = pageSlug(p.File)
		if !ValidSlug(p.Slug) {
			return i18n.Errorf("%s : %s %q : nom de fichier inutilisable (lettres et chiffres)", where, field, p.File)
		}
		if seen[p.Slug] {
			return i18n.Errorf("%s : deux pages ont le même nom de fichier %q", where, p.Slug)
		}
		seen[p.Slug] = true
		b, mt, err := []byte(nil), int64(0), error(nil)
		if txt, ok := draft[abs]; ok {
			b = []byte(txt)
		} else {
			b, mt, err = ReadFileStable(abs)
		}
		switch {
		case errors.Is(err, os.ErrNotExist):
			continue // signalé par Check
		case err != nil:
			return fmt.Errorf("%s : %s : %w", where, p.File, err)
		case len(b) > MaxPageBytes || !utf8.Valid(b):
			return i18n.Errorf("%s : %s : texte invalide ou trop long (%d Ko au plus)", where, p.File, MaxPageBytes>>10)
		}
		p.Text, p.MTime = string(b), mt
		p.Images = map[string]string{}
		for _, ref := range pageImageRefs(p.Text) {
			ia, err := safefs.Resolve(root, st.Dir, ref)
			if err != nil {
				return refErrScope(scope, where, p.File+" : image", ref, err)
			}
			if err := checkSize(where, p.File+" : image", ia); err != nil {
				return err
			}
			p.Images[ref] = ia
		}
	}
	return nil
}
