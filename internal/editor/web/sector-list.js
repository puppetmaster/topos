'use strict';
/* Éditeur de secteur : liste des voies et formulaire d'une voie.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initList(), appelée par editorPage()
   dans l'ordre des fichiers. */

// photos de la voie : rien si elle n'est tracée que sur la photo affichée ; « photo 2 » si elle l'est ailleurs
// seulement ; « photos 1, 2 » si elle l'est sur plusieurs (la photo affichée en gras)
// voie choisie (fiche détaillée au PDF et au fascicule) : sa dégaine et le nombre de dégaines, dans la ligne de la liste
function choiceTag(r) {
  const n = r.choice && r.choice.draws > 0 ? r.choice.draws : 0;
  if (!n) return null;
  const t = trn(n, 'Voie choisie : fiche détaillée, {0} dégaine', 'Voie choisie : fiche détaillée, {0} dégaines', n);
  return h('span', { class: 'tag choice', title: t, 'aria-label': t }, '◆ ' + n);
}

function lineTag(r) {
  const tp = tracedPhotos(r);
  if (!tp.length) {
    const one = r.lines.some(l => l.points.length);
    return h('span', { class: 'tag noline', title: one ? tr('tracé incomplet (< 2 points)') : tr('pas de tracé') }, one ? '1 pt' : tr('∅ pas de tracé'));
  }
  if (tp.length === 1 && tp[0] === S.photoId) return null;
  const n = id => S.photos.findIndex(p => p.id === id) + 1;
  const many = tp.length > 1;
  return h('span', { class: 'tag photos', title: many ? tr('tracée sur plusieurs photos') : tr('tracée sur une autre photo') },
    (many ? tr('photos ') : tr('photo ')), ...tp.flatMap((id, i) => [i ? ', ' : '', id === S.photoId ? h('strong', null, String(n(id))) : String(n(id))]));
}

// filtre de la liste : numéro, nom ou cotation, sans tenir compte de la casse ni des accents
const fold = x => String(x == null ? '' : x).normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();

const untraced = r => !tracedPhotos(r).length;
// voie choisie (fiche détaillée) : une note d'au moins une dégaine
const chosen = r => !!(r.choice && r.choice.draws > 0);

// filtre texte (numéro, nom, cotation) et, avec « À tracer », les seules voies sans tracé complet
function visibleRoutes() {
  const q = fold(S.filter.trim());
  let rs = S.untraced ? S.routes.filter(untraced) : S.routes;
  if (S.chosen) rs = rs.filter(chosen);
  const pt = curPart();
  if (pt) rs = rs.filter(r => pt.routes.has(r.id));
  return q ? rs.filter(r => fold(r.num).includes(q) || fold(r.name).includes(q) || fold(effGrade(r)).includes(q)) : rs;
}

function syncTodo() {
  if (!el.todoBtn) return;
  const n = S.routes.filter(untraced).length;
  if (S.untraced && !n) S.untraced = false; // plus rien à tracer : le filtre s'efface de lui-même
  el.todoBtn.hidden = !n;
  el.todoBtn.textContent = tr('À tracer (') + n + ')';
  el.todoBtn.setAttribute('aria-pressed', String(!!S.untraced));
}

function toggleTodo() { S.untraced = !S.untraced; renderList(); }

// « Voies choisies (n) » : n'affiche que les voies à fiche détaillée (bouton absent sans voie choisie)
function syncChosen() {
  if (!el.chosenBtn) return;
  const n = S.routes.filter(chosen).length;
  if (S.chosen && !n) S.chosen = false; // plus aucune voie choisie : le filtre s'efface de lui-même
  el.chosenBtn.hidden = !n;
  el.chosenBtn.textContent = tr('◆ Voies choisies (') + n + ')';
  el.chosenBtn.setAttribute('aria-pressed', String(!!S.chosen));
}

function toggleChosen() { S.chosen = !S.chosen; renderList(); }

// sous-secteur choisi dans la liste (S.part, son nom) ; null : toutes les voies (ou plus de tel sous-secteur)
function curPart() { return S.part ? sectorParts().find(p => p.name === S.part) || null : null; }

// vue d'ensemble où découper une nouvelle zone : la photo affichée si elle n'est pas un zoom, sinon celle dont elle
// est le zoom, sinon la première photo qui n'est ni un zoom ni une zone ; null s'il n'y en a pas
function zoneSource() {
  const cur = photo();
  if (cur && !cur.zoom && !cur.part) return cur.id;
  if (cur && cur.zoom && S.photos.some(p => p.id === cur.zoom.of)) return cur.zoom.of;
  const p = S.photos.find(q => !q.zoom && !q.part) || S.photos.find(q => !q.zoom);
  return p ? p.id : null;
}

// ----- zones (sous-secteurs) : une barre d'onglets au-dessus de la photo -----
// « Tout le secteur », puis une zone par nom de photo (sectorParts, dans l'ordre des photos) avec son nombre de voies,
// puis « + Zone » (cadre tiré sur la vue d'ensemble, startZoomFrame). Un onglet montre la photo de la zone et ne garde
// que ses voies dans la liste ; son menu ⋯ la renomme (toutes ses photos), la déplace ou la supprime. Une zone de
// plusieurs photos les propose à droite. Sans zone, la barre disparaît : « Découper en zones… » est dans le menu ⋯ de
// la liste.
let zoneEdit = null; // nom de la zone en cours de renommage (son onglet est un champ)

function syncZoneBar() {
  if (!el.zoneBar) return;
  const parts = sectorParts();
  if (S.part && !parts.some(p => p.name === S.part)) followPhotoZone(); // zone renommée puis annulée : l'onglet reste celui de la photo
  el.zoneBar.hidden = !parts.length;
  if (!parts.length || zoneEdit != null) return;
  const total = S.routes.length;
  const tab = (name, label, n, extra) => h('div', { class: 'zt' + (name === S.part ? ' on' : '') + (name ? '' : ' all'), role: 'presentation' },
    h('button', { type: 'button', class: 'ztab', role: 'tab', 'aria-selected': String(name === S.part), 'data-zone': name,
      title: name ? tr('Montrer la zone « {0} » (double-clic : renommer)', name) : tr('Montrer tout le secteur'),
      onclick: () => choosePart(name), ondblclick: name ? () => startZoneRename(name) : null },
    label, h('span', { class: 'n' }, String(n))), extra);
  const cur = curPart();
  el.zoneBar.replaceChildren(...[
    h('div', { class: 'zonetabs', role: 'tablist', 'aria-label': tr('Zones du secteur') },
      tab('', tr('Tout le secteur'), total),
      ...parts.map((p, i) => tab(p.name, p.name, p.routes.size,
        kebab(tr('Actions de la zone « {0} »', p.name), () => zoneMenu(p, i, parts.length), { cls: 'btn sm icon kebab zmore', title: tr('Renommer, déplacer ou supprimer la zone') }))),
      zoneSource() ? h('button', { type: 'button', class: 'ztab add', id: 'f-zone-new', title: tr('Nouvelle zone : tirer un cadre sur la vue d\'ensemble'), onclick: () => newZone() }, tr('+ Zone')) : null),
    cur && cur.photos.length > 1 ? h('div', { class: 'zphotos', role: 'group', 'aria-label': tr('Photos de la zone') },
      h('span', { class: 'note' }, tr('Photos de la zone :')),
      cur.photos.map((id, i) => { const q = S.photos.find(x => x.id === id);
        return h('button', { type: 'button', class: 'zph' + (id === S.photoId ? ' on' : ''), 'aria-pressed': String(id === S.photoId), onclick: () => { if (id !== S.photoId) setPhoto(id); } },
          (q && q.caption) || tr('Photo {0}', i + 1)); })) : null].filter(Boolean));
}

