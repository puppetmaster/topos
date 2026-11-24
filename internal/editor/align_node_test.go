package editor

import (
	"os"
	"os/exec"
	"testing"
)

// TestAlignJS exécute web/align.js avec node sur les vecteurs de
// internal/geom/align_test.go : les deux implémentations doivent concorder.
func TestAlignJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : portage JS du calage non vérifié")
	}
	const script = `
const M = require('./web/align.js');
const g = { W: 1600, H: 1000, aspect: 1.5 };
const T = [0.1, -0.05, 1.25, -3];
const A = [0.2, 0.3], B = [0.8, 0.7];
const PA = [0.3417912650932109, 0.38176703114454663], PB = [1.1082087349067893, 0.8515663021887867];
const near = (a, b, e) => a.every((x, i) => Math.abs(x - b[i]) < e);
const fail = m => { console.error(m); process.exit(1); };
if (!near(M.toPhoto(T, g, A), PA, 1e-12) || !near(M.toPhoto(T, g, B), PB, 1e-12)) fail('toPhoto');
const got = M.align(A, B, PA, PB, g);
if (!got || !near(got, T, 1e-9)) fail('align ' + got);
if (!near(M.toRef(T, g, PA), A, 1e-9)) fail('toRef');
if (M.align(A, A, PA, PB, g) !== null || M.align(A, B, PA, PA, g) !== null) fail('dégénéré');
for (const tr of [[0, 0, 1, 0], [-0.3, 0.2, 0.5, 45], [0.05, 0.1, 2.5, -170], [0.2, -0.4, 0.8, 179]]) {
  const gg = { W: 1200, H: 900, aspect: 0.75 };
  const r = M.align([0.1, 0.2], [0.9, 0.6], M.toPhoto(tr, gg, [0.1, 0.2]), M.toPhoto(tr, gg, [0.9, 0.6]), gg);
  if (!near(r, tr, 1e-9)) fail('aller-retour ' + tr + ' -> ' + r);
}
// zoom / rotation autour d'un pivot : le point sous le pivot ne bouge pas
const piv = [0.4, 0.5];
for (const t2 of [M.scaleAround(T, g, 1.3, piv), M.rotateAround(T, g, 0.25, piv)]) {
  if (!near(M.toPhoto(t2, g, M.toRef(T, g, piv)), piv, 1e-9)) fail('pivot');
}
console.log('ok');
`
	cmd := exec.Command(node, "-e", script)
	cmd.Dir = "."
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
