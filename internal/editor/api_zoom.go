package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// zoomRequest : création d'un sous-secteur par un cadre tiré sur une photo du secteur.
type zoomRequest struct {
	MTime int64 `json:"mtime,string"`
	// Photo : photo découpée (vue d'ensemble) ; Rect : cadre [x, y, largeur, hauteur] en fraction de
	// cette photo ; Part : nom du sous-secteur.
	Photo string     `json:"photo"`
	Rect  [4]float64 `json:"rect"`
	Part  string     `json:"part"`
}

// handleZoomCreate découpe dans l'image d'origine d'une photo le cadre demandé (pleine résolution,
// JPEG), l'ajoute au secteur comme vue zoomée nommée (part, zoom) et y déplace les tracés de la photo
// qui tiennent dans le cadre (model.CreateZoom). Le cadre est arrondi au pixel près.
func (s *scope) handleZoomCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	var req zoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	req.Part = strings.TrimSpace(req.Part)
	if req.Part == "" {
		apiError(w, 400, "nom du sous-secteur manquant")
		return
	}
	if err := model.ValidPart(req.Part); err != nil {
		apiError(w, 400, "sous-secteur : %v", err)
		return
	}
	if req.MTime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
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
	of := sec.Photo(req.Photo)
	switch {
	case of == nil:
		apiError(w, 400, "photo %q inconnue", req.Photo)
		return
	case of.Zoom != nil:
		apiError(w, 400, "la photo %q est déjà un zoom : tirez le cadre sur la vue d'ensemble", req.Photo)
		return
	}
	z := &model.Zoom{Of: of.ID, Rect: req.Rect}
	if !z.ValidRect() {
		apiError(w, 400, "cadre hors de la photo")
		return
	}
	imgBase := s.siteBase(st)
	imgDir := model.ImagesDir
	if !st.Implicit {
		if rel, err := filepath.Rel(imgBase, st.Dir); err == nil {
			imgDir = path.Join(filepath.ToSlash(rel), model.ImagesDir)
		}
	}
	if _, err := SafeJoin(imgBase, imgDir); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	srcRel, err := filepath.Rel(imgBase, of.Abs)
	if err != nil || strings.HasPrefix(srcRel, "..") {
		apiError(w, 403, "image hors du site")
		return
	}
	defer s.lockSector(sec.Path)()
	if err := model.CheckUnchanged(sec.Path, req.MTime); err != nil {
		apiError(w, 409, "%v : rechargez le secteur", model.ErrConflict)
		return
	}
	root, err := os.OpenRoot(imgBase)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	data, rect, err := cropImage(root, srcRel, req.Rect)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	z.Rect = rect
	stem := model.ZoomPhotoName(sec.Slug, req.Part)
	dstRel, err := mount.Reserve(root, imgDir, stem, ".jpg")
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := mount.WriteFile(root, dstRel, data, 0o644); err != nil {
		_ = mount.Remove(root, dstRel)
		apiWriteError(w, err, "")
		return
	}
	id := strings.TrimSuffix(path.Base(dstRel), ".jpg")
	for n := 2; sec.Photo(id) != nil; n++ {
		id = fmt.Sprintf("%s-%d", strings.TrimSuffix(path.Base(dstRel), ".jpg"), n)
	}
	rel, err := filepath.Rel(filepath.Dir(sec.Path), filepath.Join(imgBase, filepath.FromSlash(dstRel)))
	if err != nil {
		_ = mount.Remove(root, dstRel)
		apiError(w, 500, "%v", err)
		return
	}
	mt, _, err := model.CreateZoom(sec, model.Photo{ID: id, File: filepath.ToSlash(rel), Part: req.Part, Zoom: z}, req.MTime)
	if err != nil {
		if mt == 0 { // photo non ajoutée : l'image n'a plus d'objet
			_ = mount.Remove(root, dstRel)
		}
		s.invalidateLoad()
		apiWriteError(w, err, "rechargez le secteur")
		return
	}
	s.invalidateLoad()
	if err := s.raiseSectorFormat(st.Slug, sec.Slug); err != nil {
		apiWriteError(w, err, "")
		return
	}
	s.respondSector(w, st.Slug, sec.Slug, mt)
}

// cropImage découpe le cadre rect (fractions) de l'image src (relative à root) à pleine résolution et
// l'encode en JPEG. Renvoie aussi le cadre arrondi au pixel (en fractions).
func cropImage(root *os.Root, src string, rect [4]float64) ([]byte, [4]float64, error) {
	f, err := root.Open(src)
	if err != nil {
		return nil, rect, err
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := imgproc.Probe(f)
	if err != nil {
		return nil, rect, i18n.Errorf("image d'origine : %w", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, rect, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, rect, i18n.Errorf("image d'origine : %w", err)
	}
	W, H := cfg.Width, cfg.Height
	x0, y0 := int(math.Round(rect[0]*float64(W))), int(math.Round(rect[1]*float64(H)))
	x1, y1 := min(W, int(math.Round((rect[0]+rect[2])*float64(W)))), min(H, int(math.Round((rect[1]+rect[3])*float64(H))))
	if x1-x0 < 16 || y1-y0 < 16 {
		return nil, rect, i18n.Errorf("cadre trop petit (%d×%d px)", x1-x0, y1-y0)
	}
	b := img.Bounds()
	sub := image.NewRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	draw.Draw(sub, sub.Bounds(), img, image.Pt(b.Min.X+x0, b.Min.Y+y0), draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, sub, &jpeg.Options{Quality: 90}); err != nil {
		return nil, rect, err
	}
	fw, fh := float64(W), float64(H)
	return buf.Bytes(), [4]float64{float64(x0) / fw, float64(y0) / fh, float64(x1-x0) / fw, float64(y1-y0) / fh}, nil
}