function zoneMenu(p, i, n) {
  return [
    { label: tr('Renommer…'), note: tr('double-clic'), onclick: () => startZoneRename(p.name) },
    { label: tr('Déplacer vers la gauche'), disabled: i === 0, note: tr('ordre dans le PDF et la page web'), onclick: () => moveZone(p.name, -1) },
    { label: tr('Déplacer vers la droite'), disabled: i === n - 1, onclick: () => moveZone(p.name, 1) },
    '-',
    { label: tr('Supprimer la zone…'), danger: true, onclick: () => deleteZone(p.name) },
  ];
}

function newZone() { const src = zoneSource(); if (src) startZoomFrame(src); }

// choisir une zone : la liste n'en montre que les voies, et sa photo s'affiche si la photo courante n'en est pas une ;
// « Tout le secteur » revient à la vue d'ensemble si la photo affichée est celle d'une zone
function choosePart(name) {
  S.part = name;
  const pt = curPart(), cur = photo();
  if (pt && !pt.photos.includes(S.photoId)) setPhoto(pt.photos[0]);
  else if (!pt && cur && (cur.part || '').trim()) { const src = zoneSource(); if (src && src !== S.photoId) setPhoto(src); else renderList(); }
  else renderList();
}

// une photo affichée (menu Photo, clic sur un tracé déduit…) choisit sa zone ; une vue d'ensemble garde la liste entière
function followPhotoZone() {
  const p = photo();
  S.part = p ? (p.part || '').trim() : '';
}

// renommer : l'onglet devient un champ ; Entrée ou sortie du champ renomme toutes les photos de la zone, Échap annule
function startZoneRename(name) {
  closeMenu();
  const btn = el.zoneBar.querySelector(`.ztab[data-zone="${CSS.escape(name)}"]`);
  if (!btn) return;
  zoneEdit = name;
  let done = false;
  const finish = ok => {
    if (done) return; done = true;
    const v = inp.value.replace(/\s+/g, ' ').trim();
    zoneEdit = null;
    if (ok && v && v !== name) renameZone(name, v); else syncZoneBar();
  };
  const inp = h('input', { type: 'text', class: 'zname', value: name, maxlength: 60, autocomplete: 'off', 'aria-label': tr('Nom de la zone'),
    onkeydown: ev => { ev.stopPropagation(); if (ev.key === 'Enter') { ev.preventDefault(); finish(true); } else if (ev.key === 'Escape') { ev.preventDefault(); finish(false); } },
    onblur: () => finish(true) });
  btn.replaceWith(inp);
  inp.focus(); inp.select();
}

function renameZone(from, to) {
  if (sectorParts().some(p => p.name === to)) { toast(tr('Une zone s\'appelle déjà « {0} »', to), 'warn'); syncZoneBar(); return; }
  pushHistory();
  let n = 0;
  for (const q of S.photos) if ((q.part || '').trim() === from) { q.part = to; n++; }
  if (S.part === from) S.part = to;
  renderPhotoSel(); renderAll();
  toast(trn(n, 'Zone renommée « {1} » (sa photo)', 'Zone renommée « {1} » (ses {0} photos)', n, to));
}

// déplacer une zone : ses photos passent, d'un bloc, avant la zone précédente ou après la suivante (l'ordre des zones
// est celui de leur première photo)
function moveZone(name, d) {
  const parts = sectorParts(), i = parts.findIndex(p => p.name === name), j = i + d;
  if (i < 0 || j < 0 || j >= parts.length) return;
  pushHistory();
  const mine = S.photos.filter(q => (q.part || '').trim() === name), rest = S.photos.filter(q => (q.part || '').trim() !== name);
  const other = parts[j].photos;
  const at = d < 0 ? rest.findIndex(q => q.id === other[0]) : rest.findIndex(q => q.id === other[other.length - 1]) + 1;
  rest.splice(at, 0, ...mine);
  S.photos = rest;
  renderPhotoSel(); renderAll();
}

// Reporte un tracé d'un zoom sur la photo dont il est découpé (rect : [x, y, l, h] dans celle-ci) : positions
// converties, poignées mises à l'échelle ; les fractions de longueur, indices de relais et renvois restent tels quels.
function lineFromZoom(l, rect, of) {
  const [x, y, w, hh] = rect, pt = q => [x + q[0] * w, y + q[1] * hh];
  const o = structuredClone(l);
  o.photo = of;
  o.points = l.points.map(pt);
  if (o.starts) o.starts = o.starts.map(s => ({ ...s, points: (s.points || []).map(pt) }));
  if (o.label) o.label = pt(o.label);
  if (o.grade_pos) o.grade_pos = pt(o.grade_pos);
  if (o.pitch_pos) for (const k of Object.keys(o.pitch_pos)) o.pitch_pos[k] = pt(o.pitch_pos[k]);
  if (o.nodes) o.nodes = o.nodes.map(nd => ({ ...nd, ...(nd.in ? { in: [nd.in[0] * w, nd.in[1] * hh] } : {}), ...(nd.out ? { out: [nd.out[0] * w, nd.out[1] * hh] } : {}) }));
  return o;
}

// Supprimer une zone : ses vues zoomées sont retirées du secteur et leurs tracés reviennent sur la vue d'ensemble
// d'où elles sont découpées (une voie déjà tracée là garde ce tracé) ; une photo de la zone qui n'est pas un zoom
// reste dans le secteur, sans nom de zone. Les images ne sont jamais supprimées ; Ctrl+Z annule.
async function deleteZone(name) {
  const mine = S.photos.filter(q => (q.part || '').trim() === name);
  if (!mine.length) return;
  const zooms = mine.filter(q => q.zoom && S.photos.some(x => x.id === q.zoom.of && x.id !== q.id && (x.part || '').trim() !== name));
  const kept = mine.filter(q => !zooms.includes(q));
  const zids = new Set(zooms.map(q => q.id));
  const moved = S.routes.filter(r => (r.lines || []).some(l => zids.has(l.photo) && l.points.length >= 2));
  const lost = zooms.reduce((a, q) => a + ((q.annotations || []).length), 0);
  const body = [];
  if (zooms.length) body.push(h('p', null, trn(zooms.length, 'Sa vue zoomée est retirée du secteur (l\'image reste sur le disque).', 'Ses {0} vues zoomées sont retirées du secteur (les images restent sur le disque).', zooms.length)));
  if (moved.length) body.push(h('p', null, trn(moved.length, '{0} voie tracée sur la zone revient sur la vue d\'ensemble.', '{0} voies tracées sur la zone reviennent sur la vue d\'ensemble.', moved.length)));
  if (kept.length) body.push(h('p', null, trn(kept.length, 'Sa photo, qui n\'est pas un zoom, reste dans le secteur, sans nom de zone.', 'Ses {0} photos qui ne sont pas des zooms restent dans le secteur, sans nom de zone.', kept.length)));
  if (lost) body.push(h('p', { class: 'warn' }, trn(lost, '{0} annotation dessinée sur la zone est retirée avec elle.', '{0} annotations dessinées sur la zone sont retirées avec elle.', lost)));
  body.push(h('p', { class: 'note' }, undoHint(tr('Vous pouvez annuler (Ctrl+Z).'))));
  const ok = await dialog({ title: tr('Supprimer la zone « {0} » ?', name), body, danger: true, confirm: tr('Supprimer la zone') });
  if (!ok) return;
  pushHistory();
  // voie déjà tracée sur la vue d'ensemble : elle garde ce tracé-là, dont les points n'ont pas les mêmes indices que ceux
  // de son tracé sur la zone. Un départ ou une arrivée communs avec elle n'y désigneraient plus le même endroit : la
  // voie reportée garde sa forme, sans ce lien.
  const own = new Set(S.routes.flatMap(r => (r.lines || []).filter(l => l.points.length >= 2).map(l => l.photo + '\n' + r.num)));
  for (const r of S.routes) {
    const ls = r.lines || [];
    for (const l of ls.filter(x => zids.has(x.photo))) {
      const z = zooms.find(q => q.id === l.photo).zoom;
      if (l.points.length < 2 || ls.some(x => x.photo === z.of)) continue;
      const o = lineFromZoom(l, z.rect, z.of);
      for (const k of ['from', 'join']) if (o[k] && own.has(z.of + '\n' + o[k].route)) o[k] = null;
      ls.push(o);
    }
    r.lines = ls.filter(x => !zids.has(x.photo));
  }
  for (const q of kept) q.part = '';
  const back = zooms.length && zids.has(S.photoId) ? zooms.find(q => q.id === S.photoId).zoom.of : null;
  S.photos = S.photos.filter(q => !zids.has(q.id));
  if (S.part === name) S.part = '';
  S.selPt = null; S.hoverPt = null;
  if (back) setPhoto(back);
  else { renderPhotoSel(); renderAll(); }
  toast(tr('Zone « {0} » supprimée', name));
}

