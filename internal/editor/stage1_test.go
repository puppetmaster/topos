package editor

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/testimg"
)

const stage1Sector = `# secteur
name: A
photos:
  - id: p1
    file: ../images/p1.jpg
  - id: p2
    file: ../images/p2.jpg
illustrations:
  - { file: ../images/i1.jpg, caption: Une }
routes:
  - num: "1"
    name: V1
    grade: 6a
    line:
      photo: p1
      points: [[0.1, 0.9], [0.2, 0.5]]
  - num: "2"
    name: V2
    grade: 5c
    pitches:
      - { grade: 5c, length: 20 }
`

func stage1Server(t *testing.T) (*Server, string, string) {
	t.Helper()
	s, dir := newTestServer(t)
	for _, f := range []string{"p1.jpg", "p2.jpg", "i1.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, "images", f), jpegBytes(t, 120, 80), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(sector, []byte(stage1Sector), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, dir, sector
}

func getSector(t *testing.T, s *Server, slug string) sectorJSON {
	t.Helper()
	w := do(s, "GET", "/api/sector/"+slug, nil, "")
	if w.Code != 200 {
		t.Fatalf("GET : %d %s", w.Code, w.Body)
	}
	var v sectorJSON
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// saveBody construit une requête d'enregistrement : extra = champs JSON supplémentaires.
func saveBody(v sectorJSON, extra string) string {
	return `{"mtime":"` + itoa(v.MTime) + `","name":"A","description":""` + extra + `}`
}

const routesKeep = `"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","line":{"photo":"p1","points":[[0.1,0.9],[0.2,0.5]],"belays":[],"label":null}},` +
	`{"orig":1,"num":"2","name":"V2","grade":"5c"}]`

func TestSectorFieldsAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if v.File != "01-a.yaml" || len(v.Illustrations) != 1 || v.Illustrations[0].URL == "" || len(v.Routes[1].Pitches) != 1 || v.Routes[1].Pitches[0].Color == "" {
		t.Fatalf("lecture : %+v", v)
	}
	body := saveBody(v, `,"approach":" 5 min ","orientation":"SO",`+routesKeep+
		`,"photos":[{"id":"p1","caption":"Vue","credit":"Moi","no_title":true,"references":[]}]`)
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	for _, want := range []string{"approach: 5 min", "orientation: SO", "caption: Vue", "credit: Moi", "no_title: true", "# secteur", "pitches:"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manque %q :\n%s", want, b)
		}
	}
	v = getSector(t, s, "a")
	if v.Approach != "5 min" || v.Orientation != "SO" || !v.Photos[0].NoTitle || v.Photos[0].Credit != "Moi" {
		t.Errorf("relecture : %+v", v)
	}
	// champs trop longs ou sur plusieurs lignes : refusés, fichier intact
	before, _ := os.ReadFile(sector)
	for _, extra := range []string{
		`,"approach":"a\nb",` + routesKeep, `,"orientation":"` + strings.Repeat("x", 41) + `",` + routesKeep,
		`,"approach":"` + strings.Repeat("x", 301) + `",` + routesKeep,
		`,"photos":[{"id":"p1","caption":"a\nb","references":[]}],` + routesKeep,
	} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, extra)); w.Code != 400 {
			t.Errorf("%s : %d", extra[:30], w.Code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
}

func TestPitchesAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	routes := func(pitches string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a"` + pitches + `},{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	// absent : longueurs conservées
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(""))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if v = getSector(t, s, "a"); len(v.Routes[1].Pitches) != 1 {
		t.Fatalf("pitches perdues : %+v", v.Routes[1].Pitches)
	}
	// ajout / réordonnancement
	body := saveBody(v, `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","pitches":[{"orig":-1,"grade":"6b","length":30},{"orig":-1,"grade":"7a"}]},`+
		`{"orig":1,"num":"2","name":"V2","grade":"5c","pitches":[{"orig":0,"grade":"5c","length":25}]}]`)
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	p := v.Routes[0].Pitches
	if len(p) != 2 || p[0].Grade != "6b" || p[0].Length != 30 || p[1].Grade != "7a" || p[0].Band == "" || p[0].Color == p[1].Color {
		t.Errorf("pitches : %+v", p)
	}
	if v.Routes[1].Pitches[0].Length != 25 {
		t.Errorf("modification : %+v", v.Routes[1].Pitches)
	}
	// invalides : cotation illisible, vide, longueur négative / énorme, trop de longueurs
	before, _ := os.ReadFile(sector)
	many := strings.Repeat(`{"orig":-1,"grade":"5a"},`, model.MaxPitches) + `{"orig":-1,"grade":"5a"}`
	for _, pj := range []string{
		`[{"orig":-1,"grade":"zzz"}]`, `[{"orig":-1,"grade":""}]`, `[{"orig":-1,"grade":"5a","length":-3}]`,
		`[{"orig":-1,"grade":"5a","length":99999}]`, `[` + many + `]`, `[{"orig":7,"grade":"5a"}]`,
	} {
		code := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(`,"pitches":`+pj))).Code
		if code != 400 && code != 500 {
			t.Errorf("%.40s : %d", pj, code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	// liste vide : retirées
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(`,"pitches":[]`))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if v = getSector(t, s, "a"); len(v.Routes[0].Pitches) != 0 {
		t.Errorf("non retirées : %+v", v.Routes[0].Pitches)
	}
}

