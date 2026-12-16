'use strict';
/* « Ouvrir depuis GitHub ou Codeberg » : un assistant qui connecte le compte (GitHub par code, Codeberg par OAuth,
   une autre instance Forgejo ou Gitea par OAuth ou jeton), puis liste les projets topo du compte.

   Un projet topo, ce sont deux dépôts : celui des données (topo.yaml ou library.yaml), que l'on copie pour
   travailler, et celui du site, que « Publier » remplit. L'assistant ne propose que les dépôts de données, chacun
   avec son site (GET <base>/forge/topos, voir internal/editor/forge_topos.go) ; une copie déjà rangée dans le
   dossier des topos s'ouvre au lieu d'être recopiée.

   Partagé par l'éditeur (common.js, base « /api ») et l'accueil (internal/editor/home.go, base « /action ») : le
   script ne dépend de rien d'autre ; l'hôte fournit le cadre (fenêtre ou panneau) et les actions finales. */

/**
 * @param {{
 *   base: string,                         // préfixe des routes : '/api' ou '/action'
 *   headers?: Record<string, string>,     // en-têtes ajoutés (accueil : X-Topo-Home)
 *   cls?: { btn?: string, primary?: string, note?: string, err?: string, link?: string },
 *   parent?: { need: boolean, value: string },  // dossier où ranger la copie, s'il faut le demander
 *   rootNote?: string,                    // « La copie sera rangée dans … »
 *   onClone: (repo: string, parent: string) => void,
 *   onOpenLocal: (path: string) => void,
 *   onClose?: () => void,
 * }} o
 * @returns {{ el: HTMLElement, destroy: () => void }}
 */
