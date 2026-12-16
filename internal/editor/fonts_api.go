package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/puppetmaster/topos/internal/fonts"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// Polices des couvertures : GET /api/fonts (ou /api/t/{topo}/fonts) liste les familles utilisables (celles
// du thème du topo, puis celles de la machine, sauf en mode hébergé) avec, pour chaque fichier, l'adresse
// où le navigateur le charge (GET …/font/{id}) : l'aperçu de la couverture a les mêmes lettres que le PDF.

// coverAspect : largeur / hauteur de la page de couverture (format et orientation du topo ; page portrait si
// « cover » est dans pdf.portrait d'un document paysage).
func coverAspect(t *model.Topo, th *theme.Theme) float64 {
	land := t.PDF.Orientation == "landscape"
	if land && th != nil && slices.Contains(th.PDF.Portrait, "cover") {
		land = false
	}
	if land {
		return 297.0 / 210
	}
	return 210.0 / 297
}

// noSystemFonts : le service hébergé n'utilise que les polices du thème.
func (s *Server) noSystemFonts() bool { return s.opts.Hosted != nil }

type coverFontFace struct {
	Weight int    `json:"weight"`
	Italic bool   `json:"italic"`
	URL    string `json:"url"`
}

type coverFont struct {
	Name   string          `json:"name"`
	Source string          `json:"source"` // theme | system
	Faces  []coverFontFace `json:"faces"`
}

// fichiers de police servis : identifiant → chemin (système) ou fichier du thème du topo
var fontFiles sync.Map

type fontRef struct {
	path  string
	theme bool
}

func fontID(source, path string) string {
	h := sha256.Sum256([]byte(source + "\x00" + path))
	return hex.EncodeToString(h[:12])
}

func (s *scope) handleFonts(w http.ResponseWriter, r *http.Request) {
	_, th, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	prefix := strings.TrimSuffix(r.URL.Path, "/fonts") + "/font/"
	var out []coverFont
	add := func(list []fonts.Family, source string, isTheme bool, skip func(string) bool) {
		for _, f := range list {
			if skip != nil && skip(f.Name) {
				continue
			}
			fj := coverFont{Name: f.Name, Source: source}
			for _, x := range f.Faces {
				id := fontID(s.v.key+source, x.Path)
				fontFiles.Store(id, fontRef{path: x.Path, theme: isTheme})
				fj.Faces = append(fj.Faces, coverFontFace{Weight: x.Weight, Italic: x.Italic, URL: prefix + id})
			}
			out = append(out, fj)
		}
	}
	own := pdf.ThemeFonts(th)
	add(own, "theme", true, nil)
	if !s.noSystemFonts() {
		add(fonts.System(), "system", false, func(name string) bool { _, dup := fonts.Find(own, name); return dup })
	}
	writeJSON(w, 200, map[string]any{"fonts": out, "title": th.Fonts.Title, "body": th.Fonts.Body, "system": !s.noSystemFonts()})
}

func (s *scope) handleFontFile(w http.ResponseWriter, r *http.Request) {
	v, ok := fontFiles.Load(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	ref := v.(fontRef)
	var b []byte
	var err error
	if ref.theme {
		_, th, lerr := s.loadTopo()
		if lerr != nil {
			apiError(w, 500, "%v", lerr)
			return
		}
		b, err = th.ReadFile(ref.path)
	} else {
		if s.noSystemFonts() {
			http.NotFound(w, r)
			return
		}
		b, err = os.ReadFile(ref.path)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := "font/ttf"
	if strings.HasSuffix(strings.ToLower(ref.path), ".otf") {
		ct = "font/otf"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b)
}

// coverDesignView : copie de la couverture composée pour l'éditeur : adresse de chaque image posée (URL) ;
// relRoot, si donné, réécrit leur chemin relativement à la racine des chemins de l'éditeur (images d'un site).
func (s *Server) coverDesignView(d *model.CoverDesign, relRoot func(string) (string, error)) *model.CoverDesign {
	if d == nil {
		return nil
	}
	c := *d
	c.Shapes = append([]model.CoverShape(nil), d.Shapes...)
	for i := range c.Shapes {
		sh := &c.Shapes[i]
		if sh.Kind != "image" || sh.Abs == "" {
			continue
		}
		sh.URL = s.mediaURL(sh.Abs)
		if relRoot != nil {
			if rel, err := relRoot(sh.Abs); err == nil {
				sh.File = rel
			}
		}
	}
	return &c
}