// Le nom d'une longueur (champ « Nom » de la carte) : enregistré, relu, ramené sur une ligne, retiré si vide.
func TestPitchNameAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	routes := func(name string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","pitches":[{"orig":-1,"grade":"6b","length":30,"name":` + name + `,"description":"Dalle"},{"orig":-1,"grade":"6c"}]},` +
			`{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(`"Le pilier"`))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	p := getSector(t, s, "a").Routes[0].Pitches
	if len(p) != 2 || p[0].Name != "Le pilier" || p[0].Description != "Dalle" || p[1].Name != "" {
		t.Fatalf("pitches : %+v", p)
	}
	if y, _ := os.ReadFile(sector); !strings.Contains(string(y), "name: Le pilier") {
		t.Errorf("nom absent du YAML :\n%s", y)
	}
	// saisie sur plusieurs lignes : une seule ligne écrite
	v = getSector(t, s, "a")
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(`"Le\npilier "`))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if p = getSector(t, s, "a").Routes[0].Pitches; strings.ContainsAny(p[0].Name, "\n") || !strings.HasPrefix(p[0].Name, "Le") {
		t.Errorf("nom sur plusieurs lignes : %q", p[0].Name)
	}
	// vidé : la clé est retirée
	v = getSector(t, s, "a")
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(`""`))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if p = getSector(t, s, "a").Routes[0].Pitches; p[0].Name != "" {
		t.Errorf("nom non retiré : %q", p[0].Name)
	}
	if y, _ := os.ReadFile(sector); strings.Contains(string(y), "Pilier") || strings.Contains(string(y), "pilier") {
		t.Errorf("nom resté dans le YAML :\n%s", y)
	}
}

func TestPhotoOrderAndDeleteAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	noLine := `"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a"},{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	// suppression de p1 alors que la voie 1 y trace : refusée
	before, _ := os.ReadFile(sector)
	w := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+routesKeep+`,"photo_order":["p2"]`))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "p1") {
		t.Fatalf("attendu 400 : %d %s", w.Code, w.Body)
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	// tracé retiré dans la même requête : accepté ; l'image reste sur le disque
	w = do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+noLine+`,"photo_order":["p2"],"photos":[{"id":"p2","caption":"Seule","references":[]}]`))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	if len(v.Photos) != 1 || v.Photos[0].ID != "p2" || v.Photos[0].Caption != "Seule" || v.Routes[0].Line != nil || len(v.Routes) != 2 {
		t.Fatalf("après suppression : %+v", v)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(sector), "..", "images", "p1.jpg")); err != nil {
		t.Error("l'image a été supprimée")
	}
	// photo inconnue dans l'ordre
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+noLine+`,"photo_order":["zz"]`)); w.Code == 200 {
		t.Error("photo inconnue acceptée")
	}
}

func TestPhotoReorderAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+routesKeep+`,"photo_order":["p2","p1"]`)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	if v.Photos[0].ID != "p2" || v.Photos[1].ID != "p1" || v.Routes[0].Line.Photo != "p1" {
		t.Errorf("%+v", v.Photos)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "# secteur") {
		t.Error("commentaire perdu")
	}
}

func TestIllustrationAPI(t *testing.T) {
	s, dir, sector := stage1Server(t)
	v := getSector(t, s, "a")
	// envoi : fichier dans images/, YAML intact, nom réservé sans écraser
	before, _ := os.ReadFile(sector)
	w := upload(t, s, map[string]string{"kind": "illustration", "mtime": itoa(v.MTime)}, "Mon Dessin.jpg", jpegBytes(t, 40, 30))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var il illJSON
	if err := json.Unmarshal(w.Body.Bytes(), &il); err != nil {
		t.Fatal(err)
	}
	if il.File != "../images/mon-dessin.jpg" || il.W != 40 || il.H != 30 || il.URL == "" {
		t.Errorf("%+v", il)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "mon-dessin.jpg")); err != nil {
		t.Error(err)
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("le YAML a changé à l'envoi")
	}
	w2 := upload(t, s, map[string]string{"kind": "illustration", "mtime": itoa(v.MTime)}, "Mon Dessin.jpg", jpegBytes(t, 41, 30))
	var il2 illJSON
	_ = json.Unmarshal(w2.Body.Bytes(), &il2)
	if il2.File == il.File {
		t.Error("fichier écrasé")
	}
	// enregistrement : ajout, ordre, légende ; puis retrait (le fichier reste)
	body := saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":-1,"file":"`+il.File+`","caption":"Neuf","credit":"Moi"},{"orig":0,"file":"../images/i1.jpg","caption":"Une"}]`)
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	if len(v.Illustrations) != 2 || v.Illustrations[0].Caption != "Neuf" || v.Illustrations[0].W != 40 || v.Illustrations[1].File != "../images/i1.jpg" {
		t.Fatalf("%+v", v.Illustrations)
	}
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+routesKeep+`,"illustrations":[]`)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if v = getSector(t, s, "a"); len(v.Illustrations) != 0 {
		t.Errorf("non retirées : %+v", v.Illustrations)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "i1.jpg")); err != nil {
		t.Error("image supprimée")
	}
	// références invalides : traversée, extension, inexistant, lien vers l'extérieur
	for _, f := range []string{"../../outside.jpg", "../topo.yaml", "/etc/passwd.jpg", "../images/absent.jpg", "..\\\\x.jpg", ""} {
		code := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":-1,"file":"`+f+`"}]`)).Code
		if code == 200 {
			t.Errorf("%q accepté", f)
		}
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(dir), "outside.jpg"), filepath.Join(dir, "images", "lien.jpg")); err == nil {
		if code := do(s, "POST", "/api/sector/a", nil, saveBody(v, `,`+routesKeep+`,"illustrations":[{"orig":-1,"file":"../images/lien.jpg"}]`)).Code; code == 200 {
			t.Error("lien vers l'extérieur accepté")
		}
	}
}