function topoOpenRepo(o) {
  const cls = Object.assign({ btn: 'btn', primary: 'btn primary', note: 'note', err: 'orp-err', link: 'orp-link' }, o.cls || {});
  const root = orpEl('div', { class: 'orp', 'aria-live': 'polite' });
  let timer = 0, dead = false;
  /** @type {any} */ let gh = null;       // GET <base>/github : { available, account, login }
  /** @type {any} */ let list = null;     // GET <base>/forge/topos
  /** @type {any} */ let other = null;    // autre hébergeur : { url, probe, waiting, token }
  let mode = 'loading';                   // loading | connect | other | list | url | logout
  let error = '', filter = '';
  const parentIn = o.parent && o.parent.need ? orpEl('input', { type: 'text', value: o.parent.value || '', spellcheck: 'false', 'aria-label': 'Dossier où ranger la copie' }) : null;

  async function call(method, path, body) {
    const opt = { method, headers: Object.assign({ Accept: 'application/json' }, o.headers || {}) };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    const r = await fetch(o.base + path, opt);
    let j = null;
    try { j = await r.json(); } catch (e) { /* réponse vide */ }
    if (!r.ok) throw new Error((j && j.error) || ('erreur ' + r.status));
    return j;
  }
  const later = (fn, ms) => { clearTimeout(timer); if (!dead) timer = setTimeout(fn, ms); };
  const btn = (label, onclick, primary) => orpEl('button', { type: 'button', class: primary ? cls.primary : cls.btn, onclick }, label);
  const link = (label, onclick) => orpEl('button', { type: 'button', class: cls.link, onclick }, label);
  const note = (...kids) => orpEl('p', { class: cls.note }, ...kids);
  const acct = () => (gh && gh.account) || null;

  async function start() {
    mode = 'loading'; paint();
    try { gh = await call('GET', '/github'); } catch (e) { gh = { available: false }; }
    if (!gh.available) { mode = 'url'; paint(); return; }
    if (gh.account) { await load(false); return; }
    mode = 'connect';
    paint(); if (gh.login && gh.login.state === 'pending') follow();
  }
  async function load(refresh) {
    mode = 'list'; list = null; error = ''; paint();
    try { list = await call('GET', '/forge/topos' + (refresh ? '?refresh=1' : '')); } catch (e) { error = e.message; list = { projects: [] }; }
    if (dead) return;
    if (list && !list.account) { gh.account = null; mode = 'connect'; }
    paint();
  }
  // GitHub : connexion par code ; on attend le compte
  async function githubLogin() {
    error = '';
    try { gh = await call('POST', '/github/login', {}); } catch (e) { error = e.message; }
    paint(); follow();
  }
  function follow() {
    later(async () => {
      try { gh = await call('GET', '/github'); } catch (e) { /* réessai */ }
      if (gh.account) { other = null; await load(true); return; }
      const pending = gh.login && gh.login.state === 'pending';
      const waiting = other && other.waiting && Date.now() - other.waiting < 10 * 60 * 1000;
      if (!pending && other) other.waiting = 0;
      paint();
      if (pending || waiting) follow();
    }, 2000);
  }
  async function probe(url) {
    error = '';
    try { const p = await call('POST', '/forge/probe', { url }); other = { url: p.url, probe: p }; } catch (e) { error = e.message; }
    mode = 'other'; paint();
  }
  async function oauth() {
    error = '';
    let r;
    try { r = await call('POST', '/forge/oauth/start', { url: other.url }); } catch (e) { error = e.message; paint(); return; }
    window.open(r.url, '_blank', 'noopener'); // application : navigateur du système
    other.waiting = Date.now();
    paint(); follow();
  }
  async function tokenLogin(tok) {
    error = '';
    try { gh = await call('POST', '/forge/token', { url: other.url, token: tok }); } catch (e) { error = e.message; paint(); return; }
    other = null; await load(true);
  }
  async function logout() {
    try { gh = await call('POST', '/github/logout', {}); } catch (e) { error = e.message; }
    list = null; mode = 'connect'; paint();
  }
  const parentVal = () => (parentIn ? parentIn.value.trim() : '');
  function clone(repo) {
    if (parentIn && !parentVal()) { parentIn.focus(); return; }
    o.onClone(repo, parentVal());
  }

  // ---- écrans ----
  function paint() {
    if (dead) return;
    const kids = mode === 'loading' ? [note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), ' Un instant…')]
      : mode === 'connect' ? connect()
        : mode === 'other' ? connectOther()
          : mode === 'logout' ? confirmLogout()
            : mode === 'url' ? byURL()
              : projects();
    root.replaceChildren(...(error ? [orpEl('p', { class: cls.err, role: 'alert' }, error)] : []), ...kids.filter(Boolean));
  }
  function connect() {
    const l = gh && gh.login;
    if (l && l.state === 'pending') {
      return [
        orpEl('p', null, 'Sur la page de GitHub qui s\'ouvre, collez ce code puis cliquez sur ', orpEl('strong', null, 'Authorize'), ' :'),
        orpEl('p', { class: 'orp-code', 'aria-label': 'Code de connexion' }, l.user_code),
        orpEl('p', { class: 'orp-acts' }, btn('Copier le code et ouvrir GitHub', () => {
          if (navigator.clipboard) navigator.clipboard.writeText(l.user_code).catch(() => {});
          window.open(l.verification_uri, '_blank', 'noopener');
        }, true)),
        note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), ' En attente de votre accord sur GitHub : cette fenêtre continue toute seule. ',
          link('Annuler', async () => { try { gh = await call('POST', '/github/login/cancel', {}); } catch (e) { /* déjà fini */ } paint(); }))];
    }
    return [
      l && l.state === 'error' ? orpEl('p', { class: cls.err }, 'La connexion n\'a pas abouti (' + l.error + ').') : null,
      orpEl('p', null, 'Connectez le compte où vos topos sont sauvegardés : topo y retrouve vos projets.'),
      orpEl('div', { class: 'orp-choices' },
        btn('GitHub', githubLogin, true),
        btn('Codeberg', () => probe('codeberg.org'), true),
        btn('Autre hébergeur…', () => { other = { url: '' }; mode = 'other'; paint(); })),
      note('Le compte reste sur cet appareil ; c\'est aussi celui de « Publier ». ', link('Copier un dépôt par son adresse', () => { mode = 'url'; paint(); }))];
  }
  function connectOther() {
    const back = link('Retour', () => { other = null; mode = 'connect'; paint(); });
    if (!other.probe) {
      const inp = orpEl('input', { type: 'text', value: other.url, placeholder: 'git.exemple.org', spellcheck: 'false', 'aria-label': 'Adresse de l\'hébergeur',
        onkeydown: ev => { if (ev.key === 'Enter') probe(inp.value); } });
      setTimeout(() => inp.focus());
      return [orpEl('p', null, 'Adresse de votre instance Forgejo ou Gitea :'), inp,
        orpEl('p', { class: 'orp-acts' }, btn('Continuer', () => probe(inp.value), true)), note(back)];
    }
    const p = other.probe;
    if (p.oauth && !other.token) {
      const useToken = link('utiliser un jeton d\'accès', () => { other.token = true; other.waiting = 0; paint(); });
      if (other.waiting) return [
        orpEl('p', null, 'La page de ', orpEl('strong', null, p.name), ' s\'est ouverte dans le navigateur : connectez-vous si besoin, puis cliquez sur « Autoriser ». Revenez ensuite ici : la suite est automatique.'),
        note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), ' En attente…'),
        orpEl('p', { class: 'orp-acts' }, btn('Rouvrir la page', oauth)),
        note('Ça ne marche pas ? Vous pouvez aussi ', useToken, '. ', back)];
      return [orpEl('p', null, 'Topo va ouvrir la page de ', orpEl('strong', null, p.name), ' : connectez-vous, puis autorisez topo. Aucun jeton à créer.'),
        orpEl('p', { class: 'orp-acts' }, btn('Se connecter à ' + p.name, oauth, true)),
        note('Ou ', useToken, '. ', back)];
    }
    const tok = orpEl('input', { type: 'password', autocomplete: 'off', spellcheck: 'false', 'aria-label': 'Jeton', onkeydown: ev => { if (ev.key === 'Enter') tokenLogin(tok.value); } });
    return [
      orpEl('p', null, '1. Sur ', orpEl('strong', null, p.name), ', créez un jeton d\'accès pour croquis :'),
      orpEl('p', { class: 'orp-acts' }, btn('Ouvrir la page des jetons', () => window.open(p.token_url, '_blank', 'noopener'))),
      note(p.token_help),
      orpEl('p', null, '2. Collez le jeton ici :'), tok,
      orpEl('p', { class: 'orp-acts' }, btn('Connecter', () => tokenLogin(tok.value), true)),
      note('Le jeton reste sur cet appareil. ', back)];
  }
  function confirmLogout() {
    const a = acct() || {};
    return [orpEl('p', null, 'Déconnecter le compte ' + (a.forge || '') + ' ', orpEl('strong', null, a.login || ''), ' de topo ?'),
      note('« Publier » demandera aussi de se reconnecter. Rien n\'est supprimé en ligne.'),
      orpEl('p', { class: 'orp-acts' }, btn('Annuler', () => { mode = 'list'; paint(); }), btn('Déconnecter', logout, true))];
  }
  function byURL() {
    const url = orpEl('input', { type: 'text', placeholder: 'https://codeberg.org/compte/mon-topo-donnees', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Adresse du dépôt des données',
      onkeydown: ev => { if (ev.key === 'Enter' && url.value.trim()) clone(url.value.trim()); } });
    setTimeout(() => url.focus());
    return [
      orpEl('p', null, 'Adresse du ', orpEl('strong', null, 'dépôt des données'), ' du topo (celui qui contient topo.yaml ou library.yaml, pas celui du site) :'),
      url, parentField(),
      o.rootNote ? note(o.rootNote) : null,
      orpEl('p', { class: 'orp-acts' }, gh && gh.available ? btn('Retour', () => start()) : null, btn('Copier et ouvrir', () => { if (url.value.trim()) clone(url.value.trim()); }, true)),
      gh && gh.available && !gh.account ? null : note('Un dépôt public, ou un dépôt auquel git a accès sur cet appareil.')];
  }
  function parentField() {
    return parentIn ? orpEl('label', { class: 'orp-field' }, 'Ranger la copie dans (un dossier au nom du dépôt y sera créé)', parentIn) : null;
  }
  function projects() {
    const a = acct() || (list && list.account) || {};
    const head = orpEl('p', { class: 'orp-acct' }, 'Compte ' + (a.forge || '') + ' : ', orpEl('strong', null, a.login || ''), ' · ',
      link('Changer de compte', () => { mode = 'logout'; paint(); }));
    if (!list) return [head, note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), ' Recherche des topos dans vos dépôts…')];
    const all = list.projects || [];
    const q = filter.trim().toLowerCase();
    const shown = q ? all.filter(p => (p.title + ' ' + p.repo).toLowerCase().includes(q)) : all;
    const search = all.length > 6 ? orpEl('input', { type: 'search', value: filter, placeholder: 'Chercher un topo', 'aria-label': 'Chercher un topo',
      oninput: ev => { filter = ev.target.value; const pos = ev.target.selectionStart; paint(); const s = root.querySelector('input[type=search]'); if (s) { s.focus(); s.setSelectionRange(pos, pos); } } }) : null;
    const items = shown.map(p => orpEl('li', { class: 'orp-item' },
      orpEl('div', { class: 'orp-main' },
        orpEl('strong', null, p.title), ' ', orpEl('span', { class: 'orp-tag' }, p.kind === 'library' ? 'bibliothèque' : 'topo'),
        p.private ? orpEl('span', { class: 'orp-tag' }, 'privé') : null,
        orpEl('small', null, 'Données : ' + p.repo),
        ...(p.sites.length ? p.sites.map(s => orpEl('small', null, 'Site' + (s.topo ? ' (' + s.topo + ')' : '') + ' : ' + s.repo + (s.url ? ' — ' : ''),
          s.url ? orpEl('a', { href: s.url, target: '_blank', rel: 'noopener noreferrer' }, s.url.replace(/^https?:\/\//, '')) : null))
          : [orpEl('small', null, 'Site : pas encore publié')]),
        p.local ? orpEl('small', null, 'Déjà sur cet appareil : ' + p.local) : null),
      p.local ? btn('Ouvrir', () => o.onOpenLocal(p.local), true) : btn('Copier et ouvrir', () => clone(p.repo), true)));
    return [head,
      all.length ? null : orpEl('p', null, 'Aucun topo dans les dépôts de ce compte. Les topos sont repérés par leur dépôt des données (topo.yaml ou library.yaml) ; « Publier » le crée à la première publication.'),
      search,
      shown.length ? orpEl('ul', { class: 'orp-list' }, ...items) : (all.length ? note('Aucun topo ne correspond.') : null),
      parentField(),
      o.rootNote && all.length ? note(o.rootNote) : null,
      list.skipped ? note(list.skipped + ' dépôt' + (list.skipped > 1 ? 's' : '') + ' n\'ont pas pu être lus (droits, limite de l\'hébergeur).') : null,
      note(link('Actualiser', () => load(true)), ' · ', link('Copier un autre dépôt par son adresse', () => { mode = 'url'; paint(); }))];
  }

  start();
  return { el: root, destroy() { dead = true; clearTimeout(timer); } };
}

/** @returns {any} */
function orpEl(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith('on') && typeof v === 'function') e.addEventListener(k.slice(2), v);
    else if (k === 'value') e.value = v;
    else e.setAttribute(k, v === true ? '' : String(v));
  }
  for (const k of kids.flat()) if (k !== null && k !== undefined && k !== false) e.append(k instanceof Node ? k : String(k));
  return e;
}
