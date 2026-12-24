package editor

import (
	"bytes"
	"image"
	"image/gif"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListenPreviewWanted(t *testing.T) {
	ed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ed.Close() }()
	edAddr := ed.Addr().String()

	// port demandé libre : exigé tel quel (« port » seul, « :port » et « hôte:port »)
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(free.Addr().String())
	_ = free.Close()
	for _, want := range []string{port, ":" + port, "127.0.0.1:" + port} {
		ln, err := listenPreview(edAddr, want)
		if err != nil {
			t.Fatalf("%q : %v", want, err)
		}
		if _, p, _ := net.SplitHostPort(ln.Addr().String()); p != port {
			t.Errorf("%q : port %s, attendu %s", want, p, port)
		}
		_ = ln.Close()
	}
	// occupé : erreur (pas de repli silencieux sur un autre port)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	if ln, err := listenPreview(edAddr, busy.Addr().String()); err == nil {
		_ = ln.Close()
		t.Error("port occupé accepté")
	}
	// invalide, ou identique à l'éditeur
	for _, bad := range []string{"abc", "host:xx", "70000", edAddr} {
		if ln, err := listenPreview(edAddr, bad); err == nil {
			_ = ln.Close()
			t.Errorf("%q accepté", bad)
		}
	}
	// sans demande : comportement d'avant (un écouteur est ouvert)
	ln, err := listenPreview(edAddr, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
}

// Audit A-31 : les envois d'images d'un secteur n'acceptent que JPEG et PNG, et le disent ; ceux du topo
// (couverture, pages) gardent la liste complète.
func TestPhotoUploadFormatMessage(t *testing.T) {
	s, dir := newTestServer(t)
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	var g bytes.Buffer
	_ = gif.Encode(&g, img, nil)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	st, err := os.Stat(sector)
	if err != nil {
		t.Fatal(err)
	}
	w := upload(t, s, map[string]string{"kind": "photo", "mtime": itoa(st.ModTime().UnixNano())}, "anim.gif", g.Bytes())
	if w.Code != 400 || !strings.Contains(w.Body.String(), "(JPEG ou PNG)") || strings.Contains(w.Body.String(), "WebP") {
		t.Errorf("GIF refusé pour une photo : %d %s", w.Code, w.Body)
	}
}
