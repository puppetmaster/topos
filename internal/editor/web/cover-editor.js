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
  } else if (!(d.texts || []).length && !d.color && o.generated) {
    page.classList.add('generated');
    page.append(...[].concat(o.generated));
  } else {
    page.style.background = d.color || 'var(--accent)';
  }
  (d.texts || []).forEach((t, i) => { const n = coverTextNode(t, o.fonts, o.defFont); n.dataset.i = i; page.append(n); });
  return page;
}

// ----- éditeur -----
// coverEditor(o) : fenêtre de composition. o = { title, image, aspect, design }. Résout la nouvelle composition
// (objet, éventuellement vide) ou null (annulé).
async function coverEditor(o) {
  let list = null;
  try { list = await coverFonts(); } catch (e) { toast('Polices : ' + e.message, 'err'); }
  const defFont = list ? list.title : '';
  const D = JSON.parse(JSON.stringify(o.design || {}));
  D.texts = (D.texts || []).map(coverText);
  if (!D.focus || D.focus.length !== 2) D.focus = [0.5, 0.5];
  let sel = D.texts.length ? 0 : -1;
  let natural = null; // taille de l'image (cadrage)
  return new Promise(resolve => {
    const prev = document.activeElement;
    const stage = h('div', { class: 'cvstage' });
    const panel = h('div', { class: 'cvpanel' });
    const box = h('div', { class: 'modal dlg coved' },
      h('div', { class: 'box', role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title },
        h('div', { class: 'cvhead' }, h('h2', null, o.title), h('span', { class: 'sp' }),
          h('button', { class: 'btn', onclick: () => done(null) }, 'Annuler'),
          h('button', { class: 'btn primary', onclick: () => done(clean()) }, 'Valider')),
        h('div', { class: 'cvbody' }, h('div', { class: 'cvwrap' }, stage), panel)));
    if (o.image) {
      const im = new Image();
      im.onload = () => { natural = [im.naturalWidth, im.naturalHeight]; };
      im.src = o.image;
    }
    function clean() {
      const out = {};
      if (o.image && (Math.abs(D.focus[0] - 0.5) > 0.001 || Math.abs(D.focus[1] - 0.5) > 0.001)) out.focus = D.focus.map(v => Math.round(v * 1e4) / 1e4);
      if (!o.image && D.color) out.color = D.color;
      const texts = D.texts.filter(t => t.text.trim() !== '');
      if (texts.length) out.texts = texts;
      return out;
    }
    function draw() {
      const page = coverView({ design: D, image: o.image, aspect: o.aspect, fonts: list, defFont });
      page.classList.add('edit');
      [...page.querySelectorAll('.cvtext')].forEach(n => {
        const i = +n.dataset.i;
        if (i === sel) {
          n.classList.add('sel');
          n.append(h('span', { class: 'cvgrip', title: 'Largeur du texte', 'aria-hidden': 'true', onpointerdown: ev => startResize(ev, i) }));
        }
        n.addEventListener('pointerdown', ev => startMove(ev, i));
        n.addEventListener('dblclick', () => { const ta = panel.querySelector('textarea'); if (ta) ta.focus(); });
      });
      page.addEventListener('pointerdown', ev => { if (ev.target === page || ev.target.classList.contains('cvimg')) startPan(ev); });
      stage.replaceChildren(page);
    }
    const rect = () => stage.firstChild.getBoundingClientRect();
    const clamp01 = v => Math.min(1, Math.max(0, v));
    function drag(ev, move) {
      ev.preventDefault();
      const r = rect(), x0 = ev.clientX, y0 = ev.clientY;
      const mv = e => move((e.clientX - x0) / r.width, (e.clientY - y0) / r.height, r);
      const up = () => { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); syncPanel(); };
      window.addEventListener('pointermove', mv);
      window.addEventListener('pointerup', up);
    }
    function startMove(ev, i) {
      if (ev.target.classList.contains('cvgrip')) return;
      ev.stopPropagation();
      if (sel !== i) { sel = i; draw(); syncPanel(); }
      const t = D.texts[i], x = t.x, y = t.y;
      drag(ev, (dx, dy) => { t.x = clamp01(x + dx); t.y = clamp01(y + dy); draw(); });
    }
    function startResize(ev, i) {
      ev.stopPropagation();
      const t = D.texts[i], left = t.x - coverAx(t.align) * t.w, w = t.w;
      drag(ev, dx => { t.w = Math.min(1, Math.max(0.05, w + dx)); t.x = clamp01(left + coverAx(t.align) * t.w); draw(); });
    }
    function startPan(ev) {
      if (sel !== -1) { sel = -1; draw(); syncPanel(); }
      if (!o.image || !natural) return;
      const f = D.focus.slice();
      drag(ev, (dx, dy, r) => {
        // débord de l'image (en fractions de la page) sur chaque axe : le cadrage ne bouge que là où l'image dépasse
        const s = Math.max(r.width / natural[0], r.height / natural[1]);
        const ox = natural[0] * s / r.width - 1, oy = natural[1] * s / r.height - 1;
        D.focus = [ox > 0.001 ? clamp01(f[0] - dx / ox) : 0.5, oy > 0.001 ? clamp01(f[1] - dy / oy) : 0.5];
        stage.querySelector('.cvimg').style.objectPosition = `${D.focus[0] * 100}% ${D.focus[1] * 100}%`;
      });
    }
    function add() {
      D.texts.push(coverText({ text: o.defaultText || 'Titre', x: 0.5, y: 0.4, size: 8, bold: true, shadow: !!o.image }));
      sel = D.texts.length - 1; draw(); syncPanel();
      const ta = panel.querySelector('textarea'); if (ta) { ta.focus(); ta.select(); }
    }
    const segBtns = (cur, opts, set) => h('span', { class: 'seg' }, opts.map(([v, label, title]) =>
      h('button', { class: 'btn sm' + (cur === v ? ' on' : ''), 'aria-pressed': String(cur === v), title, onclick: () => set(v) }, label)));
    function syncPanel() {
      const t = D.texts[sel];
      const kids = [h('div', { class: 'cvtools' },
        h('button', { class: 'btn sm primary', onclick: add }, '+ Texte'),
        o.image ? h('span', { class: 'note' }, 'Glissez l\'image pour la cadrer.') : h('label', { class: 'cvrow' }, 'Fond ',
          h('input', { type: 'color', value: D.color || '#1f6fb5', 'aria-label': 'Couleur du fond', oninput: ev => { D.color = ev.target.value; draw(); } }),
          D.color ? h('button', { class: 'btn sm', onclick: () => { D.color = ''; draw(); syncPanel(); } }, 'Couleur du thème') : null))];
      if (!t) {
        kids.push(h('p', { class: 'note' }, D.texts.length ? 'Touchez un texte pour le régler ; glissez-le pour le déplacer, sa poignée pour l\'élargir.'
          : 'Aucun texte : ' + (o.image ? 'l\'image seule fait la couverture (rien n\'y est écrit).' : 'ajoutez un titre avec « + Texte ».')));
        panel.replaceChildren(...kids);
        return;
      }
      const upd = fn => { fn(); draw(); };
      const ta = h('textarea', { rows: 3, maxlength: 300, 'aria-label': 'Texte', oninput: () => upd(() => { t.text = ta.value; }) });
      ta.value = t.text;
      const fonts = list ? list.fonts : [];
      const dl = h('datalist', { id: 'cvfonts' }, fonts.map(f => h('option', { value: f.name }, f.source === 'theme' ? 'thème' : '')));
      const fin = h('input', { type: 'text', list: 'cvfonts', value: t.font || '', placeholder: defFont ? defFont + ' (titres)' : 'police des titres', 'aria-label': 'Police', autocomplete: 'off',
        onchange: () => {
          const v = fin.value.trim();
          const f = fonts.find(x => x.name.toLowerCase() === v.toLowerCase());
          if (v && !f) { toast('Police inconnue : ' + v, 'err'); fin.value = t.font || ''; return; }
          upd(() => { t.font = f ? f.name : ''; });
        } });
      const size = h('input', { type: 'range', min: 1, max: 30, step: 0.5, value: t.size, 'aria-label': 'Taille', oninput: () => upd(() => { t.size = +size.value; sv.textContent = fmtPct(t.size); }) });
      const sv = h('output', null, fmtPct(t.size));
      const width = h('input', { type: 'range', min: 5, max: 100, step: 1, value: Math.round(t.w * 100), 'aria-label': 'Largeur', oninput: () => upd(() => {
        const left = t.x - coverAx(t.align) * t.w; t.w = +width.value / 100; t.x = clamp01(left + coverAx(t.align) * t.w); }) });
      const col = h('input', { type: 'color', value: t.color, 'aria-label': 'Couleur du texte', oninput: () => upd(() => { t.color = col.value; }) });
      const oc = h('input', { type: 'color', value: t.outline || '#222222', disabled: !t.outline, 'aria-label': 'Couleur du contour', oninput: () => upd(() => { t.outline = oc.value; }) });
      const ob = h('input', { type: 'checkbox', checked: !!t.outline, onchange: () => upd(() => { t.outline = ob.checked ? oc.value : ''; oc.disabled = !ob.checked; }) });
      const sh = h('input', { type: 'checkbox', checked: t.shadow, onchange: () => upd(() => { t.shadow = sh.checked; }) });
      const rerender = () => { draw(); syncPanel(); };
      kids.push(
        h('label', { class: 'cvfield' }, 'Texte', ta),
        h('label', { class: 'cvfield' }, 'Police' + (list && list.system ? ' (thème et ordinateur)' : ' (thème)'), fin, dl),
        h('div', { class: 'cvrow' }, segBtns(t.bold, [[true, 'G', 'Gras']], () => { t.bold = !t.bold; rerender(); }),
          segBtns(t.italic, [[true, 'I', 'Italique']], () => { t.italic = !t.italic; rerender(); }),
          segBtns(t.align, [['left', '⇤', 'Aligné à gauche'], ['center', '↔', 'Centré'], ['right', '⇥', 'Aligné à droite']], v => {
            const left = t.x - coverAx(t.align) * t.w; t.align = v; t.x = clamp01(left + coverAx(v) * t.w); rerender(); })),
        h('label', { class: 'cvfield' }, h('span', null, 'Taille ', sv), size),
        h('label', { class: 'cvfield' }, 'Largeur du bloc', width),
        h('div', { class: 'cvrow' }, h('label', null, 'Couleur ', col), h('label', null, ob, ' Contour ', oc), h('label', null, sh, ' Ombre')),
        h('div', { class: 'cvrow' },
          h('button', { class: 'btn sm', onclick: () => { D.texts.push({ ...t, y: clamp01(t.y + 0.06) }); sel = D.texts.length - 1; rerender(); } }, 'Dupliquer'),
          h('button', { class: 'btn sm danger', onclick: () => { D.texts.splice(sel, 1); sel = -1; rerender(); } }, 'Supprimer')));
      panel.replaceChildren(...kids);
    }
    const fmtPct = v => String(v).replace('.', ',') + ' %';
    function onkey(ev) {
      if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); return; }
      if (isTyping(ev.target) || sel < 0) return;
      const t = D.texts[sel];
      const step = ev.shiftKey ? 0.02 : 0.004;
      const mv = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
      if (mv) { ev.preventDefault(); t.x = clamp01(t.x + mv[0]); t.y = clamp01(t.y + mv[1]); draw(); }
      else if (ev.key === 'Delete' || ev.key === 'Backspace') { ev.preventDefault(); D.texts.splice(sel, 1); sel = -1; draw(); syncPanel(); }
    }
    function done(v) {
      document.removeEventListener('keydown', onkey, true);
      box.remove();
      if (prev && prev.focus) prev.focus();
      resolve(v);
    }
    document.addEventListener('keydown', onkey, true);
    document.body.append(box);
    draw(); syncPanel();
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
