package editor

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Gestion des secteurs : actions immédiates (non annulables), confirmées côté
// client. Chacune est protégée comme les autres écritures (Host, Origin, jeton,
// JSON exigé) ; les écritures de topo.yaml et du dossier des secteurs sont
// sérialisées par le verrou de topo.yaml.

// topoLock sérialise les actions de gestion des secteurs.
func (s *scope) topoLock() func() {
	if s.lib { // sites partagés : une seule action de gestion à la fois dans la bibliothèque
		return s.lockSector(filepath.Join(s.root, model.LibraryFile))
	}
	return s.lockSector(filepath.Join(s.dir, "topo.yaml"))
}

type sectorsReq struct {
	Name  string   `json:"name"`
	Slugs []string `json:"slugs"`
	// Restauration d'un secteur supprimé : Trashed (chemin renvoyé par la suppression), File (chemin du
	// secteur dans son site, « sectors/NN-x.yaml »), Index (rang dans `sectors:`, -1 : à la fin).
	Trashed string `json:"trashed"`
	File    string `json:"file"`
	Index   int    `json:"index"`
	// TopoMTime : date de modification (ns, chaîne) du fichier qui porte la liste
	// des secteurs. Pour un topo hérité ou un site implicite, c'est topo.yaml ;
	// SiteMTime (site.yaml) la remplace pour un site de sites/ (à défaut, TopoMTime).
	TopoMTime int64 `json:"topo_mtime,string"`
	SiteMTime int64 `json:"site_mtime,string"`
}

// listMTime : date attendue du fichier qui porte la liste des secteurs du site.
func (r sectorsReq) listMTime(st *model.Site) int64 {
	if !st.Implicit && r.SiteMTime != 0 {
		return r.SiteMTime
	}
	return r.TopoMTime
}

func decodeSectorsReq(w http.ResponseWriter, r *http.Request) (sectorsReq, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req sectorsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return req, false
	}
	return req, true
}

// targetSite désigne le site visé par une route de secteurs : celui de l'URL
// (/api/site/{site}/…), ou, pour les routes sans site, l'unique site du topo
// (400 s'il y en a plusieurs : il faut préciser). Écrit la réponse d'erreur et
// renvoie nil en cas de refus.
func targetSite(w http.ResponseWriter, t *model.Topo, r *http.Request) *model.Site {
	if site := r.PathValue("site"); site != "" {
		if st := t.Site(site); st != nil {
			return st
		}
		apiError(w, 404, "site introuvable")
		return nil
	}
	if len(t.Sites) != 1 {
		apiError(w, 400, "ce topo a %d sites : utilisez /api/site/<site>/…", len(t.Sites))
		return nil
	}
	return t.Sites[0]
}

