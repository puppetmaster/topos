package render

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

// Interdictions et avertissements (`warning:` d'un site, d'un secteur, d'une
// voie). Cette implémentation est la seule : le PDF, le site et l'éditeur
// l'appellent. Rien n'y dépend de la date : un avertissement écrit est toujours
// affiché, c'est à l'auteur de le retirer.

// Niveaux d'un avertissement (WarningItem.Scope).
const (
	ScopeSite   = "site"
	ScopeSector = "sector"
	ScopeRoute  = "route"
	// ScopeZone : zone interdite d'une photo (zone rouge hachurée avec motif ou période).
	ScopeZone = "zone"
)

// WarningText normalise un `warning` (espaces de bord retirés) ; vide = aucun.
func WarningText(s string) string { return strings.TrimSpace(s) }

// WarningItem est une ligne du bandeau d'un secteur : un texte et, pour les
// voies, les numéros regroupés sous ce même texte.
type WarningItem struct {
	Scope string
	// Text : le texte tel qu'écrit (Markdown en ligne ; chaque rendu le convertit).
	Text string
	// Nums : numéros des voies concernées (ScopeRoute), dans l'ordre du secteur.
	Nums []string
}

// Prefix renvoie « Voie 11 » ou « Voies 11, 12 » pour un avertissement de voie
// (texte brut, à échapper par l'appelant), vide pour un site ou un secteur.
func (w WarningItem) Prefix(lang string) string {
	if w.Scope == ScopeZone {
		return WarningLabels(lang)["zone"]
	}
	if w.Scope != ScopeRoute || len(w.Nums) == 0 {
		return ""
	}
	l := WarningLabels(lang)
	word := l["route"]
	if len(w.Nums) > 1 {
		word = l["routes"]
	}
	return word + " " + strings.Join(w.Nums, ", ")
}

// WarningLabels : libellés des avertissements. « warning » est le mot affiché
// avec le symbole (le sens du bandeau ne repose pas sur la couleur seule).
func WarningLabels(lang string) map[string]string {
	return Labels(map[string]string{"warning": i18n.K("Attention"), "route": i18n.K("Voie"), "routes": i18n.K("Voies"), "zone": i18n.K("Zone interdite")}, lang)
}

// SiteWarnings renvoie l'avertissement du site seul (liste vide sans texte).
func SiteWarnings(st *model.Site) []WarningItem {
	if st == nil {
		return nil
	}
	if t := WarningText(st.Warning); t != "" {
		return []WarningItem{{Scope: ScopeSite, Text: t}}
	}
	return nil
}

// SectorWarnings renvoie ce que la page d'un secteur doit afficher : l'avertissement
// du site, celui du secteur, puis ceux des voies regroupés par texte identique
// (ordre de première apparition). Un texte déjà affiché à un niveau supérieur
// n'est pas répété. st peut être nil.
func SectorWarnings(st *model.Site, s *model.Sector) []WarningItem {
	out := SiteWarnings(st)
	seen := map[string]bool{}
	for _, w := range out {
		seen[w.Text] = true
	}
	if t := WarningText(s.Warning); t != "" && !seen[t] {
		out = append(out, WarningItem{Scope: ScopeSector, Text: t})
		seen[t] = true
	}
	for _, t := range sectorZoneTexts(s) {
		if !seen["zone\x00"+t] {
			out = append(out, WarningItem{Scope: ScopeZone, Text: t})
			seen["zone\x00"+t] = true
		}
	}
	idx := map[string]int{}
	for _, r := range s.Routes {
		t := WarningText(r.Warning)
		if t == "" || seen[t] {
			continue
		}
		if i, ok := idx[t]; ok {
			out[i].Nums = append(out[i].Nums, r.Num)
			continue
		}
		idx[t] = len(out)
		out = append(out, WarningItem{Scope: ScopeRoute, Text: t, Nums: []string{r.Num}})
	}
	return out
}

