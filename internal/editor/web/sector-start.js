'use strict';
/* Éditeur de secteur : conflit et rechargement, envoi de photos, démarrage.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initStart(), appelée par editorPage()
   dans l'ordre des fichiers. */

async function reloadFromDisk() {
  if (AS.hasUnsaved() && !await dialog({ title: tr('Recharger depuis le disque ?'), confirm: tr('Abandonner mes modifications'), danger: true,
    body: [h('p', null, tr('Vos modifications de ce secteur qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.'))] })) return;
  try {
    const d = await api(API);
    loadFrom(d);
    S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); S.undo = []; S.redo = []; S.sel = null; S.selPt = null; S.guideDone = false;
    if (!S.photos.some(p => p.id === S.photoId)) S.photoId = S.photos[0] && S.photos[0].id;
    el.banner.replaceChildren(); AS.clearConflict(); loadPhoto(); renderAll(); toast(tr('Secteur rechargé'));
  } catch (e) { toast(tr('Rechargement impossible : ') + e.message, 'err'); }
}

// ce qui est sur le disque et que « Garder ma version » remplacerait (voie par voie, par identité : nom puis tracé)
function diffWithDisk(d) {
  const lines = Autosave.diffFields(
    { name: d.name, description: d.description || '', approach: d.approach || '', orientation: d.orientation || '', foot: geoText(d.foot), warning: d.warning || '' },
    { name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, foot: S.foot, warning: S.warning },
    { name: tr('Nom du secteur'), description: tr('Description du secteur'), approach: tr('Approche'), orientation: tr('Orientation'), foot: tr('Départ du secteur'), warning: tr('Interdiction du secteur') });
  // appariement par identité de voie (nom, puis tracé), pas par numéro : après une renumérotation, comparer par numéro
  // listerait presque toutes les voies. En dernier recours seulement, le même numéro.
  const labels = { name: tr('nom'), grade: tr('cotation'), description: tr('description'), status: tr('statut'), length: tr('longueur'), warning: tr('interdiction'), openers: tr('ouvreurs'), pitches: tr('longueurs') };
  // valeurs comparables d'une voie : texte tel qu'affiché (disque → vous, avec show() de diffFields)
  const flat = r => ({ name: r.name, grade: r.grade, description: r.description, status: r.status, length: r.length, warning: r.warning,
    openers: (r.openers || []).join(', '), pitches: (r.pitches || []).map(p => [p.grade, p.length].filter(x => x !== '' && x != null).join(' ')).join(', ') });
  const norm = v => String(v == null ? '' : v).trim().toLowerCase();
  // tracé principal : celui du disque (dr.line) ou le premier de la voie de l'éditeur (r.lines)
  const lineKey = r => { const l = r.lines ? r.lines[0] : r.line; return l && l.points ? JSON.stringify(l.points) : ''; };
  const free = new Set(S.routes), pairs = [], lost = [];
  const take = (dr, pick) => { const m = [...free].filter(pick); if (m.length === 1) { free.delete(m[0]); pairs.push([dr, m[0]]); return true; } return false; };
  const steps = [
    (dr, m) => norm(m.name) !== '' && norm(m.name) === norm(dr.name) && lineKey(m) !== '' && lineKey(m) === lineKey(dr),
    (dr, m) => norm(m.name) !== '' && norm(m.name) === norm(dr.name),
    (dr, m) => lineKey(m) !== '' && lineKey(m) === lineKey(dr),
    (dr, m) => String(m.num) === String(dr.num),
  ];
  let todo = d.routes.slice();
  for (const f of steps) { todo = todo.filter(dr => !take(dr, m => f(dr, m))); }
  lost.push(...todo);
  const renum = pairs.filter(([dr, m]) => String(dr.num) !== String(m.num)).length;
  if (renum) lines.push(renum > 1 ? renum + tr(' voies renumérotées (même voie, autre numéro sur le disque)') : tr('1 voie renumérotée (même voie, autre numéro sur le disque)'));
  for (const [dr, m] of pairs) {
    const num = String(m.num);
    for (const l of Autosave.diffFields(flat(dr), flat(m), labels)) lines.push(tr('Voie {0}', num) + ' · ' + l);
    if (JSON.stringify([dr.line, ...(dr.lines || [])].filter(Boolean)) !== JSON.stringify(m.lines)) lines.push(tr('Voie {0}', num) + ' · ' + tr('tracé : différent'));
  }
  for (const dr of lost) lines.push(tr('Voie {0} « {1} » : sur le disque seulement, elle sera supprimée', dr.num, dr.name || tr('sans nom')));
  for (const r of free) lines.push(tr('Voie {0} « {1} » : ajoutée chez vous, elle sera créée', r.num, r.name || tr('sans nom')));
  const dp = new Set(d.photos.map(p => p.id)), mp = new Set(S.photos.map(p => p.id));
  for (const id of dp) if (!mp.has(id)) lines.push(tr('Photo « {0} » : sur le disque seulement, elle sera retirée du secteur', id));
  return lines;
}

// version d'ailleurs adoptée sans modification locale : la voie et la photo affichées restent choisies
function adoptExternal(d) {
  const selNum = selRoute() && selRoute().num, ph = S.photoId;
  loadFrom(d);
  S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); S.undo = []; S.redo = []; S.sel = null; S.selPt = null;
  S.photoId = S.photos.some(p => p.id === ph) ? ph : S.photos[0] && S.photos[0].id;
  loadPhoto(); renderAll();
  const r = selNum != null && S.routes.find(x => x.num === selNum);
  if (r) selectRoute(r.id, true); else phoneHome();
  toast(tr('Secteur mis à jour : modifié ailleurs'), 'info');
}

