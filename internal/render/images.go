package render

import (
	"context"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
)

// ImageSources liste les images sources d'un topo (couverture, panoramas, photos
// de secteur, illustrations), sans doublon, dans l'ordre d'apparition. C'est un
// sur-ensemble de ce que chaque rendu demande au cache d'images.
func ImageSources(t *model.Topo) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	add(t.CoverAbs)
	if t.Panorama != nil {
		add(t.Panorama.Abs)
	}
	for _, st := range t.Sites {
		if st.Panorama != nil {
			add(st.Panorama.Abs)
		}
		for _, s := range st.Sectors {
			for i := range s.Photos {
				add(s.Photos[i].Abs)
			}
			for _, il := range s.Illustrations {
				add(il.Abs)
			}
		}
	}
	return out
}

// WarmImages calcule en parallèle, avant le rendu, les variantes (widths, quality)
// de toutes les images du topo : le rendu les retrouve ensuite dans le cache. Sans
// cache, ne fait rien. Une image illisible n'est pas signalée ici : le rendu
// la rencontrera et dira laquelle ; seule l'annulation de ctx est renvoyée.
func WarmImages(ctx context.Context, rc *Context, widths []int, quality int) error {
	if rc.Cache == nil {
		return nil
	}
	var jobs []imgproc.Job
	for _, src := range ImageSources(rc.Topo) {
		jobs = append(jobs, imgproc.Job{Src: src, Widths: widths, Quality: quality})
	}
	_ = rc.Cache.Warm(ctx, jobs, 0) // erreurs d'image : rapportées par le rendu
	return ctx.Err()
}
