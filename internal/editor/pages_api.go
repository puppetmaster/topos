package editor

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/puppetmaster/topos/internal/model"
)

// Pages libres d'un site (site.yaml : pages ; voir model.SitePage) :
//
//	GET  …/site/{site}/pages                 -> {pages:[{slug,title,file}]}
//	POST …/site/{site}/pages {title}         -> {slug}               (page vide, pages/<nom>.md)
//	POST …/site/{site}/pages/order {slugs}   -> {}
//	GET  …/site/{site}/page/{page}           -> {slug,title,file,text,mtime}
//	POST …/site/{site}/page/{page} {title,text,mtime} -> {mtime}  (409 : modifiée ailleurs)
//	POST …/site/{site}/page/{page}/delete    -> {}                   (fichier dans la corbeille du site)

type pageRef struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	File  string `json:"file"`
}

// sitePageScope charge le topo et renvoie le site de la requête (réponse faite sinon).
func (s *scope) sitePageScope(w http.ResponseWriter, r *http.Request) *model.Site {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return nil
	}
	st := t.Site(r.PathValue("site"))
	if st == nil {
		apiError(w, 404, "site introuvable")
		return nil
	}
	if st.Implicit {
		apiError(w, 400, "ce topo est au format hérité : convertissez-le pour avoir des sites et leurs pages")
		return nil
	}
	return st
}

func decodeStrict(w http.ResponseWriter, r *http.Request, max int64, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return false
	}
	return true
}

func (s *scope) handlePagesList(w http.ResponseWriter, r *http.Request) {
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	out := []pageRef{}
	for _, p := range st.Pages {
		out = append(out, pageRef{p.Slug, p.Title, p.File})
	}
	writeJSON(w, 200, map[string]any{"pages": out, "limits": map[string]int{"title": model.MaxPageTitle, "text": model.MaxPageBytes}})
}

func (s *scope) handlePageCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
	}
	if !decodeStrict(w, r, 4<<10, &req) || s.provisional(w) {
		return
	}
	defer s.topoLock()()
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	slug, smt, err := model.AddSitePage(st, req.Title)
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	writeJSON(w, 200, map[string]string{"slug": slug, "site_mtime": strconv.FormatInt(smt, 10)})
}

func (s *scope) handlePagesOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slugs []string `json:"slugs"`
	}
	if !decodeStrict(w, r, 16<<10, &req) || s.provisional(w) {
		return
	}
	defer s.topoLock()()
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	smt, err := model.OrderSitePages(st, req.Slugs)
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page")
		return
	}
	writeJSON(w, 200, map[string]string{"site_mtime": strconv.FormatInt(smt, 10)})
}

func (s *scope) handlePageGet(w http.ResponseWriter, r *http.Request) {
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	p := st.Page(r.PathValue("page"))
	if p == nil {
		apiError(w, 404, "page introuvable")
		return
	}
	// adresses des images du texte, pour l'aperçu
	imgs := map[string]string{}
	for ref, abs := range p.Images {
		imgs[ref] = s.mediaURL(abs)
	}
	dir, _ := s.relRoot(st.Dir) // dossier du site relatif à celui des chemins de /api/images
	writeJSON(w, 200, map[string]any{"slug": p.Slug, "title": p.Title, "file": p.File, "text": p.Text, "mtime": strconv.FormatInt(p.MTime, 10),
		"images": imgs, "site_dir": dir})
}

func (s *scope) handlePageSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
		Text  string `json:"text"`
		MTime int64  `json:"mtime,string"`
	}
	if !decodeStrict(w, r, model.MaxPageBytes+(16<<10), &req) || s.provisional(w) {
		return
	}
	defer s.topoLock()()
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	before, _, _ := s.loadTopo() // déjà chargé par sitePageScope
	mt, smt, err := model.SaveSitePage(st, r.PathValue("page"), req.Title, req.Text, req.MTime)
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "la page a été modifiée ailleurs : rechargez-la (votre texte non enregistré serait perdu ; copiez-le d'abord)")
		return
	}
	s.carryTranslations(before)
	out := map[string]string{"mtime": strconv.FormatInt(mt, 10)}
	if smt != 0 {
		out["site_mtime"] = strconv.FormatInt(smt, 10)
	}
	writeJSON(w, 200, out)
}

func (s *scope) handlePageDelete(w http.ResponseWriter, r *http.Request) {
	if s.provisional(w) {
		return
	}
	defer s.topoLock()()
	st := s.sitePageScope(w, r)
	if st == nil {
		return
	}
	smt, err := model.DeleteSitePage(st, r.PathValue("page"))
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	writeJSON(w, 200, map[string]string{"site_mtime": strconv.FormatInt(smt, 10)})
}