// Au-dessus de la liste : le filtre quand elle est longue, « + Voie » en saisie rapide (ou sans photo à tracer), et de quoi
// quitter la saisie rapide. Le reste est dans « + Ajouter » et dans le menu ⋯ de l'en-tête.
const FILTER_MIN = 9;
function syncListTools() {
  el.filter.hidden = S.routes.length < FILTER_MIN && !S.filter && document.activeElement !== el.filter;
  el.addRouteBtn.hidden = !S.quick && !!photo();
  el.listTools.hidden = el.filter.hidden && el.addRouteBtn.hidden;
  el.quickBtn.hidden = el.quickNote.hidden = !S.quick;
  el.quickBar.hidden = !S.quick && el.todoBtn.hidden && el.chosenBtn.hidden;
}

function renderList() {
  syncFsBar(); // choix de la voie de la barre du bas
  syncTodo();
  syncChosen();
  syncZoneBar();
  syncListTools();
  const vis = visibleRoutes(), q = S.filter.trim(), filtered = !!q || !!S.untraced || !!S.chosen || !!curPart();
  if (S.quick) renderQuick(vis);
  else {
    delete el.list.dataset.quick;
    el.list.setAttribute('role', 'listbox');
    const canSort = !filtered && S.routes.length > 1;
    el.list.replaceChildren(...vis.map(r => h('li', {
      class: r.id === S.sel ? 'sel' : '', role: 'option', tabindex: 0, 'aria-selected': String(r.id === S.sel), 'data-id': r.id, title: r.description || '',
      onclick: () => selectRoute(r.id),
      onkeydown: ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); ev.stopPropagation(); selectRoute(r.id); } },
    },
      canSort ? sortHandle(tr('la voie ') + (r.num || r.name || '')) : null,
      h('span', { class: 'pill', style: { background: routeBg(r), color: r.text } }, r.num),
      h('span', { class: 'nm' }, r.name || tr('(sans nom)')),
      warned(r) ? warnSign() : null,
      choiceTag(r),
      lineTag(r),
      r.status === 'project' ? h('span', { class: 'tag', title: tr('projet') }, tr('projet')) : null,
      r.status === 'closed' ? h('span', { class: 'tag closed', title: tr('voie fermée') }, tr('Fermée')) : null,
      h('span', { class: 'gr' }, effGrade(r) || ''))));
    el.listDnD = canSort;
  }
  renderBorders();
  el.count.hidden = !filtered;
  el.count.textContent = trn(vis.length, '{0} voie sur {1}', '{0} voies sur {1}', vis.length, S.routes.length) + (curPart() ? ' : ' + S.part : '') + (S.untraced ? tr(' : à tracer') : '') + (S.chosen ? tr(' : voies choisies') : '');
  el.listEmpty.hidden = vis.length > 0;
  el.listEmpty.textContent = S.routes.length ? (q ? tr('Aucune voie{0} ne correspond à « {1} ».', (S.untraced ? tr(' à tracer') : '') + (S.chosen ? tr(' choisie') : ''), q) : S.chosen && !S.untraced ? tr('Aucune voie choisie ici : retirez un filtre.') : tr('Toutes les voies sont tracées.')) : tr('Ce secteur n\'a pas encore de voie : « + Voie » pour en ajouter une.');
  syncRoutesView();
}

// ----- saisie rapide : nom et cotation de chaque voie directement dans la liste -----
// Les lignes ne sont reconstruites que si les voies affichées changent (sinon une frappe perdrait le curseur) ; le reste
// (pastille, sélection, valeurs modifiées ailleurs, cotation illisible) est mis à jour sur place. Entrée : même champ de la
// voie suivante (Maj+Entrée : précédente) ; Entrée sur la dernière voie : nouvelle voie. Chaque champ est une étape d'annulation.
function renderQuick(vis) {
  el.listDnD = false;
  el.list.setAttribute('role', 'list');
  const key = vis.map(r => r.id).join(',');
  if (el.list.dataset.quick !== key) {
    el.list.dataset.quick = key;
    el.list.replaceChildren(...vis.map(quickRow));
  }
  for (const li of el.list.children) {
    const r = S.routes.find(x => String(x.id) === li.dataset.id);
    if (!r) continue;
    li.classList.toggle('sel', r.id === S.sel);
    const pill = li.querySelector('.pill');
    pill.textContent = r.num; pill.style.background = routeBg(r); pill.style.color = r.text;
    const nm = li.querySelector('.qname'), gr = li.querySelector('.qgrade');
    if (document.activeElement !== nm && nm.value !== r.name) nm.value = r.name;
    if (document.activeElement !== gr && gr.value !== r.grade) gr.value = r.grade;
    nm.setAttribute('aria-label', tr('Nom de la voie ') + r.num); gr.setAttribute('aria-label', tr('Cotation de la voie ') + r.num);
    const bad = gradeState(r.grade) === 'bad';
    gr.classList.toggle('bad', bad);
    gr.title = bad ? tr('Cotation illisible : elle ne sera pas enregistrée tant qu\'elle n\'est pas corrigée.') : '';
    const tag = lineTag(r), old = li.querySelector('.tag');
    if (old) old.remove();
    if (tag) li.append(tag);
  }
}

// Annuler, rétablir et recharger recréent les voies (mêmes id) sans reconstruire les lignes : une ligne retrouve sa voie
// au moment de la frappe. Garder l'objet r de sa création écrirait dans une voie qui n'est plus dans S.routes.
function quickRow({ id, name, grade, num, color, text }) {
  const onRoute = fn => { const r = S.routes.find(x => x.id === id); if (r) fn(r); };
  const nm = h('input', { type: 'text', class: 'qname', value: name, autocomplete: 'off', placeholder: 'nom',
    oninput: ev => onRoute(r => field(() => { r.name = ev.target.value; })) });
  const gr = h('input', { type: 'text', class: 'qgrade', value: grade, autocomplete: 'off', placeholder: 'cot.', oninput: ev => onRoute(r => quickGrade(r, ev.target)) });
  return h('li', { 'data-id': id, onkeydown: quickKey, onfocusin: () => onRoute(quickFocus) },
    h('span', { class: 'pill', style: { background: color, color: text }, onclick: () => nm.focus() }, num), nm, gr);
}

async function quickGrade(r, inp) {
  field(() => { r.grade = inp.value.trim(); applyGrade(r); });
  const asked = r.grade;
  try {
    await fetchGrade(asked);
    if (r.grade !== asked) return; // saisie plus récente
    applyGrade(r); renderList(); renderSvg(); updateStatus();
  } catch (e) { /* ignoré */ }
}

// la voie dont on remplit la ligne est la voie choisie : son tracé ressort sur la photo
function quickFocus(r) { if (S.sel !== r.id) selectRoute(r.id); }

