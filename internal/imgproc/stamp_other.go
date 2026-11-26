//go:build !linux && !darwin

package imgproc

import "os"

// ctimeNS : pas de date de changement fiable sur cette plateforme ; l'index
// persistant des sources n'est alors pas utilisé (la source est relue et hachée).
func ctimeNS(os.FileInfo) (int64, bool) { return 0, false }
