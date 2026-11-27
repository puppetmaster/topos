package site

import "testing"

// Habillage : la première illustration ouvre la colonne de droite, les suivantes alternent
// et s'espacent le long de la liste ; une illustration haute couvre plus de rangées.
func TestPlaceIllustrations(t *testing.T) {
	ils := []*IllustrationView{{Image: Image{W: 600, H: 1000}}, {Image: Image{W: 1000, H: 600}}}
	placeIllustrations(ils, 20)
	a, b := ils[0], ils[1]
	if a.Col != 2 || a.Row != 1 || b.Col != 1 || b.Row <= a.Row+a.Rows-1 {
		t.Errorf("places : %+v %+v", *a, *b)
	}
	if a.Rows <= b.Rows || a.Rows > 6 || b.Rows < 3 {
		t.Errorf("rangées : haute %d, large %d", a.Rows, b.Rows)
	}
	if a.MRow != 3 || b.MRow <= a.MRow {
		t.Errorf("rangées sur une colonne : %d, %d", a.MRow, b.MRow)
	}
	placeIllustrations(nil, 5) // sans illustration : rien
}