const quickInput = (id, col) => el.list.querySelector(`li[data-id="${id}"] ${col || '.qname'}`);

function quickKey(ev) {
  if (ev.key !== 'Enter' || !ev.target.matches('input')) return;
  ev.preventDefault(); ev.stopPropagation();
  const col = ev.target.classList.contains('qgrade') ? '.qgrade' : '.qname';
  const li = ev.target.closest('li'), nx = ev.shiftKey ? li.previousElementSibling : li.nextElementSibling;
  if (nx) { const i = nx.querySelector(col); i.focus(); i.select(); return; }
  if (ev.shiftKey || S.filter.trim() || S.untraced || S.chosen) return;
  addRoute(); // après la dernière voie : numéro suivant ; addRoute place le curseur sur son nom
}

function toggleQuick() {
  S.quick = !S.quick; pref('quick', S.quick);
  el.quickBtn.setAttribute('aria-pressed', String(S.quick));
  renderList(); renderForm();
  if (!S.quick) return;
  const i = quickInput(S.sel != null ? S.sel : (visibleRoutes()[0] || {}).id);
  if (i) { i.focus(); i.select(); }
}

// liste ou fiche : une voie sélectionnée remplace la liste par sa fiche (« ← Toutes les voies » pour revenir) ;
// en saisie rapide, la liste reste
// Voie choisie retenue : dans l'adresse (#voie-<numéro>, comme les liens de la page web : un rechargement ou un lien
// partagé la rouvre) et pour l'onglet (sessionStorage, par secteur : revenir au secteur par le fil d'Ariane la retrouve).
const selMemoKey = () => 'topo.edit.sel.' + location.pathname;
function syncSelMemo() {
  if (!S.memoReady) return; // pas avant d'avoir relu la voie à rouvrir (initStart)
  const r = selRoute(), hash = r ? '#voie-' + encodeURIComponent(r.num) : '';
  if (location.hash !== hash) history.replaceState(history.state, '', location.pathname + location.search + hash);
  try { if (r) sessionStorage.setItem(selMemoKey(), r.num); else sessionStorage.removeItem(selMemoKey()); } catch (e) { /* ignoré */ }
}

// voie à rouvrir au chargement : celle de l'adresse, sinon celle que l'onglet avait choisie
function rememberedRoute() {
  const m = /^#voie-(.+)$/.exec(location.hash);
  let num = m ? safeDecode(m[1]) : null;
  if (num == null) try { num = sessionStorage.getItem(selMemoKey()); } catch (e) { /* ignoré */ }
  return num == null ? null : S.routes.find(r => r.num === num) || null;
}

function syncRoutesView() {
  syncSelMemo();
  const r = selRoute(), detail = !!r && !S.quick;
  el.listView.hidden = detail; el.detailView.hidden = !detail;
  if (!detail) return;
  el.dPill.textContent = r.num; el.dPill.style.background = routeBg(r); el.dPill.style.color = r.text;
  el.dName.textContent = r.name || tr('(sans nom)');
  el.dPill.classList.toggle('border', !!r.ext); if (r.ext) { el.dPill.style.background = '#fff'; el.dPill.style.color = r.color; el.dPill.style.borderColor = r.color; }
  // voie voisine : le menu ⋯ ne garde que son tracé (routeMenuItems)
}

// ----- voies des secteurs voisins (S.borders) -----
// Sous la liste : celles tracées ici (un clic les choisit), puis « + Voie d'un secteur voisin… » : le secteur, la voie,
// « Ajouter et tracer ». Elles ne se numérotent ni ne se décrivent ici : seule leur fiche d'origine les modifie.
let borderPick = null; // { sector, route } en cours de choix
function renderBorders() {
  const box = el.borderBox, nbs = S.neighbors || [];
  if (!box) return;
  const list = borders();
  box.hidden = !list.length && !borderPick;
  if (box.hidden) { box.replaceChildren(); return; }
  const items = list.map(r => h('li', { class: r.id === S.sel ? 'sel' : '', role: 'option', tabindex: 0, 'aria-selected': String(r.id === S.sel), 'data-border': r.id,
    onclick: () => selectRoute(r.id), onkeydown: ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); selectRoute(r.id); } } },
  h('span', { class: 'pill border', style: { color: r.color, borderColor: r.color } }, r.num),
  h('span', { class: 'nm' }, r.name || tr('(voie disparue)')), lineTag(r), h('span', { class: 'tag' }, r.ext.sectorName), h('span', { class: 'gr' }, r.grade || '')));
  let pick;
  if (borderPick) {
    const sec = nbs.find(n => n.slug === borderPick.sector) || nbs[0];
    const taken = new Set(list.filter(b => b.ext.sector === sec.slug && b.line).map(b => b.ext.route));
    const ssel = h('select', { id: 'f-border-sector', 'aria-label': tr('Secteur voisin'), onchange: ev => { borderPick = { sector: ev.target.value, route: '' }; renderBorders(); $('#f-border-route').focus(); } },
      nbs.filter(n => n.routes.length).map(n => h('option', { value: n.slug, selected: n.slug === sec.slug }, n.name)));
    const rsel = h('select', { id: 'f-border-route', 'aria-label': tr('Voie du secteur voisin'), onchange: ev => { borderPick.route = ev.target.value; } },
      h('option', { value: '' }, tr('Choisir une voie…')),
      sec.routes.map(rt => h('option', { value: rt.num, disabled: taken.has(rt.num) || null, selected: rt.num === borderPick.route }, `${rt.num} · ${rt.name}${rt.grade ? ' (' + rt.grade + ')' : ''}${taken.has(rt.num) ? tr(' — déjà ici') : ''}`)));
    borderPick.sector = sec.slug;
    pick = h('div', { class: 'borderpick' }, h('label', null, tr('Secteur'), ssel), h('label', null, tr('Voie'), rsel),
      h('div', { class: 'row' },
        h('button', { type: 'button', class: 'btn sm primary', id: 'f-border-add', onclick: () => addBorder(sec, borderPick.route) }, tr('Ajouter et tracer')),
        h('button', { type: 'button', class: 'btn sm', onclick: () => { borderPick = null; renderBorders(); } }, tr('Annuler'))));
  } else {
    pick = nbs.some(n => n.routes.length) ? h('button', { type: 'button', class: 'linkbtn', id: 'f-border-new', onclick: () => { borderPick = { sector: '', route: '' }; renderBorders(); } }, tr('+ Voie d\'un secteur voisin…')) : null;
  }
  box.replaceChildren(h('h3', { class: 'subhead', id: 'f-borders-title' }, tr('Secteurs voisins')),
    list.length ? h('ul', { class: 'borderlist', role: 'listbox', 'aria-labelledby': 'f-borders-title' }, items) : h('p', { class: 'note' }, tr('Une voie à la frontière, décrite dans un autre secteur, peut être tracée ici à titre indicatif (tirets, sans cotation).')),
    pick);
}

// « Voie d'un secteur voisin… » (menu « + Ajouter ») : le choix s'ouvre sous la liste
function pickBorder() {
  if (S.sel != null) deselect();
  showTab('routes');
  borderPick = { sector: '', route: '' }; renderBorders();
  if (phone() && !S.fs) setSheet('complet');
  const s = $('#f-border-sector');
  if (s) { s.scrollIntoView({ block: 'nearest' }); s.focus({ preventScroll: true }); }
}

function addBorder(sec, num) {
  const rt = sec.routes.find(x => x.num === num);
  if (!rt) { toast(tr('Choisissez une voie du secteur ') + sec.name, 'warn'); const s = $('#f-border-route'); if (s) s.focus(); return; }
  pushHistory(); S.typing = false;
  const b = mkBorder({ sector: sec.slug, route: rt.num, num: sec.short + rt.num, name: rt.name, grade: rt.grade, color: rt.color, text: rt.text, sector_name: sec.name });
  S.borders = borders().concat(b); borderPick = null;
  selectRoute(b.id); startDraw(b); updateStatus();
}

