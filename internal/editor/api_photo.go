// Envoi d'une photo de secteur.

package editor

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store/mount"
)

const maxUpload = 40 << 20

// imageUpload : image reçue par un formulaire multipart, déjà contrôlée.
type imageUpload struct {
	data []byte
	cfg  image.Config
	ext  string // .jpg ou .png
	stem string // nom de fichier nettoyé (peut être vide)
}

// readImageUpload lit le champ « file » : taille bornée, dimensions lues avant
// tout décodage (plafonds de imgproc). Formats : JPEG, PNG, WebP et GIF (couverture,
// bannière, pages) ; photosOnly : JPEG et PNG seulement (photos, illustrations et
// images de référence d'un secteur, comme le sélecteur de fichier de l'éditeur), avec
// un message qui nomme les formats de l'usage. Écrit la réponse d'erreur et renvoie
// false en cas de refus.
func readImageUpload(w http.ResponseWriter, r *http.Request, photosOnly bool) (imageUpload, bool) {
	f, hdr, err := r.FormFile("file")
	if err != nil {
		apiError(w, 400, "fichier manquant")
		return imageUpload{}, false
	}
	defer func() { _ = f.Close() }() // lecture seule
	data, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil || len(data) > maxUpload {
		apiError(w, 413, "image trop volumineuse (max %d Mo)", maxUpload>>20)
		return imageUpload{}, false
	}
	// Dimensions lues avant tout décodage : plafonds de pixels (bombe de décompression).
	cfg, format, err := imgproc.Probe(bytes.NewReader(data))
	if errors.Is(err, imgproc.ErrTooLarge) {
		apiError(w, 413, "%v", err)
		return imageUpload{}, false
	}
	ext := ""
	switch format {
	case "jpeg":
		ext = ".jpg"
	case "png", "gif", "webp":
		ext = "." + format
	}
	if photosOnly && (format == "gif" || format == "webp") {
		ext = ""
	}
	if err != nil || ext == "" {
		if photosOnly {
			apiError(w, 400, "format d'image non pris en charge pour une photo (JPEG ou PNG)")
		} else {
			apiError(w, 400, "format d'image non pris en charge (JPEG, PNG, WebP ou GIF)")
		}
		return imageUpload{}, false
	}
	// photo de téléphone : couchée, avec une mention EXIF « à tourner » que ni le PDF ni le site ne liraient
	if ext == ".jpg" {
		if data, cfg, err = imgproc.Upright(data, cfg); err != nil {
			apiError(w, 400, "image illisible : %v", err)
			return imageUpload{}, false
		}
	}
	stem := model.Slugify(strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename)))
	if len(stem) > 60 {
		stem = strings.Trim(stem[:60], "-")
	}
	return imageUpload{data: data, cfg: cfg, ext: ext, stem: stem}, true
}