// sectorZoneTexts : motif et période des zones des photos du secteur.
func sectorZoneTexts(s *model.Sector) []string {
	var out []string
	for i := range s.Photos {
		for _, it := range AnnotLegend(AnnotLayout(s.Photos[i].Annotations, s.Photos[i].Aspect()), "fr") {
			if it.Kind == model.AnnotZone && it.Detail != "" && it.NoClimb {
				out = append(out, it.Detail)
			}
		}
	}
	return out
}

// RouteWarned indique que la voie porte elle-même un avertissement : elle reçoit alors le
// petit sens interdit, sur la photo et dans les listes. Celui de son secteur ou de son site
// ne marque pas chaque voie : le bandeau du secteur (ou du site) suffit.
func RouteWarned(r *model.Route) bool {
	return WarningText(r.Warning) != ""
}

// RouteConcerned indique que la voie est concernée par un avertissement : le sien, celui de
// son secteur ou celui de son site. Sert aux index des voies, loin du bandeau du secteur.
func RouteConcerned(st *model.Site, s *model.Sector, r *model.Route) bool {
	return (st != nil && WarningText(st.Warning) != "") || WarningText(s.Warning) != "" || RouteWarned(r)
}

// SectorHasWarning indique qu'au moins un avertissement touche le secteur (site, secteur ou une voie).
func SectorHasWarning(st *model.Site, s *model.Sector) bool {
	return len(SectorWarnings(st, s)) > 0 || (st != nil && WarningText(st.Warning) != "")
}

// SiteHasWarning indique qu'au moins un avertissement touche le site (le sien, un secteur ou une voie).
func SiteHasWarning(st *model.Site) bool {
	if WarningText(st.Warning) != "" {
		return true
	}
	for _, s := range st.Sectors {
		if SectorHasWarning(st, s) {
			return true
		}
	}
	return false
}

// Petit sens interdit accolé à la pastille d'une voie concernée (en fraction de
// la largeur de la photo, à l'échelle des pastilles). Le PDF dessine la pastille
// à 5,4 mm quelle que soit la photo : pour ne jamais déborder ni se superposer
// quand elle est plus grande que l'encombrement moyen (badgeSize), le choix du
// côté raisonne avec des tailles volontairement généreuses.
const (
	warnBadgeSize = 0.038 // pastille supposée
	warnMarkSize  = 0.031 // sens interdit
	warnMarkGap   = 0.003
	warnEdge      = 0.004 // marge au bord de la photo
)

