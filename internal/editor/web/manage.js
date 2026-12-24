'use strict';
/* Gestion des sites et des secteurs : actions immédiates sur topo.yaml, site.yaml et sectors/ (renommer, déplacer,
   créer, supprimer…), partagées par les pages Sites, Site et par l'éditeur de secteur. */

const jsonPost = (url, body) => api(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
async function refreshTopo() { topo = await api('/api/topo'); }
const inSite = (st, text) => topo.multi ? text + tr(' (site {0})', st.name) : text;

// Forme comparable d'un nom de secteur : NFC, apostrophes typographiques ramenées à ', espaces regroupés, casse
// et accents ignorés (les claviers iOS et macOS tapent ’ ; le serveur compare de la même façon).
const nameKey = n => String(n || '').normalize('NFC').replace(/[’‘ʼ]/g, "'").replace(/\s+/g, ' ').trim().toLocaleLowerCase()
  .normalize('NFD').replace(/[\u0300-\u036f]/g, '');
const sameName = (a, b) => nameKey(a) === nameKey(b);

// Crée un secteur vide dans le site st ; renvoie son identifiant, ou null (annulé / échec).
async function createSectorFlow(st) {
  const dupNote = h('p', { class: 'note warn', role: 'alert', hidden: true });
  const r = await dialog({
    title: tr('Nouveau secteur'), confirm: tr('Créer'),
    body: [h('p', { class: 'note' }, topo.multi ? tr('Un secteur vide est créé dans le site « {0} » : ajoutez-y ensuite des photos et des voies.', st.name) : tr('Un secteur vide est créé : ajoutez-y ensuite des photos et des voies.'))],
    fields: [{ label: tr('Nom du secteur'), placeholder: tr('ex. Grand mur'), maxlength: 120 }],
    after: () => dupNote,
    valid: v => {
      const twin = v[0].trim() === '' ? null : st.sectors.find(x => sameName(x.name, v[0]));
      dupNote.hidden = !twin;
      dupNote.textContent = twin ? tr('Un secteur « {0} » existe déjà dans ce site : choisissez un autre nom.', twin.name) : '';
      return v[0].trim() !== '' && !twin;
    },
  });
  if (!r) return null;
  try {
    const res = await jsonPost(siteAPI(st.slug) + '/sectors', { name: r[0].trim(), ...listTimes(st) });
    await refreshTopo();
    toast(tr('Secteur créé : ') + res.file);
    return res.slug;
  } catch (e) { toast(tr('Création impossible : ') + e.message, 'err'); return null; }
}

// Supprime (déplace dans .corbeille/) après saisie du nom ; renvoie true si fait.
async function deleteSectorFlow(st, sec, onRestore) {
  const last = st.sectors.length <= 1;
  if (last) {
    await dialog({ title: tr('Suppression impossible'), confirm: 'OK', hideCancel: true,
      body: [h('p', null, (topo.multi ? tr('Le site « {0} » doit garder au moins un secteur : créez-en un autre avant de supprimer celui-ci.', st.name) : tr('Le topo doit garder au moins un secteur : créez-en un autre avant de supprimer celui-ci.')))] });
    return false;
  }
  const r = await dialog({
    title: tr('Supprimer le secteur'), confirm: tr('Supprimer'), danger: true,
    body: [
      h('p', null, tr('Le fichier '), h('code', null, sec.file), tr(' sera déplacé dans '), h('code', null, topo.trashDir + '/'), tr(' (rien n\'est effacé : « Annuler la suppression », dans le message qui suit, le remet en place).')),
      h('p', null, tr('Pour confirmer, tapez le nom du secteur : '), h('strong', null, sec.name)),
    ],
    fields: [{ label: tr('Nom du secteur'), maxlength: 200 }],
    valid: v => sameName(v[0], sec.name),
  });
  if (!r) return false;
  try {
    const index = st.sectors.findIndex(x => x.slug === sec.slug);
    // le serveur compare le nom exact : on envoie celui du secteur, que l'utilisateur a confirmé à la normalisation près
    const res = await jsonPost(secAPI(st.slug, sec.slug) + '/delete', { name: sec.name, ...listTimes(st) });
    await refreshTopo();
    toast(tr('Secteur supprimé : ') + sec.name, null, { label: tr('Annuler la suppression'), onclick: async () => {
      try {
        await jsonPost(siteAPI(st.slug) + '/sectors/restore', { trashed: res.trashed, file: res.file, index: res.index >= 0 ? res.index : index, ...listTimes(siteOf(st.slug) || st) });
        await refreshTopo();
        toast(tr('Secteur remis : ') + sec.name);
        if (onRestore) onRestore();
      } catch (e) { toast(tr('Restauration impossible : ') + e.message, 'err'); }
    } });
    return true;
  } catch (e) { toast(tr('Suppression impossible : ') + e.message, 'err'); return false; }
}

// Déplace le secteur slug du site st de d rangs (−1 : plus tôt) ; renvoie true si fait.
// Place le secteur slug à la position `to` (0 = premier) ; lève l'erreur du serveur (l'appelant remet l'ancien ordre).
async function moveSectorTo(st, slug, to) {
  const slugs = st.sectors.map(s => s.slug);
  const i = slugs.indexOf(slug);
  if (i < 0 || to < 0 || to >= slugs.length || i === to) return;
  slugs.splice(to, 0, slugs.splice(i, 1)[0]);
  await jsonPost(siteAPI(st.slug) + '/sectors/order', { slugs, ...listTimes(st) });
  await refreshTopo();
}
async function moveSectorFlow(st, slug, d) {
  const i = st.sectors.findIndex(s => s.slug === slug);
  if (i < 0 || i + d < 0 || i + d >= st.sectors.length) return false;
  try { await moveSectorTo(st, slug, i + d); return true; } catch (e) { toast(tr('Réordonnancement impossible : ') + e.message, 'err'); return false; }
}

// Conversion d'un topo hérité au format à sites : plan (essai à blanc), confirmation explicite, puis conversion.
// o : { isDirty() -> bool (modifications non enregistrées dans cet onglet : refus), why }. Renvoie l'identifiant du site créé par la conversion, ou false.
async function convertFlow(o) {
  o = o || {};
  if (o.isDirty && o.isDirty()) {
    await dialog({ title: tr('Modifications non enregistrées'), confirm: 'OK', hideCancel: true,
      body: [h('p', null, tr('Enregistrez ou annulez d\'abord vos modifications : la conversion déplace des fichiers et recharge l\'éditeur.'))] });
    return false;
  }
  let plan;
  try { plan = await jsonPost('/api/migrate', { dry_run: true }); } catch (e) {
    await dialog({ title: tr('Conversion impossible'), confirm: 'OK', hideCancel: true, body: [h('p', null, e.message)] });
    return false;
  }
  const list = (title, items, note) => items.length ? h('details', { class: 'plan' }, h('summary', null, title + ' (' + items.length + ')'),
    note ? h('p', { class: 'note' }, note) : null, h('ul', null, items.map(x => h('li', null, h('code', null, x))))) : null;
  const sectors = plan.moves.filter(m => /^sectors\//.test(m.from)).length;
  const r = await dialog({
    title: tr('Passer au format à sites'), confirm: tr('Convertir ce topo'), wide: true,
    body: [
      o.why ? h('p', null, o.why) : null,
      h('p', null, trh('Les secteurs et leurs images seront rangés dans un site « {0} » (dossier {1}). Les voies, les tracés, la page web et le PDF restent identiques.', h('strong', null, plan.name), h('code', null, 'sites/' + plan.site + '/'))),
      h('p', { class: 'note' }, trn(plan.moves.length, '{0} fichier déplacé', '{0} fichiers déplacés', plan.moves.length) + tr(' (dont ') + trn(sectors, '{0} secteur', '{0} secteurs', sectors) + ').'
        + tr(' Rien n\'est effacé ; si une étape échoue, tout est remis comme avant. Un enregistrement fait pendant la conversion n\'est pas perdu.')),
      list(tr('Fichiers déplacés'), plan.moves.map(m => m.from + ' → ' + m.to)),
      list(tr('Chemins d\'images réécrits'), plan.rewrites),
      list(tr('Images laissées en place'), plan.kept, tr('Elles servent aussi à la couverture, à l\'introduction ou ailleurs.')),
      list(tr('Images que rien ne référence'), plan.unreferenced, tr('Laissées en place.')),
      h('p', { class: 'note' }, tr('Cette conversion ne se défait pas d\'un clic : si le dossier est suivi avec git, pensez à valider vos modifications avant.')),
    ].filter(Boolean),
  });
  if (!r) return false;
  try {
    const res = await jsonPost('/api/migrate', {});
    await refreshTopo();
    toast(tr('Topo converti : ') + res.moves.length + tr(' fichiers déplacés dans sites/') + res.site + '/');
    return res.site;
  } catch (e) {
    toast(tr('Conversion impossible : ') + e.message, 'err');
    try { await refreshTopo(); } catch (e2) { /* ignoré */ }
    return false;
  }
}