async function keepMine() {
  let d;
  try { d = await api(API); } catch (e) { return toast(tr('Lecture du disque impossible : ') + e.message, 'err'); }
  if (!await Autosave.keepDialog(diffWithDisk(d))) return;
  // les positions des voies dans le fichier ont pu changer : on ne garde que celles qui désignent encore la même voie
  const sameAt = (list, i, key, val) => list[i] && String(list[i][key]) === String(val);
  for (const r of S.routes) {
    const o = S.origById.get(r.id), sr = o != null ? S.savedP.routes[o] : null;
    if (o == null || !sr || !sameAt(d.routes, o, 'num', sr.num)) { S.origById.delete(r.id); for (const pi of r.pitches || []) S.pitchOrig.delete(pi.pid); }
  }
  for (const il of S.illustrations) { const o = S.illOrig.get(il.iid); if (o == null || !sameAt(d.illustrations, o, 'file', il.file)) S.illOrig.delete(il.iid); }
  for (const p of S.photos) {
    const dp = d.photos.find(x => x.id === p.id);
    for (const rf of p.references) { const o = S.refOrig.get(rf.rid); if (!dp || o == null || !sameAt(dp.references || [], o, 'file', rf.file)) S.refOrig.delete(rf.rid); }
  }
  S.mtime = d.mtime; S.savedKey = ''; // tout est renvoyé
  el.banner.replaceChildren(); AS.clearConflict(); toast(tr('Votre version remplace celle du disque'));
}

// modification externe : surveillance légère de la date du fichier (sans jamais confondre avec nos propres enregistrements)
async function pollExternal() {
  if (document.hidden || S.sending || AS.inConflict()) return;
  const seq = S.seq;
  try {
    // since : inchangé, le serveur répond 204 sans rien construire ni envoyer (d === null)
    const d = await api(API + (S.mtime ? '?since=' + encodeURIComponent(S.mtime) : ''));
    if (S.sending || S.seq !== seq || AS.inConflict()) return; // un enregistrement a eu lieu pendant la lecture
    if (!d || d.mtime === S.mtime) return;
    // rien en attente ici : on prend la version d'ailleurs sans rien demander ; sinon, choix habituel (conflit)
    if (!AS.hasUnsaved()) adoptExternal(d); else AS.setConflict(tr('Le secteur a été modifié en dehors de cet écran.'));
  } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
}


// Ajout d'une photo (bouton, zone de dépôt, glisser-déposer) : elle est tout de suite dans le fichier du secteur
async function uploadPhotoFile(f) {
  if (!f) return;
  if (!/^image\/(jpeg|png)$/.test(f.type) && !/\.(jpe?g|png)$/i.test(f.name)) return toast(tr('« {0} » n\'est pas une photo JPEG ou PNG.', f.name), 'warn');
  await withUpload(tr('Ajout de la photo'), async () => {
    const fd = new FormData();
    fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast(tr('Envoi de ') + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    const have = new Set(S.photos.map(p => p.id));
    const added = wrapPhotos(res.photos.filter(p => !have.has(p.id)));
    // une étape d'annulation, comme une illustration : Ctrl+Z retire la photo ajoutée (l'image reste dans le dossier),
    // et n'est jamais perdue en annulant une modification antérieure
    if (added.length) pushHistory();
    S.photos = [...S.photos, ...added];
    // la photo est déjà dans le fichier : elle fait partie de l'état enregistré
    for (const p of added) { S.savedP.photos.push(photoPayload(p)); S.savedP.photo_order.push(p.id); }
    S.savedKey = keyOf(S.savedP);
    S.mtime = res.mtime;
    S.photoId = S.photos[S.photos.length - 1].id;
    S.refSel = null; S.align = false; S.calib = null;
    if (S.sel != null) { S.sel = null; S.selPt = null; }
    loadPhoto(); renderAll();
    toast(tr('Photo ajoutée'));
  });
}

function initStart() {
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);
  liveEvents('sector:' + site + '/' + slug, pollExternal);

  // ----- démarrage -----
  initNodeBar();
  loadTitleFont();
  schedulePdfWidths(300);
  showTab('routes');
  const r0 = rememberedRoute();
  loadPhoto();
  renderAll();
  S.memoReady = true;
  // lien #voie-N suivi dans la même page (adresse modifiée à la main, lien interne) : on ouvre cette voie
  window.addEventListener('hashchange', () => {
    const m = /^#voie-(.+)$/.exec(location.hash), r = m && S.routes.find(x => x.num === safeDecode(m[1]));
    if (r && r.id !== S.sel) selectRoute(r.id);
  });
  if (r0) selectRoute(r0.id); else if (location.hash !== FIELD_HASH) { syncSelMemo(); phoneHome(); } // voie de l'adresse (#voie-12) ou de l'onglet
  initField();
  window.__topoEditor = { S, payload, snapshot, AS, selectRoute, setPhoto, flush: () => AS.flush(), RefMath, curRef, undo, redo, showTab, setMode, grades, renderAll, deselect, addRoute, toggleChain, openStart, setField }; // pour les tests automatisés
}
