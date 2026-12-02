package site

import (
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

func TestSiteOrientations(t *testing.T) {
	st := &model.Site{Sectors: []*model.Sector{{Orientation: "Ouest"}, {}, {Orientation: " sud "}, {Orientation: "O"}, {Orientation: "SE"}, {Orientation: "sud-est"}, {Orientation: "variable"}}}
	got := siteOrientations(st, "fr")
	if len(got) != 4 || got[0] != (OrientView{"Ouest", 2}) || got[1] != (OrientView{"Sud", 1}) || got[2] != (OrientView{"Sud-Est", 2}) || got[3] != (OrientView{"variable", 1}) {
		t.Errorf("orientations : %+v", got)
	}
	if siteOrientations(&model.Site{Sectors: []*model.Sector{{}}}, "fr") != nil {
		t.Error("aucune orientation : liste vide attendue")
	}
}

func TestRelHistogram(t *testing.T) {
	h := []HistView{{Band: "5", Count: 10}, {Band: "6", Count: 40}, {Band: "?", Count: 0}}
	relHistogram(h)
	if h[0].Rel != 25 || h[1].Rel != 100 || h[2].Rel != 0 {
		t.Errorf("hauteurs : %+v", h)
	}
	relHistogram(nil)
}

func TestSiteHero(t *testing.T) {
	pano := &Image{Src: "pano.jpg"}
	st := &SiteView{Name: "S", Panorama: pano, Sectors: []*SectorView{{}, {Photos: []*PhotoView{{Image: Image{Src: "p.jpg"}}}}}}
	if h := siteHero(st); h == nil || h.Src != "p.jpg" || h.Alt != "S" {
		t.Errorf("photo de secteur attendue : %+v", h)
	}
	st.Sectors = nil
	if siteHero(st) != pano {
		t.Error("panorama en repli attendu")
	}
}