// fiche d'une voie voisine : ce qu'elle est, où la modifier, son tracé ici (tracer, rappels), la retirer
function borderForm(r) {
  const x = r.ext, url = secURL(site, x.sector) + '#voie-' + encodeURIComponent(x.route), n = r.line ? r.line.points.length : 0;
  el.form.replaceChildren(...[
    h('div', { class: 'titlerow bordertitle' }, h('span', { class: 'pill border', style: { color: r.color, borderColor: r.color } }, r.num), h('strong', null, r.name || tr('(voie disparue)'))),
    h('p', { class: 'note', id: 'f-border-note' }, r.name ? tr('Voie du secteur {0}{1} : nom, cotation et description se modifient dans ce secteur. Ici, seul son tracé, en tirets, à titre indicatif.', x.sectorName, r.grade ? ' (' + r.grade + ')' : '')
      : tr('La voie {0} n\'existe plus dans le secteur {1} : retirez-la, ou recréez-la là-bas.', x.route, x.sectorName)),
    h('p', null, h('a', { href: url, id: 'f-border-open', onclick: ev => { if (!guardLeave(url)) ev.preventDefault(); } }, tr('Ouvrir dans le secteur ') + x.sectorName + ' ›')),
    n < 2 ? h('div', { class: 'drawcall' }, h('button', { class: 'btn primary', id: 'f-draw-route', onclick: () => startDraw(r) }, n ? tr('Continuer le tracé') : tr('Tracer sur cette photo')),
      h('span', { class: 'note' }, tr('Cliquez sur la photo, du pied au sommet.'))) : null,
    r.line && n >= 2 ? h('details', { class: 'card', open: true }, h('summary', null, h('span', { class: 'cardtitle' }, tr('Sur la photo'))), h('div', { class: 'cardbody' }, recallControls(r))) : null,
    h('div', { class: 'row' }, h('button', { type: 'button', class: 'btn sm danger', id: 'f-border-del', onclick: () => {
      pushHistory(); S.borders = borders().filter(b => b !== r); deselect(); updateStatus(); toast(tr('Voie voisine retirée de ce secteur (Ctrl+Z pour annuler)'));
    } }, tr('Retirer de ce secteur')))].filter(Boolean));
}


async function fetchGrade(g) {
  if (grades.has(g) && grades.get(g).rank !== undefined) return grades.get(g);
  let info;
  try { info = await api('/api/grade?g=' + encodeURIComponent(g)); } catch (e) {
    if (!e.status) gradeRetryLater(g); // serveur injoignable : la cotation sera vérifiée dès son retour
    throw e;
  }
  gradesLate.delete(g);
  grades.set(g, info);
  return info;
}

// Cotations dont la vérification a échoué faute de réseau (gradesLate, lu par snapshot) : relancées avec un délai
// croissant (1 s… 15 s) jusqu'à la réponse du serveur ; les voies concernées sont alors recalculées et l'enregistrement
// automatique reprend. Sans cela, la cotation restait « en cours de vérification » et n'était jamais enregistrée.
let gradeRetryTimer = 0, gradeRetryDelay = 0;
function gradeRetryLater(g) {
  gradesLate.add(g);
  netDown('grade', true);
  if (gradeRetryTimer) return;
  gradeRetryDelay = Math.min(15000, gradeRetryDelay ? gradeRetryDelay * 2 : 1000);
  gradeRetryTimer = setTimeout(retryGrades, gradeRetryDelay);
}
async function retryGrades() {
  gradeRetryTimer = 0;
  let again = false;
  for (const g of [...gradesLate]) {
    try { grades.set(g, await api('/api/grade?g=' + encodeURIComponent(g))); gradesLate.delete(g); } catch (e) { if (e.status) gradesLate.delete(g); else again = true; }
  }
  if (again) { gradeRetryLater([...gradesLate][0]); return; }
  gradeRetryDelay = 0; netDown('grade', false);
  for (const r of S.routes) applyGrade(r);
  renderList(); renderSvg(); updateStatus();
  if (selRoute()) renderForm();
}

function applyGrade(r) {
  const eg = effGrade(r);
  const g = eg ? grades.get(eg) : (!(r.pitches || []).length ? Object.assign({ band: '?' }, unknownBand()) : null);
  if (g) { r.band = g.band; r.color = g.color; r.text = g.text; }
}


