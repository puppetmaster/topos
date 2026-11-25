package editor

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Aucun chemin absolu de la machine ne doit apparaître dans un message montré à
// l'utilisateur : les erreurs du système (« lstat /home/…/topos/x: no such file »)
// en contiennent. apiError (et les autres sorties d'erreur) passent par scrubPaths.

var (
	scrubMu    sync.RWMutex
	scrubRoots []string // dossiers connus (topo ouvert, bibliothèque, cache, maison, temporaire), du plus long au plus court
)

// addScrubRoot mémorise un dossier dont le préfixe est retiré des messages (lui et sa version
// sans liens symboliques).
func addScrubRoot(dirs ...string) {
	scrubMu.Lock()
	defer scrubMu.Unlock()
	for _, d := range dirs {
		if d == "" || d == "/" || d == "." {
			continue
		}
		for _, v := range []string{filepath.Clean(d), evalOr(d)} {
			if v == "" || v == "/" {
				continue
			}
			dup := false
			for _, r := range scrubRoots {
				if r == v {
					dup = true
				}
			}
			if !dup {
				scrubRoots = append(scrubRoots, v)
			}
		}
	}
	sort.Slice(scrubRoots, func(i, j int) bool { return len(scrubRoots[i]) > len(scrubRoots[j]) })
}

func evalOr(d string) string {
	if r, err := filepath.EvalSymlinks(d); err == nil {
		return filepath.Clean(r)
	}
	return ""
}

// absPathRe : chemins absolus d'une machine (Unix : dossiers usuels ; Windows : lecteur) qui subsistent
// après le retrait des dossiers connus. Remplacés par leur dernier élément. Les adresses de l'API
// (/api/…, /edit/…) ne sont jamais touchées.
var absPathRe = regexp.MustCompile(`(?:/(?:home|Users|tmp|var|root|mnt|opt|srv|private|run|media|usr|etc)(?:/[^\s:;,'"«»)<>]+)+|[A-Za-z]:\\[^\s:;,'"«»)<>]+)`)

func init() {
	addScrubRoot(os.TempDir())
	if h, err := os.UserHomeDir(); err == nil {
		addScrubRoot(h)
	}
}

// scrubPaths retire les chemins absolus d'un message : le préfixe d'un dossier connu disparaît
// (« /home/x/topo/sectors/a.yaml » devient « sectors/a.yaml »), les autres chemins sont réduits à
// leur nom de fichier.
func scrubPaths(msg string) string {
	scrubMu.RLock()
	roots := append([]string(nil), scrubRoots...)
	scrubMu.RUnlock()
	for _, r := range roots {
		msg = strings.ReplaceAll(msg, r+string(filepath.Separator), "")
		msg = strings.ReplaceAll(msg, r, "le dossier")
	}
	return absPathRe.ReplaceAllStringFunc(msg, func(p string) string {
		p = strings.TrimRight(p, ".")
		if i := strings.LastIndexAny(p, `/\`); i >= 0 && i < len(p)-1 {
			return p[i+1:]
		}
		return "…"
	})
}
