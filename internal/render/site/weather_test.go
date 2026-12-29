package site

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// Sans `weather:`, ni bloc, ni script, ni origine extérieure ; avec, le bloc sur la page d'un site et de ses secteurs
// seulement, qui seules peuvent interroger le service.
func TestSiteWeather(t *testing.T) {
	out, _ := renderDir(t, demoTree(t, false))
	for name := range fileList(t, out) {
		if strings.HasSuffix(name, "meteo.js") {
			t.Errorf("%s publié sans météo", name)
		}
		if strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".css") {
			if s := readOut(t, out, name); strings.Contains(s, "open-meteo") || strings.Contains(s, "data-weather") || strings.Contains(s, ".wx-note") {
				t.Errorf("%s : météo sans l'avoir demandée", name)
			}
		}
	}

	dir := demoTree(t, true)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	if err := os.WriteFile(yml, []byte(strings.Replace(string(b), "format: 5\n", "format: 11\n", 1)+"\nweather: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, topo := renderDir(t, dir)
	readOut(t, out, "assets/meteo.js")
	if !strings.Contains(readOut(t, out, "assets/theme.css"), ".wx-note") {
		t.Error("feuille de la météo absente")
	}
	block := regexp.MustCompile(`<section class="wx" data-weather data-mode="(site|sector)" data-lat="(-?[0-9]+\.[0-9]{2})" data-lon="(-?[0-9]+\.[0-9]{2})" data-az="([0-9 ]*)" data-labels="([^"]+)"[^>]* hidden>`)
	modes := map[string]int{}
	for name := range fileList(t, out) {
		if !strings.HasSuffix(name, ".html") {
			continue
		}
		s := readOut(t, out, name)
		m := block.FindStringSubmatch(s)
		if has := strings.Contains(s, "connect-src 'self' "+WeatherOrigin+";"); has != (m != nil) {
			t.Errorf("%s : origine de la météo autorisée %v, bloc %v", name, has, m != nil)
		}
		if m == nil {
			continue
		}
		modes[m[1]]++
		var l map[string]string
		if err := json.Unmarshal([]byte(html.UnescapeString(m[5])), &l); err != nil || len(l) != len(weatherLabels) {
			t.Fatalf("%s : libellés %v (%d)", name, err, len(l))
		}
		if want := map[bool]string{true: "Rock", false: "Rocher"}[strings.HasPrefix(name, "en/")]; l["rock"] != want {
			t.Errorf("%s : libellé %q, attendu %q", name, l["rock"], want)
		}
	}
	n := 0
	for _, st := range topo.Sites {
		n += len(st.Sectors)
	}
	if modes["sector"] != 2*n || modes["site"] == 0 { // deux langues
		t.Errorf("blocs : %v pour %d secteurs", modes, n)
	}
}

// Chaque texte demandé par meteo.js existe, et chaque texte fourni sert.
func TestWeatherLabelsUsed(t *testing.T) {
	b, err := os.ReadFile("../../../themes/default/web/assets/" + weatherAsset)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for k := range weatherLabels {
		if !strings.Contains(js, "'"+k+"'") && !strings.Contains(js, "L."+k) && !strings.HasPrefix(k, "sky_") {
			t.Errorf("libellé %q jamais employé", k)
		}
	}
	for _, m := range regexp.MustCompile(`tr\('([a-z_]+)'[,)]`).FindAllStringSubmatch(js, -1) {
		if weatherLabels[m[1]] == "" {
			t.Errorf("meteo.js demande %q, absent", m[1])
		}
	}
}

func TestWeatherPoint(t *testing.T) {
	a, b := &model.Location{Lat: 1, Lon: 2}, &model.Location{Lat: 3, Lon: 4}
	if (&model.Site{Location: a, Parking: b}).WeatherPoint() != a || (&model.Site{Parking: b}).WeatherPoint() != b || (&model.Site{}).WeatherPoint() != nil {
		t.Error("point de la météo")
	}
}
