package model

import "os"

// Stale indique qu'un fichier chargé a changé sur le disque depuis sa lecture
// (date de modification différente de celle relevée au chargement) : le topo en
// cache ne doit plus servir. Un fichier que le chargement n'a pas lu sur le
// disque (brouillon, topo en mémoire) n'est pas contrôlé.
func (t *Topo) Stale() bool {
	changed := func(path string, mtime int64) bool {
		if mtime == 0 || path == "" {
			return false
		}
		st, err := os.Stat(path)
		return err != nil || st.ModTime().UnixNano() != mtime
	}
	if changed(t.Dir+"/topo.yaml", t.MTime) || changed(t.IntroAbs, t.IntroMTime) {
		return true
	}
	// traductions : fichiers i18n/<langue>.yaml et Markdown traduits lus au chargement
	trChanged := func(trs map[string]*Translations) bool {
		for _, tr := range trs {
			if changed(tr.Path, tr.MTime) {
				return true
			}
		}
		return false
	}
	filesChanged := func(fs map[string]TranslatedFile) bool {
		for _, f := range fs {
			if changed(f.Abs, f.MTime) {
				return true
			}
		}
		return false
	}
	if trChanged(t.Tr) || filesChanged(t.IntroTr) {
		return true
	}
	for _, st := range t.Sites {
		if !st.Implicit && changed(st.Path, st.MTime) {
			return true
		}
		if trChanged(st.Tr) {
			return true
		}
		for i := range st.Pages {
			if filesChanged(st.Pages[i].Tr) {
				return true
			}
		}
		for _, s := range st.Sectors {
			if changed(s.Path, s.MTime) {
				return true
			}
		}
	}
	return false
}

// CheckUnchanged renvoie ErrConflict si le fichier path n'a pas la date de
// modification mtime (ou a disparu). Contrôle anticipé : l'écriture qui suit
// refait le sien, sous verrou.
func CheckUnchanged(path string, mtime int64) error {
	st, err := os.Stat(path)
	if err != nil || st.ModTime().UnixNano() != mtime {
		return ErrConflict
	}
	return nil
}

// TopoMTime : date de topo.yaml lue au moment du plan.
func (p *MigratePlan) TopoMTime() int64 { return p.topoMTime }

// ReadStableIn est ReadFileStable pour un fichier sous root (os.Root : aucun lien sortant suivi).
func ReadStableIn(root *os.Root, name string) ([]byte, int64, error) {
	return readStable(root.Stat, root.Open, name)
}

// Stale : un topo ou un site résumé a changé sur le disque depuis sa lecture (les
// dates des cartes ne seraient plus celles du contenu).
func (w *Workspace) Stale() bool {
	changed := func(path string, mtime int64) bool {
		if mtime == 0 {
			return false
		}
		st, err := os.Stat(path)
		return err != nil || st.ModTime().UnixNano() != mtime
	}
	for _, ts := range w.Library.Topos {
		if ts.Topo != nil && ts.Topo.Stale() {
			return true
		}
		if !w.Library.Virtual && changed(ts.Dir+"/topo.yaml", ts.MTime) {
			return true
		}
	}
	for _, ss := range w.Library.Sites {
		if !w.Library.Virtual && changed(ss.Dir+"/"+SiteFile, ss.MTime) {
			return true
		}
		if ss.Site != nil && !ss.Site.Implicit && changed(ss.Site.Path, ss.Site.MTime) {
			return true
		}
	}
	return false
}
