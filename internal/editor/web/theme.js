'use strict';
/* Page « Apparence » (/edit/_theme) : couleurs, tailles de texte et polices du thème.
   Chargée après common.js (h, sv, api, jsonPost, dialog, navBar, toast, topo, previewURL…) ;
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
  topoMTimeSink = d => { if (meta) meta.topo_mtime = d; }; // voir common.js
  try { meta = await api('/api/theme'); } catch (e) {
    errorPage('Apparence indisponible', 'Impossible de charger le thème de ce topo : ' + e.message, null, { label: 'Topos', href: '/edit' });
    return;
  }

  const MIN_CONTRAST = 4.5;
  const COLOR_KEYS = [
    ['text', 'Texte', 'PDF'],
    ['muted', 'Texte discret', 'PDF'],
    ['background', 'Fond', 'PDF'],
    ['accent', 'Couleur d\'accent', 'page web et PDF'],
    ['badge', 'Pastille de date (couverture)', 'PDF'],
  ];
  const TEXT_KEYS = [
    ['grade', 'Cotations sur les tracés'],
    ['name', 'Noms le long des tracés'],
    ['badge', 'Pastilles numérotées'],
  ];
  const FONT_KEYS = [['title', 'Police des titres'], ['body', 'Police du texte']];
  // allure du PDF (theme.yaml, section pdf) ; format et orientation : page Topo
  // portrait : liste écrite « cover,stats » dans F (comparable par valeur), envoyée en tableau
  const PDF_KEYS = ['scale', 'margin', 'corners', 'illustration_corners', 'titles', 'footer', 'portrait'];
  const PDF_PORTRAITS = { cover: 'Couverture', intro: 'Présentation et crédits', site: 'Ouverture des sites', pages: 'Pages des sites (histoire…)', stats: 'Table des secteurs', index: 'Index des voies' };
  const PDF_TITLES = { rule: 'Filets de part et d\'autre', plain: 'Texte seul', band: 'Bandeau de couleur' };
  const PDF_FOOTERS = { pages: 'Numéro et total (6 / 37)', number: 'Numéro seul (6)', none: 'Aucun' };
  const SAMPLE_TEXT = 'Le grimpeur vise la dalle 6a+';

  // ----- état -----
  // F : valeurs effectives en cours d'édition (instantanés JSON = historique et détection
  // des changements). Une valeur égale à celle du thème embarqué n'est pas une surcharge.
  let F, D, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0, sending = false, seq = 0;
  let undoStack = [], redoStack = [];
  const el = {};
  const readOnly = () => meta.mode === 'external';

  function shape(v) {
    const bands = {};
    for (const [k, b] of Object.entries(v.bands)) bands[k] = { bg: b.bg, text: b.explicit_text ? b.text : '' };
    return { colors: { ...v.colors }, bands, text: { ...v.text }, fonts: { ...v.fonts }, belay: { ...v.belay }, pitches: { ...v.pitches }, pdf: { ...v.pdf, portrait: (v.pdf.portrait || []).join(',') }, base: meta.base || 'default' };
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
    for (const [k] of COLOR_KEYS) if (!ThemeColor.valid(ThemeColor.norm(F.colors[k]))) errs['c.' + k] = 'Couleur invalide : écrivez-la comme #1f6fb5.';
    for (const [k, b] of Object.entries(F.bands)) {
      if (!ThemeColor.valid(ThemeColor.norm(b.bg))) errs['b.' + k] = 'Couleur invalide : écrivez-la comme #1f6fb5.';
      else if (b.text !== '' && !ThemeColor.valid(ThemeColor.norm(b.text))) errs['bt.' + k] = 'Couleur des chiffres invalide : écrivez-la comme #ffffff.';
    }
    for (const [k] of TEXT_KEYS) {
      const v = F.text[k];
      if (!(v >= meta.limits.text_min && v <= meta.limits.text_max)) errs['t.' + k] = `Entre ${meta.limits.text_min} et ${meta.limits.text_max}.`;
    }
    for (const [k] of FONT_KEYS) if (!meta.fonts.some(f => f.family === F.fonts[k])) errs['f.' + k] = 'Police indisponible.';
    if (!meta.belays.some(b => b.id === F.belay.default)) errs['r.default'] = 'Type de relais inconnu.';
  }

  const FF = () => F;
  // ----- diff : surcharges à envoyer -----
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  function overrides(f) {
    const F = f || FF();
    const S = JSON.parse(savedJSON);
    const o = { colors: {}, bands: {}, text: {}, fonts: {}, belay: {}, pitches: {}, pdf: {} };
    for (const [k] of COLOR_KEYS) if (F.colors[k] !== S.colors[k]) o.colors[k] = ThemeColor.norm(F.colors[k]) === D.colors[k] ? null : ThemeColor.norm(F.colors[k]);
    for (const k of Object.keys(F.bands)) {
      if (same(F.bands[k], S.bands[k])) continue;
      o.bands[k] = same(F.bands[k], D.bands[k]) ? null : { bg: ThemeColor.norm(F.bands[k].bg), text: ThemeColor.norm(F.bands[k].text) };
    }
    for (const [k] of TEXT_KEYS) if (F.text[k] !== S.text[k]) o.text[k] = F.text[k] === D.text[k] ? null : F.text[k];
    for (const [k] of FONT_KEYS) if (F.fonts[k] !== S.fonts[k]) o.fonts[k] = F.fonts[k] === D.fonts[k] ? null : F.fonts[k];
    if (F.belay.default !== S.belay.default) o.belay.default = F.belay.default === D.belay.default ? null : F.belay.default;
    if (F.pitches.labels !== S.pitches.labels) o.pitches.labels = F.pitches.labels === D.pitches.labels ? null : F.pitches.labels;
    for (const k of PDF_KEYS) if (F.pdf[k] !== S.pdf[k]) o.pdf[k] = F.pdf[k] === D.pdf[k] ? null : F.pdf[k];
    if (typeof o.pdf.portrait === 'string') o.pdf.portrait = o.pdf.portrait.split(',').filter(Boolean);
    if (F.base !== S.base) o.base = F.base === 'default' ? '' : F.base;
    return o;
  }

  // ----- palettes prêtes à l'emploi -----
  // Une palette donne la couleur de fond de chaque niveau (8 niveaux + « ? ») ; la couleur des chiffres est
  // toujours le noir ou le blanc le plus lisible (contraste vérifié : 4,5:1 au moins, 7:1 pour « Contrasté »).
  // « Classique » = les couleurs d'origine du thème par défaut (D). Les autres suivent la position des niveaux.
  const PALETTES = [
    { id: 'classique', name: 'Classique', desc: 'Les couleurs d\'origine.', min: 4.5 },
    { id: 'contraste', name: 'Contrasté', desc: 'Très lisible, même en plein soleil.', min: 7,
      cols: ['#c6f26f', '#ffe14d', '#ffa21a', '#005f00', '#0033cc', '#a81d00', '#5c0000', '#4b004b', '#d0d0d0'] },
    { id: 'dalton', name: 'Daltonisme', desc: 'Se distinguent aussi sans voir le rouge et le vert.', min: 4.5,
      cols: ['#56b4e9', '#009e73', '#f0e442', '#e69f00', '#d55e00', '#cc79a7', '#0072b2', '#000000', '#cccccc'] },
    { id: 'doux', name: 'Doux', desc: 'Pastel, discret sur la photo.', min: 4.5,
      cols: ['#d3f0c4', '#e6d4f5', '#fbeab0', '#b6e0c8', '#b3d0f2', '#fbc9a6', '#e8b4b4', '#c9b2d9', '#dddddd'] },
    { id: 'degrade', name: 'Dégradé', desc: 'Du clair au foncé : plus c\'est dur, plus c\'est sombre.', min: 4.5,
      cols: ['#dcecfb', '#b9d8f5', '#8fc0ee', '#62a3e0', '#3a82c8', '#1f62a8', '#134a85', '#0b3263', '#cccccc'] },
  ];
  // niveaux d'une palette pour les bandes de CE topo (le système de cotation peut en avoir plus ou moins de 8)
  function paletteBands(p) {
    if (!p.cols) return JSON.parse(JSON.stringify(D.bands));
    const keys = meta.bands.map(b => b.key).filter(k => k !== '?');
    const n = keys.length, out = {};
    keys.forEach((k, i) => {
      const c = p.cols[n <= 1 ? 0 : Math.round(i * 7 / (n - 1))];
      out[k] = { bg: c, text: betterText(c) };
    });
    if (meta.bands.some(b => b.key === '?')) out['?'] = { bg: p.cols[8], text: betterText(p.cols[8]) };
    return out;
  }
  // palette dont les niveaux sont ceux en cours (fond ET chiffres) ; 'custom' : réglages personnels
  function currentPalette() {
    const eff = k => { const b = bandEff(k); return b.bg + '/' + b.text; };
    for (const p of PALETTES) {
      const pb = paletteBands(p);
      if (Object.keys(F.bands).every(k => {
        const q = pb[k]; if (!q) return false;
        const bg = ThemeColor.norm(q.bg), tx = q.text === '' ? ThemeColor.textOn(bg) : ThemeColor.norm(q.text);
        return eff(k) === bg + '/' + tx;
      })) return p.id;
    }
    return 'custom';
  }
  // contraste le plus faible d'une palette (chaque niveau avec ses chiffres)
  function paletteWorst(p) {
    return Math.min(...Object.values(paletteBands(p)).map(b => ThemeColor.contrast(ThemeColor.norm(b.bg), b.text === '' ? ThemeColor.textOn(ThemeColor.norm(b.bg)) : ThemeColor.norm(b.text))));
  }
  async function applyPalette(id) {
    const p = PALETTES.find(x => x.id === id);
    if (!p || readOnly() || currentPalette() === id) return;
    if (currentPalette() === 'custom' && !await dialog({ title: 'Remplacer vos couleurs ?', confirm: 'Remplacer', body: [
      h('p', null, 'Vos couleurs personnelles seront remplacées par la palette « ' + p.name + ' ». Le bouton Annuler (Ctrl+Z) les rétablit.')] })) return;
    commit();
    F.bands = paletteBands(p);
    changed(true); buildBody();
  }

  /** @type {[string, number][]} */
  const SIZES = [['Petit', 0.85], ['Normal', 1], ['Grand', 1.25]];
  const sizeNow = () => {
    const v = F.text;
    for (const [n, f] of SIZES) if ([v.grade, v.name, v.badge].every(x => Math.abs(x - f) < 0.001)) return n;
    return 'custom';
  };
  const FONT_CHOICES = [
    { id: 'main', name: 'Manuscrite', desc: 'Titres à la main, texte net (par défaut).', title: () => D.fonts.title, body: () => D.fonts.body },
    { id: 'plain', name: 'Sobre', desc: 'Une seule police, sans fantaisie.', title: () => D.fonts.body, body: () => D.fonts.body },
  ];
  const fontNow = () => {
    for (const c of FONT_CHOICES) if (F.fonts.title === c.title() && F.fonts.body === c.body()) return c.id;
    return 'custom';
  };
  const fontOK = c => meta.fonts.some(f => f.family === c.title()) && meta.fonts.some(f => f.family === c.body());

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
    // visible seulement à côté d'un réglage modifié (la place reste réservée : les lignes ne bougent pas)
    const b = h('button', { class: 'btn sm resetbtn', type: 'button', title: 'Revenir à la valeur du thème par défaut', 'aria-label': 'Réinitialiser ' + label,
      onclick: () => { doReset(); changed(true); buildBody(); } }, 'réinitialiser');
    const sync = () => { const d = isDefault(); b.disabled = readOnly() || d; b.classList.toggle('isdefault', d); };
    syncers.push(sync);
    sync();
    return b;
  };

  // pastille de cotation + cotation écrite sur le tracé (Kalam, halo blanc), en SVG
  function gradeSwatch(k, sample) {
    const svg = sv('svg', { class: 'gswatch', viewBox: '0 0 150 38', width: 150, height: 38, role: 'img', 'aria-label': 'Aperçu du niveau ' + k });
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
      msg.textContent = (ok ? '✓ ' : '⚠ ') + 'contraste ' + c.toFixed(1).replace('.', ',') + ':1' + (ok ? '' : ' (trop faible : difficile à lire)');
      const best = betterText(b.bg);
      fix.hidden = ok || readOnly();
      fix.textContent = 'Utiliser des chiffres ' + (best === '#ffffff' ? 'blanc' : 'noir');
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
      const auto = h('input', { type: 'checkbox', disabled: readOnly(), 'aria-label': 'Chiffres automatiques, niveau ' + key,
        onchange: () => {
          if (auto.checked) F.bands[key].text = '';
          else F.bands[key].text = ThemeColor.textOn(ThemeColor.norm(F.bands[key].bg));
          changed(true); sync();
        } });
      syncers.push(() => { auto.checked = F.bands[key].text === ''; auto.disabled = readOnly(); });
      auto.checked = F.bands[key].text === '';
      const bgRow = colorRow('Couleur, niveau ' + key, () => F.bands[key].bg, v => { F.bands[key].bg = v; });
      const txRow = colorRow('Chiffres, niveau ' + key, () => F.bands[key].text === '' ? bandEff(key).text : F.bands[key].text,
        v => { F.bands[key].text = v; }, { disabled: () => F.bands[key].text === '' });
      return h('div', { class: 'bandrow' },
        h('div', { class: 'bandname' }, h('strong', null, key === '?' ? '?' : 'Niveau ' + key), h('span', { class: 'note' }, key === '?' ? 'cotation inconnue' : '')),
        h('div', { class: 'bandctl' },
          h('span', { class: 'lbl' }, 'Couleur'), bgRow,
          h('span', { class: 'lbl' }, 'Chiffres'), txRow,
          h('label', { class: 'chk autochk' }, auto, 'automatique'),
          resetBtn('le niveau ' + key, () => same(F.bands[key], D.bands[key]), () => { F.bands[key] = { ...D.bands[key] }; })),
        gradeSwatch(key, sample),
        contrastInfo(key),
        errSlot('b.' + key), errSlot('bt.' + key));
    });
    return card('Couleur de chaque niveau',
      h('p', { class: 'note' }, 'La couleur sert au tracé, à la cotation écrite sur la photo et à la pastille ; « automatique » choisit des chiffres noirs ou blancs, selon le plus lisible. Un message prévient quand le texte est difficile à lire.'),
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
      h('p', { class: 'note' }, 'Texte, fond et pastille de date servent au PDF ; la page web garde ses teintes claires et sombres. L\'accent colore la page web et le PDF.'),
      ...COLOR_KEYS.map(([k, label, used]) => h('div', { class: 'cfield' },
        h('span', { class: 'lbl' }, label, h('span', { class: 'note used' }, ' (' + used + ')')),
        colorRow(label, () => F.colors[k], v => { F.colors[k] = v; }),
        resetBtn(label, () => ThemeColor.norm(F.colors[k]) === D.colors[k], () => { F.colors[k] = D.colors[k]; }),
        errSlot('c.' + k))));
  }

  function textCard() {
    return card('Tailles du texte (une par une)',
      h('p', { class: 'note' }, `Facteurs de taille (1 = taille normale, de ${meta.limits.text_min} à ${meta.limits.text_max}). Chaque photo et chaque voie peut encore ajuster le sien : les facteurs se multiplient.`),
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
    return card('Polices (une par une)',
      h('p', { class: 'note' }, 'Les polices proposées sont celles que la page web et le PDF savent afficher.'),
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
    return card('Type de relais',
      h('p', { class: 'note' }, 'Utilisé pour les relais dont la voie ne précise pas le type (chaque voie peut choisir le sien dans l\'éditeur). Les mêmes symboles sont dessinés sur la page web et dans le PDF.'),
      h('div', { class: 'cfield fontfield' },
        h('span', { class: 'lbl' }, 'Type par défaut'), sel,
        resetBtn('le type de relais', () => F.belay.default === D.belay.default, () => { F.belay.default = D.belay.default; }),
        errSlot('r.default')),
      swatches);
  }

  // grandes voies : étiquettes « L1 », « L2 »… au milieu de chaque longueur, sur la photo (thème : pitches.labels)
  function pitchesCard() {
    const box = h('input', { type: 'checkbox', id: 'pitch-labels', disabled: readOnly(), 'aria-describedby': 'pitch-labels-note',
      onchange: () => { F.pitches.labels = box.checked; changed(true); } });
    const upd = () => { box.checked = F.pitches.labels; box.disabled = readOnly(); };
    upd();
    syncers.push(upd);
    return card('Grandes voies',
      h('label', { class: 'chk' }, box, 'Étiquettes L1, L2… sur les tracés des grandes voies'),
      h('p', { class: 'note', id: 'pitch-labels-note' }, 'Désactivées, les étiquettes disparaissent de la page web et du PDF ; le tableau des longueurs reste.'),
      h('div', { class: 'cfield' }, resetBtn('les étiquettes des longueurs', () => F.pitches.labels === D.pitches.labels, () => { F.pitches.labels = D.pitches.labels; })));
  }

  // ----- style du PDF : variante de départ (base) et allure -----
  // Changer de style enregistre aussitôt puis relit le thème : les valeurs « d'origine » (D) deviennent
  // celles du nouveau style ; vos réglages personnels restent appliqués par-dessus.
  async function chooseBase(name) {
    if (readOnly() || F.base === name) return;
    commit(); F.base = name; changed(true);
    if (!await AS.flush()) { toast('Pas enregistré : ' + (AS.reason() || 'voir le bandeau'), 'warn'); return; }
    try {
      const m = await api('/api/theme');
      adopt(m); savedKey = JSON.stringify(F);
      el.banner2.replaceChildren(modeBanner()); buildBody();
    } catch (e) { toast('Relecture du thème impossible : ' + e.message, 'err'); }
  }
  function styleCard() {
    const btns = meta.variants.map(v => choiceBtn([h('strong', null, v.label || v.name), h('span', { class: 'note' }, v.description || '')],
      { id: 'base-' + v.name, cls: 'basechoice', on: () => F.base === v.name, onclick: () => chooseBase(v.name) }));
    return card('Style du PDF', h('div', { class: 'choices bases' }, ...btns),
      h('p', { class: 'note' }, 'Point de départ de l\'apparence : vos réglages personnels restent appliqués par-dessus. Le format du papier (A4, A5) et l\'orientation se choisissent dans la page Topo.'));
  }
  function pdfCard() {
    const L = meta.pdf_limits;
    const pct = v => Math.round(v * 100) + ' %', mm = v => String(v).replace('.', ',') + ' mm';
    const range = (k, label, step, fmt) => {
      const out = h('output', { class: 'pdfv' });
      const inp = h('input', { type: 'range', id: 'pdf-' + k, min: L[k][0], max: L[k][1], step, disabled: readOnly(), 'aria-label': label,
        oninput: () => { F.pdf[k] = +inp.value; out.textContent = fmt(F.pdf[k]); changed(); } });
      syncers.push(() => { inp.value = F.pdf[k]; out.textContent = fmt(F.pdf[k]); inp.disabled = readOnly(); });
      return h('div', { class: 'cfield pdffield' }, h('span', { class: 'lbl' }, label), inp, out,
        resetBtn(label.toLowerCase(), () => F.pdf[k] === D.pdf[k], () => { F.pdf[k] = D.pdf[k]; }));
    };
    const select = (k, label, names) => {
      const sel = h('select', { id: 'pdf-' + k, disabled: readOnly(), 'aria-label': label, onchange: () => { F.pdf[k] = sel.value; changed(true); } },
        ...L[k].map(v => h('option', { value: v }, names[v] || v)));
      syncers.push(() => { sel.value = F.pdf[k]; sel.disabled = readOnly(); });
      return h('div', { class: 'cfield pdffield' }, h('span', { class: 'lbl' }, label), sel,
        resetBtn(label.toLowerCase(), () => F.pdf[k] === D.pdf[k], () => { F.pdf[k] = D.pdf[k]; }));
    };
    return card('Mise en page du PDF',
      range('scale', 'Taille des textes', 0.01, pct),
      range('margin', 'Marges', 1, mm),
      range('corners', 'Coins des photos', 0.5, v => v ? mm(v) : 'carrés'),
      range('illustration_corners', 'Coins des illustrations', 0.5, v => v ? mm(v) : 'carrés'),
      h('p', { class: 'pdfrow' }, h('button', { type: 'button', class: 'btn sm', id: 'pdf-ill-like-photos', disabled: readOnly(),
        title: 'Donner aux illustrations le même arrondi que les photos',
        onclick: () => { F.pdf.illustration_corners = F.pdf.corners; changed(true); } }, 'Comme les photos')),
      select('titles', 'Titres', PDF_TITLES),
      select('footer', 'Pied de page', PDF_FOOTERS),
      portraitField(),
      h('p', { class: 'note' }, 'La taille des textes agrandit ou resserre aussi les espacements : plus petite, plus de voies tiennent sur une page.'));
  }

  // Rotation automatique des pages (pdf.portrait) : dans un PDF paysage, toutes les pages sauf les secteurs passent en
  // portrait (liste complète) ; décochée, tout reste en paysage (liste vide). Une liste partielle (écrite à la main) est
  // dite telle quelle ; cocher la case la complète.
  function portraitField() {
    const L = meta.pdf_limits.portrait || [];
    const cur = () => (F.pdf.portrait || '').split(',').filter(Boolean);
    const cb = h('input', { type: 'checkbox', id: 'pdf-portrait', disabled: readOnly(), onchange: () => {
      F.pdf.portrait = cb.checked ? L.join(',') : ''; changed(true);
    } });
    const part = h('span', { class: 'note pdfportrait-part' });
    syncers.push(() => {
      const c = cur();
      cb.checked = c.length > 0; cb.indeterminate = c.length > 0 && c.length < L.length; cb.disabled = readOnly();
      part.textContent = cb.indeterminate ? ' (en partie : ' + c.map(k => (PDF_PORTRAITS[k] || k).toLowerCase()).join(', ') + ')' : '';
    });
    const land = meta.orientation !== 'portrait';
    return h('div', { class: 'cfield pdffield pdfportrait' },
      h('label', { class: 'chk' }, cb, ' Rotation automatique des pages', part),
      resetBtn('rotation automatique des pages', () => F.pdf.portrait === D.pdf.portrait, () => { F.pdf.portrait = D.pdf.portrait; }),
      h('p', { class: 'note' }, (land ? '' : 'Sans effet ici : le PDF de ce topo est en portrait, toutes ses pages aussi. ') +
        'PDF en paysage : les secteurs restent en paysage, toutes les autres pages (couverture, présentation, sites, histoire, index) passent en portrait ; l\'imprimante tourne la feuille. Décochée : tout en paysage.'));
  }

  // ----- réglages simples : palette, taille du texte, police, relais -----
  function choiceBtn(content, o) {
    const b = h('button', { type: 'button', class: 'choice' + (o.cls ? ' ' + o.cls : ''), 'aria-pressed': 'false', id: o.id, title: o.title, disabled: o.disabled, onclick: o.onclick }, ...content);
    syncers.push(() => { b.setAttribute('aria-pressed', String(o.on())); b.disabled = readOnly() || (o.disabled && true); });
    return b;
  }
  function paletteCard() {
    const buttons = PALETTES.map(p => {
      const pb = paletteBands(p);
      const sw = h('span', { class: 'palsw' }, meta.bands.map(({ key, sample }) => {
        const q = pb[key] || { bg: '#cccccc', text: '#111111' };
        const s = h('span', { class: 'pill' }, key === '?' ? '?' : sample.replace(/[a-c][+]?$/, ''));
        s.style.backgroundColor = q.bg; s.style.color = q.text === '' ? ThemeColor.textOn(ThemeColor.norm(q.bg)) : q.text;
        return s;
      }));
      return choiceBtn([h('strong', null, p.name), h('span', { class: 'note' }, p.desc), sw], { id: 'pal-' + p.id, cls: 'palchoice', on: () => currentPalette() === p.id, onclick: () => applyPalette(p.id) });
    });
    const custom = h('p', { class: 'note customnote', id: 'pal-custom', hidden: true }, h('strong', null, 'Personnalisée. '), 'Vos propres couleurs sont gardées ; choisir une palette les remplace (vous pourrez annuler).');
    syncers.push(() => { custom.hidden = currentPalette() !== 'custom'; });
    return card('Couleurs des niveaux', h('div', { class: 'choices pal' }, ...buttons), custom);
  }
  function sizeCard() {
    const btns = SIZES.map(([n, f]) => choiceBtn([n], { id: 'size-' + n.toLowerCase(), cls: 'sizechoice', on: () => sizeNow() === n,
      onclick: () => { commit(); F.text.grade = F.text.name = F.text.badge = f; changed(true); sync(); } }));
    const note = h('p', { class: 'note', hidden: true }, 'Tailles personnalisées (voir « Réglages détaillés »).');
    syncers.push(() => { note.hidden = sizeNow() !== 'custom'; });
    return card('Taille du texte sur les photos', h('div', { class: 'choices size', role: 'group', 'aria-label': 'Taille du texte' }, ...btns), note);
  }
  function fontChoiceCard() {
    const btns = FONT_CHOICES.map(c => {
      const sample = h('span', { class: 'fontsample' }, SAMPLE_TEXT);
      const upd = () => { sample.style.fontFamily = stack(c.title(), 'cursive'); sample.style.fontWeight = '700'; };
      upd(); syncers.push(upd);
      return choiceBtn([h('strong', null, c.name), h('span', { class: 'note' }, c.desc), sample], { id: 'font-' + c.id, cls: 'fontchoice', disabled: !fontOK(c), on: () => fontNow() === c.id,
        onclick: () => { commit(); F.fonts.title = c.title(); F.fonts.body = c.body(); changed(true); sync(); } });
    });
    const note = h('p', { class: 'note', hidden: true }, 'Polices personnalisées (voir « Réglages détaillés »).');
    syncers.push(() => { note.hidden = fontNow() !== 'custom'; });
    return card('Écriture', h('div', { class: 'choices fonts' }, ...btns), note);
  }

  // ----- aperçu réel : une page du PDF rendue par Typst avec les réglages en cours -----
  let pvTimer = 0, pvCtrl = null, pvSeq = 0, pvKey = '';
  function realPreview(force) {
    if (!el.real) return;
    clearTimeout(pvTimer);
    pvTimer = setTimeout(async () => {
      if (Object.keys(errs).length) return;
      const body = JSON.stringify({ scope: 'sample', ppi: 130, theme: overrides() });
      if (!force && body === pvKey) return;
      pvKey = body;
      if (pvCtrl) pvCtrl.abort();
      const my = ++pvSeq; pvCtrl = new AbortController();
      el.realBusy.hidden = false;
      try {
        const res = await api('/api/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body, signal: pvCtrl.signal });
        const im = h('img', { alt: 'Aperçu d\'une page du PDF avec ces réglages', draggable: false });
        await new Promise((ok, ko) => { im.onload = ok; im.onerror = () => ko(new Error('image illisible')); im.src = res.pages[0]; });
        if (my !== pvSeq) return;
        el.realBox.replaceChildren(im); el.realErr.hidden = true;
      } catch (e) {
        if (my !== pvSeq || e.name === 'AbortError') return;
        pvKey = '';
        if (e.status === 409) return;
        el.realErr.textContent = 'Aperçu de la page indisponible pour l\'instant (' + e.message + '). Les tracés ci-dessus restent exacts.'; el.realErr.hidden = false;
      } finally { if (my === pvSeq) el.realBusy.hidden = true; }
    }, 700);
  }

  // ----- aperçu : bande de photo fictive et page d'exemple, avec les valeurs en cours -----
  function refreshPreview() {
    const bands = meta.bands;
    const n = bands.length;
    const W = 1000, H = 440;
    const gs = F.text.grade, ns = F.text.name, bs = F.text.badge;
    const svg = sv('svg', { class: 'strip', viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': 'Aperçu : tracés fictifs, un par niveau' });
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
    if (meta.mode === 'external') {
      return h('div', { class: 'banner warn' }, h('span', null, h('strong', null, 'Lecture seule. '), meta.reason + '.'),
        infoTip('Pour modifier l\'apparence ici, copiez le thème dans le dossier du topo et déclarez-le dans topo.yaml (theme: …), ou modifiez son theme.yaml à la main.', 'Comment modifier ce thème'));
    }
    const tech = meta.mode === 'embedded'
      ? 'À la première modification, theme/theme.yaml est créé dans le topo (seules les valeurs modifiées y sont écrites) et « theme: theme » est ajouté à topo.yaml. Le thème d\'origine reste intact.'
      : 'Le fichier ' + meta.dir + '/theme.yaml est modifié sur place (commentaires conservés, ancienne version dans theme.yaml.bak). Seules les valeurs différentes du thème d\'origine y sont écrites.';
    return h('p', { class: 'note themenote' }, 'Vos choix s\'enregistrent tout seuls, pour ce topo.', infoTip(tech));
  }

  function buildBody() {
    syncers.length = 0; errNodes.length = 0;
    el.preview = h('div', { class: 'previewbox' });
    el.realBox = h('div', { class: 'realbox' }, h('p', { class: 'note' }, 'Préparation de l\'aperçu…'));
    el.realBusy = h('span', { class: 'pvspinline', role: 'status', hidden: true }, 'mise à jour…');
    el.realErr = h('p', { class: 'note warn', role: 'alert', hidden: true });
    el.real = true;
    const previewWrap = h('div', { class: 'tcol previewcol' },
      h('section', { class: 'tcard' }, h('h2', null, 'Aperçu ', el.realBusy), el.realBox, el.realErr,
        h('p', { class: 'note' }, 'Une page du PDF avec vos réglages.')));
    const detail = h('details', { class: 'moredetail', id: 'detail-settings' },
      h('summary', null, 'Réglages détaillés'),
      h('p', { class: 'note' }, 'Chaque couleur, chaque taille et chaque police, une par une.'),
      h('section', { class: 'tcard' }, h('h2', null, 'Sur la photo, avec vos réglages'), el.preview),
      h('div', { class: 'tcol' }, bandsCard(), colorsCard(), textCard(), fontsCard()));
    try { detail.open = sessionStorage.getItem('topo.theme.detail') === '1'; } catch (e) { /* stockage indisponible */ }
    detail.addEventListener('toggle', () => { try { sessionStorage.setItem('topo.theme.detail', detail.open ? '1' : '0'); } catch (e) { /* ignoré */ } });
    el.body.replaceChildren(
      h('div', { class: 'tcol' }, styleCard(), pdfCard(), paletteCard(), sizeCard(), fontChoiceCard(), belayCard(), pitchesCard(), detail),
      previewWrap);
    sync();
    realPreview(true);
  }

  // ----- enregistrement automatique (voir autosave.js) -----
  // Les valeurs invalides (couleur en cours de frappe…) gardent leur dernière valeur enregistrée : le reste s'enregistre.
  function snapshot() {
    const S0 = JSON.parse(savedJSON), f = JSON.parse(JSON.stringify(F)), problems = Object.values(errs);
    for (const k of Object.keys(errs)) {
      const [g, n] = [k.slice(0, k.indexOf('.')), k.slice(k.indexOf('.') + 1)];
      if (g === 'c') f.colors[n] = S0.colors[n];
      else if (g === 'b') f.bands[n] = S0.bands[n];
      else if (g === 'bt') f.bands[n] = { ...f.bands[n], text: S0.bands[n].text };
      else if (g === 't') f.text[n] = S0.text[n];
      else if (g === 'f') f.fonts[n] = S0.fonts[n];
      else if (g === 'r') f.belay[n] = S0.belay[n];
    }
    return { key: JSON.stringify(f), body: { mode: meta.mode, topo_mtime: meta.topo_mtime, theme_mtime: meta.theme_mtime, overrides: overrides(f) }, problems, f };
  }
  async function send(snap, o) {
    sending = true; seq++;
    try {
      const m = await api('/api/theme', { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: !!(o && o.keepalive), body: JSON.stringify(snap.body) });
      meta = m; topo.topoMTime = m.topo_mtime;
      savedJSON = JSON.stringify(snap.f); savedKey = snap.key;
      registerFonts();
      setBanner('');
      el.banner2.replaceChildren(modeBanner());
      checkBuild();
    } finally { sending = false; seq++; }
  }
  let savedKey = '';
  const AS = Autosave.create({
    readOnly: readOnly, snapshot, saved: () => savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok' && i.state !== 'ro', 'Apparence', topo.title, 'Topos'); } },
    onConflict: () => conflict(),
  });

  function refreshUI() {
    realPreview();
    el.undo.disabled = readOnly() || !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = readOnly() || !redoStack.length;
    AS.touch();
  }
  function setBanner(msg) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  function conflict() {
    el.banner.replaceChildren(Autosave.conflictBar('thème', reloadFromDisk, keepMine));
    refreshUI();
  }
  async function reloadFromDisk() {
    if (AS.hasUnsaved() && !await dialog({ title: 'Recharger depuis le disque ?', confirm: 'Abandonner mes modifications', danger: true,
      body: [h('p', null, 'Vos modifications de l\'apparence qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.')] })) return;
    try {
      const m = await api('/api/theme');
      adopt(m); savedKey = JSON.stringify(F);
      setBanner(''); AS.clearConflict(); el.banner2.replaceChildren(modeBanner()); buildBody(); toast('Apparence rechargée');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  async function keepMine() {
    let m;
    try { m = await api('/api/theme'); } catch (e) { return toast('Lecture du disque impossible : ' + e.message, 'err'); }
    const d = shape(m.effective), lines = [];
    for (const [k, l] of COLOR_KEYS) if (d.colors[k] !== F.colors[k]) lines.push(`Couleur « ${l} » : sur le disque ${d.colors[k]}, chez vous ${F.colors[k]}`);
    for (const k of Object.keys(F.bands)) if (JSON.stringify(d.bands[k]) !== JSON.stringify(F.bands[k])) lines.push(`Niveau ${k} : couleurs différentes`);
    for (const [k, l] of TEXT_KEYS) if (d.text[k] !== F.text[k]) lines.push(`${l} : sur le disque ×${d.text[k]}, chez vous ×${F.text[k]}`);
    for (const [k, l] of FONT_KEYS) if (d.fonts[k] !== F.fonts[k]) lines.push(`${l} : sur le disque ${d.fonts[k]}, chez vous ${F.fonts[k]}`);
    if (d.belay.default !== F.belay.default) lines.push(`Type de relais par défaut : sur le disque ${d.belay.default}, chez vous ${F.belay.default}`);
    if (d.base !== F.base) lines.push(`Style du PDF : sur le disque ${d.base}, chez vous ${F.base}`);
    for (const k of PDF_KEYS) if (d.pdf[k] !== F.pdf[k]) lines.push(`Mise en page du PDF (${k}) : sur le disque ${d.pdf[k]}, chez vous ${F.pdf[k]}`);
    if (d.pitches.labels !== F.pitches.labels) lines.push(`Étiquettes des longueurs : sur le disque ${d.pitches.labels ? 'affichées' : 'masquées'}, chez vous ${F.pitches.labels ? 'affichées' : 'masquées'}`);
    if (!await Autosave.keepDialog(lines)) return;
    // les surcharges se calculent par rapport à ce qui est sur le disque : c'est lui, désormais, l'état enregistré
    meta = m; savedJSON = JSON.stringify(d); savedKey = ''; topo.topoMTime = m.topo_mtime;
    setBanner(''); AS.clearConflict(); el.banner2.replaceChildren(modeBanner()); toast('Votre version remplace celle du disque');
  }
  async function pollExternal() {
    if (document.hidden || readOnly() || sending || AS.inConflict()) return;
    const s0 = seq;
    try {
      const m = await api('/api/theme');
      if (sending || seq !== s0 || AS.inConflict()) return;
      if (m.theme_mtime !== meta.theme_mtime || m.topo_mtime !== meta.topo_mtime) AS.setConflict('L\'apparence a été modifiée en dehors de cet écran.');
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  // Le site se reconstruit tout seul après l'écriture : on signale un échec.
  async function checkBuild() {
    await new Promise(r => setTimeout(r, 1800));
    try { const t = await api('/api/topo'); if (t.buildError) setBanner(buildMessage(t.buildError).text); } catch (e) { /* ignoré */ }
  }

  // ----- navigation et clavier -----
  const leave = Autosave.guardFor(AS, 'de l\'apparence');
  const guard = href => { commit(); return leave(href); };
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); commit(); AS.flush().then(ok => toast(ok ? 'Enregistré' : 'Pas enregistré : ' + (AS.reason() || 'voir le bandeau'), ok ? '' : 'warn')); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); if (ev.shiftKey) redo(); else undo(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'y') { ev.preventDefault(); redo(); }
  });

  // ----- page -----
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.banner = h('div');
  el.banner2 = h('div');
  el.body = h('div', { class: 'topobody themebody' });
  adopt(meta); savedKey = JSON.stringify(F);
  el.banner2.append(modeBanner());
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', guard, status: el.status, undo: el.undo, redo: el.redo,
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: 'Apparence' }], tabs: topoTabs(key, 'theme'), tabsLabel: 'Sections du topo' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      el.banner2,
      topo.buildError ? buildBanner(topo.buildError) : null,
      el.body))));
  buildBody();
  setTitle(false, 'Apparence', topo.title, 'Topos');
  window.__topoTheme = { chooseBase, F: () => F, ThemeColor, overrides, AS, undo, redo, meta: () => meta, PALETTES, paletteBands, paletteWorst, currentPalette, applyPalette };  // pour les tests automatisés
};
