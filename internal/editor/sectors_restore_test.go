package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Suppression puis annulation : le fichier revient à sa place, au même rang dans `sectors:`.
func TestSectorDeleteThenRestore(t *testing.T) {
	files := twoSiteFiles()
	files["sites/a/site.yaml"] = "name: Alpha\nsectors:\n  - sectors/01-x.yaml\n  - sectors/02-y.yaml\n"
	s, dir := sitesServer(t, files)
	mt := func() string { return mtStr(t, filepath.Join(dir, "sites/a/site.yaml")) }
	del := post(t, s, "/api/site/a/sector/x/delete", `{"name":"X","site_mtime":"`+mt()+`"}`, 200)
	if del["file"] != "sectors/01-x.yaml" || del["index"] != float64(0) {
		t.Fatalf("réponse de suppression : %v", del)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites/a/sectors/01-x.yaml")); err == nil {
		t.Fatal("fichier encore en place")
	}
	// chemins hors corbeille ou hors du dossier des secteurs : refusés
	post(t, s, "/api/site/a/sectors/restore", `{"trashed":"sites/a/site.yaml","file":"sectors/01-x.yaml","site_mtime":"`+mt()+`"}`, 400)
	post(t, s, "/api/site/a/sectors/restore", `{"trashed":"`+del["trashed"].(string)+`","file":"../x.yaml","site_mtime":"`+mt()+`"}`, 400)
	post(t, s, "/api/site/a/sectors/restore", `{"trashed":"`+del["trashed"].(string)+`","file":"sectors/01-x.txt","site_mtime":"`+mt()+`"}`, 400)
	post(t, s, "/api/site/a/sectors/restore", `{"trashed":"`+del["trashed"].(string)+`","file":"sectors/01-x.yaml","index":0,"site_mtime":"`+mt()+`"}`, 200)
	b, err := os.ReadFile(filepath.Join(dir, "sites/a/site.yaml"))
	if err != nil || strings.Index(string(b), "01-x.yaml") > strings.Index(string(b), "02-y.yaml") {
		t.Errorf("site.yaml : %s %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites/a/sectors/01-x.yaml")); err != nil {
		t.Error(err)
	}
	// rien à écraser : une seconde restauration échoue
	post(t, s, "/api/site/a/sectors/restore", `{"trashed":"`+del["trashed"].(string)+`","file":"sectors/01-x.yaml","site_mtime":"`+mt()+`"}`, 400)
}

// Deux secteurs de même nom (apostrophe, accents, casse ignorés) dans un site : refusé à la création.
func TestSectorCreateRefusesSameName(t *testing.T) {
	files := twoSiteFiles()
	files["sites/a/sectors/03-m.yaml"] = apiSec("Mur d'échauffement")
	s, _ := sitesServer(t, files)
	for _, n := range []string{"Mur d’échauffement", "MUR D'ECHAUFFEMENT", "mur  d'échauffement "} {
		post(t, s, "/api/site/a/sectors", `{"name":"`+n+`"}`, 400)
	}
	post(t, s, "/api/site/b/sectors", `{"name":"Mur d'échauffement"}`, 200) // un autre site : permis
}
