package geom

import (
	"math"
	"testing"
)

// Vecteurs partagés avec internal/editor/web/align_test.js :
// photo 1600×1000, référence d'aspect 1,5, calage [0.1, -0.05, 1.25, -3].
var (
	alignTransform = [4]float64{0.1, -0.05, 1.25, -3}
	alignRefA      = [2]float64{0.2, 0.3}
	alignRefB      = [2]float64{0.8, 0.7}
	alignPhotoA    = [2]float64{0.3417912650932109, 0.38176703114454663}
	alignPhotoB    = [2]float64{1.1082087349067893, 0.8515663021887867}
)

func TestReferenceToPhoto(t *testing.T) {
	a := ReferenceToPhoto(alignTransform, 1600, 1000, 1.5, alignRefA)
	b := ReferenceToPhoto(alignTransform, 1600, 1000, 1.5, alignRefB)
	for i := range a {
		if math.Abs(a[i]-alignPhotoA[i]) > 1e-12 || math.Abs(b[i]-alignPhotoB[i]) > 1e-12 {
			t.Fatalf("A=%v B=%v", a, b)
		}
	}
	// identité : la référence recouvre la photo à son échelle
	id := ReferenceToPhoto([4]float64{0, 0, 1, 0}, 1600, 1000, 1.6, [2]float64{0.25, 0.75})
	if math.Abs(id[0]-0.25) > 1e-12 || math.Abs(id[1]-0.75) > 1e-12 {
		t.Errorf("identité : %v", id)
	}
}

func TestAlignReferenceRecoversTransform(t *testing.T) {
	got, err := AlignReference(alignRefA, alignRefB, alignPhotoA, alignPhotoB, 1600, 1000, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if math.Abs(got[i]-alignTransform[i]) > 1e-9 {
			t.Fatalf("calage = %v, attendu %v", got, alignTransform)
		}
	}
}

func TestAlignReferenceRoundTrip(t *testing.T) {
	for _, tr := range [][4]float64{{0, 0, 1, 0}, {-0.3, 0.2, 0.5, 45}, {0.05, 0.1, 2.5, -170}, {0.2, -0.4, 0.8, 179}} {
		for _, asp := range []float64{0.75, 1, 1.5} {
			ra, rb := [2]float64{0.1, 0.2}, [2]float64{0.9, 0.6}
			pa := ReferenceToPhoto(tr, 1200, 900, asp, ra)
			pb := ReferenceToPhoto(tr, 1200, 900, asp, rb)
			got, err := AlignReference(ra, rb, pa, pb, 1200, 900, asp)
			if err != nil {
				t.Fatal(err)
			}
			for i := range got {
				if math.Abs(got[i]-tr[i]) > 1e-9 {
					t.Errorf("aspect %v : calage = %v, attendu %v", asp, got, tr)
					break
				}
			}
		}
	}
}

func TestAlignReferenceDegenerate(t *testing.T) {
	p := [2]float64{0.5, 0.5}
	if _, err := AlignReference(p, p, alignPhotoA, alignPhotoB, 1600, 1000, 1.5); err == nil {
		t.Error("points de référence confondus : erreur attendue")
	}
	if _, err := AlignReference(alignRefA, alignRefB, p, p, 1600, 1000, 1.5); err == nil {
		t.Error("points de photo confondus : erreur attendue")
	}
}