func TestReplacePhotoAPI(t *testing.T) {
	s, dir, sector := stage1Server(t)
	v := getSector(t, s, "a")
	oldBytes, _ := os.ReadFile(filepath.Join(dir, "images", "p1.jpg"))
	w := upload(t, s, map[string]string{"kind": "replace", "photo": "p1", "mtime": itoa(v.MTime)}, "neuve.jpg", jpegBytes(t, 200, 100))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var nv sectorJSON
	_ = json.Unmarshal(w.Body.Bytes(), &nv)
	p := nv.Photos[0]
	if p.ID != "p1" || p.File != "../images/neuve.jpg" || p.W != 200 || p.H != 100 || nv.Routes[0].Line.Photo != "p1" {
		t.Errorf("%+v", p)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "images", "p1.jpg")); string(got) != string(oldBytes) {
		t.Error("ancienne image modifiée")
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "# secteur") || strings.Count(string(b), "p2.jpg") != 1 {
		t.Errorf("YAML :\n%s", b)
	}
	// photo inconnue ; date périmée ; image trop grande
	if w := upload(t, s, map[string]string{"kind": "replace", "photo": "zz", "mtime": itoa(nv.MTime)}, "x.jpg", jpegBytes(t, 20, 20)); w.Code != 400 {
		t.Errorf("photo inconnue : %d", w.Code)
	}
	if w := upload(t, s, map[string]string{"kind": "replace", "photo": "p1", "mtime": itoa(v.MTime)}, "x.jpg", jpegBytes(t, 20, 20)); w.Code != 409 {
		t.Errorf("conflit : %d", w.Code)
	}
	if w := upload(t, s, map[string]string{"kind": "replace", "photo": "p1", "mtime": itoa(nv.MTime)}, "bomb.png", testimg.BombPNG(20000, 20000)); w.Code != 413 {
		t.Errorf("bombe : %d", w.Code)
	}
	if w := upload(t, s, map[string]string{"kind": "illustration", "mtime": itoa(nv.MTime)}, "bomb.png", testimg.BombPNG(20000, 20000)); w.Code != 413 {
		t.Errorf("bombe (illustration) : %d", w.Code)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "images")); true {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "bomb") || strings.HasPrefix(e.Name(), "x") {
				t.Errorf("fichier écrit : %s", e.Name())
			}
		}
	}
}

