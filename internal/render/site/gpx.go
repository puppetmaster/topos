package site

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Fichier GPX d'accès d'un site (acces.gpx) : parking, pied de la falaise, départ de chaque secteur et sentier, à ouvrir
// dans une application de randonnée. Préchargé comme les pages (offline.go) : disponible sans réseau.

const gpxFile = "acces.gpx"

type gpxPoint struct {
	Lat  string `xml:"lat,attr"`
	Lon  string `xml:"lon,attr"`
	Name string `xml:"name,omitempty"`
}

type gpxTrack struct {
	Name   string     `xml:"name"`
	Points []gpxPoint `xml:"trkseg>trkpt"`
}

type gpxDoc struct {
	XMLName xml.Name   `xml:"http://www.topografix.com/GPX/1/1 gpx"`
	Version string     `xml:"version,attr"`
	Creator string     `xml:"creator,attr"`
	Name    string     `xml:"metadata>name"`
	Points  []gpxPoint `xml:"wpt"`
	Tracks  []gpxTrack `xml:"trk"`
}

func gpxPt(lat, lon float64, name string) gpxPoint {
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 5, 64) }
	return gpxPoint{Lat: f(lat), Lon: f(lon), Name: name}
}

// hasGPX : le site a de quoi guider (la position générale seule ne suffit pas).
func hasGPX(st *model.Site) bool {
	if render.HasAccess(st) || len(st.Trail) > 0 {
		return true
	}
	for _, s := range st.Sectors {
		if s.Foot != nil {
			return true
		}
	}
	return false
}

// siteGPX : le fichier du site, sans date (le site généré est reproductible).
func siteGPX(st *model.Site, labels map[string]string) ([]byte, error) {
	d := gpxDoc{Version: "1.1", Creator: "Croquis", Name: st.Name}
	for _, ap := range render.AccessPoints(st) {
		name := labels[pointTitleKey(ap.Kind)] + " – " + st.Name
		if ap.Kind == "site" {
			name = st.Name
		}
		d.Points = append(d.Points, gpxPt(ap.Loc.Lat, ap.Loc.Lon, name))
	}
	for _, s := range st.Sectors {
		if s.Foot != nil {
			d.Points = append(d.Points, gpxPt(s.Foot.Lat, s.Foot.Lon, s.Name))
		}
	}
	if len(st.Trail) > 0 {
		tk := gpxTrack{Name: labels["trail"] + " – " + st.Name}
		for _, p := range st.Trail {
			tk.Points = append(tk.Points, gpxPt(p[0], p[1], ""))
		}
		d.Tracks = append(d.Tracks, tk)
	}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	enc := xml.NewEncoder(&b)
	enc.Indent("", " ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

// writeGPX publie le GPX du site dans dir (dossier de la langue, vide pour la principale) : dans le dossier du site, ou
// à la racine de la langue pour un topo à un seul site.
func writeGPX(root *os.Root, dir string, st *model.Site, multi bool, labels map[string]string) error {
	if st == nil || !hasGPX(st) {
		return nil
	}
	data, err := siteGPX(st, labels)
	if err != nil {
		return err
	}
	dst := gpxFile
	if multi {
		dst = st.Slug + "/" + gpxFile
	}
	return safefs.WriteFile(root, dir+dst, data, 0o644)
}

// trailLength : longueur d'un sentier, « 850 m » (à 10 m près) ou « 2,4 km ».
func trailLength(tr model.Trail, lang string) string {
	m := tr.Length()
	if m < 995 {
		return fmt.Sprintf("%.0f m", 10*float64(int(m/10+0.5)))
	}
	s := strconv.FormatFloat(m/1000, 'f', 1, 64)
	if lang != "en" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s + " km"
}
