'use strict';
/* Panneau « Aperçu PDF » : rendu fidèle (Typst) du BROUILLON de la page courante,
   sans rien enregistrer. Chargé après edit.js (h, $, api, isTyping, toast) ; chaque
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
  const MIN_W = 260, DEBOUNCE = 800;
  const ZOOMS = [0.5, 0.75, 1, 1.25, 1.5, 2, 3];
  const st = { open: false, w: 520, zoom: 1 };
  try {
    const s = JSON.parse(localStorage.getItem(KEY) || '{}');
    if (typeof s.open === 'boolean') st.open = s.open;
    if (Number.isFinite(s.w)) st.w = Math.min(Math.max(s.w, MIN_W), 2000);
    if (ZOOMS.includes(s.zoom)) st.zoom = s.zoom;
  } catch (e) { /* stockage indisponible : valeurs par défaut */ }
  const persist = () => { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) { /* ignoré */ } };

  let cfg = null, pane = null, btn = null;
  let timer = 0, seq = 0, ctrl = null, lastKey = '', retry = 0;
  const el = {};

  const maxW = () => Math.max(MIN_W, window.innerWidth - 320);
  const width = () => Math.min(Math.max(st.w, MIN_W), maxW());
  function layout() {
    document.documentElement.style.setProperty('--pvw', st.open && cfg ? width() + 'px' : '0px');
    document.body.classList.toggle('pv-open', !!(st.open && cfg));
    if (btn) { btn.setAttribute('aria-pressed', String(st.open)); btn.classList.toggle('on', st.open); }
  }

  function setBusy(b) {
    el.spin.hidden = !b;
    pane.setAttribute('aria-busy', String(b));
    el.refresh.disabled = b;
  }
  function setError(msg) { el.err.textContent = msg || ''; el.err.hidden = !msg; }
  function setNote(msg) { el.note.textContent = msg || ''; el.note.hidden = !msg; }
  function setStats(pages, ms) { el.stats.textContent = pages == null ? '' : `${pages} page${pages > 1 ? 's' : ''} · ${(ms / 1000).toFixed(1)} s`; }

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
    if (d === null) { setNote('Corrigez les erreurs du formulaire pour mettre l\'aperçu à jour.'); return; }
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
        const im = h('img', { alt: 'Page ' + (i + 1) + ' de l\'aperçu', draggable: false });
        im.loaded = new Promise((ok, ko) => {
          im.addEventListener('load', ok, { once: true });
          im.addEventListener('error', () => ko(new Error('image d\'aperçu illisible')), { once: true });
        });
        im.src = u;
        return im;
      });
      await Promise.all(imgs.map(im => im.loaded));
      if (my !== seq) return;
      el.pages.replaceChildren(...imgs.map(im => h('figure', { class: 'pvpage' }, im)));
      applyZoom();
      setStats(res.pages.length, res.ms);
      setNote(res.truncated ? 'Aperçu limité aux premières pages.' : '');
      setBusy(false);
    } catch (e) {
      if (my !== seq) return; // remplacée par une requête plus récente
      if (e.name === 'AbortError') return;
      if (e.status === 409) { lastKey = ''; setBusy(false); return; } // annulée côté serveur
      lastKey = ''; // à réessayer au prochain changement
      setBusy(false);
      if (e.status === 429) { setError('Trop de demandes : nouvel essai dans un instant…'); schedule(true, 2500); return; }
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
    const g = h('div', { class: 'pvgrip', role: 'separator', 'aria-orientation': 'vertical', 'aria-label': 'Largeur de l\'aperçu (flèches gauche / droite)', tabindex: 0 });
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
    el.refresh = h('button', { class: 'btn sm', title: 'Refaire le rendu maintenant', onclick: () => { clearTimeout(timer); render(true); } }, 'Rafraîchir');
    el.zoomOut = h('button', { class: 'btn sm icon', title: 'Dézoomer', 'aria-label': 'Dézoomer', onclick: () => zoomBy(-1) }, '−');
    el.zoomIn = h('button', { class: 'btn sm icon', title: 'Zoomer', 'aria-label': 'Zoomer', onclick: () => zoomBy(1) }, '+');
    el.zoomLabel = h('button', { class: 'btn sm', title: 'Ajuster à la largeur', onclick: () => { if (st.zoom !== 1) { st.zoom = 1; persist(); applyZoom(); schedule(true); } } }, '100 %');
    el.spin = h('div', { class: 'pvspin', role: 'status', hidden: true }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), 'Rendu en cours…');
    el.err = h('pre', { class: 'pverr', role: 'alert', hidden: true });
    el.note = h('p', { class: 'pvnote', hidden: true });
    el.pages = h('div', { class: 'pvpages' });
    el.scope = h('p', { class: 'pvscope' });
    pane = h('aside', { class: 'pvpane', 'aria-label': 'Aperçu PDF', hidden: true },
      grip(),
      h('div', { class: 'pvhead' },
        h('strong', null, 'Aperçu PDF'), el.stats, h('span', { class: 'sp' }),
        el.zoomOut, el.zoomLabel, el.zoomIn, el.refresh,
        h('button', { class: 'btn sm icon', title: 'Fermer (P)', 'aria-label': 'Fermer l\'aperçu', onclick: () => open(false) }, '×')),
      el.scope, el.note, el.err,
      h('div', { class: 'pvbody' }, el.pages, el.spin));
    document.body.append(pane);
    applyZoom();
  }

  const SCOPE_NOTE = {
    sector: 'Pages de ce secteur seul (brouillon non enregistré), sans numérotation.',
    front: 'Couverture, présentation et crédits (brouillon non enregistré).',
    sample: 'Un secteur du topo avec les valeurs en cours (brouillon non enregistré).',
  };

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
      cfg = c;
      if (!pane) build();
      el.scope.textContent = SCOPE_NOTE[c.scope().split(':')[0]] || '';
      btn = h('button', { class: 'btn pvtoggle', title: 'Aperçu PDF fidèle du brouillon (P)', 'aria-pressed': String(st.open), onclick: () => open(!st.open) }, 'Aperçu PDF');
      layout();
      if (st.open) { pane.hidden = false; render(false); }
      return btn;
    },
    /* L'état du brouillon a changé : nouveau rendu 800 ms après le dernier changement. */
    notify() { if (st.open && cfg) schedule(false); },
    refresh() { clearTimeout(timer); return render(true); },
    isOpen: () => st.open,
  };
})();
