package editor

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
)

// Traductions d'un topo (voir model/translate.go) :
//
//	GET  /api/translations?lang=en   -> page Traductions : textes d'origine et traductions, groupés par site et
//	                                    secteur, fichiers Markdown (introduction, pages), compte des traductions
//	POST /api/translations           {lang, site, text, translation} : une traduction (vide : retirée)
//	POST /api/translations/file      {lang, site, page, text} : un fichier Markdown traduit (site et page vides :
//	                                    l'introduction ; texte vide : fichier retiré)
//
// Quand un enregistrement change un texte d'origine, sa traduction le suit, marquée à revoir (carryTranslations).

// trMu : une écriture de fichier de traduction à la fois (page Traductions, report après un enregistrement).
var trMu sync.Mutex

// maxTranslationText : longueur maximale d'une traduction (un texte court : nom, description, légende).
const maxTranslationText = 64 << 10

// carryTranslations reporte les traductions des textes qu'un enregistrement vient de modifier : before est le topo
// chargé avant l'écriture. Sans erreur pour le client : l'enregistrement a réussi, un échec est seulement noté.
func (s *scope) carryTranslations(before *model.Topo) {
	if before == nil || len(before.TranslationLangs()) == 0 {
		return
	}
	after, _, err := s.loadTopo()
	if err != nil {
		return // le chargement en échec : rien à comparer (la réponse le dira)
	}
	trMu.Lock()
	defer trMu.Unlock()
	moved := false
	move := func(dir string, changes []model.TextChange) {
		for _, c := range changes {
			if err := model.MoveTranslations(dir, c.Old, c.New, c.Keep); err != nil {
				s.logf("traductions de %s : %v", dir, err)
				continue
			}
			moved = true
		}
	}
	if len(before.Tr) > 0 {
		move(before.Dir, model.ChangedTexts(before.TextSlots(), after.TextSlots()))
	}
	for _, st := range before.Sites {
		if len(st.Tr) == 0 {
			continue
		}
		if sa := after.Site(st.Slug); sa != nil {
			move(st.Dir, model.ChangedTexts(st.TextSlots(), sa.TextSlots()))
		}
	}
	if moved {
		s.invalidateLoad()
	}
}

type trEntry struct {
	Text        string `json:"text"`
	Name        bool   `json:"name,omitempty"`
	Translation string `json:"translation"`
	Review      bool   `json:"review,omitempty"`
	From        string `json:"from,omitempty"`
}

type trGroup struct {
	Key     string    `json:"key"` // « topo », « site/<site> », « sector/<site>/<secteur> »
	Title   string    `json:"title"`
	Site    string    `json:"site"` // dossier des traductions : vide pour le topo
	Sector  string    `json:"sector,omitempty"`
	Entries []trEntry `json:"entries"`
}

type trFile struct {
	Key         string `json:"key"` // « intro », « page/<site>/<page> »
	Title       string `json:"title"`
	Site        string `json:"site,omitempty"`
	Page        string `json:"page,omitempty"`
	Original    string `json:"original"`
	Translation string `json:"translation"`
	Exists      bool   `json:"exists"`
	Stale       bool   `json:"stale,omitempty"`
}

type trStats struct {
	Total  int `json:"total"`  // textes à traduire (hors noms propres) et fichiers
	Done   int `json:"done"`   // traduits et à jour
	Review int `json:"review"` // traduits, à revoir
}

// trLang : la langue demandée, si croquis sait en écrire les libellés et qu'elle n'est pas la principale.
func trLang(t *model.Topo, lang string) error {
	if !slices.Contains(model.Langs, lang) || lang == t.Lang {
		return i18n.Errorf("langue de traduction %q invalide", lang)
	}
	return nil
}

func (s *scope) handleTranslations(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	var avail []string
	for _, l := range model.Langs {
		if l != t.Lang {
			avail = append(avail, l)
		}
	}
	out := map[string]any{"main": t.Lang, "langs": t.PublishedLangs()[1:], "available": avail}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		writeJSON(w, 200, out)
		return
	}
	if err := trLang(t, lang); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var stats trStats
	entries := func(trs map[string]*model.Translations, texts []model.TextToTranslate) []trEntry {
		var es []trEntry
		for _, tx := range texts {
			e := trEntry{Text: tx.Text, Name: tx.Name}
			if tr := trs[lang]; tr != nil {
				if v, ok := tr.Texts[model.TranslationKey(tx.Text)]; ok {
					e.Translation, e.Review, e.From = v.Text, v.Review, v.From
				}
			}
			if !tx.Name {
				stats.Total++
			}
			switch {
			case e.Translation != "" && e.Review:
				stats.Review++
			case e.Translation != "" && !tx.Name:
				stats.Done++
			}
			es = append(es, e)
		}
		return es
	}
	groups := []trGroup{{Key: "topo", Title: t.Title, Entries: entries(t.Tr, t.TopoTexts())}}
	var files []trFile
	if t.IntroAbs != "" {
		f := trFile{Key: "intro", Title: i18n.T(i18n.WriterLang(w), "Introduction"), Original: t.Intro}
		if tf, ok := t.IntroTr[lang]; ok {
			f.Translation, f.Exists, f.Stale = tf.Text, true, tf.Stale(t.Intro)
		}
		files = append(files, f)
	}
	for _, st := range t.Sites {
		texts := st.SiteTexts(st.Slug)
		bySector := map[string][]model.TextToTranslate{}
		for _, tx := range texts {
			bySector[tx.Sector] = append(bySector[tx.Sector], tx)
		}
		groups = append(groups, trGroup{Key: "site/" + st.Slug, Title: st.Name, Site: st.Slug, Entries: entries(st.Tr, bySector[""])})
		for _, sec := range st.Sectors {
			if es := entries(st.Tr, bySector[sec.Slug]); len(es) > 0 {
				groups = append(groups, trGroup{Key: "sector/" + st.Slug + "/" + sec.Slug, Title: sec.Name, Site: st.Slug, Sector: sec.Slug, Entries: es})
			}
		}
		for _, p := range st.Pages {
			if p.Abs == "" {
				continue
			}
			f := trFile{Key: "page/" + st.Slug + "/" + p.Slug, Title: st.Name + " · " + p.Title, Site: st.Slug, Page: p.Slug, Original: p.Text}
			if tf, ok := p.Tr[lang]; ok {
				f.Translation, f.Exists, f.Stale = tf.Text, true, tf.Stale(p.Text)
			}
			files = append(files, f)
		}
	}
	for _, f := range files {
		stats.Total++
		switch {
		case f.Exists && f.Stale:
			stats.Review++
		case f.Exists:
			stats.Done++
		}
	}
	out["lang"], out["groups"], out["files"], out["stats"] = lang, groups, files, stats
	writeJSON(w, 200, out)
}

