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
 *   account?: boolean,                    // fenêtre « Compte » : le compte d'abord, la liste des topos sur demande
 *   onAccount?: (gh: any) => void,       // compte connecté ou déconnecté (bouton Compte de l'en-tête)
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
  let mode = 'loading';                   // loading | connect | other | account | list | url | logout
  let error = '', filter = '';
  const parentIn = o.parent && o.parent.need ? orpEl('input', { type: 'text', value: o.parent.value || '', spellcheck: 'false', 'aria-label': tr('Dossier où ranger la copie') }) : null;

  async function call(method, path, body) {
    const opt = { method, headers: Object.assign({ Accept: 'application/json' }, o.headers || {}) };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    const r = await fetch(o.base + path, opt);
    let j = null;
    try { j = await r.json(); } catch (e) { /* réponse vide */ }
    if (!r.ok) throw new Error((j && j.error) || tr('erreur {0}', r.status));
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
    if (gh.account) { if (o.account) { mode = 'account'; paint(); } else await load(false); return; }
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
  // (application Android : pas de code, la page de GitHub rouvre l'application ; code : demander quand même un code)
  async function githubLogin(code) {
    error = '';
    try {
      gh = await call('POST', '/github/login', { code: code === true });
      if (gh.login && gh.login.web) window.open(gh.login.verification_uri, '_blank', 'noopener');
    } catch (e) { error = e.message; }
    paint(); follow();
  }
  function follow() {
    later(async () => {
      try { gh = await call('GET', '/github'); } catch (e) { /* réessai */ }
      if (gh.account) { other = null; connected(); return; }
      const pending = gh.login && gh.login.state === 'pending';
      const waiting = other && other.waiting && Date.now() - other.waiting < 10 * 60 * 1000;
      if (!waiting && other) other.waiting = 0;
      if (other && gh.login && gh.login.state === 'error') { other = null; mode = 'connect'; } // il dit pourquoi
      paint();
      if (pending || (other && other.waiting)) follow();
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
    other = null; connected();
  }
  // compte tout juste connecté : la fenêtre Compte le montre, l'assistant d'ouverture liste ses topos
  function connected() {
    if (o.onAccount) o.onAccount(gh);
    if (o.account) { mode = 'account'; paint(); } else load(true);
  }
  async function logout() {
    try { gh = await call('POST', '/github/logout', {}); } catch (e) { error = e.message; }
    if (o.onAccount) o.onAccount(gh);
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
    const kids = mode === 'loading' ? [note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), tr(' Un instant…'))]
      : mode === 'connect' ? connect()
        : mode === 'other' ? connectOther()
          : mode === 'logout' ? confirmLogout()
            : mode === 'account' ? account()
            : mode === 'url' ? byURL()
              : projects();
    root.replaceChildren(...(error ? [orpEl('p', { class: cls.err, role: 'alert' }, error)] : []), ...kids.filter(Boolean));
  }
  function connect() {
    const l = gh && gh.login;
    const cancel = () => link(tr('Annuler'), async () => { try { gh = await call('POST', '/github/login/cancel', {}); } catch (e) { /* déjà fini */ } paint(); });
    if (l && l.state === 'pending' && l.web) {
      const name = l.forge || 'GitHub';
      return [
        orpEl('p', null, tr('Dans le navigateur, sur la page de '), orpEl('strong', null, name), tr(', donnez votre accord : croquis se rouvre, connecté.')),
        orpEl('p', { class: 'orp-acts' }, btn(tr('Rouvrir la page'), () => window.open(l.verification_uri, '_blank', 'noopener'), true)),
        note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), tr(' En attente…'), ' ', cancel()),
        l.forge ? null : note(tr('Ça ne marche pas ? '), link(tr('Se connecter avec un code'), () => githubLogin(true)))];
    }
    if (l && l.state === 'pending') {
      return [
        orpEl('p', null, tr('Sur la page de GitHub qui s\'ouvre, collez ce code puis cliquez sur '), orpEl('strong', null, tr('Authorize')), ' :'),
        orpEl('p', { class: 'orp-code', 'aria-label': tr('Code de connexion') }, l.user_code),
        orpEl('p', { class: 'orp-acts' }, btn(tr('Copier le code et ouvrir GitHub'), () => {
          if (navigator.clipboard) navigator.clipboard.writeText(l.user_code).catch(() => {});
          window.open(l.verification_uri, '_blank', 'noopener');
        }, true)),
        note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), tr(' En attente de votre accord sur GitHub : cette fenêtre continue toute seule. '),
          cancel())];
    }
    return [
      l && l.state === 'error' ? orpEl('p', { class: cls.err }, tr('La connexion n\'a pas abouti (') + l.error + ').') : null,
      orpEl('p', null, o.account ? tr('Connectez le compte où croquis sauvegarde vos topos et publie leur page web :') : tr('Connectez le compte où vos topos sont sauvegardés : croquis y retrouve vos topos.')),
      orpHostChoice({ github: () => githubLogin(), codeberg: () => probe('codeberg.org'), other: () => { other = { url: '' }; mode = 'other'; paint(); } }),
      o.onClone && !o.account ? note(link(tr('Copier un topo par son adresse'), () => { mode = 'url'; paint(); })) : null];
  }
  function connectOther() {
    const back = link(tr('Retour'), () => { other = null; mode = 'connect'; paint(); });
    if (!other.probe) {
      const inp = orpEl('input', { type: 'text', value: other.url, placeholder: 'git.exemple.org', spellcheck: 'false', 'aria-label': tr('Adresse de l\'hébergeur'),
        onkeydown: ev => { if (ev.key === 'Enter') probe(inp.value); } });
      setTimeout(() => inp.focus());
      return [orpEl('p', null, tr('Adresse de votre serveur Forgejo ou Gitea :')), inp,
        orpEl('p', { class: 'orp-acts' }, btn(tr('Continuer'), () => probe(inp.value), true)), note(back)];
    }
    const p = other.probe;
    if (p.oauth && !other.token) {
      const useToken = link(tr('utiliser un jeton d\'accès'), () => { other.token = true; other.waiting = 0; paint(); });
      if (other.waiting) return [
        orpEl('p', null, tr('La page de '), orpEl('strong', null, p.name), tr(' s\'est ouverte dans le navigateur : connectez-vous si besoin, puis cliquez sur « Autoriser ». Revenez ensuite ici : la suite est automatique.')),
        note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), tr(' En attente…')),
        orpEl('p', { class: 'orp-acts' }, btn(tr('Rouvrir la page'), oauth)),
        note(tr('Ça ne marche pas ? Vous pouvez aussi '), useToken, '. ', back)];
      return [orpEl('p', null, tr('croquis va ouvrir la page de '), orpEl('strong', null, p.name), tr(' : connectez-vous, puis autorisez croquis. Aucun jeton à créer.')),
        orpEl('p', { class: 'orp-acts' }, btn(tr('Se connecter à ') + p.name, oauth, true)),
        note(tr('Ou '), useToken, '. ', back)];
    }
    const tok = orpEl('input', { type: 'password', autocomplete: 'off', spellcheck: 'false', 'aria-label': tr('Jeton'), onkeydown: ev => { if (ev.key === 'Enter') tokenLogin(tok.value); } });
    return [
      orpEl('p', null, tr('1. Sur '), orpEl('strong', null, p.name), tr(', créez un jeton d\'accès pour croquis :')),
      orpEl('p', { class: 'orp-acts' }, btn(tr('Ouvrir la page des jetons'), () => window.open(p.token_url, '_blank', 'noopener'))),
      note(p.token_help),
      orpEl('p', null, tr('2. Collez le jeton ici :')), tok,
      orpEl('p', { class: 'orp-acts' }, btn(tr('Connecter'), () => tokenLogin(tok.value), true)),
      note(tr('Le jeton reste sur cet appareil. '), back)];
  }
  // le compte connecté : à qui il est, à quoi il sert, et les deux gestes possibles
  function account() {
    const a = acct() || {};
    return [
      orpEl('p', { class: 'orp-who' }, orpEl('span', { class: 'orp-dot on', 'aria-hidden': 'true' }), tr(' Connecté à ') + (a.forge || 'GitHub') + ' : ', orpEl('strong', null, a.login || '')),
      note(tr('C\'est le compte de cet appareil : croquis y sauvegarde vos topos et publie leur page web. Un seul compte à la fois ; pour en utiliser un autre, déconnectez celui-ci.')),
      orpEl('p', { class: 'orp-acts' },
        o.onClone ? btn(tr('Mes topos en ligne'), () => load(false), true) : null,
        btn(tr('Se déconnecter'), () => { mode = 'logout'; paint(); }))];
  }
  function confirmLogout() {
    const a = acct() || {};
    return [orpEl('p', null, tr('Se déconnecter du compte ') + (a.forge || '') + ' ', orpEl('strong', null, a.login || ''), ' ?'),
      note(tr('Le compte est oublié sur cet appareil ; « Publier » demandera de se reconnecter. Rien n\'est supprimé en ligne : vos topos et leur page web restent.')),
      orpEl('p', { class: 'orp-acts' }, btn(tr('Annuler'), () => { mode = o.account ? 'account' : 'list'; paint(); }), btn(tr('Se déconnecter'), logout, true))];
  }
  function byURL() {
    const url = orpEl('input', { type: 'text', placeholder: 'https://codeberg.org/compte/mon-topo-donnees', spellcheck: 'false', autocomplete: 'off', 'aria-label': tr('Adresse du dépôt des données'),
      onkeydown: ev => { if (ev.key === 'Enter' && url.value.trim()) clone(url.value.trim()); } });
    setTimeout(() => url.focus());
    return [
      orpEl('p', null, tr('Adresse de la '), orpEl('strong', null, 'sauvegarde'), tr(' du topo (le dépôt qui contient topo.yaml ou library.yaml, pas celui de la page web) :')),
      url, parentField(),
      o.rootNote ? note(o.rootNote) : null,
      orpEl('p', { class: 'orp-acts' }, gh && gh.available ? btn(tr('Retour'), () => start()) : null, btn(tr('Copier et ouvrir'), () => { if (url.value.trim()) clone(url.value.trim()); }, true)),
      gh && gh.available && !gh.account ? null : note(tr('Un dépôt public, ou un dépôt auquel git a accès sur cet appareil.'))];
  }
  function parentField() {
    return parentIn ? orpEl('label', { class: 'orp-field' }, tr('Ranger la copie dans (un dossier au nom du dépôt y sera créé)'), parentIn) : null;
  }
  function projects() {
    const a = acct() || (list && list.account) || {};
    const head = orpEl('p', { class: 'orp-acct' }, tr('Compte ') + (a.forge || '') + ' : ', orpEl('strong', null, a.login || ''), ' · ',
      o.account ? link(tr('Retour au compte'), () => { mode = 'account'; paint(); }) : link(tr('Se déconnecter'), () => { mode = 'logout'; paint(); }));
    if (!list) return [head, note(orpEl('span', { class: 'orp-dot', 'aria-hidden': 'true' }), tr(' Recherche de vos topos en ligne…'))];
    const all = list.projects || [];
    const q = filter.trim().toLowerCase();
    const shown = q ? all.filter(p => (p.title + ' ' + p.repo).toLowerCase().includes(q)) : all;
    const search = all.length > 6 ? orpEl('input', { type: 'search', value: filter, placeholder: tr('Chercher un topo'), 'aria-label': tr('Chercher un topo'),
      oninput: ev => { filter = ev.target.value; const pos = ev.target.selectionStart; paint(); const s = root.querySelector('input[type=search]'); if (s) { s.focus(); s.setSelectionRange(pos, pos); } } }) : null;
    const items = shown.map(p => orpEl('li', { class: 'orp-item' },
      orpEl('div', { class: 'orp-main' },
        orpEl('strong', null, p.title), ' ', orpEl('span', { class: 'orp-tag' }, p.kind === 'library' ? tr('bibliothèque') : 'topo'),
        p.private ? orpEl('span', { class: 'orp-tag' }, tr('privé')) : null,
        orpEl('small', null, tr('Sauvegarde : ') + p.repo),
        ...(p.sites.length ? p.sites.map(s => orpEl('small', null, tr('Page web') + (s.topo ? ' (' + s.topo + ')' : '') + ' : ' + s.repo + (s.url ? ' — ' : ''),
          s.url ? orpEl('a', { href: s.url, target: '_blank', rel: 'noopener noreferrer' }, s.url.replace(/^https?:\/\//, '')) : null))
          : [orpEl('small', null, tr('Page web : pas encore publiée'))]),
        p.local ? orpEl('small', null, tr('Déjà sur cet appareil : ') + p.local) : null),
      p.local ? btn(tr('Ouvrir'), () => o.onOpenLocal(p.local), true) : btn(tr('Copier et ouvrir'), () => clone(p.repo), true)));
    return [head,
      all.length ? null : orpEl('p', null, tr('Aucun topo sur ce compte pour l\'instant : un topo y apparaît après sa première publication (bouton « Publier »).')),
      search,
      shown.length ? orpEl('ul', { class: 'orp-list' }, ...items) : (all.length ? note(tr('Aucun topo ne correspond.')) : null),
      parentField(),
      o.rootNote && all.length ? note(o.rootNote) : null,
      list.skipped ? note(trn(list.skipped, '{0} dépôt n\'a pas pu être lu (droits, limite de l\'hébergeur).', '{0} dépôts n\'ont pas pu être lus (droits, limite de l\'hébergeur).', list.skipped)) : null,
      note(link(tr('Actualiser'), () => load(true)), ' · ', link(tr('Copier un autre topo par son adresse'), () => { mode = 'url'; paint(); }))];
  }

  start();
  return { el: root, destroy() { dead = true; clearTimeout(timer); } };
}

// Choix de l'hébergeur, en cartes : ce que chacun permet, en une ligne. Partagé par l'assistant d'ouverture, la
// fenêtre Compte et Publier (publish.js).
/** @param {{ github: () => void, codeberg: () => void, other: () => void }} act */
function orpHostChoice(act) {
  const card = (name, tag, text, onclick) => orpEl('button', { type: 'button', class: 'orp-host', onclick },
    orpEl('strong', null, name), tag ? orpEl('span', { class: 'orp-tag' }, tag) : null, orpEl('small', null, text));
  return orpEl('div', { class: 'orp-hosts' },
    card('GitHub', tr('le plus courant'), tr('Page web gratuite. Publication automatique quand vous êtes plusieurs.'), act.github),
    card(tr('Codeberg'), null, tr('Association à but non lucratif, en Europe. Page web gratuite.'), act.codeberg),
    card(tr('Mon propre serveur'), null, tr('Forgejo ou Gitea : sauvegarde seulement, pas de page web.'), act.other),
    orpEl('p', { class: 'orp-hostnote' }, tr('Un seul compte par appareil, pour publier comme pour retrouver vos topos ; vous pourrez en changer.')),
    // le service hébergé (croquis-host) a ses propres comptes, sur invitation : il reste à part, une ligne y renvoie
    orpEl('p', { class: 'orp-hostnote orp-hosted' }, tr('Un club ou une fédération ? Le service hébergé croquis-host s\'utilise dans le navigateur, avec ses propres comptes sur invitation : '),
      orpEl('button', { type: 'button', class: 'orp-link', onclick: () => window.open(ORP_HOSTED_DOC, '_blank', 'noopener') }, 'en savoir plus'), '.'));
}
// guide du service hébergé (docs/guide/service-heberge.md), ouvert dans le navigateur (application : celui du système)
const ORP_HOSTED_DOC = 'https://github.com/puppetmaster/topos/blob/main/docs/guide/service-heberge.md';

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
