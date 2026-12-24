package render_test

import (
	"testing"

	"github.com/puppetmaster/topos/internal/render"
)

// joinSector : 31b part à côté de la voie 31 et la rejoint en son point 2 (pas un relais) ;
// 32 finit sur le point 2 de 31 sans arrivée commune (ancien tracé).
const joinSector = `name: A
photos:
  - { id: p, file: ../images/p.jpg }
routes:
  - num: "31"
    name: Reference
    grade: 6a
    line: { photo: p, points: [[0.3, 0.9], [0.3, 0.7], [0.31, 0.5], [0.3, 0.1]] }
  - num: "31b"
    name: Depart variant
    grade: 6b
    line:
      photo: p
      points: [[0.5, 0.9], [0.45, 0.7], [0.31, 0.5]]
      join: { route: "31", point: 2 }
  - num: "32"
    name: Sans jonction
    grade: 6c
    line: { photo: p, points: [[0.1, 0.9], [0.31, 0.5]] }
`

func TestLinesJoin(t *testing.T) {
	rc, _ := topoWith(t, joinSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lvs := render.Lines(rc, s, &s.Photos[0])
	if len(lvs) != 3 {
		t.Fatalf("%d tracés", len(lvs))
	}
	ref, v, old := lvs[0], lvs[1], lvs[2]
	// pas de relais au point de jonction : la voie continue par la référence, qui a le sien au sommet
	if len(v.Relays) != 0 {
		t.Errorf("relais de la variante : %+v", v.Relays)
	}
	if len(ref.Relays) != 1 || len(old.Relays) != 1 {
		t.Errorf("relais : référence %+v, sans jonction %+v", ref.Relays, old.Relays)
	}
	// la variante ne dessine que son tracé propre ; sa partie commune (la suite de 31) sert à la mettre en évidence
	if last := v.Segs[len(v.Segs)-1].P1; last.X != 0.31 || last.Y != 0.5 {
		t.Errorf("fin du tracé propre : %+v", last)
	}
	if v.JoinRef == nil || v.JoinRef.Num != "31" || v.Common == nil || len(v.Common.Segs) == 0 {
		t.Fatalf("arrivée commune : %+v %+v", v.JoinRef, v.Common)
	}
	if p0, p1 := v.Common.Segs[0].P0, v.Common.Segs[len(v.Common.Segs)-1].P1; p0.X != 0.31 || p0.Y != 0.5 || p1.X != 0.3 || p1.Y != 0.1 {
		t.Errorf("partie commune : de %+v à %+v", p0, p1)
	}
}