// trTarget : le topo et le site (nil : le topo) dont on écrit les traductions ; faux, et une réponse d'erreur, si la
// langue ou le site ne conviennent pas.
func (s *scope) trTarget(w http.ResponseWriter, lang, site string) (*model.Topo, *model.Site, bool) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return nil, nil, false
	}
	if err := trLang(t, lang); err != nil {
		apiError(w, 400, "%v", err)
		return nil, nil, false
	}
	if site == "" {
		return t, nil, true
	}
	st := t.Site(site)
	if st == nil {
		apiError(w, 404, "site introuvable")
		return nil, nil, false
	}
	return t, st, true
}

func (s *scope) handleTranslationSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Lang        string `json:"lang"`
		Site        string `json:"site"`
		Text        string `json:"text"`
		Translation string `json:"translation"`
	}
	if !decodeStrict(w, r, 2*maxTranslationText+4096, &req) || s.provisional(w) {
		return
	}
	if req.Text == "" || len(req.Translation) > maxTranslationText || !utf8.ValidString(req.Translation) {
		apiError(w, 400, "traduction invalide ou trop longue (%d Ko au plus)", maxTranslationText>>10)
		return
	}
	t, st, ok := s.trTarget(w, req.Lang, req.Site)
	if !ok {
		return
	}
	dir := t.Dir
	if st != nil {
		dir = st.Dir
	}
	trMu.Lock()
	_, err := model.SetTranslation(dir, req.Lang, req.Text, model.Translation{Text: req.Translation})
	trMu.Unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *scope) handleTranslationFileSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Lang string `json:"lang"`
		Site string `json:"site"`
		Page string `json:"page"`
		Text string `json:"text"`
	}
	if !decodeStrict(w, r, model.MaxPageBytes+4096, &req) || s.provisional(w) {
		return
	}
	t, st, ok := s.trTarget(w, req.Lang, req.Site)
	if !ok {
		return
	}
	abs, original := t.IntroAbs, t.Intro
	if st != nil {
		p := st.Page(req.Page)
		if p == nil {
			apiError(w, 404, "page introuvable")
			return
		}
		abs, original = p.Abs, p.Text
	}
	if abs == "" {
		apiError(w, 400, "aucun fichier à traduire")
		return
	}
	trMu.Lock()
	var err error
	if req.Text == "" {
		err = model.RemoveTranslatedFile(abs, req.Lang)
	} else {
		_, err = model.WriteTranslatedFile(abs, req.Lang, original, req.Text)
	}
	trMu.Unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// maxPO : taille d'un catalogue importé.
const maxPO = 16 << 20

// handlePOExport : le catalogue gettext (.po) du topo dans une langue publiée, à télécharger.
func (s *scope) handlePOExport(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	if err := trLang(t, lang); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var b bytes.Buffer
	if err := t.ExportPO(&b, lang, i18n.WriterLang(w)); err != nil {
		apiWriteError(w, err, "")
		return
	}
	w.Header().Set("Content-Type", "text/x-gettext-translation; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+t.Slug+"."+lang+`.po"`)
	_, _ = w.Write(b.Bytes())
}

// handlePOImport : les traductions d'un catalogue gettext, écrites comme dans l'éditeur.
func (s *scope) handlePOImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Lang string `json:"lang"`
		PO   string `json:"po"`
	}
	if !decodeStrict(w, r, 2*maxPO, &req) || s.provisional(w) {
		return
	}
	if len(req.PO) > maxPO || !utf8.ValidString(req.PO) {
		apiError(w, 400, "catalogue invalide ou trop gros (%d Mo au plus)", maxPO>>20)
		return
	}
	t, _, ok := s.trTarget(w, req.Lang, "")
	if !ok {
		return
	}
	trMu.Lock()
	_, res, err := t.ImportPO(strings.NewReader(req.PO), req.Lang)
	trMu.Unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page")
		return
	}
	writeJSON(w, 200, map[string]any{"written": res.Written, "unchanged": res.Unchanged, "empty": res.Empty, "obsolete": len(res.Obsolete)})
}
