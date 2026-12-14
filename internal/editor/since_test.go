package editor

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// Sondage d'une page de secteur : ?since=<mtime> inchangé donne 204 sans corps ; un autre mtime, ou un
// fichier modifié depuis, le secteur complet.
func TestSectorGetSince(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	mt := strconv.FormatInt(v.MTime, 10)
	if w := do(s, "GET", "/api/sector/a?since="+mt, nil, ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("inchangé : %d, %d octets (attendu 204 vide)", w.Code, w.Body.Len())
	}
	if w := do(s, "GET", "/api/sector/a?since=1", nil, ""); w.Code != 200 {
		t.Fatalf("autre mtime : %d (attendu 200)", w.Code)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(sector, later, later); err != nil {
		t.Fatal(err)
	}
	s.invalidateAll()
	if w := do(s, "GET", "/api/sector/a?since="+mt, nil, ""); w.Code != 200 {
		t.Fatalf("fichier modifié depuis : %d (attendu 200)", w.Code)
	}
}
