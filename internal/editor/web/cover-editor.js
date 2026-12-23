'use strict';
// Couvertures composées (topo et sites) : une image (jamais rien d'écrit dessus) ou un aplat, et des textes posés
// librement, avec la police de son choix (celles du thème, puis celles de la machine). Le dessin suit celui du PDF
// (themes/default/typst/topo.typ, designed-face) : positions et tailles relatives à la page, image cadrée sur un
// point (object-position = focus), texte en unités de la hauteur de la page (cqh). Les polices viennent des mêmes
// fichiers que le PDF (GET /api/fonts) : les lettres sont les mêmes.

// ----- polices -----
let coverFontsP = null;
function coverFonts() {
  if (!coverFontsP) coverFontsP = api('/api/fonts').catch(e => { coverFontsP = null; throw e; });
  return coverFontsP;
}
const coverFontCSS = name => 'cvf ' + name; // nom à part : jamais confondu avec une police locale du navigateur
const coverFaceLoaded = new Map(); // url -> promesse
const coverLineH = new Map();      // famille|gras|italique -> hauteur de ligne (em)
// charge les fichiers de la famille name (liste de /api/fonts) ; résout quand ils sont prêts
function coverLoadFont(list, name) {
  const fam = list && name ? list.fonts.find(f => f.name.toLowerCase() === name.toLowerCase()) : null;
  if (!fam || typeof FontFace === 'undefined') return Promise.resolve();
  return Promise.all(fam.faces.map(fc => {
    if (!coverFaceLoaded.has(fc.url)) {
      const ff = new FontFace(coverFontCSS(fam.name), `url("${fc.url}")`, { weight: String(fc.weight), style: fc.italic ? 'italic' : 'normal' });
      document.fonts.add(ff);
      coverFaceLoaded.set(fc.url, ff.load().catch(() => null));
    }
    return coverFaceLoaded.get(fc.url);
  }));
}
// hauteur de ligne d'une police, comme Typst : ascendantes + descendantes + interligne de 0,12 em
function coverLineHeight(css, bold, italic) {
  const k = css + '|' + bold + '|' + italic;
  if (coverLineH.has(k)) return coverLineH.get(k);
  let lh = 1.3;
  try {
    const c = document.createElement('canvas').getContext('2d');
    c.font = `${italic ? 'italic ' : ''}${bold ? 700 : 400} 100px "${css}"`;
    const m = c.measureText('Hg');
    if (m.fontBoundingBoxAscent) lh = (m.fontBoundingBoxAscent + m.fontBoundingBoxDescent) / 100 + 0.12;
  } catch (e) { /* mesure indisponible : valeur par défaut */ }
  coverLineH.set(k, lh);
  return lh;
}

// adresse d'une image du topo à la largeur w (les images de /media/ sont réduites par le serveur)
const coverImgURL = (u, w) => (u && u.startsWith('/media/') && !u.includes('?') ? u + '?w=' + w : u || '');

