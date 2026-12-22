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
      el('button', { class: 'go', title: it.id, disabled: it.missing, onclick: () => act('open', { path: it.id }, 'Ouverture de « ' + it.name + ' »…') },
        el('strong', null, it.name), el('small', null, it.detail + (it.missing ? ' — introuvable' : ''))),
      el('button', { class: 'x', title: 'Retirer de la liste (le dossier reste sur le disque)', 'aria-label': 'Retirer ' + it.name + ' de la liste', onclick: async () => { await post('forget', { path: it.id }); places(); } }, '✕'))));
    $('#recents').hidden = !P.items.length;
    const root = $('#root');
    root.hidden = !P.root;
    root.replaceChildren('Vos topos sont rangés dans ', el('strong', null, P.root || ''), ...(P.root_set ? [' · ', el('button', { class: 'link', onclick: changeRoot }, 'Changer…')] : []));
    $('#openDir').hidden = !(P.browse || P.open_path);
    if (!P.new) document.querySelectorAll('[data-panel=topo],[data-panel=library]').forEach(b => { b.hidden = true; });
    if (!P.clone) document.querySelector('[data-panel=clone]').hidden = true;
  }
  async function post(a, body) {
    const r = await fetch('/action/' + a, { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify(body) });
    const t = await r.text();
    let j = {}; try { j = JSON.parse(t); } catch (e) { /* texte */ }
    if (!r.ok) throw new Error(j.error || t);
    return j;
  }
  async function act(a, body, label) {
    err('');
    const veil = el('div', { class: 'veil', role: 'status' }, el('p', null, label || 'Un instant…'));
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
    box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, 'Dossier des topos'),
      el('p', { class: 'note' }, 'Les topos et bibliothèques qu\'il contient sont listés ici ; les nouveaux y sont rangés. Il est créé s\'il n\'existe pas.'),
      field('Dossier', path),
      el('div', { class: 'row' }, el('button', { onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler'),
        el('button', { class: 'primary', onclick: async () => { try { await post('root', { path: path.value.trim() }); box.replaceChildren(); box.dataset.kind = ''; places(); } catch (e) { err(e.message); } } }, 'Choisir'))));
    reveal();
    path.focus({ preventScroll: true });
  }
  function field(label, input) { return [el('label', null, label), input]; }
  // le panneau s'ouvre sous les cartes : sur téléphone, hors de vue sans ce défilement
  const reveal = () => { const b = $('#panel'); if (b.firstChild && b.scrollIntoView) b.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); };
  function panel(kind) {
    const box = $('#panel');
    if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } // l'assistant d'ouverture cesse d'attendre
    if (box.dataset.kind === kind) { box.replaceChildren(); box.dataset.kind = ''; return; }
    box.dataset.kind = kind;
    const base = P && P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
    const go = el('button', { class: 'primary' }, P.browse && !P.new_named ? 'Choisir le dossier…' : 'Créer');
    const cancel = el('button', { onclick: () => { if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler');
    if (kind === 'topo' || kind === 'library') {
      const title = el('input', { maxlength: 120, placeholder: kind === 'topo' ? 'ex. Falaise de Bouilland' : 'ex. Topos de Côte-d\'Or' });
      const dir = el('input', { value: base, spellcheck: 'false' });
      title.addEventListener('input', () => { if (!dir.dataset.touched) dir.value = base + (title.value.trim() ? slugOf(title.value) : ''); });
      dir.addEventListener('input', () => { dir.dataset.touched = '1'; });
      go.addEventListener('click', () => {
        if (!title.value.trim()) { title.focus(); return; }
        act('new', { kind, title: title.value.trim(), path: P.browse || P.new_named ? '' : dir.value.trim() }, 'Création de « ' + title.value.trim() + ' »…');
      });
      box.replaceChildren(el('div', { class: 'panel' },
        el('h3', null, kind === 'topo' ? 'Nouveau topo' : 'Nouvelle bibliothèque'),
        el('p', { class: 'note' }, kind === 'topo' ? 'Un dossier avec le topo, un premier site et un premier secteur, prêts à remplir.' : 'Un dossier pour plusieurs topos qui partagent leurs sites : un site s\'y corrige une seule fois.'),
        field(kind === 'topo' ? 'Titre du topo' : 'Nom de la bibliothèque', title),
        P.new_named ? el('p', { class: 'note' }, 'Rangé dans ' + (P.root || P.parent) + ', dans un dossier nommé d\'après le titre.') : P.browse ? null : field('Dossier (créé s\'il n\'existe pas)', dir),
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
      rootNote: P.root ? 'La copie sera rangée dans ' + P.root + '.' : '',
      onClone: !P.clone ? null : (repo, parent) => act('clone', { repo, parent: P.browse || P.root ? '' : parent }, 'Copie de ' + repo + '…'),
      onOpenLocal: path => act('open', { path }, 'Ouverture…'),
    });
    box.closeWizard = () => w.destroy();
    box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, kind === 'account' ? 'Compte' : 'Ouvrir depuis un compte en ligne'), w.el, el('div', { class: 'row' }, cancel)));
    reveal();
  }
  // bouton Compte : le compte GitHub ou Codeberg de cet appareil (celui de Publier), caché sans connexion possible
  async function account(gh) {
    if (!gh) { try { gh = await (await fetch('/action/github', { headers: H })).json(); } catch (e) { gh = {}; } }
    const b = $('#acct'), a = gh.account;
    b.hidden = !gh.available;
    b.classList.toggle('on', !!a);
    b.querySelector('.who').textContent = a ? a.login + ' · ' + (a.forge || 'GitHub') : 'Compte';
    b.title = a ? 'Compte ' + (a.forge || 'GitHub') + ' de cet appareil : publication, sauvegarde, topos en ligne' : 'Connecter un compte GitHub ou Codeberg';
    b.setAttribute('aria-label', a ? 'Compte ' + (a.forge || 'GitHub') + ' : ' + a.login : 'Compte : pas connecté');
  }
  account();
  /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll('[data-panel]')).forEach(b => b.addEventListener('click', () => panel(b.dataset.panel)));
  $('#openDir').addEventListener('click', async () => {
    if (P.browse) { act('open', { path: '' }); return; }
    const base = P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
    const box = $('#panel');
    box.dataset.kind = 'open';
    const path = el('input', { value: base, spellcheck: 'false' });
    box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, 'Ouvrir un dossier'), field('Chemin du topo ou de la bibliothèque', path),
      el('div', { class: 'row' }, el('button', { onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler'),
        el('button', { class: 'primary', onclick: () => act('open', { path: path.value.trim() }) }, 'Ouvrir'))));
    reveal();
    path.focus({ preventScroll: true });
  });
  places().then(() => { if (new URLSearchParams(location.search).has('clone') && P.clone) panel('clone'); }).catch(e => err(String(e)));
  // application de bureau : Ctrl+Maj+M rétablit la barre de menu (route absente ailleurs : sans effet)
  document.addEventListener('keydown', ev => {
    if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && (ev.key === 'M' || ev.key === 'm')) { ev.preventDefault(); fetch('/action/menubar', { method: 'POST', headers: H }).catch(() => {}); }
  });
})();
