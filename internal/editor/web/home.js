'use strict';
/* Accueil de croquis (sans dossier ouvert : HomeHandler, home.go) : nouveaux topos, dossiers récents, ouverture depuis
   GitHub ou Codeberg (openrepo.js). Servi par /action/home.js, hors de edit.html : tout est dans une fonction, rien ne
   rejoint la portée globale des scripts de l'éditeur. Fichier à part, sans script en ligne : la page n'a pas besoin de
   'unsafe-inline' dans sa politique (CSP). Application de bureau : <html data-desktop="true">. */
(() => {
  const H = { 'X-Topo-Home': '1' };
  // application de bureau : la fenêtre n'a pas d'onglets ; window.open passe par le navigateur du système
  if (document.documentElement.dataset.desktop === 'true') window.open = url => { if (url) fetch('/action/desktop/open', { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify({ url: new URL(url, location.href).href }) }).catch(() => {}); return null; };
  const $ = s => document.querySelector(s);
  const el = (tag, attrs, ...kids) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(attrs || {})) { if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (v != null && v !== false) e.setAttribute(k, v === true ? '' : v); } for (const k of kids.flat()) if (k != null) e.append(k); return e; };
  let P = null;
  const slugOf = t => t.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'topo';
  const err = m => { $('#err').textContent = m || ''; };
  async function places() {
    P = await (await fetch('/action/places', { headers: H })).json();
    const list = $('#list');
    list.replaceChildren(...P.items.map(it => el('li', { class: it.missing ? 'missing' : null },
      el('button', { class: 'go', title: it.id, disabled: it.missing, onclick: () => act('open', { path: it.id }, tr('Ouverture de « ') + it.name + ' »…') },
        el('strong', null, it.name), el('small', null, it.detail + (it.missing ? ' — introuvable' : ''))),
      el('button', { class: 'x', title: tr('Retirer de la liste (le dossier reste sur le disque)'), 'aria-label': tr('Retirer ') + it.name + tr(' de la liste'), onclick: async () => { await post('forget', { path: it.id }); places(); } }, '✕'))));
    $('#recents').hidden = !P.items.length;
    const root = $('#root');
    root.hidden = !P.root;
    root.replaceChildren(tr('Vos topos sont rangés dans '), el('strong', null, P.root || ''), ...(P.root_set ? [' · ', el('button', { class: 'link', onclick: changeRoot }, tr('Changer…'))] : []));
    $('#openDir').hidden = $('#firstOpen').hidden = !(P.browse || P.open_path);
    if (!P.new) document.querySelectorAll('[data-panel=topo],[data-panel=library],#firstLib').forEach(b => { b.hidden = true; });
    if (!P.clone) document.querySelectorAll('[data-panel=clone]').forEach(b => { b.hidden = true; });
    $('#example').hidden = !P.example;
    // premier lancement (rien à rouvrir) : trois choix simples à la place des quatre cartes
    const first = !P.items.length && !!(P.new || P.clone || P.example);
    $('#first').hidden = !first;
    $('#acts').hidden = first;
    $('#first .more').hidden = $('#firstOpen').hidden && $('#firstLib').hidden;
  }
  async function post(a, body) {
    const r = await fetch('/action/' + a, { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify(body) });
    const t = await r.text();
    let j = {}; try { j = JSON.parse(t); } catch (e) { /* texte */ }
    if (!r.ok) throw new Error(j.error || t);
    return j;
  }
  async function act(a, body, label) {
    if ($('.veil')) return; // déjà en cours (Entrée répétée)
    err('');
    const veil = el('div', { class: 'veil', role: 'status' }, el('p', null, label || tr('Un instant…')));
    document.body.append(veil);
    let r;
    try { r = await post(a, body); } catch (e) { veil.remove(); err(e.message); return; }
    if (r.url == null) { veil.remove(); return; }
    if (r.url === '') { setTimeout(() => veil.remove(), 15000); return; } // la fenêtre change d'elle-même
    const t0 = Date.now();
    await new Promise(res => setTimeout(res, 600));
    while (Date.now() - t0 < 30000) {
      try { const x = await fetch('/api/workspace', { cache: 'no-store' }); if (x.ok) break; } catch (e) { /* redémarrage */ }
      await new Promise(res => setTimeout(res, 400));
    }
    location.href = r.url;
  }
  async function changeRoot() {
    if (P.browse) { try { await post('root', { path: '' }); } catch (e) { err(e.message); } places(); return; }
    const box = $('#panel');
    box.dataset.kind = 'root';
    const path = el('input', { value: P.parent || '', spellcheck: 'false' });
    const choose = async () => { try { await post('root', { path: path.value.trim() }); box.replaceChildren(); box.dataset.kind = ''; places(); } catch (e) { err(e.message); } };
    box.replaceChildren(formPanel(choose, el('h3', null, tr('Dossier des topos')),
      el('p', { class: 'note' }, tr('Les topos et bibliothèques qu\'il contient sont listés ici ; les nouveaux y sont rangés. Il est créé s\'il n\'existe pas.')),
      field(tr('Dossier'), path),
      el('div', { class: 'row' }, el('button', { type: 'button', onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, tr('Annuler')),
        el('button', { class: 'primary' }, tr('Choisir')))));
    reveal();
    path.focus({ preventScroll: true });
  }
  // panneau de saisie : un vrai formulaire, Entrée vaut son bouton principal (les autres boutons : type=button)
  const formPanel = (submit, ...kids) => el('form', { class: 'panel', onsubmit: ev => { ev.preventDefault(); submit(); } }, ...kids);
  function field(label, input) { return [el('label', null, label), input]; }
  // le panneau s'ouvre sous les cartes : sur téléphone, hors de vue sans ce défilement
  const reveal = () => { const b = $('#panel'); if (b.firstChild && b.scrollIntoView) b.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); };
  function panel(kind) {
    const box = $('#panel');
    if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } // l'assistant d'ouverture cesse d'attendre
    if (box.dataset.kind === kind) { box.replaceChildren(); box.dataset.kind = ''; return; }
    box.dataset.kind = kind;
    const base = P && P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
    const go = el('button', { class: 'primary' }, P.browse && !P.new_named ? tr('Choisir le dossier…') : tr('Créer'));
    const cancel = el('button', { type: 'button', onclick: () => { if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } box.replaceChildren(); box.dataset.kind = ''; } }, tr('Annuler'));
    if (kind === 'topo' || kind === 'library') {
      const title = el('input', { maxlength: 120, placeholder: kind === 'topo' ? tr('ex. Falaise de Bouilland') : tr('ex. Topos de Côte-d\'Or') });
      const dir = el('input', { value: base, spellcheck: 'false' });
      title.addEventListener('input', () => { if (!dir.dataset.touched) dir.value = base + (title.value.trim() ? slugOf(title.value) : ''); });
      dir.addEventListener('input', () => { dir.dataset.touched = '1'; });
      const create = () => {
        if (!title.value.trim()) { title.focus(); return; }
        act('new', { kind, title: title.value.trim(), path: P.browse || P.new_named ? '' : dir.value.trim() }, tr('Création de « ') + title.value.trim() + ' »…');
      };
      box.replaceChildren(formPanel(create,
        el('h3', null, kind === 'topo' ? tr('Nouveau topo') : tr('Nouvelle bibliothèque')),
        el('p', { class: 'note' }, kind === 'topo' ? tr('Un dossier avec le topo, un premier site et un premier secteur, prêts à remplir.') : tr('Un dossier pour plusieurs topos qui partagent leurs sites : un site s\'y corrige une seule fois.')),
        field(kind === 'topo' ? tr('Titre du topo') : tr('Nom de la bibliothèque'), title),
        P.new_named ? el('p', { class: 'note' }, tr('Rangé dans ') + (P.root || P.parent) + tr(', dans un dossier nommé d\'après le titre.')) : P.browse ? null : field(tr('Dossier (créé s\'il n\'existe pas)'), dir),
        el('div', { class: 'row' }, cancel, go)));
      reveal();
      title.focus({ preventScroll: true });
      return;
    }
    // clone, account : l'assistant partagé (openrepo.js) ; account : le compte d'abord, ses topos sur demande
    const w = topoOpenRepo({
      base: '/action', headers: H, cls: { btn: '', primary: 'primary', note: 'note', link: 'link' },
      account: kind === 'account', onAccount: gh => account(gh),
      parent: { need: !P.browse && !P.root, value: P.parent || '' },
      rootNote: P.root ? tr('La copie sera rangée dans ') + P.root + '.' : '',
      onClone: !P.clone ? null : (repo, parent) => act('clone', { repo, parent: P.browse || P.root ? '' : parent }, tr('Copie de ') + repo + '…'),
      onOpenLocal: path => act('open', { path }, tr('Ouverture…')),
    });
    box.closeWizard = () => w.destroy();
    box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, kind === 'account' ? tr('Compte') : tr('Ouvrir depuis un compte en ligne')), w.el, el('div', { class: 'row' }, cancel)));
    reveal();
  }
  // bouton Compte : le compte GitHub ou Codeberg de cet appareil (celui de Publier), caché sans connexion possible
  async function account(gh) {
    if (!gh) { try { gh = await (await fetch('/action/github', { headers: H })).json(); } catch (e) { gh = {}; } }
    const b = $('#acct'), a = gh.account;
    b.hidden = !gh.available;
    b.classList.toggle('on', !!a);
    b.querySelector('.who').textContent = a ? a.login + ' · ' + (a.forge || 'GitHub') : tr('Compte');
    b.title = a ? tr('Compte ') + (a.forge || 'GitHub') + tr(' de cet appareil : publication, sauvegarde, topos en ligne') : tr('Connecter un compte GitHub ou Codeberg');
    b.setAttribute('aria-label', a ? tr('Compte ') + (a.forge || 'GitHub') + ' : ' + a.login : tr('Compte : pas connecté'));
    online(a);
  }
  // « Vos topos en ligne » : les projets topo du compte connecté (GET /action/forge/topos, comme l'assistant
  // d'ouverture), à copier et ouvrir en un clic ; rien sans compte
  const ONLINE_MAX = 6;
  let onlineSeq = 0, onlineFor = '';
  async function online(a, refresh) {
    const sec = $('#online'), list = $('#onlineList'), more = $('#onlineMore'), who = $('#onlineWho');
    const key = a ? (a.forge || '') + ' ' + a.login : '';
    if (!a) { onlineSeq++; onlineFor = ''; sec.hidden = true; return; }
    if (key === onlineFor && !refresh) return; // déjà affichés (account() repasse après chaque fenêtre Compte)
    onlineFor = key;
    const my = ++onlineSeq;
    sec.hidden = false;
    who.textContent = tr('Compte ') + (a.forge || 'GitHub') + ' : ' + a.login + tr(' · recherche de vos topos en ligne…');
    list.replaceChildren(); more.replaceChildren();
    let j = null, e = '';
    try {
      const r = await fetch('/action/forge/topos' + (refresh ? '?refresh=1' : ''), { headers: H });
      j = await r.json();
      if (!r.ok) e = j.error || tr('erreur {0}', r.status);
    } catch (x) { e = String(x.message || x); }
    if (my !== onlineSeq) return;
    if (!e && j && !j.account) { onlineFor = ''; sec.hidden = true; return; }
    const again = el('button', { class: 'link', onclick: () => online(a, true) }, tr('Actualiser'));
    if (e) { who.replaceChildren(tr('Vos topos en ligne n\'ont pas pu être lus (') + e + '). ', again); return; }
    const all = j.projects || [];
    who.textContent = tr('Compte ') + (a.forge || 'GitHub') + ' : ' + a.login;
    if (!all.length) { who.append(tr(' · aucun topo pour l\'instant : un topo y apparaît après sa première publication (bouton « Publier » de l\'éditeur). ')); who.append(again); return; }
    list.replaceChildren(...all.slice(0, ONLINE_MAX).map(p => el('li', null,
      el('button', { class: 'go', title: p.local || p.repo, onclick: () => openOnline(p) },
        el('strong', null, p.title, el('span', { class: 'tag' }, p.kind === 'library' ? tr('bibliothèque') : 'topo'), p.private ? el('span', { class: 'tag' }, tr('privé')) : null),
        el('small', null, p.local ? tr('Déjà sur cette machine : ') + p.local : tr('Sauvegarde : ') + p.repo + (P && P.clone ? tr(' · copier et ouvrir') : ''))))));
    more.replaceChildren(...(all.length > ONLINE_MAX ? [el('button', { class: 'link', onclick: () => panel('clone') }, tr('Voir les ') + all.length + ' topos'), ' · '] : []), again);
  }
  // un topo en ligne : sa copie s'ouvre si elle est déjà là ; sinon copiée dans le dossier des topos (sans dossier
  // des topos ni dialogue : l'assistant demande où la ranger)
  function openOnline(p) {
    if (p.local) { act('open', { path: p.local }, tr('Ouverture de « ') + p.title + ' »…'); return; }
    if (!P || !P.clone) { err(tr('La copie d\'un topo en ligne a besoin de git, introuvable ici.')); return; }
    if (P.browse || P.root) act('clone', { repo: p.repo, parent: '' }, tr('Copie de « ') + p.title + ' »…');
    else panel('clone');
  }
  account();
  /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll('[data-panel]')).forEach(b => b.addEventListener('click', () => panel(b.dataset.panel)));
  $('#openDir').addEventListener('click', async () => {
    if (P.browse) { act('open', { path: '' }); return; }
    const base = P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
    const box = $('#panel');
    box.dataset.kind = 'open';
    const path = el('input', { value: base, spellcheck: 'false' });
    box.replaceChildren(formPanel(() => act('open', { path: path.value.trim() }), el('h3', null, tr('Ouvrir un dossier')), field(tr('Chemin du topo ou de la bibliothèque'), path),
      el('div', { class: 'row' }, el('button', { type: 'button', onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, tr('Annuler')),
        el('button', { class: 'primary' }, tr('Ouvrir')))));
    reveal();
    path.focus({ preventScroll: true });
  });
  $('#example').addEventListener('click', () => act('example', {}, tr('Copie du topo d\'exemple…')));
  $('#firstOpen').addEventListener('click', () => $('#openDir').click());
  $('#firstLib').addEventListener('click', () => panel('library'));
  places().then(() => { if (new URLSearchParams(location.search).has('clone') && P.clone) panel('clone'); }).catch(e => err(String(e)));
  // application de bureau : Ctrl+Maj+M rétablit la barre de menu (route absente ailleurs : sans effet)
  document.addEventListener('keydown', ev => {
    if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && (ev.key === 'M' || ev.key === 'm')) { ev.preventDefault(); fetch('/action/menubar', { method: 'POST', headers: H }).catch(() => {}); }
  });
})();