// sectorRels renvoie les chemins relatifs au dossier du site (« sectors/x.yaml »)
// des secteurs chargés, dans l'ordre du site.
func (s *scope) sectorRels(st *model.Site, secs []*model.Sector) ([]string, error) {
	var out []string
	for _, sec := range secs {
		rel, err := filepath.Rel(st.Dir, sec.Path)
		if err != nil {
			return nil, ErrEscape
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, nil
}

// relTopo : chemin d'un fichier relatif au dossier du topo.
func (s *scope) relTopo(abs string) (string, error) {
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil {
		return "", ErrEscape
	}
	return filepath.ToSlash(rel), nil
}

// relRoot : chemin d'un fichier de site relatif à la racine des sites (le dossier du
// topo autonome, ou la bibliothèque : « sites/<site>/images/x.jpg »).
func (s *scope) relRoot(abs string) (string, error) {
	rel, err := filepath.Rel(s.root, abs)
	if err != nil {
		return "", ErrEscape
	}
	return filepath.ToSlash(rel), nil
}

func (s *scope) mustRelRoot(abs string) string {
	rel, err := s.relRoot(abs)
	if err != nil {
		return "."
	}
	return rel
}

// siteMTime : date de modification de site.yaml (chaîne, ns) TELLE QUE LUE au
// chargement ; "0" pour un site implicite (sa liste de secteurs est dans topo.yaml).
// Jamais un os.Stat fait maintenant : voir sectorView.
func siteMTime(st *model.Site) string {
	if st.Implicit {
		return "0"
	}
	return strconv.FormatInt(st.MTime, 10)
}

// sectorsOK répond à une écriture de l'ordre ou de la liste des secteurs/sites.
// Les dates sont celles du contenu chargé (t, st), remplacées par celle de
// l'écriture qu'on vient de faire (wrote : fichier du site si st n'est pas nil,
// topo.yaml sinon ; un site implicite écrit topo.yaml) : le client n'adopte jamais
// la date d'une version qu'il n'a pas vue.
func (s *scope) sectorsOK(w http.ResponseWriter, t *model.Topo, st *model.Site, wrote int64, extra map[string]any) {
	topoM, siteM := t.MTime, int64(0)
	if st != nil && !st.Implicit {
		siteM = st.MTime
	}
	if wrote != 0 {
		if st != nil && !st.Implicit {
			siteM = wrote
		} else {
			topoM = wrote
		}
	}
	m := map[string]any{"topoMTime": strconv.FormatInt(topoM, 10)}
	if st != nil && !st.Implicit {
		m["siteMTime"] = strconv.FormatInt(siteM, 10)
	}
	for k, v := range extra {
		m[k] = v
	}
	writeJSON(w, 200, m)
}

func (s *scope) failSectors(w http.ResponseWriter, err error) {
	apiWriteError(w, err, "rechargez la page pour récupérer les modifications de topo.yaml ou de site.yaml")
}

// handleSectorCreate : POST /api/sectors {name} (topo à un site) ou POST
// /api/site/{site}/sectors {name} — crée sectors/NN-slug.yaml (secteur vide)
// dans le site et, si le fichier du site a une liste `sectors:`, l'y ajoute.
func (s *scope) handleSectorCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	name, err := model.ValidSectorName(req.Name)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := targetSite(w, t, r)
	if st == nil {
		return
	}
	if st.Sector(model.Slugify(name)) != nil {
		apiError(w, 400, "un secteur « %s » existe déjà", model.Slugify(name))
		return
	}
	if other := st.SectorByName(name); other != nil {
		apiError(w, 400, "un secteur nommé « %s » existe déjà dans ce site (%s)", other.Name, filepath.Base(other.Path))
		return
	}
	rel, err := model.CreateSectorIn(st.Dir, name, false)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var wrote int64
	if len(st.Order) > 0 {
		files, err := s.sectorRels(st, st.Sectors)
		if err == nil {
			wrote, err = model.SaveSiteOrder(st, append(files, rel), req.listMTime(st))
		}
		if err != nil {
			s.removeFile(path.Join(s.mustRel(st.Dir), rel)) // sans entrée dans `sectors:`, le fichier ne serait pas chargé
			s.failSectors(w, err)
			return
		}
	}
	s.invalidateLoad()
	rt, _ := s.relTopo(filepath.Join(st.Dir, filepath.FromSlash(rel)))
	s.sectorsOK(w, t, st, wrote, map[string]any{"site": st.Slug, "slug": model.SectorSlug(filepath.Base(rel)), "file": rt})
}

// mustRel : chemin d'un dossier relatif au topo (« . » si c'est le topo).
func (s *scope) mustRel(abs string) string {
	rel, err := s.relRoot(abs)
	if err != nil {
		return "."
	}
	return rel
}

// removeFile retire un fichier que l'éditeur vient de créer (retour arrière).
func (s *scope) removeFile(rel string) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	_ = mount.RemoveAll(root, rel)
}

