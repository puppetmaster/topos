'use strict';
/* Calage d'une image de référence sur la photo — fonctions pures, sans DOM.
   Portage de internal/geom/align.go (mêmes vecteurs de test, voir align_node_test.go).

   Calage t = [dx, dy, échelle, rotation°] :
   - la référence est dessinée à la largeur de la photo (échelle 1) ;
   - échelle : multiple de cette taille ; rotation (degrés, sens horaire à l'écran)
     autour du centre de la référence ;
   - dx, dy : position du coin haut-gauche de la référence mise à l'échelle,
     avant rotation, en fraction de la largeur / hauteur de la photo.
   g = { W, H, aspect } : photo en pixels et rapport largeur/hauteur de la référence.
   Points « photo » : normalisés dans la photo ; points « réf » : normalisés dans l'image de référence. */
const RefMath = (() => {
  const RAD = Math.PI / 180;
  const IDENTITY = [0, 0, 1, 0];

  // centre de la référence, en pixels de la photo
  const center = (t, g) => [t[0] * g.W + t[2] * g.W / 2, t[1] * g.H + t[2] * (g.W / g.aspect) / 2];
  // inverse : calage à partir du centre (pixels), de l'échelle et de la rotation
  const fromCenter = (c, s, rot, g) => [(c[0] - s * g.W / 2) / g.W, (c[1] - s * (g.W / g.aspect) / 2) / g.H, s, rot];

  function toPhoto(t, g, p) {
    const h = g.W / g.aspect, th = t[3] * RAD, s = t[2];
    const c = center(t, g);
    const qx = (p[0] - 0.5) * g.W, qy = (p[1] - 0.5) * h;
    const co = Math.cos(th), si = Math.sin(th);
    return [(c[0] + s * (co * qx - si * qy)) / g.W, (c[1] + s * (si * qx + co * qy)) / g.H];
  }

  function toRef(t, g, p) {
    const h = g.W / g.aspect, th = t[3] * RAD, s = t[2];
    const c = center(t, g);
    const x = (p[0] * g.W - c[0]) / s, y = (p[1] * g.H - c[1]) / s;
    const co = Math.cos(th), si = Math.sin(th);
    return [(co * x + si * y) / g.W + 0.5, (-si * x + co * y) / h + 0.5];
  }

  // Similitude (translation + échelle + rotation) amenant refA, refB sur photoA, photoB ; null si dégénéré.
  function align(refA, refB, photoA, photoB, g) {
    const h = g.W / g.aspect;
    const qa = [(refA[0] - 0.5) * g.W, (refA[1] - 0.5) * h], qb = [(refB[0] - 0.5) * g.W, (refB[1] - 0.5) * h];
    const pa = [photoA[0] * g.W, photoA[1] * g.H], pb = [photoB[0] * g.W, photoB[1] * g.H];
    const dq = [qb[0] - qa[0], qb[1] - qa[1]], dp = [pb[0] - pa[0], pb[1] - pa[1]];
    const nq = dq[0] * dq[0] + dq[1] * dq[1];
    if (nq < 1e-9 || dp[0] * dp[0] + dp[1] * dp[1] < 1e-9) return null;
    // m = dp / dq (division complexe)
    const mr = (dp[0] * dq[0] + dp[1] * dq[1]) / nq, mi = (dp[1] * dq[0] - dp[0] * dq[1]) / nq;
    const c = [pa[0] - (mr * qa[0] - mi * qa[1]), pa[1] - (mr * qa[1] + mi * qa[0])];
    return fromCenter(c, Math.hypot(mr, mi), Math.atan2(mi, mr) / RAD, g);
  }

  // Change échelle et rotation en gardant fixe le point de la référence situé sous pivot (photo normalisée).
  function around(t, g, s2, rot2, pivot) {
    const r = toRef(t, g, pivot);
    const h = g.W / g.aspect, th = rot2 * RAD;
    const qx = (r[0] - 0.5) * g.W, qy = (r[1] - 0.5) * h;
    const co = Math.cos(th), si = Math.sin(th);
    const c = [pivot[0] * g.W - s2 * (co * qx - si * qy), pivot[1] * g.H - s2 * (si * qx + co * qy)];
    return fromCenter(c, s2, rot2, g);
  }
  const scaleAround = (t, g, f, pivot) => around(t, g, Math.max(0.02, Math.min(50, t[2] * f)), t[3], pivot);
  const wrap = d => { d = ((d + 180) % 360 + 360) % 360 - 180; return d === -180 ? 180 : d; };
  const rotateAround = (t, g, deg, pivot) => around(t, g, t[2], wrap(t[3] + deg), pivot);

  // Arrondis d'écriture : dx, dy, échelle à 4 décimales, rotation à 2 (comme model.SaveSector).
  const round = t => [Math.round(t[0] * 1e4) / 1e4, Math.round(t[1] * 1e4) / 1e4, Math.round(t[2] * 1e4) / 1e4, Math.round(t[3] * 1e2) / 1e2];

  return { IDENTITY, toPhoto, toRef, align, scaleAround, rotateAround, round };
})();
if (typeof module !== 'undefined') module.exports = RefMath;
