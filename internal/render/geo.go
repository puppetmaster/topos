package render

import (
	"fmt"

	"github.com/puppetmaster/topos/internal/model"
)

// Liens géographiques communs aux rendus (site web, PDF) : de simples URL, sans
// API ni clé, ouvertes par le navigateur ou l'application de cartes du téléphone.

// Coords écrit des coordonnées « 47.10000, 4.78000 » (WGS 84, 5 décimales : ~1 m).
func Coords(l *model.Location) string { return fmt.Sprintf("%.5f, %.5f", l.Lat, l.Lon) }

// GeoURI est l'URI « geo: » (RFC 5870), que les téléphones ouvrent dans leur appli de cartes.
func GeoURI(l *model.Location) string { return fmt.Sprintf("geo:%.5f,%.5f", l.Lat, l.Lon) }

// OSMPlace est la carte OpenStreetMap centrée sur le point.
func OSMPlace(l *model.Location) string {
	return fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.5f&mlon=%.5f#map=15/%.5f/%.5f", l.Lat, l.Lon, l.Lat, l.Lon)
}

// OSMRoute est l'itinéraire OpenStreetMap vers le point (départ à choisir).
func OSMRoute(l *model.Location) string {
	return fmt.Sprintf("https://www.openstreetmap.org/directions?engine=fossgis_osrm_car&route=%%3B%.5f%%2C%.5f", l.Lat, l.Lon)
}

// GoogleRoute est l'itinéraire Google Maps vers le point (URL publique, sans clé).
func GoogleRoute(l *model.Location) string {
	return fmt.Sprintf("https://www.google.com/maps/dir/?api=1&destination=%.5f%%2C%.5f", l.Lat, l.Lon)
}

// AccessPoint : un point nommé d'un site (parking, pied de la falaise, position).
type AccessPoint struct {
	Kind string // parking | foot | site
	Loc  *model.Location
}

// AccessPoints liste les points connus du site, dans l'ordre où on les rencontre :
// parking, pied de la falaise, puis la position générale du site.
func AccessPoints(st *model.Site) []AccessPoint {
	var out []AccessPoint
	if st.Parking != nil {
		out = append(out, AccessPoint{"parking", st.Parking})
	}
	if st.Foot != nil {
		out = append(out, AccessPoint{"foot", st.Foot})
	}
	if st.Location != nil {
		out = append(out, AccessPoint{"site", st.Location})
	}
	return out
}

// RouteTarget est le point vers lequel guider : le parking, à défaut le pied de la
// falaise, à défaut la position du site. Nil sans aucune coordonnée.
func RouteTarget(st *model.Site) *AccessPoint {
	if pts := AccessPoints(st); len(pts) > 0 {
		return &pts[0]
	}
	return nil
}

// HasAccess : le site a un parking ou un point au pied (la position seule n'ajoute
// rien à ce que montre déjà le lien « Voir sur la carte »).
func HasAccess(st *model.Site) bool { return st.Parking != nil || st.Foot != nil }
