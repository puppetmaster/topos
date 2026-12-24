'use strict';
/* Gros plan d'une fiche de voie choisie — fonctions pures, sans DOM (testées avec node, voir choice_zoom_node_test.go).

   Même calcul que le gabarit du PDF (choice-zoom, themes/default/typst/topo.typ) et que model.Topo.ChoiceFill : la photo est
   placée dans la boîte du gros plan de façon que le cadre tienne en entier dans la partie nette ; ce qui dépasse de la
   boîte n'est pas imprimé. Dimensions en mm ; cadre [x, y, l, h] et résultats en fractions de la photo. */
const ChoiceZoom = (() => {
  const FADE = 0.32;     // model.choiceFadeRatio : largeur du fondu, en fraction de la boîte
  const MIN_FILL = 0.7;  // model.ChoiceMinFill
  const FULL = 3;        // model.FullPageDraws

  // part de la largeur de la boîte que couvre la photo quand une demi-page montre le cadre en entier (model.ChoiceFill)
  // sharp : [largeur, hauteur] de la partie nette, boxW : largeur de la boîte
  function fill(aspect, frame, sharp, boxW) {
    if (!(aspect > 0) || !(frame[2] > 0) || !(frame[3] > 0)) return 1;
    return Math.min(sharp[0] / frame[2], sharp[1] * aspect / frame[3]) / boxW;
  }

  // la fiche est-elle imprimée sur une page entière ? 3 dégaines, ou demi-page dont la photo, réduite pour montrer tout le
  // cadre, couvrirait trop peu de sa boîte (render/pdf/choices.go)
  function isFull(draws, aspect, frame, zone) {
    if (draws >= FULL) return true;
    return !!zone && fill(aspect, frame, zone.half, zone.half_box[0]) < MIN_FILL;
  }

  // la partie de la photo (aspect : largeur / hauteur) que montre la boîte [w, h, il, it, ib] pour ce cadre ; cover : pleine
  // page. Rend { x, y, w, h } en fractions de la photo.
  function view(aspect, frame, box, cover) {
    const [fx, fy, fw, fh] = frame, [w, h, il, it, ib] = box;
    const sw = w - w * FADE / 2 - il, sh = h - it - ib;
    let pw = Math.min(sw / fw, sh * aspect / fh);
    // la photo va jusqu'aux bords haut et bas du papier (pleine page : toujours ; demi-page : tant que la largeur du cadre le permet)
    pw = Math.max(pw, cover ? h * aspect : Math.min(h * aspect, sw / fw));
    const phh = pw / aspect;
    const dx = pw <= w ? 0 : Math.min(0, Math.max(w - pw, il + sw / 2 - (fx + fw / 2) * pw));
    const dy = phh >= h ? Math.min(0, Math.max(h - phh, it + sh / 2 - (fy + fh / 2) * phh))
      : Math.max(0, Math.min(h - phh, it + sh / 2 - (fy + fh / 2) * phh));
    const x0 = Math.max(0, -dx), x1 = Math.min(pw, w - dx), y0 = Math.max(0, -dy), y1 = Math.min(phh, h - dy);
    return { x: x0 / pw, y: y0 / phh, w: (x1 - x0) / pw, h: (y1 - y0) / phh };
  }

  // ce que la fiche d'une voie (draws dégaines) imprime de sa photo, avec la zone du serveur (choice_zone) ; null sans zone
  function printed(draws, aspect, frame, zone) {
    if (!zone || !zone.half_box || !zone.full_box) return null;
    const full = isFull(draws, aspect, frame, zone);
    return { full, rect: view(aspect, frame, full ? zone.full_box : zone.half_box, full) };
  }

  return { fill, isFull, view, printed };
})();
if (typeof module !== 'undefined') module.exports = ChoiceZoom;