// ----- dessin -----
const coverAx = a => (a === 'left' ? 0 : a === 'right' ? 1 : 0.5);
const coverText = t => ({ w: 0.9, align: 'center', color: '#ffffff', font: '', bold: false, italic: false, outline: '', shadow: false, ...t });
// Un texte posé sur la page (div en pourcentages ; la taille en unités de hauteur du conteneur).
function coverTextNode(t0, fontsList, defFont) {
  const t = coverText(t0);
  const fam = t.font || defFont || '';
  const css = coverFontCSS(fam);
  const d = h('div', { class: 'cvtext' }, t.text);
  const s = d.style;
  s.left = ((t.x - coverAx(t.align) * t.w) * 100) + '%';
  s.top = (t.y * 100) + '%';
  s.width = (t.w * 100) + '%';
  s.textAlign = t.align;
  s.fontSize = `calc(${t.size} * 1cqh)`;
  s.fontFamily = `"${css}", "${fam}", sans-serif`;
  s.fontWeight = t.bold ? '700' : '400';
  s.fontStyle = t.italic ? 'italic' : 'normal';
  s.color = t.color;
  if (t.outline) s.webkitTextStroke = `calc(${t.size} * 0.045cqh) ${t.outline}`;
  if (t.shadow) s.textShadow = `calc(${t.size} * 0.05cqh) calc(${t.size} * 0.05cqh) 0 rgba(0,0,0,.6)`;
  s.lineHeight = String(coverLineHeight(css, t.bold, t.italic));
  coverLoadFont(fontsList, fam).then(() => { coverLineH.delete(css + '|' + t.bold + '|' + t.italic); s.lineHeight = String(coverLineHeight(css, t.bold, t.italic)); });
  return d;
}
// Formes et tracés en SVG (même dessin que cover-shapes de topo.typ) : repère de la page, 1000 unités de haut et
// 1000 × aspect de large ; épaisseurs et rayons en pour cent de la hauteur (× 10). front : celles de devant les textes.
function svgEl(tag, attrs) { const e = document.createElementNS(SVGNS, tag); for (const k in attrs) if (attrs[k] != null) e.setAttribute(k, attrs[k]); return e; }
// courbe de Catmull-Rom par les points (en unités du repère), en cubiques : la même que le PDF
function coverPathD(pts) {
  const n = pts.length, at = i => pts[Math.min(n - 1, Math.max(0, i))];
  let d = `M${pts[0][0]} ${pts[0][1]}`;
  for (let i = 0; i < n - 1; i++) {
    const p0 = at(i - 1), p1 = at(i), p2 = at(i + 1), p3 = at(i + 2);
    d += ` C${p1[0] + (p2[0] - p0[0]) / 6} ${p1[1] + (p2[1] - p0[1]) / 6} ${p2[0] - (p3[0] - p1[0]) / 6} ${p2[1] - (p3[1] - p1[1]) / 6} ${p2[0]} ${p2[1]}`;
  }
  return d;
}
function coverShapesSVG(shapes, aspect, front) {
  const A = (aspect || 210 / 297) * 1000;
  const svg = svgEl('svg', { class: 'cvshapes', viewBox: `0 0 ${A} 1000`, preserveAspectRatio: 'none', 'aria-hidden': 'true' });
  (shapes || []).forEach((sh, i) => {
    if (!!sh.front !== front) return;
    const op = sh.opacity || 1, w = (sh.width || 0) * 10;
    const stroke = sh.stroke && w > 0 ? { stroke: sh.stroke, 'stroke-width': w, 'stroke-opacity': op, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' } : { stroke: 'none' };
    const fill = sh.fill ? { fill: sh.fill, 'fill-opacity': op } : { fill: 'none' };
    const g = svgEl('g', { 'data-s': i });
    const X = x => x * A, Y = y => y * 1000;
    if (sh.kind === 'image') {
      // réduction (mediaAt) : un original de 14 Mo décodé dans la page pèserait 60 Mo pour une vignette de couverture
      if (sh.url) g.append(svgEl('image', { href: mediaAt(sh.url, 800), x: X(sh.x || 0), y: Y(sh.y || 0), width: X(sh.w), height: Y(sh.h), preserveAspectRatio: 'none' }));
    } else if (sh.kind === 'rect') {
      const r = (sh.radius || 0) * 10;
      g.append(svgEl('rect', { x: X(sh.x || 0), y: Y(sh.y || 0), width: X(sh.w), height: Y(sh.h), rx: r, ry: r, ...fill, ...stroke }));
    } else if (sh.kind === 'ellipse') {
      g.append(svgEl('ellipse', { cx: X((sh.x || 0) + sh.w / 2), cy: Y((sh.y || 0) + sh.h / 2), rx: X(sh.w) / 2, ry: Y(sh.h) / 2, ...fill, ...stroke }));
    } else {
      const pts = (sh.points || []).map(p => [X(p[0]), Y(p[1])]);
      if (pts.length < 2) return;
      let d;
      if (sh.kind === 'line') {
        const [a, b] = pts;
        let end = b;
        if (sh.arrow) {
          const dx = b[0] - a[0], dy = b[1] - a[1], len = Math.hypot(dx, dy);
          const l = Math.min(Math.max(w * 4, 12), len), ux = len ? dx / len : 1, uy = len ? dy / len : 0;
          end = [b[0] - ux * l, b[1] - uy * l];
          g.append(svgEl('polygon', { points: `${b[0]},${b[1]} ${end[0] - uy * l * 0.6},${end[1] + ux * l * 0.6} ${end[0] + uy * l * 0.6},${end[1] - ux * l * 0.6}`, fill: sh.stroke, 'fill-opacity': op }));
        }
        d = `M${a[0]} ${a[1]} L${end[0]} ${end[1]}`;
      } else {
        d = coverPathD(pts);
      }
      g.prepend(svgEl('path', { d, fill: 'none', class: 'cvhit', stroke: 'transparent', 'stroke-width': Math.max(w, 28) }));
      g.append(svgEl('path', { d, fill: 'none', ...stroke }));
    }
    svg.append(g);
  });
  return svg;
}
// La page de couverture : o = { design, image (adresse), aspect, fonts (liste), defFont, generated (nœuds si rien) }.
function coverView(o) {
  const d = o.design || {};
  const page = h('div', { class: 'cvpage' });
  page.style.aspectRatio = String(o.aspect || 210 / 297);
  const focus = d.focus && d.focus.length === 2 ? d.focus : [0.5, 0.5];
  if (o.image) {
    const img = h('img', { class: 'cvimg', src: o.image, alt: '', draggable: 'false' });
    img.style.objectPosition = `${focus[0] * 100}% ${focus[1] * 100}%`;
    page.append(img);
  } else if (!(d.texts || []).length && !(d.shapes || []).length && !d.color && o.generated) {
    page.classList.add('generated');
    page.append(...[].concat(o.generated));
    return page;
  } else {
    page.style.background = d.color || 'var(--accent)';
  }
  page.append(coverShapesSVG(d.shapes, o.aspect, false));
  (d.texts || []).forEach((t, i) => { const n = coverTextNode(t, o.fonts, o.defFont); n.dataset.i = i; page.append(n); });
  page.append(coverShapesSVG(d.shapes, o.aspect, true));
  return page;
}

// ----- éditeur -----
// Outils : sélection (déplacer, régler ; Maj ou le bouton « Sélection multiple » pour en choisir plusieurs), texte, rectangle, ellipse, trait,
// flèche, crayon (main levée), image posée. Chaque forme garde les réglages du dernier dessin de son outil.
const COVER_TOOLS = [
  ['select', 'pointer', tr('Sélectionner et déplacer')], ['text', 'T', tr('Texte')], ['rect', 'rect', tr('Rectangle ou bandeau')],
  ['ellipse', 'ellipse', tr('Ellipse ou pastille')], ['line', 'line', tr('Trait')], ['arrow', 'arrow', tr('Flèche')], ['path', 'pencil', tr('Dessin à main levée')],
  ['image', 'image', tr('Poser une image (logo, photo)')],
];
const coverToolStyle = {
  rect: { fill: '#000000', opacity: 0.4, radius: 1 }, ellipse: { fill: '#8e1b1b' },
  line: { stroke: '#ffffff', width: 0.5 }, arrow: { stroke: '#ffffff', width: 0.6, arrow: true }, path: { stroke: '#ffffff', width: 0.5 },
};
// simplification d'un tracé (Ramer-Douglas-Peucker), distances dans le repère de la page (x × aspect)
function coverSimplify(pts, eps, aspect) {
  if (pts.length < 3) return pts;
  const dist = (p, a, b) => {
    const ax = a[0] * aspect, ay = a[1], bx = b[0] * aspect, by = b[1], px = p[0] * aspect, py = p[1];
    const dx = bx - ax, dy = by - ay, l2 = dx * dx + dy * dy;
    const t = l2 ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / l2)) : 0;
    return Math.hypot(px - ax - t * dx, py - ay - t * dy);
  };
  let best = 0, at = 0;
  for (let i = 1; i < pts.length - 1; i++) { const d = dist(pts[i], pts[0], pts[pts.length - 1]); if (d > best) { best = d; at = i; } }
  if (best <= eps) return [pts[0], pts[pts.length - 1]];
  return coverSimplify(pts.slice(0, at + 1), eps, aspect).slice(0, -1).concat(coverSimplify(pts.slice(at), eps, aspect));
}
// boîte d'une forme dans la page [gauche, haut, droite, bas]
function coverShapeBox(sh) {
  if (sh.points && sh.points.length) {
    const xs = sh.points.map(p => p[0]), ys = sh.points.map(p => p[1]);
    return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
  }
  return [sh.x || 0, sh.y || 0, (sh.x || 0) + sh.w, (sh.y || 0) + sh.h];
}
// décalage [dx, dy] qui aligne la boîte b sur la référence ref (mêmes repères) : bord gauche, centre, droit, haut, milieu, bas
function coverAlignDelta(b, ref, how) {
  switch (how) {
    case 'left': return [ref[0] - b[0], 0];
    case 'hcenter': return [(ref[0] + ref[2]) / 2 - (b[0] + b[2]) / 2, 0];
    case 'right': return [ref[2] - b[2], 0];
    case 'top': return [0, ref[1] - b[1]];
    case 'vcenter': return [0, (ref[1] + ref[3]) / 2 - (b[1] + b[3]) / 2];
    case 'bottom': return [0, ref[3] - b[3]];
  }
  return [0, 0];
}
// taille d'une image (pixels), pour la poser à ses proportions
// taille d'une image, l'image de mesure vidée aussitôt (son décodage ne reste pas en mémoire)
const coverImgSize = url => new Promise(res => {
  const im = new Image();
  im.onload = () => { res([im.naturalWidth, im.naturalHeight]); im.removeAttribute('src'); };
  im.onerror = () => res(null);
  im.src = url;
});