// fiche : numéro et nom en titre, « Tracer cette voie » tant qu'elle n'est pas tracée, cotation, longueur et statut sur
// une ligne, ouvreurs, description, interdiction ; puis les cartes repliables (« Départ »,
// « Grande voie », « Sur la photo ») dont l'en-tête résume le contenu.
function renderForm() {
  const r = selRoute();
  syncRoutesView();
  // défilement de l'onglet : en haut pour une nouvelle fiche, à sa place en revenant à la liste
  const panel = el.tabPanel.routes;
  if (!S.quick) { // saisie rapide : la liste reste affichée, son défilement ne bouge pas
    if (r && S.shownSel == null) S.listScroll = panel.scrollTop;
    if (r && S.shownSel !== S.sel) panel.scrollTop = 0;
    if (!r && S.shownSel != null) panel.scrollTop = S.listScroll || 0;
  }
  S.shownSel = r && !S.quick ? S.sel : null;
  if (S.ask != null && (!r || S.ask !== r.id || !phone() || S.fs)) S.ask = null;
  el.side.classList.toggle('asking', S.ask != null);
  if (S.ask != null) { renderAsk(r); return; }
  if (!r) { el.form.replaceChildren(); placeTitle(); return; }
  if (r.ext) { borderForm(r); placeTitle(); return; }
  const bind = (prop, conv) => ev => field(() => { r[prop] = conv ? conv(ev.target.value) : ev.target.value; });
  // description : l'éditeur des pages, compact et sur une ligne (le site et le PDF n'en montrent que gras, italique, liens)
  const descField = rr => {
    const ed = docEditor({ value: rr.description || '', label: tr('Description de la voie'), id: 'f-desc', compact: true, inline: true,
      placeholder: tr('Le pas clé, le rocher, la protection…'), oninput: () => field(() => { rr.description = ed.value(); }) });
    return h('div', { class: 'docfield' }, h('span', { class: 'k' }, tr('Description')), ed.root);
  };
  let numBefore = r.num;
  let numColor = () => {}; // couleur du numéro (titre) quand la cotation change ; fixée plus bas
  const gbadge = h('span', { class: 'gradebadge', style: { background: badgeBg(r.color, r.grade) } });
  const gradeErr = h('p', { class: 'fielderr', id: 'f-grade-err', role: 'alert', hidden: true });
  const gradeIn = h('input', {
    type: 'text', value: r.grade, id: 'f-grade', 'aria-describedby': 'f-grade-err', autocomplete: 'off', oninput: async ev => {
      field(() => { r.grade = ev.target.value.trim(); applyGrade(r); gbadge.style.background = badgeBg(r.color, r.grade); numColor(); });
      const asked = r.grade;
      try {
        await fetchGrade(asked);
        if (r.grade !== asked) return; // saisie plus récente
        applyGrade(r); gbadge.style.background = badgeBg(r.color, r.grade); numColor(); renderList(); renderSvg();
        showGradeState(); updateStatus();
      } catch (e) { /* ignoré */ }
    },
  });
  // cotation illisible : dite près du champ, et non enregistrée tant qu'elle ne l'est pas
  function showGradeState() {
    const bad = gradeState(r.grade) === 'bad';
    gradeIn.classList.toggle('bad', bad);
    gradeErr.hidden = !bad;
    gradeErr.textContent = bad ? tr('Cotation illisible : « {0} » n\'est pas reconnue. Elle ne sera pas enregistrée tant qu\'elle n\'est pas corrigée.', r.grade) : '';
  }
  showGradeState();
  // interdiction : un lien tant qu'elle est vide (champ affiché d'office si elle est remplie ; un clic l'ouvre et y met le
  // curseur) ; la portée (PDF et page web) en infobulle, la note seulement quand le secteur ou le site en a déjà une
  const inherited = !!(S.warning || S.siteWarning);
  const warnField = () => [
    h('label', { class: 'warnfield', title: WARN_HELP }, tr('Interdiction ou avertissement'), h('input', { type: 'text', id: 'f-warning', maxlength: WARN_MAX, value: r.warning || '', placeholder: WARN_EXAMPLE, title: WARN_HELP, 'aria-describedby': inherited ? 'f-warning-note' : null, oninput: bind('warning') })),
    inherited ? h('p', { class: 'note', id: 'f-warning-note' }, tr('Le secteur ou le site a déjà un avertissement : cette voie le porte aussi.')) : null,
  ].filter(Boolean);
  const warnBox = h('div', { class: 'warnbox' });
  if (r.warning || S.warnOpen === r.id) warnBox.append(...warnField());
  else {
    warnBox.append(h('button', { type: 'button', class: 'linkbtn', id: 'f-warn-add', onclick: () => {
      S.warnOpen = r.id; warnBox.replaceChildren(...warnField()); $('#f-warning').focus();
    } }, tr('+ Interdiction ou avertissement')));
  }
  const ln = r.line, n = ln ? ln.points.length : 0;
  const tp = tracedPhotos(r).filter(id => id !== S.photoId).map(id => S.photos.findIndex(p => p.id === id) + 1);
  const elsewhere = !ln && tp.length ? (tp.length > 1 ? tr('les photos ') : tr('la photo ')) + tp.join(', ') : '';
  // rendu sur la photo (nom le long du tracé, relais) : carte repliable, seulement avec un tracé ; son contenu n'est
  // construit qu'à l'ouverture (rien de caché ne reste dans la page) ; l'en-tête résume le réglage, même replié
  const lineCtl = () => h('div', { class: 'namectl linectl' }, h('span', { class: 'k' }, tr('Style du tracé')), LineStyleCtl({ idp: 'f-ls', inherit: tr('la photo'),
    get: () => (r.line && r.line.style) || {},
    set: s => field(() => { if (Object.keys(s).length) r.line.style = s; else delete r.line.style; }) }).el);
  const onphotoBody = () => h('div', { class: 'cardbody' }, recallControls(r), nameControls(r), lineCtl());
  let onphoto = null;
  if (r.line) {
    onphoto = h('details', { class: 'card', id: 'f-onphoto', open: S.onphoto || null, ontoggle: ev => {
      S.onphoto = ev.target.open; pref('onphoto', S.onphoto);
      if (S.onphoto && ev.target.children.length < 2) ev.target.append(onphotoBody());
    } }, h('summary', null, h('span', { class: 'cardtitle' }, tr('Sur la photo')), h('span', { class: 'cardsum', id: 'f-onphoto-sum' }, nameSummary(r.line))));
    if (S.onphoto) onphoto.append(onphotoBody());
  }
  const nameIn = h('input', { type: 'text', value: r.name, id: 'f-name', oninput: bind('name'), onkeydown: ev => {
    if (ev.key === 'Enter' && !r.line) { ev.preventDefault(); const b = $('#f-draw-route'); if (b) b.focus(); }
  } });
  // numéro et nom : le titre de la fiche, modifiables directement (le numéro aux couleurs de la cotation)
  const numIn = h('input', { type: 'text', value: r.num, id: 'f-num', 'aria-label': tr('Numéro'), title: tr('Numéro de la voie'), oninput: bind('num'),
    style: { background: routeBg(r), color: r.text },
    // numéro d'avant la saisie ; la renumérotation des voisines se décide à la validation (change), jamais à chaque frappe
    onfocus: () => { numBefore = r.num; }, onchange: () => { const b = numBefore; numBefore = r.num; numTyped(r, b); } });
  nameIn.setAttribute('aria-label', tr('Nom')); nameIn.placeholder = tr('Nom de la voie');
  numColor = () => { numIn.style.background = routeBg(r); numIn.style.color = r.text; };
  // téléphone : l'essentiel (nom, cotation, longueur, description), le reste replié sous une ligne qui dit ce qui est réglé
  const small = phone() && !S.fs;
  const status = () => h('label', null, tr('Statut'), h('select', { id: 'f-status', onchange: bind('status') },
      [['', tr('normale')], ['project', tr('projet')], ['closed', tr('fermée')]].map(([v, t]) => h('option', { value: v, selected: v === (r.status || '') }, t))));
  const openers = () => h('label', null, tr('Ouvreur(s)'), h('input', { type: 'text', id: 'f-openers', value: r.openers.join(', '), placeholder: tr('séparés par des virgules'), oninput: bind('openers', v => v.split(',').map(x => x.trim()).filter(Boolean)) }));
  const rest = () => [warnBox, startCard(r), bigwall(r), choiceCard(r), onphoto];
  const foldBox = () => h('details', { class: 'card fold', id: 'f-more', open: S.ficheMore || !!r.warning || S.warnOpen === r.id || null, ontoggle: ev => { S.ficheMore = ev.target.open; } },
    h('summary', null, h('span', { class: 'cardtitle' }, tr('Statut, ouvreurs, grande voie, interdiction')),
      h('span', { class: 'cardsum' }, [r.status === 'project' ? tr('projet') : r.status === 'closed' ? tr('fermée') : '', (r.pitches || []).length > 1 ? tr('Grande voie') : '', r.choice ? tr('Voie choisie') : ''].filter(Boolean).join(' · '))),
    h('div', { class: 'cardbody' }, status(), openers(), ...rest()));
  const stepBox = h('div', { class: 'askbtns' }, h('button', { class: 'btn', type: 'button', id: 'f-form-prev', onclick: () => stepRoute(-1) }, tr('‹ Précédente')),
    h('button', { class: 'btn', type: 'button', id: 'f-form-next', onclick: () => stepRoute(1) }, tr('Suivante ›')));
  // cotation, longueur et statut sur une ligne : la pastille de couleur dans le champ de la cotation, « m » dans celui de la longueur
  const metaRow = h('div', { class: 'metarow' },
    h('label', null, tr('Cotation'), h('span', { class: 'inbox gradein' }, gbadge, gradeIn)),
    h('label', null, tr('Longueur'), h('span', { class: 'inbox unitin' },
      h('input', { type: 'number', id: 'f-length', min: 0, step: 1, value: r.length || '', oninput: bind('length', v => parseInt(v, 10) || 0) }),
      h('span', { class: 'unit', 'aria-hidden': 'true' }, 'm'))),
    small ? null : status());
  const drawcall = n < 2 ? h('div', { class: 'drawcall' }, h('button', { class: 'btn primary', id: 'f-draw-route', onclick: () => startDraw(r) }, n ? tr('Continuer le tracé de cette voie') : elsewhere ? tr('Tracer aussi sur cette photo') : tr('Tracer cette voie')),
    h('span', { class: 'note' }, n ? tr('Un seul point posé pour l\'instant.') : elsewhere ? tr('Elle est tracée sur {0} ; cliquez sur celle-ci, du pied au sommet.', elsewhere) : tr('Cliquez ensuite sur la photo, du pied au sommet.'))) : null;
  el.form.replaceChildren(...[
    h('div', { class: 'titlerow' }, numIn, nameIn),
    // « Tracer cette voie » juste sous le titre : l'étape suivante d'une voie neuve reste en vue
    // voie tracée sur une autre photo seulement : on peut la tracer aussi sur celle-ci (une voie à la jonction de deux photos)
    drawcall,
    metaRow,
    gradeErr,
    gradePad(gradeIn),
    el.calc = h('p', { class: 'note calc', id: 'f-calc', hidden: true }),
    small ? null : openers(),
    descField(r),
    ...(small ? [foldBox(), stepBox] : rest())].filter(Boolean));
  placeTitle();
  syncBelayBox(); syncCalc();
}

