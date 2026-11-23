'use strict';
/* Éditeur de tracés — JS sans dépendance. Le lissage des courbes est calculé
   par le serveur (/api/smooth, internal/geom) : même rendu que le PDF et le site. */

// ---------- utilitaires ----------
const $ = (sel, el = document) => el.querySelector(sel);
const SVGNS = 'http://www.w3.org/2000/svg';

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k in el && k !== 'list') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(c));
  return el;
}
const esc = s => String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

async function api(url, opts) {
  const r = await fetch(url, opts);
  let j = null;
  try { j = await r.json(); } catch (e) { /* corps non JSON */ }
  if (!r.ok) throw Object.assign(new Error((j && j.error) || r.statusText), { status: r.status });
  return j;
}

function toast(msg, kind) {
  let box = $('#toasts');
  if (!box) { box = h('div', { id: 'toasts', 'aria-live': 'polite' }); document.body.append(box); }
  const t = h('div', { class: 'toast ' + (kind || '') }, msg);
  box.append(t);
  setTimeout(() => t.remove(), kind === 'err' ? 7000 : 2600);
}

const isTyping = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);

let topo = null; // /api/topo

// ---------- routage ----------
(async function main() {
  try { topo = await api('/api/topo'); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Impossible de charger le topo : ' + e.message));
    return;
  }
  const m = location.pathname.match(/^\/edit\/([^/]+)\/?$/);
  if (m) await editorPage(decodeURIComponent(m[1])); else pickerPage();
})();

// ---------- sélecteur de secteur ----------
function pickerPage() {
  document.title = 'Éditeur — ' + topo.title;
  const app = $('#app');
  app.className = '';
  const cards = topo.sectors.map(s => h('a', { class: 'card', href: '/edit/' + encodeURIComponent(s.slug) },
    h('div', { class: 'thumb', style: s.cover ? { backgroundImage: `url("${s.cover}")` } : {} }),
    h('div', { class: 'body' },
      h('h2', null, s.name),
      h('div', { class: 'meta' }, `${s.routes} voie${s.routes > 1 ? 's' : ''} · ${s.drawn} tracée${s.drawn > 1 ? 's' : ''} · ${s.photos} photo${s.photos > 1 ? 's' : ''}`),
      h('div', { class: 'bar' }, h('i', { style: { width: (s.routes ? 100 * s.drawn / s.routes : 0) + '%' } })))));
  app.replaceChildren(h('div', { class: 'picker' },
    h('header', null,
      h('h1', null, topo.title),
      h('span', { class: 'sub' }, 'Éditeur de tracés — choisissez un secteur'),
      h('a', { class: 'btn', href: '/', target: '_blank' }, 'Aperçu du site'),
      topo.pdf ? h('a', { class: 'btn', href: '/topo.pdf', target: '_blank' }, 'PDF') : null),
    topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
    h('div', { class: 'cards' }, cards)));
}