// coverEditor(o) : fenêtre de composition. o = { title, image: { path, url } | null, aspect, design, defaultText,
// site (images du site : choix et envois) }. Résout { design, image } (image de fond choisie, ou null) ou null (annulé).
async function coverEditor(o) {
  let list = null;
  try { list = await coverFonts(); } catch (e) { toast(tr('Polices : ') + e.message, 'err'); }
  const defFont = list ? list.title : '';
  const aspect = o.aspect || 210 / 297;
  let bg = o.image && o.image.path ? { ...o.image } : null; // image de fond
  let D = JSON.parse(JSON.stringify(o.design || {}));
  const norm = () => {
    D.texts = (D.texts || []).map(coverText);
    D.shapes = D.shapes || [];
    if (!D.focus || D.focus.length !== 2) D.focus = [0.5, 0.5];
  };
  norm();
  /** @type {{k: string, i: number}[]} */
  let sels = D.texts.length ? [{ k: 't', i: 0 }] : [];
  let tool = 'select', multi = false;
  let natural = null; // taille de l'image de fond (cadrage)
  const loadNatural = () => { natural = null; if (bg) coverImgSize(bg.url).then(n => { natural = n; }); };
  loadNatural();
  return new Promise(resolve => {
    // historique de la fenêtre : un état par geste terminé (composition et image de fond)
    const snap = () => JSON.stringify({ D, bg });
    let undo = [], redo = [], last = snap();
    const commit = () => { const now = snap(); if (now !== last) { undo.push(last); if (undo.length > 200) undo.shift(); redo = []; last = now; } syncHead(); };
    const restore = st => { const v = JSON.parse(st); D = v.D; bg = v.bg; norm(); last = st; sels = []; loadNatural(); draw(); syncPanel(); syncHead(); };
    const doUndo = () => { commit(); if (undo.length) { redo.push(last); restore(undo.pop()); } };
    const doRedo = () => { if (redo.length) { undo.push(last); restore(redo.pop()); } };
    const prev = document.activeElement;
    const stage = h('div', { class: 'cvstage' });
    const panel = h('div', { class: 'cvpanel' });
    const undoB = h('button', { class: 'btn sm', title: tr('Annuler (Ctrl+Z)'), 'aria-label': tr('Annuler le dernier geste'), onclick: doUndo }, icon('undo'));
    const redoB = h('button', { class: 'btn sm', title: tr('Rétablir (Ctrl+Maj+Z)'), 'aria-label': tr('Rétablir le geste annulé'), onclick: doRedo }, icon('redo'));
    const toolBar = h('div', { class: 'cvtoolbar', role: 'toolbar', 'aria-label': tr('Outils') });
    const box = h('div', { class: 'modal dlg coved' },
      h('div', { class: 'box', role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title },
        h('div', { class: 'cvhead' }, h('h2', null, o.title), undoB, redoB, h('span', { class: 'sp' }),
          h('button', { class: 'btn', onclick: () => done(null) }, tr('Annuler')),
          h('button', { class: 'btn primary', onclick: () => done({ design: clean(), image: bg }) }, tr('Valider'))),
        toolBar,
        h('div', { class: 'cvbody' }, h('div', { class: 'cvwrap' }, stage), panel)));
    function syncHead() { undoB.disabled = !undo.length && snap() === last; redoB.disabled = !redo.length; }
    const setTool = k => { tool = k; stage.dataset.tool = k; syncTools(); };
    function syncTools() {
      toolBar.replaceChildren(...COVER_TOOLS.map(([k, ic, label]) => h('button', { class: 'btn sm' + (tool === k ? ' on' : ''), title: label, 'aria-label': label, 'aria-pressed': String(tool === k),
        onclick: () => { if (k === 'text') addText(); else if (k === 'image') addImage(); else setTool(k); } }, ICONS[ic] ? icon(ic) : h('span', { class: 'cvtxt' }, ic))),
        h('span', { class: 'cvsep' }),
        h('button', { class: 'btn sm' + (multi ? ' on' : ''), title: tr('Choisir plusieurs éléments (comme Maj + clic)'), 'aria-label': tr('Sélection multiple'), 'aria-pressed': String(multi),
          onclick: () => { multi = !multi; syncTools(); } }, icon('multi')),
        h('button', { class: 'btn sm', title: bg ? tr('Changer l\'image de fond') : tr('Choisir une image de fond'), onclick: pickBackground }, bg ? tr('Image de fond…') : tr('+ Image de fond')));
    }
    async function pickBackground() {
      const r = await pickImage('cover', bg ? bg.path : '', o.site);
      if (r === null) return;
      bg = r === 'none' ? null : { path: r.path, url: coverImgURL(r.url, 1600) };
      D.focus = [0.5, 0.5];
      loadNatural(); commit(); draw(); syncPanel(); syncTools();
    }
    async function addImage(replace) {
      const r = await pickImage('cover', replace ? replace.file : '', o.site);
      if (r === null || r === 'none') return;
      // proportions : celles de la liste d'images, sinon mesurées sur une petite réduction (jamais l'original)
      const n = r.w > 0 && r.h > 0 ? [r.w, r.h] : await coverImgSize(coverImgURL(r.url, 320));
      const ratio = n ? n[0] / n[1] : 1;
      if (replace) {
        // même largeur, hauteur aux proportions de la nouvelle image
        Object.assign(replace, { file: r.path, url: r.url, h: replace.w * aspect / ratio });
      } else {
        const w = ratio >= 1 ? 0.4 : 0.3;
        D.shapes.push({ kind: 'image', file: r.path, url: r.url, x: 0.5 - w / 2, y: 0.35, w, h: w * aspect / ratio, front: true });
        sels = [{ k: 's', i: D.shapes.length - 1 }];
      }
      setTool('select'); commit(); draw(); syncPanel();
    }
    function clean() {
      const out = {};
      if (bg && (Math.abs(D.focus[0] - 0.5) > 0.001 || Math.abs(D.focus[1] - 0.5) > 0.001)) out.focus = D.focus.map(v => Math.round(v * 1e4) / 1e4);
      if (!bg && D.color) out.color = D.color;
      const texts = D.texts.filter(t => t.text.trim() !== '');
      if (texts.length) out.texts = texts;
      const shapes = D.shapes.filter(sh => sh.kind === 'image' ? !!sh.file && sh.w > 0 && sh.h > 0
        : (sh.kind === 'line' || sh.kind === 'path') ? (sh.points || []).length >= 2 && sh.stroke && sh.width > 0 : sh.w > 0 && sh.h > 0 && (sh.fill || (sh.stroke && sh.width > 0)));
      if (shapes.length) out.shapes = shapes.map(sh => { const c = { ...sh }; if (c.opacity >= 1) delete c.opacity; return c; });
      return out;
    }
    const isSel = (k, i) => sels.some(x => x.k === k && x.i === i);
    let textBoxes = []; // boîtes des textes au dernier dessin (leur hauteur dépend de la police)
    function draw(guides) {
      const page = coverView({ design: D, image: bg ? bg.url : '', aspect, fonts: list, defFont });
      page.classList.add('edit');
      [...page.querySelectorAll('.cvtext')].forEach(n => {
        const i = +n.dataset.i;
        if (isSel('t', i)) {
          n.classList.add('sel');
          if (sels.length === 1) n.append(h('span', { class: 'cvgrip', title: tr('Largeur du texte'), 'aria-hidden': 'true', onpointerdown: ev => startResizeText(ev, i) }));
        }
        n.addEventListener('pointerdown', ev => { if (tool === 'select') startMove(ev, { k: 't', i }); });
        n.addEventListener('dblclick', () => { const ta = panel.querySelector('textarea'); if (ta) ta.focus(); });
      });
      [...page.querySelectorAll('.cvshapes g')].forEach(g => {
        const i = +g.dataset.s;
        if (isSel('s', i)) g.classList.add('sel');
        g.addEventListener('pointerdown', ev => { if (tool === 'select') startMove(ev, { k: 's', i }); });
      });
      if (sels.length === 1 && sels[0].k === 's' && D.shapes[sels[0].i]) page.append(handles(D.shapes[sels[0].i]));
      if (guides && (guides.x || guides.y)) {
        const A = aspect * 1000;
        const svg = svgEl('svg', { class: 'cvguides', viewBox: `0 0 ${A} 1000`, preserveAspectRatio: 'none' });
        if (guides.x) svg.append(svgEl('line', { x1: A / 2, y1: 0, x2: A / 2, y2: 1000 }));
        if (guides.y) svg.append(svgEl('line', { x1: 0, y1: 500, x2: A, y2: 500 }));
        page.append(svg);
      }
      page.addEventListener('pointerdown', ev => {
        if (tool !== 'select') { startDraw(ev); return; }
        if (ev.target === page || ev.target.classList.contains('cvimg') || ev.target.classList.contains('cvshapes')) startPan(ev);
      });
      stage.replaceChildren(page);
      fit();
      // hauteur réelle des textes (pour les aligner)
      const pr = page.getBoundingClientRect();
      textBoxes = [...page.querySelectorAll('.cvtext')].map(n => { const r = n.getBoundingClientRect(); return pr.height ? r.height / pr.height : 0; });
    }
    // taille de la page en pixels, la plus grande qui tienne dans la zone de travail : WebKit (application de
    // bureau) ne déduit pas la largeur d'un conteneur de taille (container-type) de sa hauteur et de aspect-ratio
    function fit() {
      const page = stage.firstChild;
      if (!page) return;
      const r = stage.getBoundingClientRect();
      let hh = r.height, w = hh * aspect;
      if (w > r.width) { w = r.width; hh = w / aspect; }
      page.style.width = w + 'px';
      page.style.height = hh + 'px';
    }
    const onResize = () => { fit(); };
    window.addEventListener('resize', onResize);
    function boxOf(x) {
      if (x.k === 't') { const t = D.texts[x.i], l = t.x - coverAx(t.align) * t.w; return [l, t.y, l + t.w, t.y + (textBoxes[x.i] || t.size / 100 * 1.3)]; }
      return coverShapeBox(D.shapes[x.i]);
    }
    function shift(x, dx, dy) {
      if (x.k === 't') { const t = D.texts[x.i]; t.x = clamp01(t.x + dx); t.y = clamp01(t.y + dy); }
      else { const sh = D.shapes[x.i]; moveShape(sh, JSON.parse(JSON.stringify(sh)), dx, dy); }
    }
    // alignement : un élément sur la page ; plusieurs, sur la boîte qui les contient tous
    function align(how) {
      const boxes = sels.map(boxOf);
      const ref = sels.length > 1 ? [Math.min(...boxes.map(b => b[0])), Math.min(...boxes.map(b => b[1])), Math.max(...boxes.map(b => b[2])), Math.max(...boxes.map(b => b[3]))] : [0, 0, 1, 1];
      sels.forEach((x, j) => { const [dx, dy] = coverAlignDelta(boxes[j], ref, how); shift(x, dx, dy); });
      commit(); draw(); syncPanel();
    }
    // poignées de la forme choisie : coins (rectangle, ellipse, image aux proportions gardées), extrémités (trait)
    function handles(sh) {
      const A = aspect * 1000;
      const svg = svgEl('svg', { class: 'cvhandles', viewBox: `0 0 ${A} 1000`, preserveAspectRatio: 'none' });
      const knob = (x, y, onmove) => {
        const c = svgEl('circle', { cx: x * A, cy: y * 1000, r: 11, class: 'cvknob' });
        c.addEventListener('pointerdown', ev => { ev.stopPropagation(); const s0 = JSON.parse(JSON.stringify(sh)); drag(ev, (dx, dy) => { onmove(s0, dx, dy); draw(); }); });
        svg.append(c);
      };
      if (sh.kind === 'rect' || sh.kind === 'ellipse' || sh.kind === 'image') {
        for (const [cx, cy] of [[0, 0], [1, 0], [0, 1], [1, 1]]) {
          knob((sh.x || 0) + cx * sh.w, (sh.y || 0) + cy * sh.h, (s0, dx, dy) => {
            // le coin opposé reste en place ; la boîte se retourne si on la franchit
            const ox = (s0.x || 0) + (1 - cx) * s0.w, oy = (s0.y || 0) + (1 - cy) * s0.h;
            let nx = (s0.x || 0) + cx * s0.w + dx, ny = (s0.y || 0) + cy * s0.h + dy;
            if (sh.kind === 'image') { // proportions de l'image : la hauteur suit la largeur
              const r = s0.h / s0.w, w = Math.max(0.02, Math.abs(nx - ox));
              nx = ox + Math.sign(nx - ox || 1) * w;
              ny = oy + Math.sign(ny - oy || 1) * w * r;
            }
            Object.assign(sh, { x: Math.min(ox, nx), y: Math.min(oy, ny), w: Math.max(0.005, Math.abs(nx - ox)), h: Math.max(0.005, Math.abs(ny - oy)) });
          });
        }
      } else if (sh.kind === 'line') {
        sh.points.forEach((p, j) => knob(p[0], p[1], (s0, dx, dy) => { sh.points[j] = [s0.points[j][0] + dx, s0.points[j][1] + dy]; }));
      }
      return svg;
    }
    const rect = () => stage.firstChild.getBoundingClientRect();
    const clamp01 = v => Math.min(1, Math.max(0, v));
    const clampP = v => Math.min(1.5, Math.max(-0.5, v));
    function drag(ev, move, end) {
      ev.preventDefault();
      const r = rect(), x0 = ev.clientX, y0 = ev.clientY;
      const mv = e => move((e.clientX - x0) / r.width, (e.clientY - y0) / r.height, r, e);
      const up = () => { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); if (end) end(); commit(); draw(); syncPanel(); };
      window.addEventListener('pointermove', mv);
      window.addEventListener('pointerup', up);
    }
    function moveShape(sh, s0, dx, dy) {
      if (s0.points) sh.points = s0.points.map(p => [clampP(p[0] + dx), clampP(p[1] + dy)]);
      else { sh.x = clampP((s0.x || 0) + dx); sh.y = clampP((s0.y || 0) + dy); }
    }
    // déplacement de la sélection (Maj, ou le bouton Sélection multiple : ajoute ou retire l'élément) ; repères et aimant au centre de la page
    function startMove(ev, x) {
      if (ev.target.classList.contains('cvgrip')) return;
      ev.stopPropagation();
      const add = ev.shiftKey || multi;
      if (add) {
        sels = isSel(x.k, x.i) ? sels.filter(y => !(y.k === x.k && y.i === x.i)) : [...sels, x];
        draw(); syncPanel();
        if (!isSel(x.k, x.i)) return;
      } else if (!isSel(x.k, x.i)) { sels = [x]; draw(); syncPanel(); }
      const start = sels.map(y => y.k === 't' ? { ...D.texts[y.i] } : JSON.parse(JSON.stringify(D.shapes[y.i])));
      const b0 = sels.map(boxOf);
      const all = [Math.min(...b0.map(b => b[0])), Math.min(...b0.map(b => b[1])), Math.max(...b0.map(b => b[2])), Math.max(...b0.map(b => b[3]))];
      drag(ev, (dx, dy) => {
        // aimant : le centre de la sélection se cale sur le centre de la page (à 1 % près)
        const cx = (all[0] + all[2]) / 2 + dx, cy = (all[1] + all[3]) / 2 + dy;
        const gx = Math.abs(cx - 0.5) < 0.01, gy = Math.abs(cy - 0.5) < 0.01;
        if (gx) dx += 0.5 - cx;
        if (gy) dy += 0.5 - cy;
        sels.forEach((y, j) => {
          if (y.k === 't') { const t = D.texts[y.i]; t.x = clamp01(start[j].x + dx); t.y = clamp01(start[j].y + dy); }
          else moveShape(D.shapes[y.i], start[j], dx, dy);
        });
        draw({ x: gx, y: gy });
      });
    }
    function startResizeText(ev, i) {
      ev.stopPropagation();
      const t = D.texts[i], left = t.x - coverAx(t.align) * t.w, w = t.w;
      drag(ev, dx => { t.w = Math.min(1, Math.max(0.05, w + dx)); t.x = clamp01(left + coverAx(t.align) * t.w); draw(); });
    }
    function startPan(ev) {
      if (sels.length) { sels = []; draw(); syncPanel(); }
      if (!bg || !natural) return;
      const f = D.focus.slice();
      drag(ev, (dx, dy, r) => {
        // débord de l'image (en fractions de la page) sur chaque axe : le cadrage ne bouge que là où l'image dépasse
        const s = Math.max(r.width / natural[0], r.height / natural[1]);
        const ox = natural[0] * s / r.width - 1, oy = natural[1] * s / r.height - 1;
        D.focus = [ox > 0.001 ? clamp01(f[0] - dx / ox) : 0.5, oy > 0.001 ? clamp01(f[1] - dy / oy) : 0.5];
        stage.querySelector('.cvimg').style.objectPosition = `${D.focus[0] * 100}% ${D.focus[1] * 100}%`;
      });
    }
    // dessin d'une nouvelle forme avec l'outil courant
    function startDraw(ev) {
      ev.stopPropagation();
      const r = rect();
      const at = e => [clampP((e.clientX - r.left) / r.width), clampP((e.clientY - r.top) / r.height)];
      const p0 = at(ev);
      const kind = tool === 'arrow' ? 'line' : tool;
      const sh = { kind, ...JSON.parse(JSON.stringify(coverToolStyle[tool])) };
      if (kind === 'rect' || kind === 'ellipse') Object.assign(sh, { x: p0[0], y: p0[1], w: 0, h: 0 });
      else sh.points = [p0, p0.slice()];
      D.shapes.push(sh);
      const i = D.shapes.length - 1;
      sels = [{ k: 's', i }];
      const raw = [p0];
      drag(ev, (dx, dy, _r, e) => {
        const p = at(e);
        if (kind === 'rect' || kind === 'ellipse') {
          let x = Math.min(p0[0], p[0]), y = Math.min(p0[1], p[1]), w = Math.abs(p[0] - p0[0]), hh = Math.abs(p[1] - p0[1]);
          if (e.shiftKey) { const m = Math.max(w * aspect, hh); w = m / aspect; hh = m; x = p[0] < p0[0] ? p0[0] - w : p0[0]; y = p[1] < p0[1] ? p0[1] - hh : p0[1]; } // carré, cercle
          Object.assign(sh, { x, y, w, h: hh });
        } else if (kind === 'line') {
          sh.points[1] = p;
        } else {
          const q = raw[raw.length - 1];
          if (Math.hypot((p[0] - q[0]) * aspect, p[1] - q[1]) > 0.003) { raw.push(p); sh.points = raw.slice(); }
        }
        draw();
      }, () => {
        if (kind === 'path') sh.points = coverSimplify(raw, 0.0015, aspect);
        const tiny = kind === 'rect' || kind === 'ellipse' ? sh.w < 0.01 && sh.h < 0.01
          : Math.hypot((sh.points[sh.points.length - 1][0] - sh.points[0][0]) * aspect, sh.points[sh.points.length - 1][1] - sh.points[0][1]) < 0.01 && sh.points.length < 3;
        if (tiny || sh.points && sh.points.length < 2) { D.shapes.splice(i, 1); sels = []; }
        if (tool !== 'path') setTool('select');
      });
      draw();
    }
    function addText() {
      D.texts.push(coverText({ text: o.defaultText || tr('Titre'), x: 0.5, y: 0.4, size: 8, bold: true, shadow: !!bg }));
      sels = [{ k: 't', i: D.texts.length - 1 }];
      setTool('select'); commit(); draw(); syncPanel();
      const ta = panel.querySelector('textarea'); if (ta) { ta.focus(); ta.select(); }
    }
    function remove() {
      if (!sels.length) return;
      for (const k of ['t', 's']) {
        const arr = k === 't' ? D.texts : D.shapes;
        sels.filter(x => x.k === k).map(x => x.i).sort((a, b) => b - a).forEach(i => arr.splice(i, 1));
      }
      sels = []; commit(); draw(); syncPanel();
    }
    const segBtns = (cur, opts, set) => h('span', { class: 'seg' }, opts.map(([v, label, title]) =>
      h('button', { class: 'btn sm' + (cur === v ? ' on' : ''), 'aria-pressed': String(cur === v), title, 'aria-label': title, onclick: () => set(v) }, label)));
    const fmtPct = v => decimal(v) + ' %';
    // un réglage du panneau : redessine à chaque mouvement, compte pour l'historique à la fin du geste
    const live = (input, apply) => { input.addEventListener('input', () => { apply(); draw(); }); input.addEventListener('change', commit); return input; };
    function alignBar() {
      const many = sels.length > 1;
      const b = (how, ic, label) => h('button', { class: 'btn sm', title: label, 'aria-label': label, onclick: () => align(how) }, ic);
      return h('div', { class: 'cvfield' }, many ? tr('Aligner les éléments choisis') : tr('Placer sur la page'),
        h('div', { class: 'cvrow cvalign' },
          b('left', '⇤', many ? tr('Aligner à gauche') : tr('Au bord gauche')), b('hcenter', '↔', many ? tr('Centrer horizontalement entre eux') : tr('Centrer horizontalement sur la page')),
          b('right', '⇥', many ? tr('Aligner à droite') : tr('Au bord droit')),
          b('top', '⤒', many ? tr('Aligner en haut') : tr('En haut')), b('vcenter', '↕', many ? tr('Centrer verticalement entre eux') : tr('Centrer verticalement sur la page')),
          b('bottom', '⤓', many ? tr('Aligner en bas') : tr('En bas'))));
    }
    function syncPanel() {
      const kids = [];
      if (!bg) {
        kids.push(h('label', { class: 'cvrow' }, tr('Fond '),
          live(h('input', { type: 'color', value: D.color || '#1f6fb5', 'aria-label': tr('Couleur du fond') }), function () { D.color = this.value; }),
          D.color ? h('button', { class: 'btn sm', onclick: () => { D.color = ''; commit(); draw(); syncPanel(); } }, tr('Couleur du thème')) : null));
      } else {
        kids.push(h('div', { class: 'cvrow' }, h('span', { class: 'note' }, tr('Glissez l\'image de fond pour la cadrer.')),
          h('button', { class: 'btn sm danger', onclick: () => { bg = null; loadNatural(); commit(); draw(); syncPanel(); syncTools(); } }, tr('Retirer l\'image de fond'))));
      }
      if (sels.length > 1) {
        kids.push(h('strong', null, trn(sels.length, '{0} élément choisi', '{0} éléments choisis', sels.length)), alignBar(),
          h('div', { class: 'cvrow' }, h('button', { class: 'btn sm danger', onclick: remove }, tr('Supprimer'))));
      } else if (sels.length === 1) {
        const x = sels[0];
        kids.push(...(x.k === 't' ? textPanel(D.texts[x.i]) : shapePanel(D.shapes[x.i], x.i)));
        kids.splice(kids.length - 1, 0, alignBar());
      } else {
        kids.push(h('p', { class: 'note' }, tr('Choisissez un outil pour dessiner (Maj : carré, cercle) ; la flèche (Sélectionner) pour choisir un élément, le déplacer, le régler ; ') +
          tr('Maj + clic ou le bouton Sélection multiple pour en choisir plusieurs et les aligner. ') +
          (D.texts.length || D.shapes.length ? '' : bg ? tr('Sans rien de plus, l\'image seule fait la couverture.') : tr('Ajoutez un titre avec « T ».'))));
      }
      panel.replaceChildren(...kids);
    }
    function textPanel(t) {
      const ta = h('textarea', { rows: 3, maxlength: 300, 'aria-label': tr('Texte') });
      ta.value = t.text;
      live(ta, () => { t.text = ta.value; });
      const fonts = list ? list.fonts : [];
      const dl = h('datalist', { id: 'cvfonts' }, fonts.map(f => h('option', { value: f.name }, f.source === 'theme' ? tr('thème') : '')));
      const fin = h('input', { type: 'text', list: 'cvfonts', value: t.font || '', placeholder: defFont ? defFont + ' (titres)' : tr('police des titres'), 'aria-label': tr('Police'), autocomplete: 'off',
        onchange: () => {
          const v = fin.value.trim();
          const f = fonts.find(x => x.name.toLowerCase() === v.toLowerCase());
          if (v && !f) { toast(tr('Police inconnue : ') + v, 'err'); fin.value = t.font || ''; return; }
          t.font = f ? f.name : ''; commit(); draw();
        } });
      const sv = h('output', null, fmtPct(t.size));
      const size = live(h('input', { type: 'range', min: 1, max: 30, step: 0.5, value: t.size, 'aria-label': tr('Taille') }), () => { t.size = +size.value; sv.textContent = fmtPct(t.size); });
      const width = live(h('input', { type: 'range', min: 5, max: 100, step: 1, value: Math.round(t.w * 100), 'aria-label': tr('Largeur') }), () => {
        const left = t.x - coverAx(t.align) * t.w; t.w = +width.value / 100; t.x = clamp01(left + coverAx(t.align) * t.w); });
      const col = live(h('input', { type: 'color', value: t.color, 'aria-label': tr('Couleur du texte') }), () => { t.color = col.value; });
      const oc = live(h('input', { type: 'color', value: t.outline || '#222222', disabled: !t.outline, 'aria-label': tr('Couleur du contour') }), () => { t.outline = oc.value; });
      const ob = live(h('input', { type: 'checkbox', checked: !!t.outline }), () => { t.outline = ob.checked ? oc.value : ''; oc.disabled = !ob.checked; });
      const shd = live(h('input', { type: 'checkbox', checked: t.shadow }), () => { t.shadow = shd.checked; });
      const rerender = () => { commit(); draw(); syncPanel(); };
      return [
        h('label', { class: 'cvfield' }, tr('Texte'), ta),
        h('label', { class: 'cvfield' }, tr('Police') + (list && list.system ? tr(' (thème et ordinateur)') : tr(' (thème)')), fin, dl),
        h('div', { class: 'cvrow' }, segBtns(t.bold, [[true, tr('G'), tr('Gras')]], () => { t.bold = !t.bold; rerender(); }),
          segBtns(t.italic, [[true, 'I', tr('Italique')]], () => { t.italic = !t.italic; rerender(); }),
          segBtns(t.align, [['left', '⇤', tr('Texte aligné à gauche')], ['center', '↔', tr('Texte centré')], ['right', '⇥', tr('Texte aligné à droite')]], v => {
            const left = t.x - coverAx(t.align) * t.w; t.align = v; t.x = clamp01(left + coverAx(v) * t.w); rerender(); })),
        h('label', { class: 'cvfield' }, h('span', null, tr('Taille '), sv), size),
        h('label', { class: 'cvfield' }, tr('Largeur du bloc'), width),
        h('div', { class: 'cvrow' }, h('label', null, tr('Couleur '), col), h('label', null, ob, tr(' Contour '), oc), h('label', null, shd, tr(' Ombre'))),
        actions(() => ({ ...t, y: clamp01(t.y + 0.06) }), D.texts, 't'),
      ];
    }
    function shapePanel(sh, idx) {
      const box = sh.kind === 'rect' || sh.kind === 'ellipse';
      const rerender = () => { commit(); draw(); syncPanel(); };
      const remember = () => { const k = sh.kind === 'line' && sh.arrow ? 'arrow' : sh.kind; coverToolStyle[k] = { ...coverToolStyle[k], ...(box ? { fill: sh.fill } : {}), stroke: sh.stroke, width: sh.width, opacity: sh.opacity, ...(sh.kind === 'rect' ? { radius: sh.radius } : {}) }; };
      const kids = [h('strong', null, { rect: tr('Rectangle'), ellipse: tr('Ellipse'), image: tr('Image'), line: sh.arrow ? tr('Flèche') : tr('Trait'), path: tr('Dessin à main levée') }[sh.kind])];
      if (sh.kind === 'image') {
        kids.push(h('div', { class: 'cvrow' }, h('button', { class: 'btn sm', onclick: () => addImage(sh) }, tr('Remplacer l\'image…'))),
          h('p', { class: 'note' }, tr('Ses coins la redimensionnent sans la déformer.')));
      } else {
        if (box) {
          const fc = live(h('input', { type: 'color', value: sh.fill || '#000000', disabled: !sh.fill, 'aria-label': tr('Couleur du remplissage') }), () => { sh.fill = fc.value; remember(); });
          const fb = live(h('input', { type: 'checkbox', checked: !!sh.fill }), () => {
            if (!fb.checked && !(sh.stroke && sh.width > 0)) { fb.checked = true; toast(tr('Une forme sans remplissage a besoin d\'un contour'), 'err'); return; }
            sh.fill = fb.checked ? fc.value : ''; fc.disabled = !fb.checked; remember(); });
          kids.push(h('div', { class: 'cvrow' }, h('label', null, fb, tr(' Remplissage '), fc)));
        }
        const stroked = !!(sh.stroke && sh.width > 0);
        const sc = live(h('input', { type: 'color', value: sh.stroke || '#ffffff', disabled: box && !stroked, 'aria-label': tr('Couleur du trait') }), () => { sh.stroke = sc.value; if (!sh.width) sh.width = 0.5; remember(); });
        const wv = h('output', null, fmtPct(sh.width || 0));
        const wr = live(h('input', { type: 'range', min: 0.05, max: 5, step: 0.05, value: sh.width || 0.5, disabled: box && !stroked, 'aria-label': tr('Épaisseur du trait') }), () => { sh.width = +wr.value; wv.textContent = fmtPct(sh.width); remember(); });
        if (box) {
          const sb = live(h('input', { type: 'checkbox', checked: stroked }), () => {
            if (!sb.checked && !sh.fill) { sb.checked = true; toast(tr('Une forme sans contour a besoin d\'un remplissage'), 'err'); return; }
            if (sb.checked) { sh.stroke = sc.value; sh.width = +wr.value; } else { sh.stroke = ''; sh.width = 0; }
            sc.disabled = wr.disabled = !sb.checked; remember(); });
          kids.push(h('div', { class: 'cvrow' }, h('label', null, sb, tr(' Contour '), sc)));
        } else {
          kids.push(h('div', { class: 'cvrow' }, h('label', null, tr('Couleur '), sc)));
        }
        kids.push(h('label', { class: 'cvfield' }, h('span', null, tr('Épaisseur '), wv), wr));
        const ov = h('output', null, Math.round((sh.opacity || 1) * 100) + ' %');
        const op = live(h('input', { type: 'range', min: 5, max: 100, step: 5, value: Math.round((sh.opacity || 1) * 100), 'aria-label': tr('Opacité') }), () => { sh.opacity = +op.value / 100; ov.textContent = op.value + ' %'; remember(); });
        kids.push(h('label', { class: 'cvfield' }, h('span', null, tr('Opacité '), ov), op));
        if (sh.kind === 'rect') {
          const rv = h('output', null, fmtPct(sh.radius || 0));
          const rr = live(h('input', { type: 'range', min: 0, max: 15, step: 0.5, value: sh.radius || 0, 'aria-label': tr('Coins arrondis') }), () => { sh.radius = +rr.value; rv.textContent = fmtPct(sh.radius); remember(); });
          kids.push(h('label', { class: 'cvfield' }, h('span', null, tr('Coins arrondis '), rv), rr));
        }
        if (sh.kind === 'line') {
          kids.push(h('div', { class: 'cvrow' }, h('label', null, live(h('input', { type: 'checkbox', checked: !!sh.arrow }), function () { sh.arrow = this.checked; }), tr(' Pointe de flèche'))));
        }
      }
      kids.push(h('div', { class: 'cvrow' }, h('label', null, h('input', { type: 'checkbox', checked: !!sh.front, onchange: ev => { sh.front = ev.target.checked; rerender(); } }), tr(' Devant les textes'))));
      kids.push(h('div', { class: 'cvrow' },
        h('button', { class: 'btn sm', title: tr('Dessinée par-dessus les autres formes'), onclick: () => { D.shapes.push(...D.shapes.splice(idx, 1)); sels = [{ k: 's', i: D.shapes.length - 1 }]; rerender(); } }, tr('Au-dessus')),
        h('button', { class: 'btn sm', title: tr('Dessinée sous les autres formes'), onclick: () => { D.shapes.unshift(...D.shapes.splice(idx, 1)); sels = [{ k: 's', i: 0 }]; rerender(); } }, tr('En dessous'))));
      kids.push(actions(() => { const c = JSON.parse(JSON.stringify(sh)); moveShape(c, sh, 0.03, 0.03); return c; }, D.shapes, 's'));
      return kids;
    }
    function actions(copy, arr, k) {
      return h('div', { class: 'cvrow' },
        h('button', { class: 'btn sm', onclick: () => { arr.push(copy()); sels = [{ k, i: arr.length - 1 }]; commit(); draw(); syncPanel(); } }, tr('Dupliquer')),
        h('button', { class: 'btn sm danger', onclick: remove }, tr('Supprimer')));
    }
    function onkey(ev) {
      if ([...document.querySelectorAll('.modal')].pop() !== box) return; // une fenêtre par-dessus (choix d'image) : à elle les touches
      if (ev.key === 'Escape') {
        ev.preventDefault(); ev.stopPropagation();
        if (tool !== 'select') { setTool('select'); return; }
        done(null); return;
      }
      if (isTyping(ev.target)) return;
      if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'z' || ev.key === 'Z')) { ev.preventDefault(); ev.stopPropagation(); if (ev.shiftKey) doRedo(); else doUndo(); return; }
      if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'a' || ev.key === 'A')) {
        ev.preventDefault(); sels = [...D.texts.map((_, i) => ({ k: 't', i })), ...D.shapes.map((_, i) => ({ k: 's', i }))]; draw(); syncPanel(); return;
      }
      if (!sels.length) return;
      const step = ev.shiftKey ? 0.02 : 0.004;
      const mv = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
      if (mv) { ev.preventDefault(); sels.forEach(x => shift(x, mv[0], mv[1])); commit(); draw(); }
      else if (ev.key === 'Delete' || ev.key === 'Backspace') { ev.preventDefault(); remove(); }
    }
    function done(v) {
      document.removeEventListener('keydown', onkey, true);
      window.removeEventListener('resize', onResize);
      box.remove();
      if (prev && prev.focus) prev.focus();
      resolve(v);
    }
    document.addEventListener('keydown', onkey, true);
    document.body.append(box);
    stage.dataset.tool = tool;
    syncTools(); draw(); syncPanel(); syncHead();
  });
}

// Aperçu réduit d'une couverture pour les cartes « Couverture » (topo, site), polices chargées à la demande.
function coverThumb(o) {
  const wrap = h('div', { class: 'cvthumb' });
  const paint = l => wrap.replaceChildren(coverView({ ...o, fonts: l, defFont: l ? l.title : '' }));
  paint(null);
  if (o.design && (o.design.texts || []).length) coverFonts().then(paint, () => {});
  return wrap;
}
