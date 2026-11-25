'use strict';
/* Page « Apparence » (/edit/_theme) : couleurs, tailles de texte et polices du thème.
   Chargée après edit.js (h, sv, api, jsonPost, dialog, navBar, toast, topo, previewURL…) ;
   s'inscrit dans PAGES. Lecture : GET /api/theme. Écriture : POST /api/theme (surcharges
   seulement ; null = retirer la surcharge), mtimes en chaînes. Le thème effectif (thème
   embarqué + thème du topo) est affiché ; seul un thème local du topo est écrit.
   Aucun innerHTML : DOM par h()/sv(). Les polices d'aperçu sont chargées par l'API
   FontFace depuis /api/theme/font/… (font-src 'self'), sous des noms internes (tfN). */

// ---------- calculs de couleur (miroir de internal/theme : NormalizeHex, TextOn) ----------
const ThemeColor = (() => {
  const re = /^#[0-9a-f]{6}([0-9a-f]{2})?$/;
  function norm(h) {
    h = String(h).trim().toLowerCase();
    if (h === '') return '';
    h = '#' + h.replace(/^#/, '');
    if (h.length === 4) h = '#' + h[1] + h[1] + h[2] + h[2] + h[3] + h[3];
    if (h.length === 9 && h.endsWith('ff')) h = h.slice(0, 7);
    return h;
  }
  const valid = h => re.test(h);
  // parseHex comme le Go : tout ce qui n'est pas #rrggbb (canal alpha compris) donne du noir
  function rgb(h) {
    h = h.replace(/^#/, '');
    if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
    if (h.length !== 6 || !/^[0-9a-f]{6}$/.test(h)) return [0, 0, 0];
    const v = parseInt(h, 16);
    return [v >> 16 & 255, v >> 8 & 255, v & 255];
  }
  function lum(h) {
    const [r, g, b] = rgb(h).map(c => { c /= 255; return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4); });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  }
  const textOn = bg => lum(bg) > 0.30 ? '#111111' : '#ffffff';
  function contrast(a, b) {
    const la = lum(a), lb = lum(b);
    return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
  }
  // #rrggbb pour <input type=color> (le canal alpha éventuel est ignoré)
  const pick = h => valid(h) ? h.slice(0, 7) : '#000000';
  return { norm, valid, lum, textOn, contrast, pick };
})();

PAGES['topo-theme'] = async function themePage(key) {
  const app = $('#app');
  app.className = '';
  let meta;
  try { meta = await api('/api/theme'); } catch (e) {
    errorPage('Apparence indisponible', 'Impossible de charger le thème de ce topo : ' + e.message, null, { label: 'Topos', href: '/edit' });
    return;
  }

  const MIN_CONTRAST = 4.5;
  const COLOR_KEYS = [
    ['text', 'Texte', 'PDF'],
    ['muted', 'Texte secondaire', 'PDF'],
    ['background', 'Fond', 'PDF'],
    ['accent', 'Accent', 'site et PDF'],
    ['badge', 'Pastille de date (couverture)', 'PDF'],
  ];
  const TEXT_KEYS = [
    ['grade', 'Cotations sur les tracés'],
    ['name', 'Noms le long des tracés'],
    ['badge', 'Pastilles numérotées'],
  ];
  const FONT_KEYS = [['title', 'Police des titres'], ['body', 'Police du texte']];
  const SAMPLE_TEXT = 'Le grimpeur vise la dalle 6a+';

  // ----- état -----
  // F : valeurs effectives en cours d'édition (instantanés JSON = historique et détection
  // des changements). Une valeur égale à celle du thème embarqué n'est pas une surcharge.
  let F, D, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0;
  let undoStack = [], redoStack = [], saving = false;
  const el = {};
  const readOnly = () => meta.mode === 'external';

  function shape(v) {
    const bands = {};
    for (const [k, b] of Object.entries(v.bands)) bands[k] = { bg: b.bg, text: b.explicit_text ? b.text : '' };
    return { colors: { ...v.colors }, bands, text: { ...v.text }, fonts: { ...v.fonts }, belay: { ...v.belay } };
  }
  function adopt(m) {
    meta = m;
    F = shape(m.effective);
    D = shape(m.defaults);
    savedJSON = lastSnap = JSON.stringify(F);
    pendingBefore = null; undoStack = []; redoStack = [];
    topo.topoMTime = m.topo_mtime;
    registerFonts();
  }

  const dirty = () => JSON.stringify(F) !== savedJSON;

  // ----- historique -----
  function commit() {
    clearTimeout(snapTimer);
    const now = JSON.stringify(F);
    if (pendingBefore !== null && pendingBefore !== now) { undoStack.push(pendingBefore); if (undoStack.length > 100) undoStack.shift(); redoStack = []; }
    pendingBefore = null; lastSnap = now;
    refreshUI();
  }
  function changed(now) {
    if (pendingBefore === null) pendingBefore = lastSnap;
    clearTimeout(snapTimer);
    if (now) commit(); else snapTimer = setTimeout(commit, 600);
    sync();
  }
  function restore(snap) {
    F = JSON.parse(snap);
    lastSnap = snap; pendingBefore = null;
    buildBody();
  }
  function undo() { commit(); if (!undoStack.length) return; redoStack.push(JSON.stringify(F)); restore(undoStack.pop()); }
  function redo() { commit(); if (!redoStack.length) return; undoStack.push(JSON.stringify(F)); restore(redoStack.pop()); }

  // ----- polices : noms internes tfN (aucun conflit avec les @font-face de la page) -----
  const alias = {};
  const loadedFaces = new Set();
  function registerFonts() {
    meta.fonts.forEach((f, i) => {
      alias[f.family] = 'tf' + i;
      for (const face of f.faces) {
        const key = face.url;
        if (loadedFaces.has(key) || typeof FontFace === 'undefined') continue;
        loadedFaces.add(key);
        try {
          const ff = new FontFace('tf' + i, 'url(' + face.url + ')', { weight: String(face.weight), style: face.italic ? 'italic' : 'normal' });
          document.fonts.add(ff);
          ff.load().then(() => { if (el.preview) refreshPreview(); }, () => {});
        } catch (e) { /* aperçu avec la police de repli */ }
      }
    });
  }
  const stack = (fam, generic) => (alias[fam] ? alias[fam] + ', ' : '') + '"' + fam.replace(/"/g, '') + '", ' + generic;
  const titleFont = () => stack(F.fonts.title, 'cursive');
  const bodyFont = () => stack(F.fonts.body, 'sans-serif');

  // ----- validation -----
  let errs = {};
  function validate() {
    errs = {};
    for (const [k] of COLOR_KEYS) if (!ThemeColor.valid(ThemeColor.norm(F.colors[k]))) errs['c.' + k] = 'Couleur invalide (#rrggbb).';
    for (const [k, b] of Object.entries(F.bands)) {
      if (!ThemeColor.valid(ThemeColor.norm(b.bg))) errs['b.' + k] = 'Couleur de fond invalide (#rrggbb).';
      else if (b.text !== '' && !ThemeColor.valid(ThemeColor.norm(b.text))) errs['bt.' + k] = 'Couleur de texte invalide (#rrggbb).';
    }
    for (const [k] of TEXT_KEYS) {
      const v = F.text[k];
      if (!(v >= meta.limits.text_min && v <= meta.limits.text_max)) errs['t.' + k] = `Entre ${meta.limits.text_min} et ${meta.limits.text_max}.`;
    }
    for (const [k] of FONT_KEYS) if (!meta.fonts.some(f => f.family === F.fonts[k])) errs['f.' + k] = 'Police indisponible.';
    if (!meta.belays.some(b => b.id === F.belay.default)) errs['r.default'] = 'Type de relais inconnu.';
  }

  // ----- diff : surcharges à envoyer -----
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  function overrides() {
    const S = JSON.parse(savedJSON);
    const o = { colors: {}, bands: {}, text: {}, fonts: {}, belay: {} };
    for (const [k] of COLOR_KEYS) if (F.colors[k] !== S.colors[k]) o.colors[k] = ThemeColor.norm(F.colors[k]) === D.colors[k] ? null : ThemeColor.norm(F.colors[k]);
    for (const k of Object.keys(F.bands)) {
      if (same(F.bands[k], S.bands[k])) continue;
      o.bands[k] = same(F.bands[k], D.bands[k]) ? null : { bg: ThemeColor.norm(F.bands[k].bg), text: ThemeColor.norm(F.bands[k].text) };
    }
    for (const [k] of TEXT_KEYS) if (F.text[k] !== S.text[k]) o.text[k] = F.text[k] === D.text[k] ? null : F.text[k];
    for (const [k] of FONT_KEYS) if (F.fonts[k] !== S.fonts[k]) o.fonts[k] = F.fonts[k] === D.fonts[k] ? null : F.fonts[k];
    if (F.belay.default !== S.belay.default) o.belay.default = F.belay.default === D.belay.default ? null : F.belay.default;
    return o;
  }

  // ----- composants -----
  function card(title, ...kids) { return h('section', { class: 'tcard' }, h('h2', null, title), ...kids); }
  const bandEff = k => {
    const b = F.bands[k];
    const bg = ThemeColor.norm(b.bg), tx = b.text === '' ? ThemeColor.textOn(bg) : ThemeColor.norm(b.text);
    return { bg: ThemeColor.valid(bg) ? bg : '#000000', text: ThemeColor.valid(tx) ? tx : '#ffffff' };
  };
  const syncers = [];   // fonctions de mise à jour des éléments dérivés
  const colorRow = (label, get, set, o) => {
    o = o || {};
    const pick = h('input', { type: 'color', 'aria-label': label, disabled: readOnly() || o.disabled,
      oninput: () => { txt.value = pick.value; set(pick.value); changed(); } });
    const txt = h('input', { type: 'text', class: 'hex', maxlength: 9, spellcheck: false, autocomplete: 'off', 'aria-label': label + ' (hexadécimal)', disabled: readOnly() || o.disabled,
      oninput: () => { const n = ThemeColor.norm(txt.value); if (ThemeColor.valid(n)) pick.value = ThemeColor.pick(n); set(txt.value); changed(); } });
    const upd = () => {
      const v = get();
      pick.value = ThemeColor.pick(ThemeColor.norm(v));
      if (document.activeElement !== txt) txt.value = v;
      txt.classList.toggle('bad', !ThemeColor.valid(ThemeColor.norm(v)));
      pick.disabled = txt.disabled = readOnly() || (o.disabled && o.disabled());
    };
    upd();
    syncers.push(upd);
    return h('span', { class: 'colorrow' }, pick, txt);
  };
  const resetBtn = (label, isDefault, doReset) => {
    const b = h('button', { class: 'btn sm', type: 'button', title: 'Revenir à la valeur du thème par défaut', 'aria-label': 'Réinitialiser ' + label,
      onclick: () => { doReset(); changed(true); buildBody(); } }, 'réinitialiser');
    syncers.push(() => { b.disabled = readOnly() || isDefault(); });
    b.disabled = readOnly() || isDefault();
    return b;
  };

  // pastille de cotation + cotation écrite sur le tracé (Kalam, halo blanc), en SVG
  function gradeSwatch(k, sample) {
    const svg = sv('svg', { class: 'gswatch', viewBox: '0 0 150 38', width: 150, height: 38, role: 'img', 'aria-label': 'Aperçu de la bande ' + k });
    svg.update = () => {
      const b = bandEff(k);
      svg.replaceChildren(
        sv('rect', { x: 2, y: 5, width: 62, height: 28, rx: 6, fill: b.bg }),
        sv('text', { x: 33, y: 24.5, 'text-anchor': 'middle', 'font-size': 15, 'font-weight': 700, 'font-family': bodyFont(), fill: b.text }, sample),
        sv('text', { x: 78, y: 26, 'font-size': 22, 'font-weight': 700, 'font-family': titleFont(), fill: b.bg, stroke: '#fff', 'stroke-width': 4.8, 'stroke-linejoin': 'round', 'paint-order': 'stroke' }, sample));
    };
    svg.update();
    syncers.push(svg.update);
    return svg;
  }

  // Contraste de la bande + correction en un clic : texte noir ou blanc, le plus lisible sur le fond de la bande.
  function contrastInfo(k) {
    const box = h('span', { class: 'contrast' });
    const msg = h('span');
    const fix = h('button', { class: 'btn sm', id: 'fix-' + k, onclick: () => {
      const bg = ThemeColor.norm(bandEff(k).bg);
      F.bands[k].text = betterText(bg);
      changed(true); sync();
    } });
    box.append(msg, fix);
    const upd = () => {
      const b = bandEff(k);
      const c = ThemeColor.contrast(b.bg, b.text);
      const ok = c >= MIN_CONTRAST;
      box.className = 'contrast ' + (ok ? 'ok' : 'warn');
      msg.textContent = (ok ? '✓ ' : '⚠ ') + 'contraste ' + c.toFixed(1).replace('.', ',') + ':1' + (ok ? '' : ' (moins de 4,5:1 : texte difficile à lire)');
      const best = betterText(b.bg);
      fix.hidden = ok || readOnly();
      fix.textContent = 'Utiliser du texte ' + (best === '#ffffff' ? 'blanc' : 'noir');
      fix.title = 'Fixe la couleur du texte de la bande ' + (k === '?' ? '« ? »' : k) + ' à ' + best + ' (contraste ' + ThemeColor.contrast(b.bg, best).toFixed(1).replace('.', ',') + ':1)';
    };
    upd();
    syncers.push(upd);
    return box;
  }
  // noir (#111111) ou blanc : celui qui a le meilleur contraste avec le fond
  function betterText(bg) {
    return ThemeColor.contrast(bg, '#111111') >= ThemeColor.contrast(bg, '#ffffff') ? '#111111' : '#ffffff';
  }

  function bandsCard() {
    const rows = meta.bands.map(({ key, sample }) => {
      const auto = h('input', { type: 'checkbox', disabled: readOnly(), 'aria-label': 'Texte automatique, bande ' + key,
        onchange: () => {
          if (auto.checked) F.bands[key].text = '';
          else F.bands[key].text = ThemeColor.textOn(ThemeColor.norm(F.bands[key].bg));
          changed(true); sync();
        } });
      syncers.push(() => { auto.checked = F.bands[key].text === ''; auto.disabled = readOnly(); });
      auto.checked = F.bands[key].text === '';
      const bgRow = colorRow('Fond, bande ' + key, () => F.bands[key].bg, v => { F.bands[key].bg = v; });
      const txRow = colorRow('Texte, bande ' + key, () => F.bands[key].text === '' ? bandEff(key).text : F.bands[key].text,
        v => { F.bands[key].text = v; }, { disabled: () => F.bands[key].text === '' });
      return h('div', { class: 'bandrow' },
        h('div', { class: 'bandname' }, h('strong', null, key === '?' ? '?' : 'Bande ' + key), h('span', { class: 'note' }, key === '?' ? 'cotation inconnue' : '')),
        h('div', { class: 'bandctl' },
          h('span', { class: 'lbl' }, 'Fond'), bgRow,
          h('span', { class: 'lbl' }, 'Texte'), txRow,
          h('label', { class: 'chk autochk' }, auto, 'auto'),
          resetBtn('la bande ' + key, () => same(F.bands[key], D.bands[key]), () => { F.bands[key] = { ...D.bands[key] }; })),
        gradeSwatch(key, sample),
        contrastInfo(key),
        errSlot('b.' + key), errSlot('bt.' + key));
    });
    return card('Bandes de cotation',
      h('p', { class: 'note' }, 'Fond (bg) : couleur du tracé, de la cotation écrite sur la photo et de la pastille. Texte : couleur des chiffres de la pastille ; « auto » choisit le blanc ou le noir le plus lisible (même calcul que le site et le PDF). La cotation sur la photo est dessinée en Kalam avec un halo blanc, comme sur les tracés.'),
      h('div', { class: 'bandgrid' }, ...rows));
  }

  const errNodes = [];
  function errSlot(key) {
    const node = h('div', { class: 'fielderr', role: 'alert', hidden: true });
    errNodes.push({ key, node });
    return node;
  }

  function colorsCard() {
    return card('Autres couleurs',
      h('p', { class: 'note' }, 'Le texte, le texte secondaire, le fond et la pastille de date servent au PDF ; le site garde sa palette claire/sombre. L\'accent colore le site et le PDF.'),
      ...COLOR_KEYS.map(([k, label, used]) => h('div', { class: 'cfield' },
        h('span', { class: 'lbl' }, label, h('span', { class: 'note used' }, ' (' + used + ')')),
        colorRow(label, () => F.colors[k], v => { F.colors[k] = v; }),
        resetBtn(label, () => ThemeColor.norm(F.colors[k]) === D.colors[k], () => { F.colors[k] = D.colors[k]; }),
        errSlot('c.' + k))));
  }

  function textCard() {
    return card('Tailles du texte',
      h('p', { class: 'note' }, `Facteurs multiplicatifs (1 = taille de base, de ${meta.limits.text_min} à ${meta.limits.text_max}), valeur par défaut du topo. Chaque photo peut les ajuster (text_scale, dans l'éditeur de secteur) et chaque voie le nom écrit sur son tracé (name_size) : les facteurs se multiplient.`),
      ...TEXT_KEYS.map(([k, label]) => {
        const range = h('input', { type: 'range', min: meta.limits.text_min, max: meta.limits.text_max, step: 0.05, 'aria-label': label, disabled: readOnly(),
          oninput: () => { F.text[k] = Math.round(parseFloat(range.value) * 100) / 100; changed(); } });
        const num = h('input', { type: 'text', class: 'num', inputMode: 'decimal', maxlength: 6, 'aria-label': label + ' (valeur)', disabled: readOnly(),
          oninput: () => { const v = parseFloat(num.value.replace(',', '.')); F.text[k] = Number.isNaN(v) ? NaN : v; if (!Number.isNaN(v)) range.value = v; changed(); } });
        const upd = () => {
          if (!Number.isNaN(F.text[k])) range.value = F.text[k];
          if (document.activeElement !== num) num.value = Number.isNaN(F.text[k]) ? '' : String(F.text[k]).replace('.', ',');
          num.classList.toggle('bad', !!errs['t.' + k]);
        };
        upd();
        syncers.push(upd);
        return h('div', { class: 'cfield' },
          h('span', { class: 'lbl' }, label),
          h('span', { class: 'colorrow' }, range, num, h('span', { class: 'note' }, '×')),
          resetBtn(label, () => F.text[k] === D.text[k], () => { F.text[k] = D.text[k]; }),
          errSlot('t.' + k));
      }));
  }

  function fontsCard() {
    return card('Polices',
      h('p', { class: 'note' }, 'Seules les polices disponibles pour le site et pour le PDF sont proposées : celles du thème embarqué et celles du dossier fonts/ du thème du topo (fichiers .ttf ou .otf).'),
      ...FONT_KEYS.map(([k, label]) => {
        const sel = h('select', { 'aria-label': label, disabled: readOnly(), onchange: () => { F.fonts[k] = sel.value; changed(true); } },
          meta.fonts.map(f => h('option', { value: f.family, selected: f.family === F.fonts[k] }, f.family)));
        // police en cours absente de la liste (thème écrit à la main) : conservée, signalée
        if (!meta.fonts.some(f => f.family === F.fonts[k])) sel.prepend(h('option', { value: F.fonts[k], selected: true }, F.fonts[k] + ' (indisponible)'));
        const sample = h('p', { class: 'fontsample' }, SAMPLE_TEXT);
        const upd = () => { sel.value = F.fonts[k]; sample.style.fontFamily = k === 'title' ? titleFont() : bodyFont(); sample.style.fontWeight = k === 'title' ? '700' : '400'; };
        upd();
        syncers.push(upd);
        return h('div', { class: 'cfield fontfield' },
          h('span', { class: 'lbl' }, label), sel,
          resetBtn(label, () => F.fonts[k] === D.fonts[k], () => { F.fonts[k] = D.fonts[k]; }),
          sample, errSlot('f.' + k));
      }));
  }

  // type de relais par défaut : les relais que la voie ne précise pas (line.belays, line.top)
  const BELAY_SPRITE = '/_edit/belays.svg#bel-';
  function belayCard() {
    const sel = h('select', { 'aria-label': 'Type de relais par défaut', disabled: readOnly(), onchange: () => { F.belay.default = sel.value; changed(true); } },
      meta.belays.map(b => h('option', { value: b.id, selected: b.id === F.belay.default }, b.label)));
    const swatches = h('div', { class: 'belayswatches' }, meta.belays.map(b => {
      const svg = sv('svg', { class: 'belayicon', width: 26, height: 26, viewBox: '0 0 26 26', role: 'img', 'aria-label': b.label },
        sv('use', { href: BELAY_SPRITE + b.id, x: 1, y: 1, width: 24, height: 24 }));
      return h('span', { class: 'belayswatch', 'data-belay': b.id }, svg, b.label);
    }));
    const upd = () => {
      sel.value = F.belay.default;
      for (const e of swatches.children) e.classList.toggle('cur', e.dataset.belay === F.belay.default);
    };
    upd();
    syncers.push(upd);
    return card('Relais',
      h('p', { class: 'note' }, 'Type des relais que la voie ne précise pas : tous les relais intermédiaires (belays: [3]) et le relais final (top). Une voie peut le choisir point par point dans l\'éditeur de secteur (B, Maj+B). Les mêmes symboles sont dessinés sur le site et dans le PDF ; une légende liste les types utilisés sur chaque photo.'),
      h('div', { class: 'cfield fontfield' },
        h('span', { class: 'lbl' }, 'Type par défaut'), sel,
        resetBtn('le type de relais', () => F.belay.default === D.belay.default, () => { F.belay.default = D.belay.default; }),
        errSlot('r.default')),
      swatches);
  }

  // ----- aperçu : bande de photo fictive et page d'exemple, avec les valeurs en cours -----
  function refreshPreview() {
    const bands = meta.bands;
    const n = bands.length;
    const W = 1000, H = 440;
    const gs = F.text.grade, ns = F.text.name, bs = F.text.badge;
    const svg = sv('svg', { class: 'strip', viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': 'Aperçu : tracés fictifs, un par bande de cotation' });
    // fausse falaise (valeurs fixes : c'est la photo, pas le thème)
    svg.append(sv('rect', { width: W, height: H, fill: '#8f877a' }),
      sv('polygon', { points: `0,0 ${W},0 ${W},150 640,230 300,120 0,200`, fill: '#a69e90' }),
      sv('polygon', { points: `0,${H} 0,300 260,250 520,330 ${W},260 ${W},${H}`, fill: '#756e62' }),
      sv('polygon', { points: `420,0 560,0 620,${H} 470,${H}`, fill: '#9a9283', opacity: .55 }));
    const defs = sv('defs');
    svg.append(defs);
    bands.forEach(({ key, sample }, i) => {
      const b = bandEff(key);
      const x0 = W * (i + 0.5) / n;
      const sway = i % 2 ? 26 : -26;
      const d = `M ${x0} ${H - 52} C ${x0 + sway} ${H * 0.62} ${x0 - sway} ${H * 0.38} ${x0 + sway / 2} 56`;
      const id = 'ln' + i;
      defs.append(sv('path', { id, d }));
      svg.append(
        sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': 9.5, 'stroke-linecap': 'round', opacity: .95 }),
        sv('path', { d, fill: 'none', stroke: b.bg, 'stroke-width': 5, 'stroke-linecap': 'round' }));
      // nom écrit le long du tracé (même style que la cotation)
      const fs = 17.5 * ns;
      svg.append(sv('text', { 'font-size': fs, 'font-weight': 700, 'font-family': titleFont(), fill: b.bg, stroke: '#fff', 'stroke-width': fs * .22, 'stroke-linejoin': 'round', 'paint-order': 'stroke' },
        sv('textPath', { href: '#' + id, startOffset: '50%', 'text-anchor': 'middle', side: 'left' }, 'Voie ' + (i + 1))));
      // cotation écrite à côté du tracé
      const gfs = 26 * gs;
      svg.append(sv('text', { x: x0 + 14 + (i % 3 === 1 ? 0 : sway * 0.2), y: H * (0.30 + 0.17 * (i % 3)) + 8, 'font-size': gfs, 'font-weight': 700, 'font-family': titleFont(), fill: b.bg, stroke: '#fff', 'stroke-width': gfs * .22, 'stroke-linejoin': 'round', 'paint-order': 'stroke' }, sample));
      // pastille numérotée : fond blanc, bordure de la couleur de la bande
      const bw = 34 * bs;
      svg.append(sv('rect', { x: x0 - bw / 2, y: H - 52 - bw / 2, width: bw, height: bw, rx: bw * .22, fill: '#fff', stroke: b.bg, 'stroke-width': 3 }),
        sv('text', { x: x0, y: H - 52 + 6.5 * bs, 'text-anchor': 'middle', 'font-size': 19 * bs, 'font-weight': 700, 'font-family': titleFont(), fill: '#000' }, String(i + 1)));
    });
    // liste des voies : pastilles de cotation (fond + texte de la bande)
    const pills = h('div', { class: 'pills' }, bands.map(({ key, sample }) => {
      const b = bandEff(key);
      const p = h('span', { class: 'pill' }, sample);
      p.style.backgroundColor = b.bg; p.style.color = b.text; p.style.fontFamily = bodyFont();
      return p;
    }));
    // page d'exemple : couleurs du PDF
    const page = h('div', { class: 'pagesample' },
      h('div', { class: 'pgtitle' }, 'Titre de page'),
      h('p', { class: 'pgbody' }, 'Texte courant du topo : approche, descriptions et noms de voies.'),
      h('p', { class: 'pgmuted' }, 'Texte secondaire : légendes, ouvreurs, crédits photo.'),
      h('div', { class: 'pgrule' }),
      h('span', { class: 'pgdate' }, '2026'));
    const C = k => ThemeColor.valid(ThemeColor.norm(F.colors[k])) ? ThemeColor.norm(F.colors[k]) : '#000000';
    page.style.backgroundColor = C('background'); page.style.color = C('text'); page.style.fontFamily = bodyFont();
    page.firstChild.style.fontFamily = titleFont();
    page.querySelector('.pgmuted').style.color = C('muted');
    page.querySelector('.pgrule').style.backgroundColor = C('accent');
    const dt = page.querySelector('.pgdate');
    dt.style.backgroundColor = C('badge'); dt.style.color = ThemeColor.textOn(C('badge')); dt.style.fontFamily = titleFont();
    el.preview.replaceChildren(svg, pills, page);
  }

  // met à jour tout ce qui dépend de F sans reconstruire les champs en cours de saisie
  function sync() {
    validate();
    for (const f of syncers) f();
    for (const e of errNodes) { const m = errs[e.key] || ''; e.node.textContent = m; e.node.hidden = !m; }
    refreshPreview();
    refreshUI();
  }

  // ----- construction -----
  function modeBanner() {
    const details = (...kids) => h('details', { class: 'techdetails' }, h('summary', null, 'Détails'), h('p', null, ...kids));
    if (meta.mode === 'external') {
      return h('div', { class: 'banner warn' }, h('span', null, h('strong', null, 'Lecture seule. '), meta.reason + '.'),
        details('Pour modifier l\'apparence ici, copiez le thème dans le dossier du topo et déclarez-le dans topo.yaml (theme: …), ou modifiez son theme.yaml à la main.'));
    }
    if (meta.mode === 'embedded') {
      return h('div', { class: 'banner info' }, h('span', null, 'Vous utilisez le thème par défaut. Modifiez les réglages ci-dessous : vos choix sont gardés dans votre topo, le thème par défaut reste intact.'),
        details('À la première modification, ', h('code', null, 'theme/theme.yaml'), ' est créé dans le topo (seules les valeurs modifiées y sont écrites) et ', h('code', null, 'theme: theme'), ' est ajouté à topo.yaml.'));
    }
    return h('div', { class: 'banner info' }, h('span', null, 'Vous personnalisez le thème de ce topo. Un réglage réinitialisé revient à la valeur du thème par défaut.'),
      details('Le fichier ', h('code', null, meta.dir + '/theme.yaml'), ' est modifié sur place (commentaires conservés, ancienne version dans theme.yaml.bak).'));
  }

  function buildBody() {
    syncers.length = 0; errNodes.length = 0;
    el.preview = h('div', { class: 'previewbox' });
    const previewWrap = h('div', { class: 'tcol previewcol' }, h('section', { class: 'tcard' }, h('h2', null, 'Aperçu en direct'),
      h('p', { class: 'note' }, 'Tracés fictifs avec les valeurs en cours (non enregistrées) : tracé, cotation et nom écrits en couleur de bande avec halo, pastille numérotée, pastilles de la liste des voies, page du PDF.'), el.preview));
    el.body.replaceChildren(
      h('div', { class: 'tcol' }, bandsCard(), colorsCard(), textCard(), fontsCard(), belayCard()),
      previewWrap);
    sync();
  }

  function refreshUI() {
    PV.notify();
    const d = dirty();
    const bad = Object.keys(errs).length > 0;
    setStatus(el.status, readOnly() ? 'ro' : saving ? 'saving' : d ? 'dirty' : 'ok');
    el.save.disabled = readOnly() || saving || !d || bad;
    el.save.title = bad ? 'Corrigez les valeurs en erreur' : 'Enregistrer (Ctrl+S)';
    el.undo.disabled = readOnly() || !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = readOnly() || !redoStack.length;
    setTitle(d, 'Apparence', topo.title, 'Topos');
  }
  function setBanner(msg, reload) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg, reload ? h('button', { class: 'btn sm', onclick: () => location.reload() }, 'Recharger la page') : null)] : []));
  }
  function handleErr(e, what) {
    if (e.status === 409) setBanner('Conflit : ' + e.message, true);
    else { setBanner(what + ' : ' + e.message); toast(what + ' : ' + e.message, 'err'); }
  }

  async function save() {
    commit();
    if (readOnly() || saving || !dirty() || Object.keys(errs).length) return;
    const body = { mode: meta.mode, topo_mtime: meta.topo_mtime, theme_mtime: meta.theme_mtime, overrides: overrides() };
    saving = true; refreshUI();
    try {
      const m = await jsonPost('/api/theme', body);
      saving = false;
      adopt(m);
      setBanner('');
      el.banner2.replaceChildren(modeBanner());
      buildBody();
      toast('Apparence enregistrée');
      checkBuild();
    } catch (e) { saving = false; handleErr(e, 'Enregistrement impossible'); refreshUI(); }
  }
  // Le site se reconstruit tout seul après l'écriture : on signale un échec.
  async function checkBuild() {
    await new Promise(r => setTimeout(r, 1800));
    try { const t = await api('/api/topo'); if (t.buildError) setBanner('Erreur de construction : ' + t.buildError); } catch (e) { /* ignoré */ }
  }

  // ----- navigation et clavier -----
  function guard(href) {
    commit();
    if (!dirty()) return true;
    dialog({ title: 'Quitter sans enregistrer ?', confirm: 'Quitter', danger: true,
      body: [h('p', null, 'Des modifications de l\'apparence ne sont pas enregistrées ; elles seraient perdues.')] }).then(r => { if (r) { dropGuard(); location.href = href; } });
    return false;
  }
  const onBeforeUnload = ev => { if (dirty()) { ev.preventDefault(); ev.returnValue = ''; } };
  const dropGuard = () => window.removeEventListener('beforeunload', onBeforeUnload);
  window.addEventListener('beforeunload', onBeforeUnload);
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); save(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); if (ev.shiftKey) redo(); else undo(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'y') { ev.preventDefault(); redo(); }
  });

  // ----- page -----
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.save = saveBtn(save);
  el.banner = h('div');
  el.banner2 = h('div');
  el.body = h('div', { class: 'topobody themebody' });
  adopt(meta);
  el.banner2.append(modeBanner());
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', guard, status: el.status, undo: el.undo, redo: el.redo, save: el.save,
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: 'Apparence' }], tabs: topoTabs(key, 'theme'), tabsLabel: 'Sections du topo',
      pv: PV.attach({ scope: () => 'sample', draft: () => (Object.keys(errs).length ? null : { theme: overrides() }) }) }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      el.banner2,
      topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
      el.body))));
  buildBody();
  setTitle(false, 'Apparence', topo.title, 'Topos');
  window.__topoTheme = { F: () => F, ThemeColor, overrides, save, undo, redo, dirty, meta: () => meta };  // pour les tests automatisés
};
