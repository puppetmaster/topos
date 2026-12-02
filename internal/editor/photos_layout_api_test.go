package editor

import (
	"os"
	"strings"
	"testing"
)

// pdf_photos (secteur) et pdf_side (photo) : lus, écrits, « auto » et "" retirent la clé, valeur inconnue refusée.
func TestPhotoLayoutAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if v.PDFPhotos != "" || v.Photos[0].PDFSide != "" {
		t.Fatalf("défauts : %q %q", v.PDFPhotos, v.Photos[0].PDFSide)
	}
	body := func(pp, side string) string {
		return `,"pdf_photos":"` + pp + `","photos":[{"id":"p1","pdf_side":"` + side + `","references":[]}],` + routesKeep
	}
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body("each", "right"))); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), "pdf_photos: each") || !strings.Contains(string(b), "pdf_side: right") {
		t.Fatalf("YAML :\n%s", b)
	}
	v = getSector(t, s, "a")
	if v.PDFPhotos != "each" || v.Photos[0].PDFSide != "right" {
		t.Errorf("relecture : %q %q", v.PDFPhotos, v.Photos[0].PDFSide)
	}
	for name, bad := range map[string]string{"pdf_photos": body("mosaic", ""), "pdf_side": body("each", "top")} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, bad)); w.Code != 400 {
			t.Errorf("%s inconnu : %d", name, w.Code)
		}
	}
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, body("auto", ""))); w.Code != 200 {
		t.Fatalf("POST auto : %d %s", w.Code, w.Body)
	}
	if b, _ = os.ReadFile(sector); strings.Contains(string(b), "pdf_photos") || strings.Contains(string(b), "pdf_side") {
		t.Errorf("clés non retirées :\n%s", b)
	}
}