// ---------- éditeur ----------
async function editorPage(slug) {
  let data;
  try { data = await api('/api/sector/' + encodeURIComponent(slug)); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Secteur introuvable : ' + slug + ' — ', h('a', { href: '/edit' }, 'retour')));
    return;
  }
  document.title = data.name + ' — éditeur';

  // ----- état -----
  let uid = 1;
  const S = {
    slug, mtime: data.mtime, name: '', description: '', photos: data.photos, routes: [],
    photoId: null, sel: null, selPt: null, hoverPt: null,
    view: { s: 1, tx: 0, ty: 0 }, undo: [], redo: [], origById: new Map(), savedJSON: '',
    buf: '', bufTimer: 0, space: false, typing: false, saving: false, extChanged: false, W: 1, H: 1,
  };
  const grades = new Map(); // cotation -> {band,color,text}
  const pathCache = new Map(); // clé de tracé -> chemin SVG
  const lastD = new Map(); // id de voie -> dernier chemin connu
  let inflight = false, queued = false;

  function loadFrom(d) {
    S.name = d.name; S.description = d.description; S.mtime = d.mtime; S.photos = d.photos;
    S.origById = new Map();
    S.routes = d.routes.map((r, i) => {
      const id = uid++;
      S.origById.set(id, i);
      grades.set(r.grade, { band: r.band, color: r.color, text: r.text });
      return { id, num: r.num, name: r.name, grade: r.grade, description: r.description, openers: r.openers, status: r.status, length: r.length, pitches: r.pitches, band: r.band, color: r.color, text: r.text, line: r.line };
    });
  }
  loadFrom(data);

  const payload = () => ({
    name: S.name, description: S.description,
    routes: S.routes.map(r => ({
      orig: S.origById.has(r.id) ? S.origById.get(r.id) : -1,
      num: r.num, name: r.name, grade: r.grade, description: r.description, openers: r.openers,
      status: r.status, length: r.length || 0, line: r.line,
    })),
  });
  const payloadJSON = () => JSON.stringify(payload());
  S.savedJSON = payloadJSON();
  const dirty = () => payloadJSON() !== S.savedJSON;

  const route = id => S.routes.find(r => r.id === id) || null;
  const selRoute = () => route(S.sel);
  const photo = () => S.photos.find(p => p.id === S.photoId) || null;
  S.photoId = (() => {
    const first = S.routes.find(r => r.line && S.photos.some(p => p.id === r.line.photo));
    return first ? first.line.photo : (S.photos[0] && S.photos[0].id) || null;
  })();

  // ----- historique -----
  const snap = () => JSON.stringify({ name: S.name, description: S.description, routes: S.routes, sel: S.sel });
  function restore(js) {
    const d = JSON.parse(js);
    S.name = d.name; S.description = d.description; S.routes = d.routes;
    S.sel = S.routes.some(r => r.id === d.sel) ? d.sel : null;
    S.selPt = null; S.hoverPt = null;
    renderAll();
  }
  function pushHistory() {
    S.undo.push(snap());
    if (S.undo.length > 300) S.undo.shift();
    S.redo = [];
    updateStatus();
  }
  function undo() {
    if (!S.undo.length) return toast('Rien à annuler');
    S.redo.push(snap()); restore(S.undo.pop());
  }
  function redo() {
    if (!S.redo.length) return toast('Rien à rétablir');
    S.undo.push(snap()); restore(S.redo.pop());
  }

  // ----- DOM -----
  const app = $('#app');
  const el = {};
  el.status = h('span', { class: 'status' });
  el.save = h('button', { class: 'btn primary', title: 'Enregistrer (Ctrl+S)', onclick: () => save() }, 'Enregistrer');
  el.undo = h('button', { class: 'btn icon', title: 'Annuler (Ctrl+Z)', onclick: undo }, '↶');
  el.redo = h('button', { class: 'btn icon', title: 'Rétablir (Ctrl+Maj+Z)', onclick: redo }, '↷');
  el.photoSel = h('select', { title: 'Photo', onchange: ev => setPhoto(ev.target.value) });
  el.upload = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadPhoto });
  el.banner = h('div');
  el.sectorSel = h('select', { title: 'Secteur', onchange: ev => { if (guardLeave()) location.href = '/edit/' + encodeURIComponent(ev.target.value); else ev.target.value = slug; } },
    topo.sectors.map(s => h('option', { value: s.slug, selected: s.slug === slug }, s.name)));

  el.top = h('div', { class: 'topbar' },
    h('a', { class: 'brand', href: '/edit', title: 'Tous les secteurs', onclick: ev => { if (!guardLeave()) ev.preventDefault(); } }, topo.title),
    el.sectorSel, el.photoSel,
    h('button', { class: 'btn', title: 'Ajouter une photo au secteur', onclick: () => el.upload.click() }, '+ Photo'), el.upload,
    h('span', { class: 'sp' }), el.status, el.undo, el.redo,
    h('a', { class: 'btn', href: '/secteurs/' + encodeURIComponent(slug) + '.html', target: '_blank', title: 'Aperçu du site' }, 'Aperçu'),
    el.save,
    h('button', { class: 'btn icon', title: 'Raccourcis (?)', onclick: toggleHelp }, '?'));

  el.img = h('img', { alt: '', draggable: false });
  el.ov = document.createElementNS(SVGNS, 'svg');
  el.ov.id = 'ov';
  el.world = h('div', { id: 'world' }, el.img, el.ov);
  el.zoom = h('span', { class: 'zoom' }, '100%');
  el.bufbox = h('span', { class: 'buf', hidden: true });
  el.hint = h('div', { class: 'hint' });
  el.empty = h('div', { class: 'empty', hidden: true }, 'Ce secteur n\'a pas de photo : ajoutez-en une avec « + Photo ».');
  el.stage = h('div', { id: 'stage' }, el.world, el.empty,
    h('div', { class: 'hud' },
      h('button', { class: 'btn', title: 'Zoom −', onclick: () => zoomBy(1 / 1.3) }, '−'), el.zoom,
      h('button', { class: 'btn', title: 'Zoom +', onclick: () => zoomBy(1.3) }, '+'),
      h('button', { class: 'btn', title: 'Ajuster à la fenêtre (F)', onclick: fit }, 'Ajuster'), el.bufbox),
    el.hint);

  el.sname = h('input', { type: 'text', oninput: ev => field(() => { S.name = ev.target.value; }) });
  el.sdesc = h('textarea', { rows: 3, oninput: ev => field(() => { S.description = ev.target.value; }) });
  el.list = h('ul', { id: 'routes', role: 'listbox', 'aria-label': 'Voies' });
  el.form = h('div', { class: 'form' });
  el.side = h('aside', { class: 'side' },
    h('details', { class: 'sector' }, h('summary', null, 'Secteur'),
      h('label', null, 'Nom', el.sname), h('label', null, 'Description (Markdown)', el.sdesc)),
    h('div', { class: 'listhead' }, h('span', null, 'Voies'),
      h('button', { class: 'btn sm', onclick: addRoute, title: 'Ajouter une voie (après la sélection)' }, '+ Voie')),
    el.list, el.form);

  el.editor = h('div', { class: 'editor' }, el.top, el.banner, h('div', { class: 'main' }, el.stage, el.side));
  app.replaceChildren(el.editor);

  // ----- état & statut -----
  function updateStatus() {
    const d = dirty();
    el.status.className = 'status ' + (S.saving ? '' : d ? 'dirty' : 'ok');
    el.status.textContent = S.saving ? 'Enregistrement…' : d ? '● Modifications non enregistrées' : '✓ Enregistré';
    el.save.disabled = S.saving || !d;
    el.undo.disabled = !S.undo.length;
    el.redo.disabled = !S.redo.length;
    document.title = (d ? '● ' : '') + S.name + ' — éditeur';
  }
  function guardLeave() { return !dirty() || confirm('Des modifications ne sont pas enregistrées. Quitter quand même ?'); }
  window.addEventListener('beforeunload', ev => { if (dirty()) { ev.preventDefault(); ev.returnValue = ''; } });

  // field : modification d'un champ de formulaire (un seul point d'historique par séance de saisie)
  function field(fn) {
    if (!S.typing) { pushHistory(); S.typing = true; }
    fn();
    renderList(); renderSvg(); updateStatus();
  }
  document.addEventListener('focusout', () => { S.typing = false; });

  // ----- vue (zoom / pan) -----
  function applyView() {
    const v = S.view;
    el.world.style.transform = `translate(${v.tx}px, ${v.ty}px) scale(${v.s})`;
    el.zoom.textContent = Math.round(v.s * 100) + '%';
  }
  function fit() {
    const r = el.stage.getBoundingClientRect();
    const s = Math.min(r.width / S.W, r.height / S.H) * 0.97;
    S.view = { s, tx: (r.width - S.W * s) / 2, ty: (r.height - S.H * s) / 2 };
    applyView(); renderSvg();
  }
  function zoomAt(f, cx, cy) {
    const v = S.view;
    const ns = Math.max(0.02, Math.min(12, v.s * f));
    f = ns / v.s;
    v.tx = cx - (cx - v.tx) * f; v.ty = cy - (cy - v.ty) * f; v.s = ns;
    applyView(); scheduleSvg();
  }
  function zoomBy(f) { const r = el.stage.getBoundingClientRect(); zoomAt(f, r.width / 2, r.height / 2); }
  el.stage.addEventListener('wheel', ev => {
    ev.preventDefault();
    const r = el.stage.getBoundingClientRect();
    zoomAt(Math.exp(-ev.deltaY * (ev.deltaMode === 1 ? 0.05 : 0.0015)), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  new ResizeObserver(() => scheduleSvg()).observe(el.stage);

  function setPhoto(id) {
    S.photoId = id;
    const r = selRoute();
    if (r && r.line && r.line.photo !== id) { S.sel = null; S.selPt = null; }
    loadPhoto();
    renderAll();
  }
  function loadPhoto() {
    const p = photo();
    el.empty.hidden = !!p;
    el.photoSel.replaceChildren(...S.photos.map((q, i) => h('option', { value: q.id, selected: q.id === S.photoId }, q.caption ? `${i + 1}. ${q.caption}` : `Photo ${i + 1} (${q.id})`)));
    el.photoSel.hidden = S.photos.length < 2;
    if (!p) { el.img.removeAttribute('src'); return; }
    S.W = p.w || 1000; S.H = p.h || 1000;
    sizeWorld();
    el.img.onload = () => {
      if (!p.w) { S.W = el.img.naturalWidth; S.H = el.img.naturalHeight; sizeWorld(); }
      fit();
    };
    el.img.src = p.url;
    fit();
  }
  function sizeWorld() {
    el.world.style.width = S.W + 'px'; el.world.style.height = S.H + 'px';
    el.ov.setAttribute('viewBox', `0 0 ${S.W} ${S.H}`);
  }
  const toNorm = ev => {
    const r = el.world.getBoundingClientRect();
    return [(ev.clientX - r.left) / r.width, (ev.clientY - r.top) / r.height];
  };
  const clamp01 = x => Math.max(0, Math.min(1, x));
  const r4 = x => Math.round(x * 1e4) / 1e4;

  // ----- lissage serveur -----
  const lineKey = l => S.photoId + '|' + JSON.stringify(l.points);
  function ensurePaths() {
    if (inflight) { queued = true; return; }
    const need = {};
    let n = 0;
    for (const r of S.routes) {
      const l = r.line;
      if (!l || l.photo !== S.photoId || l.points.length < 2) continue;
      const k = lineKey(l);
      if (!pathCache.has(k)) { need[k] = l.points; n++; }
    }
    if (!n) return;
    inflight = true;
    api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines: need }) })
      .then(res => {
        if (pathCache.size > 3000) pathCache.clear();
        for (const [k, d] of Object.entries(res)) pathCache.set(k, d);
      })
      .catch(e => toast('Lissage : ' + e.message, 'err'))
      .finally(() => { inflight = false; renderSvg(); if (queued) { queued = false; ensurePaths(); } });
  }
  function polyD(l) { return 'M' + l.points.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L'); }
  function pathOf(r) {
    const l = r.line;
    if (l.points.length < 2) return '';
    const d = pathCache.get(lineKey(l));
    if (d != null) { lastD.set(r.id, d); return d; }
    return lastD.get(r.id) || polyD(l);
  }

  // ----- rendu SVG -----
  let svgQueued = false;
  function scheduleSvg() { if (!svgQueued) { svgQueued = true; requestAnimationFrame(() => { svgQueued = false; renderSvg(); }); } }

  function renderSvg() {
    if (!photo()) { el.ov.innerHTML = ''; return; }
    ensurePaths();
    const k = 1 / S.view.s;
    const sel = S.sel;
    const out = [];
    const routes = S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length > 0);
    routes.sort((a, b) => (a.id === sel) - (b.id === sel));
    for (const r of routes) {
      const l = r.line, isSel = r.id === sel, dim = sel != null && !isSel;
      const col = r.color || '#7d7d7d';
      const w = isSel ? 4.5 : 3, wh = w + 3;
      const dash = r.status === 'project' ? ` stroke-dasharray="${8 * k} ${6 * k}"` : '';
      out.push(`<g opacity="${dim ? 0.4 : 1}">`);
      if (l.points.length >= 2) {
        const d = pathOf(r);
        out.push(`<path class="hit" data-route="${r.id}" d="${d}" stroke-width="${16 * k}" stroke-linecap="round"/>`);
        out.push(`<path d="${d}" fill="none" stroke="#fff" stroke-width="${wh * k}" stroke-linecap="round" stroke-linejoin="round"/>`);
        out.push(`<path d="${d}" fill="none" stroke="${col}" stroke-width="${w * k}" stroke-linecap="round" stroke-linejoin="round"${dash}/>`);
      }
      // relais : points marqués + dernier point
      const rel = new Set(l.belays); rel.add(l.points.length - 1);
      for (const i of rel) {
        const p = l.points[i]; if (!p) continue;
        out.push(`<circle cx="${p[0] * S.W}" cy="${p[1] * S.H}" r="${(isSel ? 6 : 5) * k}" fill="${col}" stroke="#fff" stroke-width="${2 * k}"/>`);
      }
      // pastille numérotée
      const lp = l.label || l.points[0];
      const bx = lp[0] * S.W, by = lp[1] * S.H, br = 11 * k;
      out.push(`<g class="badge" data-badge="${r.id}"><circle cx="${bx}" cy="${by}" r="${br}" fill="${col}" stroke="#fff" stroke-width="${2 * k}"/>` +
        `<text x="${bx}" y="${by}" fill="${r.text || '#fff'}" font-size="${(String(r.num).length > 2 ? 9 : 12) * k}">${esc(r.num)}</text></g>`);
      if (isSel) {
        l.points.forEach((p, i) => {
          const cx = p[0] * S.W, cy = p[1] * S.H;
          const active = i === S.selPt, hov = i === S.hoverPt, bel = rel.has(i);
          const rr = (active || hov ? 8 : 6) * k;
          out.push(`<circle class="pt" data-pt="${i}" cx="${cx}" cy="${cy}" r="${rr}" fill="${active ? col : '#fff'}" stroke="${active ? '#fff' : col}" stroke-width="${2.5 * k}"/>`);
          if (bel) out.push(`<circle cx="${cx}" cy="${cy}" r="${(rr + 4 * k)}" fill="none" stroke="#fff" stroke-width="${1.5 * k}" pointer-events="none"/>`);
        });
      }
      out.push('</g>');
    }
    el.ov.innerHTML = out.join('');
  }

  // ----- liste & formulaire -----
  function lineTag(r) {
    if (!r.line || r.line.points.length < 2) return h('span', { class: 'tag noline', title: r.line ? 'tracé incomplet (< 2 points)' : 'pas de tracé' }, r.line ? '1 pt' : '∅ pas de tracé');
    if (r.line.photo !== S.photoId) {
      const i = S.photos.findIndex(p => p.id === r.line.photo);
      return h('span', { class: 'tag', title: 'tracée sur une autre photo' }, 'photo ' + (i + 1));
    }
    return null;
  }
  function renderList() {
    el.list.replaceChildren(...S.routes.map(r => h('li', {
      class: r.id === S.sel ? 'sel' : '', role: 'option', 'aria-selected': r.id === S.sel, 'data-id': r.id, title: r.description || '',
      onclick: () => selectRoute(r.id),
    },
      h('span', { class: 'pill', style: { background: r.color, color: r.text } }, r.num),
      h('span', { class: 'nm' }, r.name || '(sans nom)'),
      lineTag(r),
      r.status === 'project' ? h('span', { class: 'tag', title: 'projet' }, 'projet') : null,
      r.status === 'closed' ? h('span', { class: 'tag', title: 'fermée' }, 'fermée') : null,
      h('span', { class: 'gr' }, r.grade || ''))));
    const li = $('li.sel', el.list);
    if (li) li.scrollIntoView({ block: 'nearest' });
  }

  let gradeTimer = 0;
  async function fetchGrade(g) {
    if (grades.has(g)) return grades.get(g);
    const info = await api('/api/grade?g=' + encodeURIComponent(g));
    grades.set(g, info);
    return info;
  }
  function applyGrade(r) {
    const g = grades.get(r.grade);
    if (g) { r.band = g.band; r.color = g.color; r.text = g.text; }
  }

  function renderForm() {
    const r = selRoute();
    if (!r) {
      el.form.replaceChildren(h('h3', null, 'Voie'), h('p', { style: { color: 'var(--muted)', margin: '.3rem 0' } },
        'Sélectionnez une voie dans la liste (ou tapez son numéro puis Entrée), puis cliquez sur la photo pour tracer.'),
        h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: addRoute }, '+ Ajouter une voie')));
      return;
    }
    const bind = (prop, conv) => ev => field(() => { r[prop] = conv ? conv(ev.target.value) : ev.target.value; });
    const gbadge = h('span', { class: 'gradebadge', style: { background: r.color } });
    const idx = S.routes.indexOf(r);
    el.form.replaceChildren(...[
      h('h3', null, 'Voie sélectionnée'),
      h('div', { class: 'row' },
        h('label', null, 'Num', h('input', { type: 'text', value: r.num, id: 'f-num', oninput: bind('num') })),
        h('label', null, 'Nom', h('input', { type: 'text', value: r.name, id: 'f-name', oninput: bind('name') })),
        h('label', null, 'Cotation', gbadge, h('input', {
          type: 'text', value: r.grade, id: 'f-grade', oninput: ev => {
            field(() => { r.grade = ev.target.value.trim(); applyGrade(r); });
            clearTimeout(gradeTimer);
            gradeTimer = setTimeout(async () => {
              try { const g = await fetchGrade(r.grade); applyGrade(r); gbadge.style.background = g.color; renderList(); renderSvg(); } catch (e) { /* ignoré */ }
            }, 250);
          },
        }))),
      h('div', { class: 'row2' },
        h('label', null, 'Statut', h('select', { onchange: bind('status') },
          [['', 'normale'], ['project', 'projet'], ['closed', 'fermée']].map(([v, t]) => h('option', { value: v, selected: v === (r.status || '') }, t)))),
        h('label', null, 'Longueur (m)', h('input', { type: 'number', min: 0, step: 1, value: r.length || '', oninput: bind('length', v => parseInt(v, 10) || 0) }))),
      h('label', null, 'Ouvreurs (séparés par des virgules)', h('input', { type: 'text', value: r.openers.join(', '), oninput: bind('openers', v => v.split(',').map(x => x.trim()).filter(Boolean)) })),
      h('label', null, 'Description', h('textarea', { rows: 3, value: r.description, oninput: bind('description') })),
      r.pitches ? h('p', { style: { color: 'var(--muted)', fontSize: '12px' } }, `${r.pitches} longueur(s) définie(s) dans le YAML (conservées).`) : null,
      h('div', { class: 'actions' },
        h('button', { class: 'btn sm', onclick: () => moveRoute(-1), disabled: idx === 0, title: 'Monter' }, '↑'),
        h('button', { class: 'btn sm', onclick: () => moveRoute(1), disabled: idx === S.routes.length - 1, title: 'Descendre' }, '↓'),
        h('button', { class: 'btn sm', onclick: addRoute }, '+ Voie'),
        r.line && r.line.label ? h('button', { class: 'btn sm', onclick: resetLabel, title: 'Remettre la pastille au pied de la voie' }, 'Pastille ⟲') : null,
        r.line ? h('button', { class: 'btn sm', onclick: clearLine }, 'Effacer le tracé') : null,
        h('button', { class: 'btn sm danger', onclick: deleteRoute }, 'Supprimer la voie'))].filter(Boolean));
  }
  function renderAll() {
    el.sname.value = S.name; el.sdesc.value = S.description;
    renderList(); renderForm(); renderSvg(); updateHint(); updateStatus();
  }
  function updateHint() {
    const r = selRoute();
    el.hint.textContent = !r ? 'Sélectionnez une voie : liste, ou numéro + Entrée, ou Alt-clic sur son tracé'
      : (!r.line || !r.line.points.length) ? `Voie ${r.num} : cliquez sur la photo du pied vers le sommet`
        : 'Clic : ajouter · Maj-clic : insérer · glisser : déplacer · clic droit : retirer · B : relais';
  }

  // ----- actions sur les voies -----
  function selectRoute(id) {
    S.sel = id; S.selPt = null; S.hoverPt = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== S.photoId && S.photos.some(p => p.id === r.line.photo)) { S.photoId = r.line.photo; loadPhoto(); }
    renderList(); renderForm(); renderSvg(); updateHint();
  }
  function deselect() { S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); updateHint(); }

  function nextNum() {
    const used = new Set(S.routes.map(r => r.num));
    const ints = S.routes.map(r => parseInt(r.num, 10)).filter(n => !isNaN(n));
    let n = (ints.length ? Math.max(...ints) : 0) + 1;
    while (used.has(String(n))) n++;
    return String(n);
  }
  function addRoute() {
    pushHistory();
    const nr = { id: uid++, num: nextNum(), name: 'Nouvelle voie', grade: '', description: '', openers: [], status: '', length: 0, pitches: 0, band: '?', color: (topo.bands.find(b => b.key === '?') || {}).color || '#7d7d7d', text: '#ffffff', line: null };
    applyGrade(nr);
    const i = S.routes.findIndex(r => r.id === S.sel);
    S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
    selectRoute(nr.id);
    updateStatus();
    const inp = $('#f-name'); if (inp) { inp.focus(); inp.select(); }
  }
  function deleteRoute() {
    const r = selRoute(); if (!r) return;
    if (!confirm(`Supprimer la voie « ${r.num} — ${r.name} » ?`)) return;
    pushHistory();
    S.routes = S.routes.filter(x => x.id !== r.id);
    deselect(); updateStatus();
  }
  function moveRoute(d) {
    const i = S.routes.findIndex(r => r.id === S.sel), j = i + d;
    if (i < 0 || j < 0 || j >= S.routes.length) return;
    pushHistory();
    [S.routes[i], S.routes[j]] = [S.routes[j], S.routes[i]];
    renderList(); renderForm(); updateStatus();
  }
  function clearLine() { const r = selRoute(); if (!r) return; pushHistory(); r.line = null; S.selPt = null; renderAll(); }
  function resetLabel() { const r = selRoute(); if (!r || !r.line) return; pushHistory(); r.line.label = null; renderAll(); }

  // ----- actions sur les points -----
  function ensureLine(r) {
    if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], label: null };
    return r.line;
  }
  function addPoint(ev, shift) {
    const r = selRoute();
    if (!r) return toast('Sélectionnez d\'abord une voie');
    const [x, y] = toNorm(ev);
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    const l = r.line;
    if (l && l.points.length && l.photo !== S.photoId) return toast('Le tracé de cette voie est sur une autre photo', 'warn');
    pushHistory();
    const line = ensureLine(r);
    line.photo = S.photoId;
    const p = [r4(x), r4(y)];
    let at = line.points.length;
    if (shift && line.points.length >= 2) {
      let best = Infinity;
      for (let i = 0; i < line.points.length - 1; i++) {
        const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
        if (d < best) { best = d; at = i + 1; }
      }
    }
    line.points.splice(at, 0, p);
    line.belays = line.belays.map(b => (b >= at ? b + 1 : b));
    S.selPt = at;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  function distSeg(px, py, ax, ay, bx, by) {
    const dx = bx - ax, dy = by - ay, L = dx * dx + dy * dy;
    const t = L ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / L)) : 0;
    return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
  }
  function removePoint(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return;
    pushHistory();
    const l = r.line;
    l.points.splice(i, 1);
    l.belays = l.belays.filter(b => b !== i).map(b => (b > i ? b - 1 : b));
    if (!l.points.length) r.line = null;
    S.selPt = null; S.hoverPt = null;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  function toggleBelay(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return toast('Survolez ou sélectionnez un point de la voie');
    if (i === r.line.points.length - 1) return toast('Le dernier point est toujours un relais');
    pushHistory();
    const l = r.line;
    l.belays = l.belays.includes(i) ? l.belays.filter(b => b !== i) : [...l.belays, i].sort((a, b) => a - b);
    renderSvg(); updateStatus();
  }

  // ----- pointeur -----
  let down = null;
  const panning = () => S.space;
  el.stage.addEventListener('contextmenu', ev => {
    ev.preventDefault();
    const pt = ev.target.closest && ev.target.closest('[data-pt]');
    if (pt) removePoint(+pt.dataset.pt);
  });
  el.stage.addEventListener('pointerdown', ev => {
    if (!photo()) return;
    if (ev.button === 2) return;
    el.stage.setPointerCapture(ev.pointerId);
    down = { x: ev.clientX, y: ev.clientY, moved: false, target: ev.target, shift: ev.shiftKey, alt: ev.altKey || ev.ctrlKey || ev.metaKey, type: 'bg', ev };
    if (ev.button === 1 || (ev.button === 0 && panning())) {
      ev.preventDefault();
      down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
      return;
    }
    if (ev.button !== 0) { down = null; return; }
    const t = ev.target.closest ? ev.target : ev.target.parentNode;
    const pt = t.closest('[data-pt]'), bd = t.closest('[data-badge]');
    if (pt) { down.type = 'pt'; down.idx = +pt.dataset.pt; S.selPt = down.idx; renderSvg(); }
    else if (bd) { down.type = 'badge'; down.id = +bd.dataset.badge; }
  });
  el.stage.addEventListener('pointermove', ev => {
    if (!down) {
      const pt = ev.target.closest && ev.target.closest('[data-pt]');
      const i = pt ? +pt.dataset.pt : null;
      if (i !== S.hoverPt) { S.hoverPt = i; renderSvg(); }
      return;
    }
    const dx = ev.clientX - down.x, dy = ev.clientY - down.y;
    if (!down.moved && Math.hypot(dx, dy) > 3) {
      down.moved = true;
      if (down.type === 'pt' || down.type === 'badge') pushHistory();
    }
    if (!down.moved) return;
    if (down.type === 'pan') {
      S.view.tx = down.tx + dx; S.view.ty = down.ty + dy; applyView();
    } else if (down.type === 'pt') {
      const r = selRoute(); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.points[down.idx] = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    } else if (down.type === 'badge') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.label = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    }
  });
  const endPointer = ev => {
    el.stage.classList.remove('panning');
    const d = down; down = null;
    if (!d) return;
    if (d.type === 'pt') { renderSvg(); updateHint(); return; }
    if (d.type === 'badge') {
      if (!d.moved) selectRoute(d.id); else { renderForm(); renderSvg(); }
      return;
    }
    if (d.type === 'pan' || d.moved) return;
    // clic sur le fond ou sur un tracé
    const t = d.target.closest ? d.target : d.target.parentNode;
    const hit = t.closest('[data-route]');
    if (hit && (S.sel == null || d.alt)) { selectRoute(+hit.dataset.route); return; }
    if (S.sel == null) return toast('Sélectionnez d\'abord une voie (liste ou numéro + Entrée)');
    addPoint(d.ev, d.shift);
  };
  el.stage.addEventListener('pointerup', endPointer);
  el.stage.addEventListener('pointercancel', () => { down = null; el.stage.classList.remove('panning'); });
  el.stage.addEventListener('pointerleave', () => { if (S.hoverPt != null && !down) { S.hoverPt = null; renderSvg(); } });

  // ----- clavier -----
  function setBuf(b) {
    S.buf = b;
    clearTimeout(S.bufTimer);
    el.bufbox.hidden = !b;
    el.bufbox.textContent = '→ ' + b;
    if (b) S.bufTimer = setTimeout(() => setBuf(''), 3000);
  }
  document.addEventListener('keyup', ev => { if (ev.code === 'Space') { S.space = false; el.stage.classList.remove('pan'); } });
  window.addEventListener('blur', () => { S.space = false; el.stage.classList.remove('pan'); });
  document.addEventListener('keydown', ev => {
    const mod = ev.ctrlKey || ev.metaKey;
    const k = ev.key;
    if (mod && (k === 's' || k === 'S')) { ev.preventDefault(); save(); return; }
    if (ev.key === 'Escape' && $('.modal')) { closeHelp(); return; }
    if (isTyping(ev.target)) { if (k === 'Escape') ev.target.blur(); return; }
    if (mod && (k === 'z' || k === 'Z')) { ev.preventDefault(); ev.shiftKey ? redo() : undo(); return; }
    if (mod && (k === 'y' || k === 'Y')) { ev.preventDefault(); redo(); return; }
    if (mod || ev.altKey) return;
    if (ev.code === 'Space') { ev.preventDefault(); S.space = true; el.stage.classList.add('pan'); return; }
    if (k === '?') { toggleHelp(); return; }
    if (k === 'Escape') {
      if (S.buf) setBuf(''); else if (S.selPt != null) { S.selPt = null; renderSvg(); } else if (S.sel != null) deselect();
      return;
    }
    if (k === 'Enter') {
      if (S.buf) {
        const q = S.buf.toLowerCase();
        const r = S.routes.find(x => String(x.num).toLowerCase() === q);
        setBuf('');
        if (r) selectRoute(r.id); else toast('Pas de voie numéro ' + q);
      }
      return;
    }
    if (k === 'Backspace' && S.buf) { ev.preventDefault(); setBuf(S.buf.slice(0, -1)); return; }
    if (k === 'Delete' || k === 'Backspace') {
      ev.preventDefault();
      removePoint(S.hoverPt != null ? S.hoverPt : S.selPt);
      return;
    }
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      ev.preventDefault();
      if (!S.routes.length) return;
      const i = S.routes.findIndex(r => r.id === S.sel);
      const j = i < 0 ? (k === 'ArrowDown' ? 0 : S.routes.length - 1) : Math.max(0, Math.min(S.routes.length - 1, i + (k === 'ArrowDown' ? 1 : -1)));
      selectRoute(S.routes[j].id);
      return;
    }
    if (/^[0-9]$/.test(k) || (S.buf && /^[a-zA-Z'’]$/.test(k))) { setBuf(S.buf + k); return; }
    if (k === 'b' || k === 'B') { toggleBelay(S.hoverPt != null ? S.hoverPt : S.selPt); return; }
    if (k === 'f' || k === 'F') { fit(); return; }
    if (k === '+' || k === '=') { zoomBy(1.3); return; }
    if (k === '-') { zoomBy(1 / 1.3); return; }
  });

  // ----- aide -----
  function closeHelp() { const m = $('.modal'); if (m) m.remove(); }
  function toggleHelp() {
    if ($('.modal')) return closeHelp();
    const rows = [
      ['Clic sur la photo', 'ajouter un point à la voie sélectionnée (du pied au sommet)'],
      ['Maj + clic', 'insérer un point sur le segment le plus proche'],
      ['Glisser un point', 'le déplacer'],
      ['Clic droit · Suppr · Retour arrière', 'retirer le point survolé (ou sélectionné)'],
      ['B', 'relais (oui/non) sur le point survolé ou sélectionné'],
      ['Glisser la pastille', 'déplacer le numéro (label)'],
      ['Numéro puis Entrée', 'sélectionner une voie (ex. 12 ↵)'],
      ['↑ / ↓', 'voie précédente / suivante'],
      ['Alt + clic sur un tracé', 'sélectionner cette voie'],
      ['Échap', 'désélectionner point, puis voie'],
      ['Molette', 'zoom autour du curseur'],
      ['Espace + glisser · bouton du milieu', 'déplacer la photo'],
      ['F · + · −', 'ajuster · zoomer · dézoomer'],
      ['Ctrl+Z · Ctrl+Maj+Z', 'annuler · rétablir'],
      ['Ctrl+S', 'enregistrer'],
      ['?', 'afficher / masquer cette aide'],
    ].map(([a, b]) => h('tr', null, h('td', null, ...a.split(' · ').flatMap((x, i) => [i ? ' ' : '', h('kbd', null, x)])), h('td', null, b)));
    document.body.append(h('div', { class: 'modal', onclick: ev => { if (ev.target.classList.contains('modal')) closeHelp(); } },
      h('div', { class: 'box', role: 'dialog', 'aria-label': 'Raccourcis' }, h('h2', null, 'Raccourcis clavier'), h('table', null, rows),
        h('p', { style: { textAlign: 'right', margin: '1rem 0 0' } }, h('button', { class: 'btn', onclick: closeHelp }, 'Fermer')))));
  }

  // ----- enregistrement -----
  function banner(kind, msg, ...buttons) {
    el.banner.replaceChildren();
    if (!msg) return;
    el.banner.replaceChildren(h('div', { class: 'banner ' + (kind || '') }, h('span', null, msg), ...buttons));
  }
  async function save() {
    if (S.saving) return;
    if (!dirty()) return toast('Rien à enregistrer');
    S.saving = true; updateStatus();
    try {
      const body = JSON.stringify({ mtime: S.mtime, ...payload() });
      const res = await api('/api/sector/' + encodeURIComponent(slug), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
      // les voies reviennent dans le même ordre : on associe les identifiants
      const old = S.routes;
      S.origById = new Map();
      res.routes.forEach((sr, i) => {
        const cr = old[i];
        if (!cr) return;
        S.origById.set(cr.id, i);
        grades.set(sr.grade, { band: sr.band, color: sr.color, text: sr.text });
        Object.assign(cr, { band: sr.band, color: sr.color, text: sr.text, pitches: sr.pitches });
      });
      S.mtime = res.mtime; S.photos = res.photos;
      S.savedJSON = payloadJSON();
      S.extChanged = false;
      banner();
      toast('Enregistré');
      if (res.issues && res.issues.length) toast('Attention : ' + res.issues.slice(0, 3).join(' ; '), 'warn');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Échec de l\'enregistrement : ' + e.message, 'err');
    } finally {
      S.saving = false; renderList(); renderSvg(); updateStatus();
    }
  }
  function conflict(msg) {
    banner('', msg || 'Le fichier a été modifié sur le disque.',
      h('button', { class: 'btn sm', onclick: reloadFromDisk }, 'Recharger depuis le disque'),
      h('button', { class: 'btn sm', onclick: () => banner() }, 'Garder mon travail ouvert'));
  }
  async function reloadFromDisk() {
    if (dirty() && !confirm('Abandonner vos modifications non enregistrées et recharger le fichier ?')) return;
    try {
      const d = await api('/api/sector/' + encodeURIComponent(slug));
      loadFrom(d);
      S.savedJSON = payloadJSON(); S.undo = []; S.redo = []; S.sel = null; S.selPt = null; S.extChanged = false;
      if (!S.photos.some(p => p.id === S.photoId)) S.photoId = S.photos[0] && S.photos[0].id;
      banner(); loadPhoto(); renderAll(); toast('Rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  // modification externe : surveillance légère de la date du fichier
  async function pollExternal() {
    if (S.saving || S.extChanged || document.hidden) return;
    try {
      const d = await api('/api/sector/' + encodeURIComponent(slug));
      if (d.mtime !== S.mtime && !S.saving) {
        S.extChanged = true;
        conflict('Le fichier du secteur a été modifié en dehors de l\'éditeur. L\'enregistrement est bloqué tant que vous n\'avez pas rechargé.');
      }
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  async function uploadPhoto(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    if (!f) return;
    const fd = new FormData();
    fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api('/api/sector/' + encodeURIComponent(slug) + '/photo', { method: 'POST', body: fd });
      S.photos = res.photos; S.mtime = res.mtime;
      S.photoId = S.photos[S.photos.length - 1].id;
      if (S.sel != null) { S.sel = null; S.selPt = null; }
      loadPhoto(); renderAll();
      toast('Photo ajoutée');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  // ----- démarrage -----
  loadPhoto();
  renderAll();
  window.__topoEditor = { S, payload, selectRoute, save }; // pour les tests automatisés
}
