package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Vue d'ensemble assemblée : les photos des sous-secteurs côte à côte, à la même hauteur, séparées et
// bordées d'une petite marge d'un fond neutre (voir model.PlanMontage).
const (
	montageMaxH   = 1600  // hauteur maximale des photos posées (px)
	montageMaxW   = 16000 // largeur maximale de la vue (px) : au-delà, la hauteur baisse
	montageMargin = 0.03  // marge, en fraction de la hauteur des photos
)

// montageBG : fond des marges, un gris chaud clair.
var montageBG = color.RGBA{0xee, 0xeb, 0xe5, 0xff}

// montageLayout place des images de tailles sizes ([largeur, hauteur]) côte à côte : renvoie la taille
// de la vue et, pour chacune, son emplacement [x, y, largeur, hauteur] en pixels.
func montageLayout(sizes [][2]int) (w, h int, place [][4]int) {
	ph := 0
	for _, s := range sizes {
		ph = max(ph, s[1])
	}
	ph = min(ph, montageMaxH)
	widths := func(ph int) (int, []int, int) {
		m := max(4, int(math.Round(float64(ph)*montageMargin)))
		ws := make([]int, len(sizes))
		tot := m
		for i, s := range sizes {
			ws[i] = max(1, int(math.Round(float64(s[0])*float64(ph)/float64(s[1]))))
			tot += ws[i] + m
		}
		return tot, ws, m
	}
	tot, ws, m := widths(ph)
	if tot > montageMaxW {
		ph = max(64, ph*montageMaxW/tot)
		tot, ws, m = widths(ph)
	}
	x := m
	for _, wi := range ws {
		place = append(place, [4]int{x, m, wi, ph})
		x += wi + m
	}
	return tot, ph + 2*m, place
}

type montageRequest struct {
	MTime int64 `json:"mtime,string"`
}

// handleMontage assemble (ou refait) la vue d'ensemble d'un secteur à sous-secteurs qui n'a pas de
// photo d'ensemble : image JPEG écrite dans le dossier images du site, photo ajoutée en tête du
// secteur, chaque photo posée devenant le zoom de son emplacement.
func (s *scope) handleMontage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<12)
	var req montageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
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
	plan, err := sec.PlanMontage()
	if err != nil {
		apiError(w, 400, "%v", err)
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
	srcs := make([]string, len(plan.Sources))
	for i, p := range plan.Sources {
		rel, err := filepath.Rel(imgBase, p.Abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			apiError(w, 403, "image hors du site (photo %q)", p.ID)
			return
		}
		srcs[i] = rel
	}
	// la vue déjà assemblée est réécrite sur place si elle est dans le site ; sinon nouveau fichier
	dstRel := ""
	if plan.Existing != nil {
		if rel, err := filepath.Rel(imgBase, plan.Existing.Abs); err == nil && !strings.HasPrefix(rel, "..") {
			dstRel = filepath.ToSlash(rel)
		}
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
	data, rects, err := buildMontage(root, srcs)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	reserved := false
	if dstRel == "" {
		if dstRel, err = mount.Reserve(root, imgDir, plan.ID, ".jpg"); err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		reserved = true
	}
	if err := mount.WriteFile(root, dstRel, data, 0o644); err != nil {
		if reserved {
			_ = mount.Remove(root, dstRel)
		}
		apiWriteError(w, err, "")
		return
	}
	file, err := filepath.Rel(filepath.Dir(sec.Path), filepath.Join(imgBase, filepath.FromSlash(dstRel)))
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	byID := make(map[string][4]float64, len(rects))
	for i, p := range plan.Sources {
		byID[p.ID] = rects[i]
	}
	mt, err := model.ApplyMontage(sec.Path, plan.ID, filepath.ToSlash(file), byID, req.MTime)
	if err != nil {
		if reserved {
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

// buildMontage lit les images srcs (relatives à root), les pose côte à côte (montageLayout) et encode
// la vue en JPEG. Renvoie aussi l'emplacement de chacune, en fractions de la vue.
func buildMontage(root *os.Root, srcs []string) ([]byte, [][4]float64, error) {
	imgs := make([]image.Image, len(srcs))
	sizes := make([][2]int, len(srcs))
	for i, src := range srcs {
		img, err := decodeImage(root, src)
		if err != nil {
			return nil, nil, err
		}
		b := img.Bounds()
		imgs[i], sizes[i] = img, [2]int{b.Dx(), b.Dy()}
	}
	w, h, place := montageLayout(sizes)
	if err := imgproc.CheckConfig(image.Config{Width: w, Height: h, ColorModel: color.RGBAModel}); err != nil {
		return nil, nil, i18n.Errorf("vue d'ensemble trop grande : %w", err)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(out, out.Bounds(), image.NewUniform(montageBG), image.Point{}, xdraw.Src)
	rects := make([][4]float64, len(place))
	fw, fh := float64(w), float64(h)
	for i, pl := range place {
		dst := image.Rect(pl[0], pl[1], pl[0]+pl[2], pl[1]+pl[3])
		xdraw.CatmullRom.Scale(out, dst, imgs[i], imgs[i].Bounds(), xdraw.Src, nil)
		imgs[i] = nil // mémoire : l'image d'origine n'a plus d'usage
		rects[i] = [4]float64{float64(pl[0]) / fw, float64(pl[1]) / fh, float64(pl[2]) / fw, float64(pl[3]) / fh}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), rects, nil
}

// decodeImage lit l'image src (relative à root), taille vérifiée avant le décodage.
func decodeImage(root *os.Root, src string) (image.Image, error) {
	f, err := root.Open(src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // lecture seule
	if _, _, err := imgproc.Probe(f); err != nil {
		return nil, i18n.Errorf("image %s : %w", path.Base(src), err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, i18n.Errorf("image %s : %w", path.Base(src), err)
	}
	return img, nil
}