// handlePhotoUpload reçoit une image (JPEG ou PNG, plafonds de imgproc) :
//   - par défaut (kind=photo) : une photo du secteur, copiée dans images/ et
//     ajoutée au YAML ;
//   - kind=replace&photo=<id> : nouvelle image de la photo <id> (copiée sous un
//     nom neuf dans images/, le YAML pointe dessus ; l'ancien fichier reste) ;
//   - kind=reference : une image de référence copiée dans images/refs/ ;
//   - kind=illustration : une illustration copiée dans images/.
//
// Pour reference et illustration le YAML n'est pas touché : le client l'ajoute
// à ses modifications et l'écrit avec « Enregistrer ».
func (s *scope) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }() // fichiers temporaires du formulaire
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
	kind := r.FormValue("kind")
	var replaceID string
	switch kind {
	case "", "photo", "reference", "illustration":
	case "replace":
		replaceID = r.FormValue("photo")
		if sec.Photo(replaceID) == nil {
			apiError(w, 400, "photo %q inconnue", replaceID)
			return
		}
	default:
		apiError(w, 400, "type d'envoi inconnu")
		return
	}
	isRef := kind == "reference"
	isIll := kind == "illustration"
	mtime, err := strconv.ParseInt(r.FormValue("mtime"), 10, 64)
	if err != nil || mtime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	up, ok := readImageUpload(w, r, true)
	if !ok {
		return
	}
	data, cfg, ext, stem := up.data, up.cfg, up.ext, up.stem
	// les images d'un site vont dans son dossier images/ (celui du topo pour un topo hérité)
	imgBase := s.siteBase(st) // dossier du topo (autonome) ou du site (bibliothèque) : rien n'est écrit ailleurs
	imgDir := model.ImagesDir
	if !st.Implicit {
		if rel, err := filepath.Rel(imgBase, st.Dir); err == nil {
			imgDir = path.Join(filepath.ToSlash(rel), model.ImagesDir)
		}
	}
	subdir, defStem := imgDir, "photo"
	switch {
	case isRef:
		subdir, defStem = imgDir+"/refs", "reference"
	case isIll:
		defStem = "illustration"
	}
	if stem == "" {
		stem = defStem
	}
	if _, err := SafeJoin(imgBase, subdir); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	// Contrôle de la date du secteur, réservation du nom et écriture sont faits
	// sous le verrou du secteur : un seul envoi ou enregistrement à la fois.
	defer s.lockSector(sec.Path)()
	if err := model.CheckUnchanged(sec.Path, mtime); err != nil {
		apiError(w, 409, "%v : rechargez le secteur", model.ErrConflict)
		return
	}
	root, err := os.OpenRoot(imgBase)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	// Le nom est réservé par création exclusive (O_EXCL) : jamais deux fois le même.
	dstRel, err := mount.Reserve(root, subdir, stem, ext)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := mount.WriteFile(root, dstRel, data, 0o644); err != nil {
		_ = mount.Remove(root, dstRel) // le nom réservé n'a plus d'objet
		apiWriteError(w, err, "")
		return
	}
	dst := filepath.Join(imgBase, filepath.FromSlash(dstRel))
	// chemin de l'image vu du fichier du secteur ; en cas d'échec, l'image écrite n'a plus d'objet
	rel, err := filepath.Rel(filepath.Dir(sec.Path), dst)
	if err != nil {
		_ = mount.Remove(root, dstRel)
		apiError(w, 500, "%v", err)
		return
	}
	rel = filepath.ToSlash(rel)
	if isIll {
		writeJSON(w, 200, illJSON{File: rel, Place: "auto", Width: model.IllustrationWidthColumn, Side: "right", URL: s.mediaURL(dst), W: cfg.Width, H: cfg.Height})
		return
	}
	if replaceID != "" {
		newMT, err := model.ReplacePhotoFile(sec.Path, replaceID, rel, mtime)
		if err != nil {
			_ = mount.Remove(root, dstRel)
			apiWriteError(w, err, "rechargez le secteur")
			return
		}
		s.invalidateLoad()
		s.respondSector(w, st.Slug, sec.Slug, newMT)
		return
	}
	if isRef {
		writeJSON(w, 200, refJSON{
			File: rel, URL: s.mediaURL(dst), W: cfg.Width, H: cfg.Height,
			Opacity: model.DefaultReferenceOpacity, Transform: model.IdentityTransform,
		})
		return
	}
	id := strings.TrimSuffix(path.Base(dstRel), ext) // stem, ou stem-2… : unique parmi les fichiers
	used := map[string]bool{}
	for _, p := range sec.Photos {
		used[p.ID] = true
	}
	base := id
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	newMT, err := model.AddPhoto(sec.Path, model.Photo{ID: id, File: rel, Caption: strings.TrimSpace(r.FormValue("caption"))}, mtime)
	if err != nil {
		_ = mount.Remove(root, dstRel)
		apiWriteError(w, err, "rechargez le secteur")
		return
	}
	s.invalidateLoad()
	s.respondSector(w, st.Slug, sec.Slug, newMT)
}