// warnBadgeBox : encombrement généreux d'une pastille, pour le choix du côté.
func warnBadgeBox(c geom.Point, aspect, scale float64) box {
	hw, hh := scale*warnBadgeSize/2, scale*warnBadgeSize*aspect/2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

// Côtés de la pastille où se pose le sens interdit (WarnSide).
const (
	SideRight  = "r"
	SideLeft   = "l"
	SideTop    = "t"
	SideBottom = "b"
)

var warnSides = []string{SideRight, SideLeft, SideTop, SideBottom}

// warnMarkBox renvoie la boîte du sens interdit posé du côté side de la pastille
// centrée en c.
func warnMarkBox(c geom.Point, side string, aspect, scale float64) box {
	dx := scale * (warnBadgeSize + warnMarkSize) / 2
	dy := dx * aspect
	gx, gy := scale*warnMarkGap, scale*warnMarkGap*aspect
	p := c
	switch side {
	case SideRight:
		p.X += dx + gx
	case SideLeft:
		p.X -= dx + gx
	case SideTop:
		p.Y -= dy + gy
	default:
		p.Y += dy + gy
	}
	hw, hh := scale*warnMarkSize/2, scale*warnMarkSize*aspect/2
	return box{p.X - hw, p.Y - hh, p.X + hw, p.Y + hh}
}

func (a box) inside() bool {
	return a.x0 >= warnEdge && a.y0 >= warnEdge && a.x1 <= 1-warnEdge && a.y1 <= 1-warnEdge
}

// placeWarnMarks choisit, pour chaque tracé concerné (warned[i]), le côté de sa
// pastille où poser le sens interdit : le premier qui reste dans la photo et ne
// recouvre ni une pastille, ni un relais, ni un nom, ni un autre sens interdit ;
// à défaut le moins gênant. Renvoie le côté de chaque tracé ("" sans marque) et
// les boîtes posées (obstacles des cotations).
func placeWarnMarks(lines []LineView, warned []bool, aspect float64, obs []box, sc Scales) ([]string, []box) {
	sides := make([]string, len(lines))
	var marks []box
	for i := range lines {
		if !warned[i] {
			continue
		}
		var others []box
		others = append(others, obs...)
		for j := range lines {
			if j != i {
				others = append(others, warnBadgeBox(lines[j].Label, aspect, sc.Badge))
			}
		}
		others = append(others, marks...)
		best, bestCost := SideRight, -1.0
		for _, side := range warnSides {
			b := warnMarkBox(lines[i].Label, side, aspect, sc.Badge)
			c := 0.0
			for _, o := range others {
				c += o.overlap(b)
			}
			if !b.inside() {
				c += 1 // hors de la photo : dernier recours
			}
			if bestCost < 0 || c < bestCost {
				best, bestCost = side, c
			}
			if c == 0 {
				break
			}
		}
		sides[i] = best
		marks = append(marks, warnMarkBox(lines[i].Label, best, aspect, sc.Badge))
	}
	return sides, marks
}

// themeWarned : dossiers de thème déjà signalés par WarnUserTheme (une fois par processus : l'éditeur régénère
// à chaque modification).
var themeWarned sync.Map

// WarnUserTheme signale, à la génération, un thème utilisateur (dossier du topo ou --allow-external-theme) :
// ses gabarits, son JavaScript et son Typst sont du code, exécuté tel quel dans le site publié et le PDF. Un
// topo reçu d'un tiers peut en contenir un. Simple avertissement, une fois par dossier : rien n'est bloqué.
func WarnUserTheme(rc *Context) {
	if rc.Theme == nil || rc.Logf == nil {
		return
	}
	dir := rc.Theme.Dir()
	if dir == "" || !themeHasCode(dir) {
		return
	}
	if _, done := themeWarned.LoadOrStore(dir, true); done {
		return
	}
	rc.Logf("ATTENTION : thème local %s : ses gabarits, son JavaScript et son Typst sont du code, repris tels quels "+
		"dans le site et le PDF ; n'utilisez qu'un thème de confiance", dir)
}

// themeHasCode : le dossier du thème contient-il du code (gabarits, JavaScript, Typst) ? Un thème fait du
// seul theme.yaml (couleurs, polices) ne fait que régler le thème embarqué : rien à signaler.
func themeHasCode(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // illisible : ignoré
		}
		switch strings.ToLower(filepath.Ext(d.Name())) {
		case ".tmpl", ".html", ".js", ".mjs", ".typ":
			if !d.IsDir() {
				found = true
				return fs.SkipAll
			}
		}
		return nil
	})
	return found
}

// CheckWarningTemplates signale, à la génération, un thème local dont les
// gabarits ignorent les avertissements alors que le topo en contient : ils
// manqueraient dans le rendu sans que rien ne le montre.
func CheckWarningTemplates(rc *Context, files ...string) {
	has := false
	for _, st := range rc.Topo.Sites {
		has = has || SiteHasWarning(st)
	}
	if !has {
		return
	}
	for _, f := range files {
		if b, err := rc.Theme.ReadFile(f); err == nil && !bytes.Contains(b, []byte("warn")) {
			rc.Logf("ATTENTION : le gabarit %s du thème n'affiche pas les interdictions (warning) de ce topo ; mettez-le à jour", f)
		}
	}
}
