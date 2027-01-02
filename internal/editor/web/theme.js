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
    errorPage(tr('Apparence indisponible'), tr('Impossible de charger le thème de ce topo : ') + e.message, null, { label: tr('Topos'), href: '/edit' });
    return;
  }

  const MIN_CONTRAST = 4.5;
  const COLOR_KEYS = [
    ['text', tr('Texte'), 'PDF'],
    ['muted', tr('Texte discret'), 'PDF'],
    ['background', tr('Fond'), 'PDF'],
    ['accent', tr('Couleur d\'accent'), tr('page web et PDF')],
    ['badge', tr('Pastille de date (couverture)'), 'PDF'],
  ];
  const TEXT_KEYS = [
    ['grade', tr('Cotations sur les tracés')],
    ['name', tr('Noms le long des tracés')],
    ['badge', tr('Pastilles numérotées')],
  ];
  const FONT_KEYS = [['title', tr('Police des titres')], ['body', tr('Police du texte')]];
  // allure du PDF (theme.yaml, section pdf) ; format et orientation : onglet Informations du topo
  // portrait : liste écrite « cover,stats » dans F (comparable par valeur), envoyée en tableau
  const PDF_KEYS = ['scale', 'margin', 'corners', 'illustration_corners', 'titles', 'footer', 'portrait'];
  const PDF_PORTRAITS = { cover: tr('Couverture'), intro: tr('Présentation et crédits'), site: tr('Ouverture des sites'), pages: tr('Pages des sites (histoire…)'), stats: tr('Table des secteurs'), index: tr('Index des voies') };
  const PDF_TITLES = { rule: tr('Filets de part et d\'autre'), plain: tr('Texte seul'), band: tr('Bandeau de couleur'),
    trail: tr('Marque de sentier'), map: tr('Titre de carte'), poster: tr('Bandeau et soleil'), frame: tr('Cadre noir et son ombre') };
  const PDF_FOOTERS = { pages: tr('Numéro et total (6 / 37)'), number: tr('Numéro seul (6)'), none: tr('Aucun') };
  const SAMPLE_TEXT = tr('Le grimpeur vise la dalle 6a+');

  // ----- état -----
  // F : valeurs effectives en cours d'édition (instantanés JSON = historique et détection
  // des changements). Une valeur égale à celle du thème embarqué n'est pas une surcharge.
  let F, D, savedJSON = '', sending = false, seq = 0;
  const hist = Autosave.history({ get: () => JSON.stringify(F), restore, onCommit: () => refreshUI() });
  const el = {};
  const readOnly = () => meta.mode === 'external';

  function shape(v, m = meta) {
    const bands = {};
    for (const [k, b] of Object.entries(v.bands)) bands[k] = { bg: b.bg, text: b.explicit_text ? b.text : '' };
    return { colors: { ...v.colors }, bands, text: { ...v.text }, fonts: { ...v.fonts }, belay: { ...v.belay }, routes: { ...v.routes }, pitches: { ...v.pitches }, lines: { width: 1, dash: 'solid', halo: 'auto', ...v.lines }, pdf: { ...v.pdf, portrait: (v.pdf.portrait || []).join(',') }, base: meta.base || 'default', v1955: !!m.version_1955 };
  }
  function adopt(m) {
    meta = m;
    F = shape(m.effective);
    D = shape(m.defaults);
    savedJSON = JSON.stringify(F); hist.reset(savedJSON);
    topo.topoMTime = m.topo_mtime;
    registerFonts();
  }


  // ----- historique -----
  function commit() { hist.commit(); }
  function changed(now) {
    hist.changed(now);
    sync();
  }
  function restore(snap) {
    F = JSON.parse(snap);
    buildBody();
  }
  const undo = () => hist.undo(), redo = () => hist.redo();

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
          const ff = new FontFace('tf' + i, 'url("' + face.url + '")', { weight: String(face.weight), style: face.italic ? 'italic' : 'normal' });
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
    for (const [k] of COLOR_KEYS) if (!ThemeColor.valid(ThemeColor.norm(F.colors[k]))) errs['c.' + k] = tr('Couleur invalide : écrivez-la comme #1f6fb5.');
    for (const [k, b] of Object.entries(F.bands)) {
      if (!ThemeColor.valid(ThemeColor.norm(b.bg))) errs['b.' + k] = tr('Couleur invalide : écrivez-la comme #1f6fb5.');
      else if (b.text !== '' && !ThemeColor.valid(ThemeColor.norm(b.text))) errs['bt.' + k] = tr('Couleur des chiffres invalide : écrivez-la comme #ffffff.');
    }
    for (const [k] of TEXT_KEYS) {
      const v = F.text[k];
      if (!(v >= meta.limits.text_min && v <= meta.limits.text_max)) errs['t.' + k] = tr('Entre {0} et {1}.', meta.limits.text_min, meta.limits.text_max);
    }
    for (const [k] of FONT_KEYS) if (!meta.fonts.some(f => f.family === F.fonts[k])) errs['f.' + k] = tr('Police indisponible.');
    if (!meta.belays.some(b => b.id === F.belay.default)) errs['r.default'] = tr('Type de relais inconnu.');
  }

  const FF = () => F;
  // ----- diff : surcharges à envoyer -----
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  function overrides(f) {
    const F = f || FF();
    const S = JSON.parse(savedJSON);
    const o = { colors: {}, bands: {}, text: {}, fonts: {}, belay: {}, routes: {}, pitches: {}, pdf: {}, lines: {} };
    for (const [k] of COLOR_KEYS) if (F.colors[k] !== S.colors[k]) o.colors[k] = ThemeColor.norm(F.colors[k]) === D.colors[k] ? null : ThemeColor.norm(F.colors[k]);
    for (const k of Object.keys(F.bands)) {
      if (same(F.bands[k], S.bands[k])) continue;
      o.bands[k] = same(F.bands[k], D.bands[k]) ? null : { bg: ThemeColor.norm(F.bands[k].bg), text: ThemeColor.norm(F.bands[k].text) };
    }
    for (const [k] of TEXT_KEYS) if (F.text[k] !== S.text[k]) o.text[k] = F.text[k] === D.text[k] ? null : F.text[k];
    for (const [k] of FONT_KEYS) if (F.fonts[k] !== S.fonts[k]) o.fonts[k] = F.fonts[k] === D.fonts[k] ? null : F.fonts[k];
    if (F.belay.default !== S.belay.default) o.belay.default = F.belay.default === D.belay.default ? null : F.belay.default;
    if (F.routes.layout !== S.routes.layout) o.routes.layout = F.routes.layout === D.routes.layout ? null : F.routes.layout;
    if (F.pitches.labels !== S.pitches.labels) o.pitches.labels = F.pitches.labels === D.pitches.labels ? null : F.pitches.labels;
    for (const k of ['width', 'dash', 'halo']) if (F.lines[k] !== S.lines[k]) o.lines[k] = F.lines[k] === D.lines[k] ? null : F.lines[k];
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
    { id: 'classique', name: tr('Classique'), desc: tr('Les couleurs d\'origine.'), min: 4.5 },
    { id: 'contraste', name: tr('Contrasté'), desc: tr('Très lisible, même en plein soleil.'), min: 7,
      cols: ['#c6f26f', '#ffe14d', '#ffa21a', '#005f00', '#0033cc', '#a81d00', '#5c0000', '#4b004b', '#d0d0d0'] },
    { id: 'dalton', name: tr('Daltonisme'), desc: tr('Se distinguent aussi sans voir le rouge et le vert.'), min: 4.5,
      cols: ['#56b4e9', '#009e73', '#f0e442', '#e69f00', '#d55e00', '#cc79a7', '#0072b2', '#000000', '#cccccc'] },
    { id: 'doux', name: tr('Doux'), desc: tr('Pastel, discret sur la photo.'), min: 4.5,
      cols: ['#d3f0c4', '#e6d4f5', '#fbeab0', '#b6e0c8', '#b3d0f2', '#fbc9a6', '#e8b4b4', '#c9b2d9', '#dddddd'] },
    { id: 'degrade', name: tr('Dégradé'), desc: tr('Du clair au foncé : plus c\'est dur, plus c\'est sombre.'), min: 4.5,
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
    if (currentPalette() === 'custom' && !await dialog({ title: tr('Remplacer vos couleurs ?'), confirm: tr('Remplacer'), body: [
      h('p', null, tr('Vos couleurs personnelles seront remplacées par la palette « {0} ». Le bouton Annuler (Ctrl+Z) les rétablit.', p.name))] })) return;
    commit();
    F.bands = paletteBands(p);
    changed(true); buildBody();
  }

  /** @type {[string, number][]} */
  const SIZES = [[tr('Petit'), 0.85], [tr('Normal'), 1], [tr('Grand'), 1.25]];
  const sizeNow = () => {
    const v = F.text;
    for (const [n, f] of SIZES) if ([v.grade, v.name, v.badge].every(x => Math.abs(x - f) < 0.001)) return n;
    return 'custom';
  };
  const FONT_CHOICES = [
    { id: 'main', name: tr('Manuscrite'), desc: tr('Titres à la main, texte net (par défaut).'), title: () => D.fonts.title, body: () => D.fonts.body },
    { id: 'plain', name: tr('Sobre'), desc: tr('Une seule police, sans fantaisie.'), title: () => D.fonts.body, body: () => D.fonts.body },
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
    const txt = h('input', { type: 'text', class: 'hex', maxlength: 9, spellcheck: false, autocomplete: 'off', 'aria-label': label + tr(' (hexadécimal)'), disabled: readOnly() || o.disabled,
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
    const b = h('button', { class: 'btn sm resetbtn', type: 'button', title: tr('Revenir à la valeur du thème par défaut'), 'aria-label': tr('Réinitialiser ') + label,
      onclick: () => { doReset(); changed(true); buildBody(); } }, tr('réinitialiser'));
    const sync = () => { const d = isDefault(); b.disabled = readOnly() || d; b.classList.toggle('isdefault', d); };
    syncers.push(sync);
    sync();
    return b;
  };

  // pastille de cotation + cotation écrite sur le tracé (Kalam, halo blanc), en SVG
  function gradeSwatch(k, sample) {
    const svg = sv('svg', { class: 'gswatch', viewBox: '0 0 150 38', width: 150, height: 38, role: 'img', 'aria-label': tr('Aperçu du niveau ') + k });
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
      msg.textContent = (ok ? '✓ ' : '⚠ ') + tr('contraste ') + decimal(c.toFixed(1)) + ':1' + (ok ? '' : tr(' (trop faible : difficile à lire)'));
      const best = betterText(b.bg);
      fix.hidden = ok || readOnly();
      fix.textContent = tr('Utiliser des chiffres ') + (best === '#ffffff' ? 'blanc' : 'noir');
      fix.title = tr('Fixe la couleur du texte de la bande {0} à {1} (contraste {2}:1)', k === '?' ? tr('« ? »') : k, best, decimal(ThemeColor.contrast(b.bg, best).toFixed(1)));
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
      const auto = h('input', { type: 'checkbox', disabled: readOnly(), 'aria-label': tr('Chiffres automatiques, niveau ') + key,
        onchange: () => {
          if (auto.checked) F.bands[key].text = '';
          else F.bands[key].text = ThemeColor.textOn(ThemeColor.norm(F.bands[key].bg));
          changed(true); sync();
        } });
      syncers.push(() => { auto.checked = F.bands[key].text === ''; auto.disabled = readOnly(); });
      auto.checked = F.bands[key].text === '';
      const bgRow = colorRow(tr('Couleur, niveau ') + key, () => F.bands[key].bg, v => { F.bands[key].bg = v; });
      const txRow = colorRow(tr('Chiffres, niveau ') + key, () => F.bands[key].text === '' ? bandEff(key).text : F.bands[key].text,
        v => { F.bands[key].text = v; }, { disabled: () => F.bands[key].text === '' });
      return h('div', { class: 'bandrow' },
        h('div', { class: 'bandname' }, h('strong', null, key === '?' ? '?' : tr('Niveau ') + key), h('span', { class: 'note' }, key === '?' ? tr('cotation inconnue') : '')),
        h('div', { class: 'bandctl' },
          h('span', { class: 'lbl' }, tr('Couleur')), bgRow,
          h('span', { class: 'lbl' }, tr('Chiffres')), txRow,
          h('label', { class: 'chk autochk' }, auto, tr('automatique')),
          resetBtn(tr('le niveau ') + key, () => same(F.bands[key], D.bands[key]), () => { F.bands[key] = { ...D.bands[key] }; })),
        gradeSwatch(key, sample),
        contrastInfo(key),
        errSlot('b.' + key), errSlot('bt.' + key));
    });
    return card(tr('Couleur de chaque niveau'),
      h('p', { class: 'note' }, tr('La couleur sert au tracé, à la cotation écrite sur la photo et à la pastille ; « automatique » choisit des chiffres noirs ou blancs, selon le plus lisible. Un message prévient quand le texte est difficile à lire.')),
      h('div', { class: 'bandgrid' }, ...rows));
  }

  const FE = Autosave.fieldErrors(), errSlot = FE.slot; // messages d'erreur des champs (clés de errs)

  function colorsCard() {
    return card(tr('Autres couleurs'),
      h('p', { class: 'note' }, tr('Texte, fond et pastille de date servent au PDF ; la page web garde ses teintes claires et sombres. L\'accent colore la page web et le PDF.')),
      ...COLOR_KEYS.map(([k, label, used]) => h('div', { class: 'cfield' },
        h('span', { class: 'lbl' }, label, h('span', { class: 'note used' }, ' (' + used + ')')),
        colorRow(label, () => F.colors[k], v => { F.colors[k] = v; }),
        resetBtn(label, () => ThemeColor.norm(F.colors[k]) === D.colors[k], () => { F.colors[k] = D.colors[k]; }),
        errSlot('c.' + k))));
  }

  function textCard() {
    return card(tr('Tailles du texte (une par une)'),
      h('p', { class: 'note' }, tr('Facteurs de taille (1 = taille normale, de {0} à {1}). Chaque photo et chaque voie peut encore ajuster le sien : les facteurs se multiplient.', meta.limits.text_min, meta.limits.text_max)),
      ...TEXT_KEYS.map(([k, label]) => {
        const range = h('input', { type: 'range', min: meta.limits.text_min, max: meta.limits.text_max, step: 0.05, 'aria-label': label, disabled: readOnly(),
          oninput: () => { F.text[k] = Math.round(parseFloat(range.value) * 100) / 100; changed(); } });
        const num = h('input', { type: 'text', class: 'num', inputMode: 'decimal', maxlength: 6, 'aria-label': label + ' (valeur)', disabled: readOnly(),
          oninput: () => { const v = parseFloat(num.value.replace(',', '.')); F.text[k] = Number.isNaN(v) ? NaN : v; if (!Number.isNaN(v)) range.value = v; changed(); } });
        const upd = () => {
          if (!Number.isNaN(F.text[k])) range.value = F.text[k];
          if (document.activeElement !== num) num.value = Number.isNaN(F.text[k]) ? '' : decimal(F.text[k]);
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
    return card(tr('Polices (une par une)'),
      h('p', { class: 'note' }, tr('Les polices proposées sont celles que la page web et le PDF savent afficher.')),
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
  function belayCard() {
    const sel = h('select', { 'aria-label': tr('Type de relais par défaut'), disabled: readOnly(), onchange: () => { F.belay.default = sel.value; changed(true); } },
      meta.belays.map(b => h('option', { value: b.id, selected: b.id === F.belay.default }, tr(b.label))));
    const swatches = h('div', { class: 'belayswatches' }, meta.belays.map(b => {
      const svg = sv('svg', { class: 'belayicon', width: 26, height: 26, viewBox: '0 0 26 26', role: 'img', 'aria-label': tr(b.label) },
        sv('use', { href: BELAY_SPRITE + b.id, x: 1, y: 1, width: 24, height: 24 }));
      return h('span', { class: 'belayswatch', 'data-belay': b.id }, svg, tr(b.label));
    }));
    const upd = () => {
      sel.value = F.belay.default;
      for (const e of swatches.children) e.classList.toggle('cur', e.dataset.belay === F.belay.default);
    };
    upd();
    syncers.push(upd);
    return card(tr('Type de relais'),
      h('p', { class: 'note' }, tr('Utilisé pour les relais dont la voie ne précise pas le type (chaque voie peut choisir le sien dans l\'éditeur). Les mêmes symboles sont dessinés sur la page web et dans le PDF.')),
      h('div', { class: 'cfield fontfield' },
        h('span', { class: 'lbl' }, tr('Type par défaut')), sel,
        resetBtn(tr('le type de relais'), () => F.belay.default === D.belay.default, () => { F.belay.default = D.belay.default; }),
        errSlot('r.default')),
      swatches);
  }

  // ----- vignettes : une page de secteur en miniature (titre, photo et ses numéros, liste des voies) -----
  // o : { bg, text, muted, accent, badge, bands: [[fond, texte]…], layout, badgeShape, titles, corners, duotone, pattern, schema }
  function miniPage(o) {
    const W = 160, H = 100;
    const s = sv('svg', { class: 'mini', viewBox: `0 0 ${W} ${H}`, 'aria-hidden': 'true', focusable: 'false' });
    const B = i => o.bands[i % o.bands.length] || ['#888888', '#ffffff'];
    const bar = (x, y, w, hgt, fill, extra) => sv('rect', { x, y, width: w, height: hgt, rx: hgt / 2, fill, ...(extra || {}) });
    s.append(sv('rect', { width: W, height: H, fill: o.bg }));
    if (o.pattern === 'contours') {
      for (let i = 0; i < 6; i++) {
        const y = 8 + i * 17;
        s.append(sv('path', { d: `M -5 ${y} C 40 ${y + 12} 80 ${y - 10} 120 ${y + 4} S 160 ${y + 2} 170 ${y + 8}`, fill: 'none', stroke: o.badge, 'stroke-opacity': i % 3 ? .18 : .32, 'stroke-width': i % 3 ? .5 : .9 }));
      }
    }
    // titre de la page
    const tw = 34;
    switch (o.titles) {
      case 'band':
        s.append(sv('rect', { x: 6, y: 5, width: W - 12, height: 11, fill: o.accent }), bar(W / 2 - tw / 2, 9, tw, 3.4, '#ffffff'));
        break;
      case 'poster':
        s.append(sv('rect', { x: 6, y: 4, width: W - 12, height: 13, fill: o.accent }),
          sv('circle', { cx: W - 15, cy: 10.5, r: 6.5, fill: o.badge }), bar(11, 8.8, tw + 6, 4, '#ffffff'));
        break;
      case 'trail':
        s.append(sv('rect', { x: 6, y: 6, width: 9, height: 3, fill: '#ffffff', stroke: '#00000022', 'stroke-width': .3 }), sv('rect', { x: 6, y: 9.4, width: 9, height: 3, fill: '#d7362b' }),
          bar(18, 7.5, tw, 3.6, o.text));
        break;
      case 'map':
        s.append(bar(6, 7, tw, 3.6, o.text), sv('rect', { x: 6, y: 14, width: W - 12, height: .7, fill: o.text }));
        break;
      case 'frame':
        s.append(sv('rect', { x: 7.2, y: 5.2, width: tw + 8, height: 11, fill: o.text }), sv('rect', { x: 6, y: 4, width: tw + 8, height: 11, fill: o.bg, stroke: o.text, 'stroke-width': 1 }), bar(10, 7.8, tw, 3.4, o.text));
        break;
      case 'plain':
        s.append(bar(6, 7.5, tw, 3.6, o.text));
        break;
      default: // rule
        s.append(sv('rect', { x: 6, y: 9, width: W / 2 - tw / 2 - 10, height: .7, fill: o.accent }), sv('rect', { x: W / 2 + tw / 2 + 4, y: 9, width: W / 2 - tw / 2 - 10, height: .7, fill: o.accent }),
          bar(W / 2 - tw / 2, 7.5, tw, 3.6, o.text));
    }
    // photo et ses tracés
    const px = 6, py = 22, pw = 82, ph = 70;
    const rx = o.corners > 0 ? 3 : 0;
    const rock = o.duotone ? ['#33465f', '#9aa3ad', '#d9d6cc'] : ['#8f877a', '#b1a998', '#6f685d'];
    if (o.schema) { // la falaise au trait : crête, dièdre, surplomb, forêt au pied
      const star = [];
      for (let i = 0; i < 26; i++) { const x = px + 3 + (i % 13) * 6.2 + (i > 12 ? 3 : 0), y = py + ph - (i > 12 ? 4 : 9); star.push(`M${x - 1.3} ${y}h2.6M${x - .7} ${y - 1.1}l1.4 2.2M${x + .7} ${y - 1.1}l-1.4 2.2`); }
      const pen = (d, w) => sv('path', { d, fill: 'none', stroke: '#111111', 'stroke-width': w || .7, 'stroke-linecap': 'round' });
      s.append(sv('rect', { x: px, y: py, width: pw, height: ph, fill: '#ffffff', stroke: '#111111', 'stroke-width': .8 }),
        pen(`M ${px} ${py + 16} C ${px + 14} ${py + 4} ${px + 24} ${py + 4} ${px + 34} ${py + 9} S ${px + 62} ${py + 2} ${px + pw} ${py + 12}`),
        pen(`M ${px} ${py + ph - 14} q 6 -4 12 0 t 12 1 t 14 -2 t 14 2 t 14 -1 t 16 0`), pen(star.join(''), .45),
        pen(`M ${px + 41} ${py + 12} l 1.5 16 l -1 14 M ${px + 41.6} ${py + 18} l -3 1 M ${px + 42} ${py + 22} l -3 1 M ${px + 42.3} ${py + 26} l -3 1 M ${px + 42} ${py + 30} l -3 1 M ${px + 41.8} ${py + 34} l -3 1`, .6),
        pen(`M ${px + 58} ${py + 30} l -1 4 M ${px + 61} ${py + 29.5} l -1 4 M ${px + 64} ${py + 29.5} l -1 4 M ${px + 67} ${py + 30} l -1 4`, .6));
    } else s.append(sv('rect', { x: px, y: py, width: pw, height: ph, rx, fill: rock[0] }),
      sv('path', { d: `M ${px} ${py + 18} L ${px + 30} ${py + 8} L ${px + 52} ${py + 22} L ${px + pw} ${py + 6} L ${px + pw} ${py + 46} L ${px} ${py + 52} Z`, fill: rock[1] }),
      sv('path', { d: `M ${px + 40} ${py} L ${px + 58} ${py} L ${px + 62} ${py + ph} L ${px + 44} ${py + ph} Z`, fill: rock[2], opacity: .5 }));
    for (let i = 0; i < 4; i++) {
      const x = px + 14 + i * 18, [c] = B(i);
      const d = `M ${x} ${py + ph - 12} C ${x + 5} ${py + 44} ${x - 5} ${py + 26} ${x + 2} ${py + 8}`;
      s.append(sv('path', { d, fill: 'none', stroke: '#ffffff', 'stroke-width': 2.6, 'stroke-linecap': 'round' }), sv('path', { d, fill: 'none', stroke: c, 'stroke-width': o.schema ? .9 : 1.4, 'stroke-linecap': 'round', 'stroke-dasharray': o.schema ? '2.4 1.8' : null }));
      const by = py + ph - 8, n = String(i + 1);
      let mark;
      switch (o.badgeShape) {
        case 'blaze': mark = [sv('path', { d: `M ${x - 4} ${by - 3} L ${x + 4.2} ${by - 3.4} L ${x + 4} ${by + 3.2} L ${x - 4.2} ${by + 3} Z`, fill: c }), '#ffffff']; break;
        case 'ring': mark = [sv('circle', { cx: x, cy: by, r: 3.6, fill: '#ffffff', stroke: c, 'stroke-width': 1.2 }), '#000000']; break;
        case 'disc': mark = [sv('circle', { cx: x, cy: by, r: 3.8, fill: c, stroke: '#ffffff', 'stroke-width': .8 }), B(i)[1]]; break;
        default: mark = [sv('rect', { x: x - 3.5, y: by - 3.5, width: 7, height: 7, rx: 1, fill: '#ffffff', stroke: c, 'stroke-width': .9 }), '#000000'];
      }
      s.append(mark[0], sv('text', { x, y: by + 1.9, 'text-anchor': 'middle', 'font-size': 5, 'font-weight': 700, fill: mark[1], 'font-family': 'sans-serif' }, n));
    }
    // liste des voies
    const lx = 94, lw = W - 6 - lx;
    let y0 = 24;
    if (o.layout === 'legend') { // profil de la paroi : une barre par voie, plus haute quand plus dure
      [0.45, 0.8, 1, 0.65].forEach((lv, i) => s.append(sv('rect', { x: lx + 6 + i * 13, y: 36 - 12 * lv, width: 6, height: 12 * lv, fill: B(i)[0] })));
      s.append(sv('rect', { x: lx, y: 36, width: lw, height: .6, fill: o.text }));
      y0 = 42;
    }
    const rows = 4, gap = o.layout === 'legend' ? 12.5 : 17;
    for (let i = 0; i < rows; i++) {
      const y = y0 + i * gap, [c, t] = B(i);
      switch (o.layout) {
        case 'trail':
          if (i < rows - 1) s.append(sv('line', { x1: lx + 4, y1: y + 5, x2: lx + 4, y2: y + gap - 1, stroke: o.muted, 'stroke-width': .7, 'stroke-dasharray': '1 1.2' }));
          s.append(sv('path', { d: `M ${lx} ${y - 1} L ${lx + 8.4} ${y - 1.5} L ${lx + 8} ${y + 4.6} L ${lx - .2} ${y + 4.3} Z`, fill: c }),
            bar(lx + 12, y, 24, 2.8, o.text), sv('rect', { x: lw + lx - 9, y: y + 3.6, width: 9, height: .9, fill: c }), bar(lw + lx - 9, y, 9, 2.6, o.text),
            bar(lx + 12, y + 5, lw - 22, 1.6, o.muted), bar(lx + 12, y + 8, lw - 34, 1.6, o.muted));
          break;
        case 'legend':
          s.append(sv('rect', { x: lx, y: y - 1, width: 6, height: 6, fill: c }), bar(lx + 9, y, 18, 2.6, o.text),
            sv('line', { x1: lx + 29, y1: y + 2, x2: lx + lw - 10, y2: y + 2, stroke: o.muted, 'stroke-width': .6, 'stroke-dasharray': '.6 1' }), bar(lx + lw - 8, y, 8, 2.6, o.text),
            bar(lx + 9, y + 5, lw - 16, 1.5, o.muted));
          break;
        case 'poster':
          s.append(sv('circle', { cx: lx + 6, cy: y + 4, r: 6, fill: c }), bar(lx + 2.6, y + 3, 6.8, 2.2, t),
            bar(lx + 16, y, 26, 3, o.text), bar(lx + 16, y + 5, lw - 18, 1.6, o.muted), bar(lx + 16, y + 8, lw - 30, 1.6, o.muted));
          break;
        case 'typed': { // un paragraphe : numéro, nom souligné, texte à la suite
          const g = y - 2;
          s.append(sv('rect', { x: lx, y: g, width: 4, height: 2.4, fill: o.text }), sv('rect', { x: lx + 6, y: g + .6, width: 20, height: 1.3, fill: o.text }), sv('rect', { x: lx + 6, y: g + 2.6, width: 20, height: .5, fill: o.text }),
            ...[[28, lw - 28, 0], [0, lw - 3, 4.2], [0, lw - 9, 8.4], [0, lw - 24, 12.6]].map(([x, w, d]) => sv('rect', { x: lx + x, y: g + .6 + d, width: w, height: 1.2, fill: o.muted, opacity: .8 })));
          break;
        }
        default: // classic
          s.append(bar(lx, y, 30, 2.8, o.text), sv('rect', { x: lx + lw - 10, y: y - 1, width: 10, height: 5, rx: 1.4, fill: c }),
            bar(lx, y + 5, lw - 14, 1.6, o.muted), bar(lx, y + 8, lw - 24, 1.6, o.muted), sv('rect', { x: lx, y: y + 12, width: lw, height: .7, fill: c }));
      }
    }
    return s;
  }
  // couleurs et traits en cours (pour les vignettes des dispositions)
  function currentLook(layout) {
    const C = k => ThemeColor.valid(ThemeColor.norm(F.colors[k])) ? ThemeColor.norm(F.colors[k]) : '#000000';
    const base = (meta.variants.find(v => v.name === (F.base || 'default')) || {}).look || {};
    const bands = meta.bands.filter(b => /^[3-8]$/.test(b.key)).map(b => { const e = bandEff(b.key); return [e.bg, e.text]; });
    return { bg: C('background'), text: C('text'), muted: C('muted'), accent: C('accent'), badge: C('badge'), bands, layout,
      badgeShape: base.badge_shape || 'square', titles: F.pdf.titles, corners: F.pdf.corners, duotone: base.duotone, pattern: base.pattern, schema: base.schema };
  }

  // liste des voies d'un secteur, dans le PDF et sur la page web (thème : routes.layout)
  const ROUTE_LAYOUTS = {
    classic: [tr('Classique'), tr('Nom et cotation sur une ligne, description dessous.')],
    trail: [tr('Sentier balisé'), tr('Chaque voie a sa marque peinte, reliée à la suivante par un pointillé.')],
    legend: [tr('Légende de carte'), tr('Pavé de couleur, points jusqu\'à la cotation, profil de la paroi sous la photo.')],
    poster: [tr('Affiche'), tr('La cotation en grand, dans la couleur du niveau.')],
    typed: [tr('Machine à écrire'), tr('Chaque voie en un paragraphe : numéro, nom souligné, cotation, description, ouvreurs entre parenthèses.')],
  };
  function routesCard() {
    const btns = (meta.route_layouts || Object.keys(ROUTE_LAYOUTS)).map(k => {
      const [name, desc] = ROUTE_LAYOUTS[k] || [k, ''];
      const thumb = h('span', { class: 'minibox' });
      const upd = () => thumb.replaceChildren(miniPage(currentLook(k)));
      upd(); syncers.push(upd);
      return choiceBtn([thumb, h('strong', null, name), h('span', { class: 'note' }, desc)],
        { id: 'routes-' + k, cls: 'basechoice', on: () => F.routes.layout === k, onclick: () => { if (F.routes.layout !== k) { F.routes.layout = k; changed(true); } } });
    });
    return card(tr('Liste des voies'),
      h('p', { class: 'note lead' }, tr('Comment les voies de chaque secteur sont présentées à côté de la photo, sur la page web et dans le PDF. Chaque style propose la sienne ; vous pouvez en choisir une autre.')),
      h('div', { class: 'choices bases' }, ...btns),
      h('div', { class: 'cfield' }, resetBtn(tr('la liste des voies'), () => F.routes.layout === D.routes.layout, () => { F.routes.layout = D.routes.layout; })));
  }

  // grandes voies : étiquettes « L1 », « L2 »… au milieu de chaque longueur, sur la photo (thème : pitches.labels)
  function pitchesCard() {
    const box = h('input', { type: 'checkbox', id: 'pitch-labels', disabled: readOnly(), 'aria-describedby': 'pitch-labels-note',
      onchange: () => { F.pitches.labels = box.checked; changed(true); } });
    const upd = () => { box.checked = F.pitches.labels; box.disabled = readOnly(); };
    upd();
    syncers.push(upd);
    return card(tr('Grandes voies'),
      h('label', { class: 'chk' }, box, tr('Étiquettes L1, L2… sur les tracés des grandes voies')),
      h('p', { class: 'note', id: 'pitch-labels-note' }, tr('Désactivées, les étiquettes disparaissent de la page web et du PDF ; le tableau des longueurs reste.')),
      h('div', { class: 'cfield' }, resetBtn(tr('les étiquettes des longueurs'), () => F.pitches.labels === D.pitches.labels, () => { F.pitches.labels = D.pitches.labels; })));
  }

  // tracés : épaisseur, trait et liseré (thème : lines), ajustables par photo et par voie
  function linesCard() {
    const ctl = LineStyleCtl({ idp: 'th-lines', get: () => F.lines, disabled: readOnly,
      set: s => { F.lines = { width: 1, dash: 'solid', halo: 'auto', ...s }; changed(true); } });
    syncers.push(ctl.refresh);
    return card(tr('Tracés'), ctl.el,
      h('p', { class: 'note' }, tr('Pour toutes les photos du topo ; chaque photo, puis chaque voie, peut avoir le sien.')),
      h('div', { class: 'cfield' }, resetBtn(tr('le style des tracés'), () => same(F.lines, D.lines), () => { F.lines = { ...D.lines }; })));
  }

  // ----- style du PDF : variante de départ (base) et allure -----
  // Changer de style enregistre aussitôt puis relit le thème : les valeurs « d'origine » (D) deviennent
  // celles du nouveau style ; vos réglages personnels restent appliqués par-dessus.
  async function chooseBase(name) {
    if (readOnly() || F.base === name) return;
    commit(); F.base = name;
    // la liste des voies suit le style choisi (chacun a la sienne) ; on peut la changer ensuite
    const lay = ((meta.variants.find(v => v.name === name) || {}).look || {}).layout;
    if (lay) F.routes.layout = lay;
    changed(true);
    if (!await AS.flush()) { toast(tr('Pas enregistré : ') + (AS.reason() || tr('voir le bandeau')), 'warn'); return; }
    try {
      const m = await api('/api/theme');
      adopt(m); savedKey = JSON.stringify(F);
      el.banner2.replaceChildren(modeBanner()); buildBody();
    } catch (e) { toast(tr('Relecture du thème impossible : ') + e.message, 'err'); }
  }
  // noms et descriptions des styles embarqués, traduits (themes/<nom>/theme.yaml : label, description, en français)
  const VARIANT_TEXT = {
    default: [tr('Classique'), tr('Titres manuscrits, couleurs vives, photos aux coins arrondis.')],
    sobre: [tr('Sobre'), tr('Une seule police, gris foncé au lieu des couleurs, photos à coins carrés ; pensé pour l\'impression.')],
    compact: [tr('Compact'), tr('Textes et marges resserrés, titres en bandeau ; plus de voies par page. Pour un topo de poche, choisissez aussi le format A5 (onglet Informations du topo).')],
    balisage: [tr('Balisage'), tr('Numéros peints comme des marques de sentier, liste des voies en parcours balisé.')],
    relief: [tr('Relief'), tr('Courbes de niveau, couleurs adoucies, profil de la paroi et liste en légende de carte.')],
    affiche: [tr('Affiche'), tr('Photos en deux tons, grand bandeau de titre et son soleil, cotations en grand dans leur couleur.')],
    1955: [tr('1955'), tr('La falaise dessinée au trait, comme dans les vieux topos ; voies en tirets, tout à l\'encre noire. Le dessin se fait par « + Ajouter › Dessin de la falaise » dans un secteur ; une photo sans dessin reste une photo.')],
  };
  function styleCard() {
    const btns = meta.variants.map(v => {
      const [label, desc] = VARIANT_TEXT[v.name] || [v.label || v.name, v.description || ''];
      const thumb = v.look && v.look.bands ? h('span', { class: 'minibox' }, miniPage({ ...v.look, bg: v.look.background, badgeShape: v.look.badge_shape })) : null;
      return choiceBtn([thumb, h('strong', null, label), h('span', { class: 'note' }, desc)].filter(Boolean),
        { id: 'base-' + v.name, cls: 'basechoice', on: () => F.base === v.name, onclick: () => chooseBase(v.name) });
    });
    return card(tr('Style'),
      h('p', { class: 'note lead' }, tr('L\'allure de tout le topo, PDF et page web : polices, couleurs, titres, forme des numéros sur les photos et liste des voies. Vos réglages ci-dessous s\'appliquent par-dessus.')),
      h('div', { class: 'choices bases' }, ...btns),
      h('p', { class: 'note' }, tr('Le format du papier (A4, A5) et l\'orientation se choisissent dans l\'onglet '),
        CTX.topo ? h('a', { href: topoURL(CTX.topo, '_infos') + '#card-pdf' }, tr('Informations, carte « Format du PDF »')) : tr('Informations, carte « Format du PDF »'), '.'));
  }
  // Version « 1955 » proposée en plus du style choisi (version_1955 de topo.yaml) : second PDF, bouton photo / dessin du site
  function version1955Card() {
    const box = h('input', { type: 'checkbox', id: 'version-1955', onchange: ev => { F.v1955 = ev.target.checked; changed(true); } });
    const note = h('p', { class: 'note' });
    syncers.push(() => {
      const own = F.base === '1955';
      box.checked = F.v1955; box.disabled = readOnly() || own;
      note.textContent = own ? tr('Votre topo est déjà dans le style 1955.')
        : !meta.drawings ? tr('Aucune falaise n\'est encore dessinée : ouvrez un secteur et choisissez « + Ajouter › Dessin de la falaise ». La version 1955 apparaîtra dès le premier dessin.')
          : tr('Le style de votre topo ne change pas. Une falaise pas encore dessinée garde sa photo dans les deux versions.');
    });
    return card(tr('Version 1955 en plus'),
      h('label', { class: 'inline' }, box, tr('Proposer aussi la version 1955')),
      h('p', { class: 'note' }, tr('Un second PDF à télécharger, les falaises dessinées au trait ; et sur le site, un bouton « Photo / Dessin 1955 » au-dessus de chaque photo dessinée.')),
      note);
  }
  function pdfCard() {
    const L = meta.pdf_limits;
    const pct = v => Math.round(v * 100) + ' %', mm = v => decimal(v) + ' mm';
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
    return card(tr('Mise en page du PDF'),
      range('scale', tr('Taille des textes'), 0.01, pct),
      range('margin', tr('Marges'), 1, mm),
      range('corners', tr('Coins des photos'), 0.5, v => v ? mm(v) : tr('carrés')),
      range('illustration_corners', tr('Coins des illustrations'), 0.5, v => v ? mm(v) : tr('carrés')),
      h('p', { class: 'pdfrow' }, h('button', { type: 'button', class: 'btn sm', id: 'pdf-ill-like-photos', disabled: readOnly(),
        title: tr('Donner aux illustrations le même arrondi que les photos'),
        onclick: () => { F.pdf.illustration_corners = F.pdf.corners; changed(true); } }, tr('Comme les photos'))),
      select('titles', tr('Titres'), PDF_TITLES),
      select('footer', tr('Pied de page'), PDF_FOOTERS),
      portraitField(),
      h('p', { class: 'note' }, tr('La taille des textes agrandit ou resserre aussi les espacements : plus petite, plus de voies tiennent sur une page.')));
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
      h('label', { class: 'chk' }, cb, tr(' Rotation automatique des pages'), part),
      resetBtn(tr('rotation automatique des pages'), () => F.pdf.portrait === D.pdf.portrait, () => { F.pdf.portrait = D.pdf.portrait; }),
      h('p', { class: 'note' }, (land ? '' : tr('Sans effet ici : le PDF de ce topo est en portrait, toutes ses pages aussi. ')) +
        tr('PDF en paysage : les secteurs restent en paysage, toutes les autres pages (couverture, présentation, sites, histoire, index) passent en portrait ; l\'imprimante tourne la feuille. Décochée : tout en paysage.')));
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
    const custom = h('p', { class: 'note customnote', id: 'pal-custom', hidden: true }, h('strong', null, tr('Personnalisée. ')), tr('Vos propres couleurs sont gardées ; choisir une palette les remplace (vous pourrez annuler).'));
    syncers.push(() => { custom.hidden = currentPalette() !== 'custom'; });
    return card(tr('Couleurs des niveaux'), h('div', { class: 'choices pal' }, ...buttons), custom);
  }
  function sizeCard() {
    const btns = SIZES.map(([n, f]) => choiceBtn([n], { id: 'size-' + n.toLowerCase(), cls: 'sizechoice', on: () => sizeNow() === n,
      onclick: () => { commit(); F.text.grade = F.text.name = F.text.badge = f; changed(true); sync(); } }));
    const note = h('p', { class: 'note', hidden: true }, tr('Tailles personnalisées (voir « Réglages détaillés »).'));
    syncers.push(() => { note.hidden = sizeNow() !== 'custom'; });
    return card(tr('Taille du texte sur les photos'), h('div', { class: 'choices size', role: 'group', 'aria-label': tr('Taille du texte') }, ...btns), note);
  }
  function fontChoiceCard() {
    const btns = FONT_CHOICES.map(c => {
      const sample = h('span', { class: 'fontsample' }, SAMPLE_TEXT);
      const upd = () => { sample.style.fontFamily = stack(c.title(), 'cursive'); sample.style.fontWeight = '700'; };
      upd(); syncers.push(upd);
      return choiceBtn([h('strong', null, c.name), h('span', { class: 'note' }, c.desc), sample], { id: 'font-' + c.id, cls: 'fontchoice', disabled: !fontOK(c), on: () => fontNow() === c.id,
        onclick: () => { commit(); F.fonts.title = c.title(); F.fonts.body = c.body(); changed(true); sync(); } });
    });
    const note = h('p', { class: 'note', hidden: true }, tr('Polices personnalisées (voir « Réglages détaillés »).'));
    syncers.push(() => { note.hidden = fontNow() !== 'custom'; });
    return card(tr('Écriture'), h('div', { class: 'choices fonts' }, ...btns), note);
  }

  // ----- aperçu réel : une page du PDF rendue par Typst avec les réglages en cours -----
  let pvTimer = 0, pvCtrl = null, pvSeq = 0, pvKey = '';
  function realPreview(force) {
    if (!el.real) return;
    clearTimeout(pvTimer);
    pvTimer = setTimeout(async () => {
      if (Object.keys(errs).length) return;
      const body = JSON.stringify({ scope: pvScope(), ppi: 110, theme: overrides() });
      if (!force && body === pvKey) return;
      pvKey = body;
      if (pvCtrl) pvCtrl.abort();
      const my = ++pvSeq; pvCtrl = new AbortController();
      el.realBusy.hidden = false;
      try {
        const res = await api('/api/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body, signal: pvCtrl.signal });
        // toutes les pages du secteur : la photo et la liste des voies sont souvent sur deux pages
        const pages = res.pages.slice(0, 4);
        const figs = await Promise.all(pages.map((u, i) => new Promise((ok, ko) => {
          const im = h('img', { alt: tr('Page {0} du secteur dans le PDF, avec ces réglages', i + 1), draggable: false });
          im.onload = () => ok(h('figure', { class: 'pvpage' }, im, pages.length > 1 ? h('figcaption', null, tr('Page {0} sur {1}', i + 1, pages.length)) : null));
          im.onerror = () => ko(new Error('image illisible'));
          im.src = u;
        })));
        if (my !== pvSeq) return;
        el.realBox.replaceChildren(...figs); el.realErr.hidden = true;
      } catch (e) {
        if (my !== pvSeq || e.name === 'AbortError') return;
        pvKey = '';
        if (e.status === 409) return;
        el.realErr.textContent = tr('Aperçu de la page indisponible pour l\'instant (') + e.message + tr('). Les tracés ci-dessus restent exacts.'); el.realErr.hidden = false;
      } finally { if (my === pvSeq) el.realBusy.hidden = true; }
    }, 700);
  }

  // secteur de l'aperçu : choisi par l'utilisateur (gardé pour la session) ou, par défaut, le plus représentatif
  let pvSector = '';
  try { pvSector = sessionStorage.getItem('topo.theme.pvsector') || ''; } catch (e) { /* stockage indisponible */ }
  const pvScope = () => pvSector ? 'sector:' + pvSector : 'sample';
  function sectorPicker() {
    const sel = h('select', { id: 'pv-sector', 'aria-label': tr('Secteur montré dans l\'aperçu') },
      h('option', { value: '' }, tr('Choisi pour vous (le plus coloré)')));
    sel.value = '';
    api('/api/topo').then(t => {
      for (const st of t.sites || []) {
        const g = h('optgroup', { label: st.name });
        for (const sc of st.sectors || []) g.append(h('option', { value: st.slug + '/' + sc.slug }, sc.name));
        if (g.children.length) sel.append(g);
      }
      sel.value = pvSector;
      if (sel.value !== pvSector) { pvSector = ''; sel.value = ''; }
    }, () => {});
    sel.addEventListener('change', () => {
      pvSector = sel.value;
      try { sessionStorage.setItem('topo.theme.pvsector', pvSector); } catch (e) { /* ignoré */ }
      realPreview(true);
    });
    return h('label', { class: 'fld pvpick' }, h('span', { class: 'lbl' }, tr('Secteur montré')), sel);
  }

  // ----- aperçu : bande de photo fictive et page d'exemple, avec les valeurs en cours -----
  function refreshPreview() {
    const bands = meta.bands;
    const n = bands.length;
    const W = 1000, H = 440;
    const gs = F.text.grade, ns = F.text.name, bs = F.text.badge;
    const svg = sv('svg', { class: 'strip', viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': tr('Aperçu : tracés fictifs, un par niveau') });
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
        sv('textPath', { href: '#' + id, startOffset: '50%', 'text-anchor': 'middle', side: 'left' }, tr('Voie ') + (i + 1))));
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
      h('div', { class: 'pgtitle' }, tr('Titre de page')),
      h('p', { class: 'pgbody' }, tr('Texte courant du topo : approche, descriptions et noms de voies.')),
      h('p', { class: 'pgmuted' }, tr('Texte secondaire : légendes, ouvreurs, crédits photo.')),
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
    FE.paint(errs);
    refreshPreview();
    refreshUI();
  }

  // ----- construction -----
  function modeBanner() {
    if (meta.mode === 'external') {
      return h('div', { class: 'banner warn' }, h('span', null, h('strong', null, tr('Lecture seule. ')), meta.reason + '.'),
        infoTip(tr('Pour modifier l\'apparence ici, copiez le thème dans le dossier du topo et déclarez-le dans topo.yaml (theme: …), ou modifiez son theme.yaml à la main.'), tr('Comment modifier ce thème')));
    }
    const tech = meta.mode === 'embedded'
      ? tr('À la première modification, theme/theme.yaml est créé dans le topo (seules les valeurs modifiées y sont écrites) et « theme: theme » est ajouté à topo.yaml. Le thème d\'origine reste intact.')
      : tr('Le fichier {0}/theme.yaml est modifié sur place (commentaires conservés, ancienne version dans theme.yaml.bak). Seules les valeurs différentes du thème d\'origine y sont écrites.', meta.dir);
    return h('p', { class: 'note themenote' }, tr('Vos choix s\'enregistrent tout seuls, pour ce topo.'), infoTip(tech));
  }

  function buildBody() {
    syncers.length = 0; FE.clear();
    el.preview = h('div', { class: 'previewbox' });
    el.realBox = h('div', { class: 'realbox' }, h('p', { class: 'note' }, tr('Préparation de l\'aperçu…')));
    el.realBusy = h('span', { class: 'pvspinline', role: 'status', hidden: true }, tr('mise à jour…'));
    el.realErr = h('p', { class: 'note warn', role: 'alert', hidden: true });
    el.real = !noBuild(); // sans construction : le dessin des tracés, à la place de la page du PDF
    const previewWrap = h('div', { class: 'tcol previewcol' },
      noBuild() ? h('section', { class: 'tcard' }, h('h2', null, tr('Sur la photo, avec vos réglages')), el.preview) :
      h('section', { class: 'tcard' }, h('h2', null, tr('Aperçu '), el.realBusy),
        h('p', { class: 'note' }, tr('Un secteur de votre topo dans le PDF, photo et liste des voies, avec vos réglages. La page web prend le même style.')),
        sectorPicker(), el.realBox, el.realErr));
    const detail = h('details', { class: 'moredetail', id: 'detail-settings' },
      h('summary', null, tr('Réglages détaillés')),
      h('p', { class: 'note' }, tr('Chaque couleur, chaque taille et chaque police, une par une.')),
      noBuild() ? null : h('section', { class: 'tcard' }, h('h2', null, tr('Sur la photo, avec vos réglages')), el.preview),
      h('div', { class: 'tcol' }, bandsCard(), colorsCard(), textCard(), fontsCard()));
    try { detail.open = sessionStorage.getItem('topo.theme.detail') === '1'; } catch (e) { /* stockage indisponible */ }
    detail.addEventListener('toggle', () => { try { sessionStorage.setItem('topo.theme.detail', detail.open ? '1' : '0'); } catch (e) { /* ignoré */ } });
    const group = (title, note) => h('div', { class: 'tgroup' }, h('h2', null, title), note ? h('p', { class: 'note' }, note) : null);
    el.body.replaceChildren(
      h('div', { class: 'tcol' },
        group(tr('1. Allure d\'ensemble'), tr('Choisissez un style, puis ajustez-le si besoin : l\'aperçu à droite suit chaque changement.')), styleCard(), version1955Card(), routesCard(),
        group(tr('2. Couleurs et écriture')), paletteCard(), fontChoiceCard(),
        group(tr('3. Sur les photos'), tr('Tracés, numéros et cotations dessinés sur les photos des secteurs.')), sizeCard(), linesCard(), belayCard(), pitchesCard(),
        group(tr('4. Pages du PDF')), pdfCard(), detail),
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
    const body = { mode: meta.mode, topo_mtime: meta.topo_mtime, theme_mtime: meta.theme_mtime, overrides: overrides(f) };
    if (f.v1955 !== S0.v1955) body.version_1955 = f.v1955;
    return { key: JSON.stringify(f), body, problems, f };
  }
  async function send(snap, o) {
    sending = true; seq++;
    try {
      const body = JSON.stringify(snap.body);
      const m = await api('/api/theme', { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: Autosave.keepalive(o, body), body });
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
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok' && i.state !== 'ro', tr('Apparence'), topo.title, tr('Topos')); } },
    onConflict: () => CF.show(),
  });

  function refreshUI() {
    realPreview();
    el.undo.disabled = readOnly() || !hist.canUndo();
    el.redo.disabled = readOnly() || !hist.canRedo();
    AS.touch();
  }
  function setBanner(msg) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  const CF = Autosave.conflicts({
    AS, banner: () => el.banner, name: tr('thème'), mine: tr('de l\'apparence'), reloaded: tr('Apparence rechargée'),
    load: () => api('/api/theme'),
    reload: m => { adopt(m); savedKey = JSON.stringify(F); },
    rebuild: () => { el.banner2.replaceChildren(modeBanner()); buildBody(); },
    diff: m => {
      const d = shape(m.effective, { ...meta, version_1955: m.version_1955 }), lines = [];
      for (const [k, l] of COLOR_KEYS) if (d.colors[k] !== F.colors[k]) lines.push(tr('Couleur « {0} » : sur le disque {1}, chez vous {2}', l, d.colors[k], F.colors[k]));
      for (const k of Object.keys(F.bands)) if (JSON.stringify(d.bands[k]) !== JSON.stringify(F.bands[k])) lines.push(tr('Niveau {0} : couleurs différentes', k));
      for (const [k, l] of TEXT_KEYS) if (d.text[k] !== F.text[k]) lines.push(tr('{0} : sur le disque ×{1}, chez vous ×{2}', l, d.text[k], F.text[k]));
      for (const [k, l] of FONT_KEYS) if (d.fonts[k] !== F.fonts[k]) lines.push(tr('{0} : sur le disque {1}, chez vous {2}', l, d.fonts[k], F.fonts[k]));
      if (d.belay.default !== F.belay.default) lines.push(tr('Type de relais par défaut : sur le disque {0}, chez vous {1}', d.belay.default, F.belay.default));
      if (d.v1955 !== F.v1955) lines.push(d.v1955 ? tr('Version 1955 en plus : proposée sur le disque, pas chez vous') : tr('Version 1955 en plus : proposée chez vous, pas sur le disque'));
      if (d.base !== F.base) lines.push(tr('Style du PDF : sur le disque {0}, chez vous {1}', d.base, F.base));
      for (const k of PDF_KEYS) if (d.pdf[k] !== F.pdf[k]) lines.push(tr('Mise en page du PDF ({0}) : sur le disque {1}, chez vous {2}', k, d.pdf[k], F.pdf[k]));
      if (d.pitches.labels !== F.pitches.labels) lines.push(tr('Étiquettes des longueurs : sur le disque {0}, chez vous {1}', d.pitches.labels ? tr('affichées') : tr('masquées'), F.pitches.labels ? tr('affichées') : tr('masquées')));
      return lines;
    },
    // les surcharges se calculent par rapport à ce qui est sur le disque : c'est lui, désormais, l'état enregistré
    // (shape avant meta = m : elle lit meta.base, comme diff)
    keep: m => { savedJSON = JSON.stringify(shape(m.effective, m)); meta = m; savedKey = ''; topo.topoMTime = m.topo_mtime; el.banner2.replaceChildren(modeBanner()); },
    external: m => { if (m.theme_mtime !== meta.theme_mtime || m.topo_mtime !== meta.topo_mtime) AS.setConflict(tr('L\'apparence a été modifiée en dehors de cet écran.')); },
    token: () => (sending ? null : seq), idle: readOnly, refresh: () => refreshUI(),
  });

  // Le site se reconstruit tout seul après l'écriture : on signale un échec.
  async function checkBuild() {
    await new Promise(r => setTimeout(r, 1800));
    try { const t = await api('/api/topo'); if (t.buildError) setBanner(buildMessage(t.buildError).text); } catch (e) { /* ignoré */ }
  }

  // ----- navigation et clavier -----
  const leave = Autosave.guardFor(AS, tr('de l\'apparence'));
  const guard = href => { commit(); return leave(href); };
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); commit(); AS.flush().then(ok => toast(ok ? tr('Enregistré') : tr('Pas enregistré : ') + (AS.reason() || tr('voir le bandeau')), ok ? '' : 'warn')); return; }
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
      crumbs: [{ label: tr('Topos'), href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: tr('Apparence') }], tabs: topoTabs(key, 'theme'), tabsLabel: tr('Sections du topo') }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      el.banner2,
      topo.buildError ? buildBanner(topo.buildError) : null,
      el.body))));
  buildBody();
  setTitle(false, tr('Apparence'), topo.title, tr('Topos'));
  window.__topoTheme = { chooseBase, F: () => F, ThemeColor, overrides, AS, undo, redo, meta: () => meta, PALETTES, paletteBands, paletteWorst, currentPalette, applyPalette };  // pour les tests automatisés
};