// handleSectorDelete : POST /api/sector/{slug}/delete {name} (ou /api/site/{site}/sector/{slug}/delete)
// — « name » doit être le nom exact du secteur (confirmation). Le fichier est
// déplacé dans <topo>/.corbeille/, jamais supprimé ; il est retiré de `sectors:`
// s'il y figure. Un site garde au moins un secteur.
func (s *scope) handleSectorDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	if req.Name != sec.Name {
		apiError(w, 400, "confirmation : le nom saisi ne correspond pas au nom du secteur")
		return
	}
	if len(st.Sectors) <= 1 {
		if st.Implicit {
			apiError(w, 400, "un topo doit garder au moins un secteur")
		} else {
			apiError(w, 400, "un site doit garder au moins un secteur")
		}
		return
	}
	defer s.lockSector(sec.Path)() // pas d'enregistrement du secteur pendant le déplacement
	rel, err := s.relRoot(sec.Path)
	if err != nil {
		apiError(w, 500, "%v", ErrEscape)
		return
	}
	var before []string
	var wrote int64
	if len(st.Order) > 0 {
		if before, err = s.sectorRels(st, st.Sectors); err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		inSite, err := filepath.Rel(st.Dir, sec.Path)
		if err != nil {
			apiError(w, 500, "%v", ErrEscape)
			return
		}
		inSite = filepath.ToSlash(inSite)
		var after []string
		for _, f := range before {
			if f != inSite {
				after = append(after, f)
			}
		}
		if wrote, err = model.SaveSiteOrder(st, after, req.listMTime(st)); err != nil {
			s.failSectors(w, err)
			return
		}
	}
	trashed, err := model.TrashSector(s.root, rel)
	if err != nil {
		if before != nil {
			_, _ = model.SaveSiteOrder(st, before, 0) // retour arrière
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, st, wrote, map[string]any{"trashed": trashed, "file": filepath.ToSlash(mustRelTo(st.Dir, sec.Path)), "index": sectorIndex(st, sec)})
}

func mustRelTo(base, abs string) string {
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return filepath.Base(abs)
	}
	return rel
}

func sectorIndex(st *model.Site, sec *model.Sector) int {
	for i, x := range st.Sectors {
		if x == sec {
			return i
		}
	}
	return -1
}

// handleSectorRestore : POST /api/sectors/restore {trashed, file, index} (ou /api/site/{site}/sectors/restore)
// — annule une suppression : remet le fichier de la corbeille à sa place dans le site et le replace dans
// `sectors:` (au rang index, ou à la fin) si le site a une liste.
func (s *scope) handleSectorRestore(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := targetSite(w, t, r)
	if st == nil {
		return
	}
	file := path.Clean(req.File)
	if !filepath.IsLocal(file) || path.Dir(file) != model.SectorsDir {
		apiError(w, 400, "fichier de secteur invalide : %s", req.File)
		return
	}
	dst := path.Join(s.mustRelRoot(st.Dir), file)
	if err := model.RestoreSector(s.root, req.Trashed, dst); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var wrote int64
	if len(st.Order) > 0 {
		files, err := s.sectorRels(st, st.Sectors)
		if err == nil {
			i := req.Index
			if i < 0 || i > len(files) {
				i = len(files)
			}
			files = append(files[:i:i], append([]string{file}, files[i:]...)...)
			wrote, err = model.SaveSiteOrder(st, files, req.listMTime(st))
		}
		if err != nil { // retour arrière : le fichier repart dans la corbeille
			_, _ = model.TrashSector(s.root, dst)
			s.failSectors(w, err)
			return
		}
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, st, wrote, map[string]any{"slug": model.SectorSlug(path.Base(file))})
}

// handleSectorOrder : POST /api/sectors/order {slugs} (ou /api/site/{site}/sectors/order)
// — nouvel ordre des secteurs du site (permutation des secteurs existants),
// écrit dans `sectors:` du fichier du site (créée si absente) ; contrôle de
// conflit sur ce fichier.
func (s *scope) handleSectorOrder(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := targetSite(w, t, r)
	if st == nil {
		return
	}
	mt := req.listMTime(st)
	if mt == 0 {
		apiError(w, 400, "topo_mtime manquant")
		return
	}
	if len(req.Slugs) != len(st.Sectors) {
		apiError(w, 400, "la liste doit contenir exactement les %d secteurs existants", len(st.Sectors))
		return
	}
	seen := map[string]bool{}
	var secs []*model.Sector
	for _, slug := range req.Slugs {
		sec := st.Sector(slug)
		if sec == nil || seen[sec.Slug] {
			apiError(w, 400, "secteur %q inconnu ou en double", slug)
			return
		}
		seen[sec.Slug] = true
		secs = append(secs, sec)
	}
	files, err := s.sectorRels(st, secs)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	wrote, err := model.SaveSiteOrder(st, files, mt)
	if err != nil {
		s.failSectors(w, err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, st, wrote, nil)
}