func sectorSlugs(t *testing.T, s *Server) []string {
	t.Helper()
	w := do(s, "GET", "/api/topo", nil, "")
	var tp struct {
		Sectors   []struct{ Slug string } `json:"sectors"`
		TopoMTime string                  `json:"topoMTime"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tp); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range tp.Sectors {
		out = append(out, x.Slug)
	}
	return out
}

func topoMT(t *testing.T, dir string) string {
	t.Helper()
	st, err := os.Stat(filepath.Join(dir, "topo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return itoa(st.ModTime().UnixNano())
}

func TestSectorCreateDeleteReorderAPI(t *testing.T) {
	s, dir := newTestServer(t)
	// création
	w := do(s, "POST", "/api/sectors", nil, `{"name":"Grand Mur"}`)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors", "02-grand-mur.yaml")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sectorSlugs(t, s), ","); got != "a,grand-mur" {
		t.Fatalf("secteurs : %s", got)
	}
	// doublon, nom invalide
	for _, bad := range []string{`{"name":"grand  mur"}`, `{"name":""}`, `{"name":"!!!"}`, `{"name":"a\u0000b"}`, `{"name":"x"`} {
		if w := do(s, "POST", "/api/sectors", nil, bad); w.Code != 400 {
			t.Errorf("%s : %d", bad, w.Code)
		}
	}
	// ordre : sans conflit, puis avec une date périmée
	old := topoMT(t, dir)
	if w := do(s, "POST", "/api/sectors/order", nil, `{"slugs":["grand-mur","a"],"topo_mtime":"`+old+`"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := strings.Join(sectorSlugs(t, s), ","); got != "grand-mur,a" {
		t.Fatalf("ordre : %s", got)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if !strings.Contains(string(b), "title: T") || !strings.Contains(string(b), "sectors:") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	if w := do(s, "POST", "/api/sectors/order", nil, `{"slugs":["a","grand-mur"],"topo_mtime":"`+old+`"}`); w.Code != 409 {
		t.Errorf("conflit sur topo.yaml : %d %s", w.Code, w.Body)
	}
	// permutation invalide / date manquante
	cur := topoMT(t, dir)
	for _, bad := range []string{`{"slugs":["a"],"topo_mtime":"` + cur + `"}`, `{"slugs":["a","a"],"topo_mtime":"` + cur + `"}`,
		`{"slugs":["a","zz"],"topo_mtime":"` + cur + `"}`, `{"slugs":["a","grand-mur"]}`} {
		if w := do(s, "POST", "/api/sectors/order", nil, bad); w.Code != 400 {
			t.Errorf("%s : %d", bad, w.Code)
		}
	}
	// création quand une liste `sectors:` existe : le secteur y est ajouté
	if w := do(s, "POST", "/api/sectors", nil, `{"name":"Petit"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := strings.Join(sectorSlugs(t, s), ","); got != "grand-mur,a,petit" {
		t.Fatalf("secteurs : %s", got)
	}
	// suppression : confirmation par le nom exact, fichier déplacé dans .corbeille
	if w := do(s, "POST", "/api/sector/petit/delete", nil, `{"name":"petit"}`); w.Code != 400 {
		t.Errorf("mauvaise confirmation : %d", w.Code)
	}
	if w := do(s, "POST", "/api/sector/petit/delete", nil, `{"name":"Petit"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors", "03-petit.yaml")); err == nil {
		t.Error("fichier encore dans sectors/")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, model.TrashDir))
	if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), "-03-petit.yaml") {
		t.Errorf("corbeille : %v", entries)
	}
	if got := strings.Join(sectorSlugs(t, s), ","); got != "grand-mur,a" {
		t.Fatalf("secteurs : %s", got)
	}
	// le dernier secteur ne se supprime pas
	if w := do(s, "POST", "/api/sector/a/delete", nil, `{"name":"A"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/sector/grand-mur/delete", nil, `{"name":"Grand Mur"}`); w.Code != 400 {
		t.Errorf("dernier secteur : %d", w.Code)
	}
	if w := do(s, "POST", "/api/sector/inconnu/delete", nil, `{"name":"x"}`); w.Code != 404 {
		t.Errorf("secteur inconnu : %d", w.Code)
	}
}

func TestSectorDeleteWithoutOrderListAndTraversal(t *testing.T) {
	s, dir := newTestServer(t)
	do(s, "POST", "/api/sectors", nil, `{"name":"Autre"}`)
	for _, slug := range []string{"..%2ftopo", "%2e%2e%2f%2e%2e%2fetc%2fpasswd", "..%5ctopo"} {
		if w := do(s, "POST", "/api/sector/"+slug+"/delete", nil, `{"name":"x"}`); w.Code == 200 {
			t.Errorf("%s : %d", slug, w.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml")); err != nil {
		t.Fatal("topo.yaml supprimé")
	}
	// sans liste `sectors:`, topo.yaml n'est pas réécrit par la suppression
	before, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if w := do(s, "POST", "/api/sector/autre/delete", nil, `{"name":"Autre"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); string(after) != string(before) {
		t.Error("topo.yaml réécrit")
	}
	// .corbeille en lien symbolique : refusé, rien n'est déplacé
	do(s, "POST", "/api/sectors", nil, `{"name":"Troisieme"}`)
	victim := t.TempDir()
	_ = os.RemoveAll(filepath.Join(dir, model.TrashDir))
	if err := os.Symlink(victim, filepath.Join(dir, model.TrashDir)); err != nil {
		t.Fatal(err)
	}
	if w := do(s, "POST", "/api/sector/troisieme/delete", nil, `{"name":"Troisieme"}`); w.Code == 200 {
		t.Error("corbeille liée acceptée")
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("écrit dans la cible : %v", entries)
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors", "02-troisieme.yaml")); err != nil {
		t.Error("le secteur a disparu malgré l'échec")
	}
}

func TestSectorManagementRejectsCrossOrigin(t *testing.T) {
	s, dir := newTestServer(t)
	evil := map[string]string{"Origin": "http://evil.example"}
	noOrigin := map[string]string{"Origin": ""}
	for _, c := range []struct{ url, body string }{
		{"/api/sectors", `{"name":"Pirate"}`},
		{"/api/sectors/order", `{"slugs":["a"],"topo_mtime":"1"}`},
		{"/api/sector/a/delete", `{"name":"A"}`},
		{"/api/sector/a", `{"mtime":"1","name":"x","routes":[]}`},
	} {
		if w := do(s, "POST", c.url, evil, c.body); w.Code != 403 {
			t.Errorf("%s origine étrangère : %d", c.url, w.Code)
		}
		if w := do(s, "POST", c.url, noOrigin, c.body); w.Code != 403 {
			t.Errorf("%s sans origine : %d", c.url, w.Code)
		}
		if w := do(s, "POST", c.url, map[string]string{"Content-Type": "text/plain"}, c.body); w.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s non JSON : %d", c.url, w.Code)
		}
	}
	if w := do(s, "POST", "/api/sectors", map[string]string{"Host": "evil.example:8080"}, `{"name":"Pirate"}`); w.Code != 403 {
		t.Errorf("Host étranger : %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors", "02-pirate.yaml")); err == nil {
		t.Error("secteur créé malgré le refus")
	}
	if _, err := os.Stat(filepath.Join(dir, "sectors", "01-a.yaml")); err != nil {
		t.Error("secteur supprimé malgré le refus")
	}
}

func TestUploadCrossOriginRejected(t *testing.T) {
	s, dir := newTestServer(t)
	var body strings.Builder
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"kind\"\r\n\r\nillustration\r\n--b--\r\n")
	w := do(s, "POST", "/api/sector/a/photo", map[string]string{"Content-Type": "multipart/form-data; boundary=b", "Origin": "http://evil.example"}, body.String())
	if w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "images")); len(entries) != 0 {
		t.Errorf("écrit : %v", entries)
	}
}

func TestBelayTypesAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	if v.BelayDefault != "relais" {
		t.Errorf("belay_default : %q", v.BelayDefault)
	}
	line := func(belays, top string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","line":{"photo":"p1","points":[[0.1,0.9],[0.2,0.5],[0.3,0.2]],"belays":` + belays + `,"top":"` + top + `","label":null}},` +
			`{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	body := saveBody(v, line(`[{"at":0,"type":""},{"at":1,"type":"rappel"}]`, "moulinette"))
	if w := do(s, "POST", "/api/sector/a", nil, body); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(sector)
	if !strings.Contains(string(b), "belays: [0, {at: 1, type: rappel}]") || !strings.Contains(string(b), "top: moulinette") {
		t.Errorf("YAML :\n%s", b)
	}
	v = getSector(t, s, "a")
	l := v.Routes[0].Line
	if len(l.Belays) != 2 || l.Belays[0] != (model.Belay{At: 0}) || l.Belays[1] != (model.Belay{At: 1, Type: "rappel"}) || l.Top != "moulinette" {
		t.Errorf("relecture : %+v %q", l.Belays, l.Top)
	}
	w := do(s, "GET", "/api/sector/a", nil, "")
	if !strings.Contains(w.Body.String(), `"belays":[{"at":0,"type":""},{"at":1,"type":"rappel"}]`) {
		t.Errorf("JSON : %s", w.Body)
	}
	before, _ := os.ReadFile(sector)
	for _, bad := range []string{
		line(`[{"at":1,"type":"lune"}]`, ""), line(`[{"at":7,"type":""}]`, ""), line(`[{"at":-1,"type":""}]`, ""),
		line(`[]`, "lune"), line(`[1]`, ""),
	} {
		if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, bad)); w.Code != 400 {
			t.Errorf("%s : %d", bad[:80], w.Code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
	// /api/smooth : types validés
	sm := func(belays string) int {
		return do(s, "POST", "/api/smooth", nil, `{"w":100,"h":100,"lines":[{"key":"1","points":[[0.1,0.9],[0.2,0.5]],"belays":`+belays+`}]}`).Code
	}
	if sm(`[{"at":0,"type":"arbre"}]`) != 200 || sm(`[{"at":0,"type":"lune"}]`) != 400 {
		t.Error("/api/smooth : validation des types")
	}
}

func TestBelaySpriteServed(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "GET", "/_edit/belays.svg", nil, "")
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(w.Body.String(), `id="bel-rappel"`) {
		t.Fatalf("sprite : %d %s %.80s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Error("CSP absente du sprite")
	}
}

func TestPitchFieldsAPI(t *testing.T) {
	s, _, sector := stage1Server(t)
	v := getSector(t, s, "a")
	routes := func(pitches string) string {
		return `,"routes":[{"orig":0,"num":"1","name":"V1","grade":"6a","pitches":` + pitches + `},{"orig":1,"num":"2","name":"V2","grade":"5c"}]`
	}
	ok := `[{"orig":-1,"grade":"6b","length":30,"bolts":12,"name":"Pilier","description":"Beau **pilier**"},{"orig":-1,"grade":"7a","length":20}]`
	if w := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(ok))); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	v = getSector(t, s, "a")
	p := v.Routes[0].Pitches
	if len(p) != 2 || p[0].Bolts != 12 || p[0].Name != "Pilier" || p[0].Description != "Beau **pilier**" || p[1].Bolts != 0 {
		t.Fatalf("champs perdus : %+v", p)
	}
	// le rang de la cotation sert au calcul du maximum côté éditeur : 7a > 6b
	if p[1].Rank <= p[0].Rank || p[0].Rank < 0 {
		t.Errorf("rangs : %d %d", p[0].Rank, p[1].Rank)
	}
	if b, _ := os.ReadFile(sector); !strings.Contains(string(b), "bolts: 12") {
		t.Errorf("bolts non écrit :\n%s", b)
	}
	before, _ := os.ReadFile(sector)
	for _, pj := range []string{
		`[{"orig":-1,"grade":"5a","bolts":-1}]`, `[{"orig":-1,"grade":"5a","bolts":` + "9999" + `}]`,
		`[{"orig":-1,"grade":"5a","description":"` + strings.Repeat("x", 2001) + `"}]`,
	} {
		if code := do(s, "POST", "/api/sector/a", nil, saveBody(v, routes(pj))).Code; code != 400 {
			t.Errorf("%.50s : %d", pj, code)
		}
	}
	if after, _ := os.ReadFile(sector); string(after) != string(before) {
		t.Error("fichier modifié par une requête refusée")
	}
}

// Toute police référencée par edit.css est servie (sans police installée sur la machine, le navigateur la télécharge).
func TestEditorFontsServed(t *testing.T) {
	s, _ := newTestServer(t)
	css := do(s, "GET", "/_edit/edit.css", nil, "").Body.String()
	urls := regexp.MustCompile(`url\("(/_edit/fonts/[^"]+)"\)`).FindAllStringSubmatch(css, -1)
	if len(urls) == 0 {
		t.Fatal("aucune police dans edit.css")
	}
	for _, u := range urls {
		if w := do(s, "GET", u[1], nil, ""); w.Code != 200 || w.Body.Len() < 1000 {
			t.Errorf("%s : %d (%d octets)", u[1], w.Code, w.Body.Len())
		}
	}
	if w := do(s, "GET", "/_edit/fonts/../../../go.mod", nil, ""); w.Code == 200 {
		t.Error("sortie du dossier des polices")
	}
	pictos := do(s, "GET", "/_edit/pictos.svg", nil, "")
	if pictos.Code != 200 || !strings.Contains(pictos.Body.String(), `id="pic-interdit"`) {
		t.Errorf("pictogrammes : %d", pictos.Code)
	}
}

func TestEditorAbout(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "GET", "/_edit/about.json", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"source":"`+SourceURL+`"`) || !strings.Contains(w.Body.String(), `"version":"dev"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