// résumé de « Sur la photo » (en-tête de la carte) : nom masqué, ou son côté et sa taille
const NAME_SIDES = [['left', 'gauche'], ['on', 'sur'], ['right', 'droite']];
function nameSummary(l) {
  const n = (l.labels || []).length, rec = n ? tr(' · {0} étiquettes', n + 1) : '';
  if (!l.name) return tr('nom masqué') + rec;
  const side = NAME_SIDES.find(s => s[0] === (l.name_side || 'left'));
  return 'nom ' + (side[0] === 'on' ? tr('sur le trait') : tr('à ') + side[1]) + (l.name_size ? ' · ×' + l.name_size.toFixed(2) : '') + rec;
}

// étiquettes de la voie : la pastille du pied, puis les rappels posés sur le tracé (line.labels, fractions de sa
// longueur) ; « + Étiquette sur le tracé » en pose une au milieu du plus grand intervalle libre, on la glisse ensuite
// sur la photo (elle reste sur le trait)
const MAX_RECALLS = 6; // model.MaxLabels
function recallControls(r) {
  const l = r.line, box = h('div', { class: 'recalls', id: 'f-recalls', role: 'group', 'aria-label': tr('Étiquettes de la voie') });
  const pill = () => h('span', { class: 'recallpill', style: fadeOf(effGrade(r)) ? { borderColor: 'transparent', background: 'linear-gradient(#fff, #fff) padding-box, ' + badgeBg(r.color, effGrade(r)) + ' border-box' } : { borderColor: r.color } }, String(r.num));
  const sum = () => { const s = $('#f-onphoto-sum'); if (s) s.textContent = nameSummary(l); };
  const paint = () => {
    const ls = l.labels || [];
    box.replaceChildren(
      h('span', { class: 'k' }, tr('Étiquettes')),
      h('div', { class: 'recallrow' }, pill(), h('span', null, tr('Au pied')), h('span', { class: 'note' }, l.label ? tr('placée à la main') : tr('placée automatiquement'))),
      ...ls.map((f, i) => h('div', { class: 'recallrow', 'data-recall-row': i }, pill(), h('span', null, tr('Rappel à {0} % du tracé', Math.round(f * 100))),
        h('button', { type: 'button', class: 'btn sm icon', title: tr('Retirer ce rappel'), 'aria-label': tr('Retirer le rappel ') + (i + 1), onclick: () => {
          field(() => { l.labels.splice(i, 1); if (!l.labels.length) delete l.labels; }); paint(); sum();
        } }, '×'))),
      ls.length < MAX_RECALLS ? h('button', { type: 'button', class: 'linkbtn', id: 'f-recall-add', onclick: () => {
        field(() => { l.labels = (l.labels || []).concat(freeFraction(l.labels || [])).sort((a, b) => a - b); }); paint(); sum();
      } }, tr('+ Étiquette sur le tracé')) : null,
      h('p', { class: 'note' }, ls.length ? tr('Glissez une étiquette sur la photo : elle reste sur le trait.') : tr('Un rappel du numéro sur le tracé, là où la voie croise ou longe d\'autres voies.')));
  };
  el.recallPaint = paint;
  paint();
  return box;
}

// milieu du plus grand intervalle libre de ]0,1[ entre les rappels existants (0,5 pour le premier)
function freeFraction(ls) {
  const cuts = [0, ...ls.slice().sort((a, b) => a - b), 1];
  let best = 0.5, gap = -1;
  for (let i = 1; i < cuts.length; i++) if (cuts[i] - cuts[i - 1] > gap) { gap = cuts[i] - cuts[i - 1]; best = (cuts[i] + cuts[i - 1]) / 2; }
  return Math.round(best * 100) / 100;
}

// nom de la voie écrit le long du tracé : interrupteur, puis (seulement s'il est allumé) côté, position (name_at) et taille
function nameControls(r) {
  const l = r.line;
  const sync = () => {
    opts.hidden = !l.name;
    const s = $('#f-onphoto-sum'); if (s) s.textContent = nameSummary(l);
  };
  const on = h('input', { type: 'checkbox', id: 'f-nameon', role: 'switch', class: 'switch', checked: !!l.name, onchange: ev => {
    field(() => { l.name = ev.target.checked; }); sync();
  } });
  // côté : trois boutons (un seul enfoncé) au lieu d'une liste
  const sideBtns = NAME_SIDES.map(([v, t]) => h('button', { type: 'button', class: 'btn sm', 'data-side': v, 'aria-pressed': String(v === (l.name_side || 'left')),
    onclick: () => {
      pushHistory(); S.typing = false; l.name_side = v === 'left' ? '' : v;
      for (const b of sideBtns) b.setAttribute('aria-pressed', String(b.dataset.side === v));
      sync(); renderSvg(); updateStatus();
    } }, t));
  const side = h('div', { class: 'seg', id: 'f-nameside', role: 'group', 'aria-labelledby': 'f-nameside-l' }, sideBtns);
  const at = h('input', { type: 'range', id: 'f-nameat', min: 0.05, max: 0.95, step: 0.01, value: l.name_at || 0.62, 'aria-labelledby': 'f-nameat-l',
    title: tr('Le nom se glisse aussi directement sur la photo'), oninput: ev => field(() => { l.name_at = r4(+ev.target.value); }) });
  // taille du nom : facteur propre à la voie (1 = pas de réglage), multiplié par thème et photo
  const sizeVal = h('span', { class: 'val' }, '×' + (l.name_size || 1).toFixed(2));
  const size = h('input', { type: 'range', id: 'f-namesize', min: 0.3, max: 3, step: 0.05, value: l.name_size || 1, 'aria-label': tr('Taille du nom'),
    oninput: ev => field(() => { const v = r2(+ev.target.value); l.name_size = v === 1 ? null : v; sizeVal.textContent = '×' + v.toFixed(2); sizeReset.disabled = !l.name_size; sync(); }) });
  const sizeReset = h('button', { class: 'btn sm icon', id: 'f-namesizer', title: tr('Revenir à la taille normale'), 'aria-label': tr('Revenir à la taille normale'), disabled: !l.name_size, onclick: () => {
    pushHistory(); S.typing = false; l.name_size = null; size.value = 1; sizeVal.textContent = '×1.00'; sizeReset.disabled = true; sync(); renderSvg(); updateStatus();
  } }, '⟲');
  const opts = h('div', { class: 'nameopts', hidden: !l.name },
    h('span', { class: 'k', id: 'f-nameside-l' }, tr('Côté')), side,
    h('span', { class: 'k', id: 'f-nameat-l' }, tr('Position')), h('span', { class: 'rangerow' }, at),
    h('span', { class: 'k' }, tr('Taille')), h('span', { class: 'rangerow' }, size, sizeVal, sizeReset));
  return h('div', { class: 'namectl' }, h('label', { class: 'inline switchrow' }, on, tr('Nom le long du tracé')), opts);
}

