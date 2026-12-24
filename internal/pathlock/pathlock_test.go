package pathlock

import (
	"sync"
	"testing"
)

func TestSetReleasesEntries(t *testing.T) {
	var s Set
	var wg sync.WaitGroup
	n := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer s.Lock("/a/./b")()
			n++ // protégé par le verrou : la course serait vue par -race
		}()
	}
	wg.Wait()
	if n != 50 {
		t.Fatalf("n = %d", n)
	}
	for _, p := range []string{"/x", "/y", "/z"} {
		s.Lock(p)()
	}
	if s.Len() != 0 {
		t.Errorf("%d verrous retenus", s.Len())
	}
}
