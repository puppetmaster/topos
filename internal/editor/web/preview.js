'use strict';
/* Panneau « Aperçu PDF » : rendu fidèle (Typst) du BROUILLON de la page courante,
   sans rien enregistrer. Chargé après common.js (h, $, api, isTyping, toast) ; chaque
   page (secteur, Topo, Apparence) l'attache avec PV.attach({ scope, draft }) puis
   appelle PV.notify() à chaque modification de son état.
   - scope() : 'sector:<slug>' | 'front' | 'sample' ;
   - draft() : { sector: … } | { topo: … } | { theme: … } (même forme que l'enregistrement),
     ou null si l'état n'est pas valide (le panneau l'indique et garde l'ancien rendu).
   Un seul rendu à la fois côté serveur : une requête plus récente annule la précédente
   (ici, on abandonne aussi la requête en cours). Aucun innerHTML : les pages sont des
   <img> dont l'adresse vient du serveur, les erreurs sont du texte (textContent). */
const PV = (function () {
  const KEY = 'topo.pv';
  /* « ouvert » ne se garde que le temps de l'onglet (sessionStorage) : une nouvelle fenêtre, un nouveau
     secteur vide ne s'ouvrent jamais sur l'aperçu tout seuls. La largeur, elle, se garde. */
  const OPEN_KEY = 'topo.pv.open';
  const OVERLAY_MAX = 1180; // en dessous, l'aperçu se pose PAR-DESSUS la page au lieu de la rétrécir
  const MIN_W = 260, DEBOUNCE = 800;
  const ZOOMS = [0.5, 0.75, 1, 1.25, 1.5, 2, 3];
  const st = { open: false, w: 520, zoom: 1 };
  try {
    const s = JSON.parse(localStorage.getItem(KEY) || '{}');
    if (Number.isFinite(s.w)) st.w = Math.min(Math.max(s.w, MIN_W), 2000);
    if (ZOOMS.includes(s.zoom)) st.zoom = s.zoom;
  } catch (e) { /* stockage indisponible : valeurs par défaut */ }
  try { st.open = sessionStorage.getItem(OPEN_KEY) === '1'; } catch (e) { /* stockage indisponible */ }
  const persist = () => {
    try { localStorage.setItem(KEY, JSON.stringify({ w: st.w, zoom: st.zoom })); sessionStorage.setItem(OPEN_KEY, st.open ? '1' : '0'); } catch (e) { /* ignoré */ }
  };

  let cfg = null, pane = null, btn = null;
  let timer = 0, seq = 0, ctrl = null, lastKey = '';
  const el = {};

  const overlay = () => window.innerWidth < OVERLAY_MAX;
  const maxW = () => overlay() ? Math.max(240, window.innerWidth - 48) : Math.max(MIN_W, window.innerWidth - 320);
  const width = () => Math.min(Math.max(st.w, overlay() ? 240 : MIN_W), maxW());
  function layout() {
    const on = !!(st.open && cfg);
    // --pvw : largeur retirée à la page (0 en superposition) ; --pvpw : largeur du panneau
    document.documentElement.style.setProperty('--pvw', on && !overlay() ? width() + 'px' : '0px');
    document.documentElement.style.setProperty('--pvpw', on ? width() + 'px' : '0px');
    document.body.classList.toggle('pv-open', on && !overlay());
    document.body.classList.toggle('pv-over', on && overlay());
    if (btn) btn.setAttribute('aria-pressed', String(st.open));
  }

  function setBusy(b) {
    el.spin.hidden = !b;
    pane.setAttribute('aria-busy', String(b));
    el.refresh.disabled = b;
  }
  function setError(msg) { el.err.textContent = msg || ''; el.err.hidden = !msg; }
  function setNote(msg) { el.note.textContent = msg || ''; el.note.hidden = !msg; }
  function setStats(pages, ms) { el.stats.textContent = pages == null ? '' : trn(pages, '{0} page', '{0} pages', pages) + ` · ${(ms / 1000).toFixed(1)} s`; }

  function applyZoom() {
    el.zoomLabel.textContent = Math.round(st.zoom * 100) + ' %';
    for (const f of el.pages.querySelectorAll('figure')) f.style.width = st.zoom * 100 + '%';
    el.zoomOut.disabled = st.zoom <= ZOOMS[0];
    el.zoomIn.disabled = st.zoom >= ZOOMS[ZOOMS.length - 1];
  }
  function zoomBy(d) {
    const i = Math.max(0, Math.min(ZOOMS.length - 1, ZOOMS.indexOf(st.zoom) + d));
    if (ZOOMS[i] === st.zoom) return;
    st.zoom = ZOOMS[i]; persist(); applyZoom();
    schedule(true); // la résolution suit le zoom
  }
  const ppiFor = () => Math.min(220, Math.round(110 * Math.max(1, st.zoom)));

  async function render(force) {
    if (!st.open || !cfg) return;
    const d = cfg.draft();
    if (d === null) { setNote(tr('L\'aperçu se met à jour dès que la page est complète et sans erreur.')); return; }
    setNote('');
    const key = JSON.stringify({ scope: cfg.scope(), ppi: ppiFor(), ...d });
    if (!force && key === lastKey) return;
    lastKey = key;
    if (ctrl) ctrl.abort();
    const my = ++seq;
    ctrl = new AbortController();
    setBusy(true); setError('');
    try {
      const res = await api('/api/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: key, signal: ctrl.signal });
      // charge toutes les images avant de remplacer les pages : pas de clignotement
      // (événement load plutôt que decode() : celui-ci peut ne jamais aboutir dans un onglet masqué)
      const imgs = res.pages.map((u, i) => {
        const im = h('img', { alt: tr('Page ') + (i + 1) + tr(' de l\'aperçu'), draggable: false });
        im.loaded = new Promise((ok, ko) => {
          im.addEventListener('load', ok, { once: true });
          im.addEventListener('error', () => ko(new Error(tr('image d\'aperçu illisible'))), { once: true });
        });
        im.src = u;
        return im;
      });
      await Promise.all(imgs.map(im => im.loaded));
      if (my !== seq) return;
      el.pages.replaceChildren(...imgs.map(im => h('figure', { class: 'pvpage' }, im)));
      applyZoom();
      setStats(res.pages.length, res.ms);
      setNote(res.truncated ? tr('Aperçu limité aux premières pages : « PDF complet » donne le document entier.') : '');
      setBusy(false);
    } catch (e) {
      if (my !== seq) return; // remplacée par une requête plus récente
      if (e.name === 'AbortError') return;
      if (e.status === 409) { lastKey = ''; setBusy(false); return; } // annulée côté serveur
      lastKey = ''; // à réessayer au prochain changement
      setBusy(false);
      if (e.status === 429) { setError(tr('Trop de demandes : nouvel essai dans un instant…')); schedule(true, 2500); return; }
      setError(e.message);
    }
  }
  function schedule(force, delay) {
    clearTimeout(timer);
    timer = setTimeout(() => render(force), delay == null ? DEBOUNCE : delay);
  }

  function open(on) {
    st.open = on; persist(); layout();
    if (!pane) return;
    pane.hidden = !on;
    if (on) { render(false); }
    else { clearTimeout(timer); if (ctrl) ctrl.abort(); seq++; setBusy(false); lastKey = ''; }
  }

  function grip() {
    const g = h('div', { class: 'pvgrip', role: 'separator', 'aria-orientation': 'vertical', 'aria-label': tr('Largeur de l\'aperçu (flèches gauche / droite)'), tabindex: 0 });
    const set = w => { st.w = Math.round(Math.min(Math.max(w, MIN_W), maxW())); layout(); };
    g.addEventListener('pointerdown', ev => {
      ev.preventDefault();
      g.setPointerCapture(ev.pointerId);
      document.body.classList.add('pv-drag');
      const move = e => set(window.innerWidth - e.clientX);
      const up = () => {
        g.removeEventListener('pointermove', move); g.removeEventListener('pointerup', up); g.removeEventListener('pointercancel', up);
        document.body.classList.remove('pv-drag'); persist();
      };
      g.addEventListener('pointermove', move); g.addEventListener('pointerup', up); g.addEventListener('pointercancel', up);
    });
    g.addEventListener('keydown', ev => {
      if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
      ev.preventDefault();
      set(width() + (ev.key === 'ArrowLeft' ? 32 : -32)); persist();
    });
    return g;
  }

  function build() {
    el.stats = h('span', { class: 'pvstats', 'aria-live': 'polite' });
    el.refresh = h('button', { class: 'btn sm', title: tr('Refaire le rendu maintenant'), onclick: () => { clearTimeout(timer); render(true); } }, tr('Rafraîchir'));
    el.zoomOut = h('button', { class: 'btn sm icon', title: tr('Dézoomer'), 'aria-label': tr('Dézoomer'), onclick: () => zoomBy(-1) }, '−');
    el.zoomIn = h('button', { class: 'btn sm icon', title: tr('Zoomer'), 'aria-label': tr('Zoomer'), onclick: () => zoomBy(1) }, '+');
    el.zoomLabel = h('button', { class: 'btn sm', title: tr('Ajuster à la largeur'), onclick: () => { if (st.zoom !== 1) { st.zoom = 1; persist(); applyZoom(); schedule(true); } } }, '100 %');
    el.spin = h('div', { class: 'pvspin', role: 'status', hidden: true }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), tr('Rendu en cours…'));
    el.err = h('pre', { class: 'pverr', role: 'alert', hidden: true });
    el.note = h('p', { class: 'pvnote', hidden: true });
    el.pages = h('div', { class: 'pvpages' });
    el.scope = h('p', { class: 'pvscope' });
    el.title = h('strong', null, tr('Aperçu PDF'));
    el.full = h('button', { class: 'btn sm', title: tr('Construire et ouvrir le PDF de tout le topo'), hidden: true, onclick: () => fullPDF() }, tr('PDF complet'));
    pane = h('aside', { class: 'pvpane', 'aria-label': tr('Aperçu PDF'), hidden: true },
      grip(),
      h('div', { class: 'pvhead' },
        el.title, el.stats, h('span', { class: 'sp' }),
        el.full, el.zoomOut, el.zoomLabel, el.zoomIn, el.refresh,
        h('button', { class: 'btn sm pvclose', title: tr('Fermer l\'aperçu (P ou Échap)'), 'aria-label': tr('Fermer l\'aperçu'), onclick: () => open(false) }, h('span', { 'aria-hidden': 'true' }, '×'), tr(' Fermer'))),
      el.scope, el.note, el.err,
      h('div', { class: 'pvbody' }, el.pages, el.spin));
    document.body.append(pane);
    applyZoom();
  }

  const SCOPE_NOTE = {
    sector: tr('Pages de ce secteur seul (brouillon non enregistré), sans numérotation.'),
    front: tr('Aperçu des premières pages seulement : couverture, présentation, crédits et table des sites (brouillon non enregistré). Le PDF complet est le bouton « PDF complet ».'),
    sample: tr('Un secteur du topo avec les valeurs en cours (brouillon non enregistré).'),
    page: tr('Cette page seule, telle qu\'elle sera dans le PDF (texte en cours, même non enregistré).'),
  };

  // superposé à la page : Échap le referme (à côté de la page, Échap garde son sens habituel dans l'éditeur)
  document.addEventListener('keydown', ev => {
    if (ev.key !== 'Escape' || !cfg || !st.open || !overlay() || document.querySelector('.modal') || document.querySelector('.menu')) return;
    ev.preventDefault(); open(false);
  });
  document.addEventListener('keydown', ev => {
    if (!cfg || ev.ctrlKey || ev.metaKey || ev.altKey || ev.key.toLowerCase() !== 'p') return;
    if (isTyping(ev.target) || document.querySelector('.modal')) return;
    ev.preventDefault();
    open(!st.open);
  });
  window.addEventListener('resize', () => { if (st.open && cfg) layout(); });

  return {
    /* Attache le panneau à la page courante ; renvoie le bouton à placer dans son en-tête. */
    attach(c) {
      if (noBuild()) return null;
      cfg = c;
      if (!pane) build();
      const kind = c.scope().split(':')[0];
      el.scope.textContent = SCOPE_NOTE[kind] || '';
      el.title.textContent = kind === 'front' ? tr('Aperçu des premières pages') : tr('Aperçu PDF');
      el.full.hidden = !fullPDFAvailable();
      // icône dessinée (le caractère ▤ manque dans bien des polices : bouton vide)
      const ico = sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' },
        sv('path', { d: 'M3.5 1.8h6l3 3v9.4h-9z' }), sv('path', { d: 'M9.5 1.8v3h3M5.5 8h5M5.5 10.5h5' }));
      btn = ibtn(ico, 'PDF', { c: 'c3 pvtoggle', aria: tr('Aperçu PDF à côté'), title: tr('Aperçu PDF fidèle du brouillon, à côté de la page (P)'), onclick: () => open(!st.open) });
      btn.setAttribute('aria-pressed', String(st.open));
      layout();
      // un secteur encore vide (ni photo ni voie) ne s'ouvre jamais sur l'aperçu tout seul
      if (st.open && c.empty && c.empty()) { st.open = false; persist(); layout(); btn.setAttribute('aria-pressed', 'false'); }
      if (st.open) { pane.hidden = false; render(false); }
      return btn;
    },
    /* L'état du brouillon a changé : nouveau rendu 800 ms après le dernier changement. */
    notify() { if (st.open && cfg) schedule(false); },
    refresh() { clearTimeout(timer); return render(true); },
    isOpen: () => st.open,
    toggle() { if (cfg) open(!st.open); },
  };
})();
