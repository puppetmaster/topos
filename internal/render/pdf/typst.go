package pdf

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// TypstPath trouve le programme typst : TOPO_TYPST s'il est défini ; sinon à côté de
// l'exécutable de topo (application de bureau fournie avec Typst ; sous macOS aussi
// dans Contents/Resources du paquet .app) ; sinon dans le PATH.
func TypstPath() (string, error) {
	if p := os.Getenv("TOPO_TYPST"); p != "" {
		if isExec(p) {
			return p, nil
		}
		return "", errors.New("TOPO_TYPST ne désigne pas un programme : " + p)
	}
	name := "typst"
	if runtime.GOOS == "windows" {
		name = "typst.exe"
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir := filepath.Dir(exe)
		for _, p := range []string{filepath.Join(dir, name), filepath.Join(dir, "..", "Resources", name)} {
			if isExec(p) {
				return p, nil
			}
		}
	}
	return exec.LookPath(name)
}

func isExec(p string) bool {
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return false
	}
	return runtime.GOOS == "windows" || st.Mode()&0o111 != 0
}