// ----- pavé de cotation (écran tactile) -----
// Taper « 6a+ » au clavier virtuel oblige à changer de clavier : sur écran tactile, un petit clavier compose la cotation
// (chiffre, lettre, signe, « / » pour une cotation double) dans l'échelle du topo, et rappelle celles déjà utilisées dans
// le secteur. Il écrit dans le champ comme une frappe (événement input : même validation, même enregistrement).
// Tout ce que le pavé peut composer est accepté par le serveur (TestGradePads, qui essaie toutes les suites de touches).
// rows : les touches ; « < » efface le dernier signe. abc : chiffres qui prennent une lettre (tous par défaut) ;
// one : une lettre ou un signe, pas les deux.
const GRADE_PADS = {
  french: { re: /^(\d)([abc]?)(\+?)$/, rows: ['3 4 5 6 7 8 9', 'a b c + / <'], fmt: (b, l, m) => b + l + m },
  font: { re: /^(\d)([ABC]?)(\+?)$/i, abc: b => b > '2', rows: ['1 2 3 4 5', '6 7 8 9 <', 'A B C + /'], fmt: (b, l, m) => b + l.toUpperCase() + m },
  uiaa: { re: /^(\d{1,2})()([+-]?)$/, rows: ['3 4 5 6 7', '8 9 10 11 12', '- + / <'], fmt: (b, l, m) => b + m },
  yds: { re: /^5\.(\d{1,2})([abcd]?)([+-]?)$/, abc: b => b.length > 1, one: true, rows: ['5 6 7 8 9 10', '11 12 13 14 15 <', 'a b c d - + /'], fmt: (b, l, m) => (b ? '5.' + b : '') + l + m, label: b => '5.' + b },
};
// gradeHalves : [première, seconde] moitié d'une cotation, chacune { b, l, m } (chiffre, lettre, signe) ; seconde null
// sans « / ». La seconde peut n'avoir qu'une lettre ou un « + » (6a/b, 7a/+).
function gradeHalves(pad, v) {
  const [x, y] = v.trim().split('/');
  const full = t => { const m = pad.re.exec(t || ''); return m ? { b: m[1], l: m[2] || '', m: m[3] || '' } : null; };
  const a = full(x);
  if (!a) return [{ b: '', l: '', m: '' }, null];
  if (y === undefined) return [a, null];
  const short = /^([a-d]?)(\+?)$/i.exec(y);
  return [a, full(y) || (short ? { b: '', l: short[1], m: short[2] } : { b: '', l: '', m: '' })];
}
// gradeKey : la cotation v après la touche k ; null si la touche n'a pas de sens ici (grisée). « 6a/ » attend sa suite.
function gradeKey(pad, v, k) {
  const [a, b] = gradeHalves(pad, v), h = b || a;
  const out = n => { const t = x => pad.fmt(x.b, x.l, x.m); return b ? t(a) + '/' + t(n) : t(n); };
  if (k === '<') {
    if (!v) return null;
    const n = h.m ? { ...h, m: '' } : h.l ? { ...h, l: '' } : { b: '', l: '', m: '' };
    return b && !n.b && !n.l && !n.m ? pad.fmt(a.b, a.l, a.m) : n.b || b ? out(n) : ''; // seconde moitié vidée : le « / » part avec
  }
  if (k === '/') return !a.b ? null : b ? pad.fmt(a.b, a.l, a.m) : v.trim() + '/';
  if (/^\d/.test(k)) { // seconde moitié : le même chiffre ou le suivant (6a/6b, 6c/7a)
    if (b && +k !== +a.b + 1 && (k !== a.b || (pad.abc && !pad.abc(k)))) return null;
    return out({ b: k, l: '', m: '' });
  }
  if (/^[a-d]$/i.test(k)) {
    if (h.b ? pad.abc && !pad.abc(h.b) : !(b && a.l)) return null;
    const same = h.l.toLowerCase() === k.toLowerCase();
    return out({ b: h.b, l: same ? '' : k, m: pad.one ? '' : same && !h.b ? '' : h.m });
  }
  if (!h.b && !(b && (h.l ? !pad.one : k === '+' && a.l && !a.m && !pad.one))) return null; // « + » seul : 7a/+
  return out({ b: h.b, l: pad.one ? '' : h.l, m: h.m === k ? '' : k });
}

function gradePad(inp) {
  const pad = GRADE_PADS[(topo && topo.grading) || 'french'] || GRADE_PADS.french;
  const box = h('div', { class: 'gradepad', role: 'group', 'aria-label': tr('Composer la cotation') });
  const write = v => { inp.value = v; inp.dispatchEvent(new Event('input', { bubbles: true })); draw(); };
  // « 6a/ » n'est pas encore une cotation : montré dans le champ, enregistré avec sa suite
  const press = k => { const v = gradeKey(pad, inp.value, k); if (v === null) return; if (v.endsWith('/')) { inp.value = v; draw(); } else write(v); };
  const NAMES = { '<': tr('Effacer le dernier signe'), '/': tr('Cotation double : 6a/b, 6c/7a') };
  const bksp = () => svgIco([sv('path', { d: 'M5.5 3.5H14v9H5.5L1.5 8zM7.5 6l4 4M11.5 6l-4 4' })]);
  const keys = [];
  const rows = pad.rows.map(row => h('div', { class: 'gkeys' }, row.split(' ').map(k => {
    const digit = /^\d/.test(k);
    const b = h('button', { type: 'button', class: 'gchip' + (digit ? '' : ' mark') + (k === '<' ? ' del' : ''), 'data-key': k, title: NAMES[k] || null, 'aria-label': NAMES[k] || null, onclick: () => press(k) },
      k === '<' ? bksp() : k === '-' ? '−' : digit && pad.label ? pad.label(k) : k);
    keys.push([k, b]);
    return b;
  })));
  const recent = h('div', { class: 'grecent', role: 'group', 'aria-label': tr('Cotations du secteur') });
  box.append(...rows, recent);
  function draw() {
    const v = inp.value.trim(), [a, second] = gradeHalves(pad, v), cur = second || a;
    for (const [k, b] of keys) {
      const on = k === '/' ? !!second : k !== '<' && (k === cur.b || k === cur.m || k.toLowerCase() === cur.l.toLowerCase());
      b.classList.toggle('on', on);
      if (k !== '<') b.setAttribute('aria-pressed', String(on));
      b.disabled = gradeKey(pad, v, k) === null;
    }
    const used = new Map(), color = new Map();
    for (const r of S.routes) if (r.grade && r.grade !== v) { used.set(r.grade, (used.get(r.grade) || 0) + 1); color.set(r.grade, r.color); }
    const list = [...used].sort((x, y) => y[1] - x[1]).slice(0, 8).map(x => x[0]).sort((x, y) => x.localeCompare(y, 'fr', { numeric: true }));
    recent.hidden = !list.length;
    recent.replaceChildren(h('span', { class: 'note' }, tr('Du secteur :')), ...list.map(x => h('button', { type: 'button', class: 'gused', onclick: () => write(x) }, h('span', { class: 'gdot', 'aria-hidden': 'true', style: { background: color.get(x) } }), x)));
  }
  inp.addEventListener('input', ev => { if (ev.isTrusted) draw(); });
  // replié tant qu'on ne touche pas la cotation : il s'ouvre avec le champ, reste ouvert tant qu'on touche le champ ou
  // le pavé (il se redessine à chaque choix), et se replie dès qu'on touche ailleurs ou qu'un autre champ prend la main
  inp.addEventListener('focus', () => box.classList.add('open'));
  const away = ev => {
    if (!box.isConnected) { document.removeEventListener('pointerdown', away, true); document.removeEventListener('focusin', away, true); return; }
    const t = ev.target;
    if (t === inp || box.contains(t) || (ev.type === 'focusin' && !(t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement || t instanceof HTMLSelectElement))) return;
    box.classList.remove('open');
    if (inp.value.endsWith('/')) { inp.value = inp.value.slice(0, -1); draw(); } // « 6a/ » laissé sans suite : 6a, déjà enregistré
  };
  document.addEventListener('pointerdown', away, true);
  document.addEventListener('focusin', away, true);
  draw();
  return box;
}
