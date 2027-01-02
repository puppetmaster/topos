'use strict';
/* Bouton « Publier » de l'en-tête : sur GitHub ou une autre forge (Codeberg, Forgejo, Gitea ; croquis serve, application
   de bureau), un assistant qui connecte le compte une fois puis, d'un clic, sauvegarde les données dans un dépôt privé et met le site en ligne (POST /api/publish/all,
   voir internal/editor/publish_all.go). Aucun jeton n'est saisi ici. Les réglages manuels (autre hébergeur, clé SSH)
   restent dans topo.yaml (publish:) et les tâches publish:pages / publish:rsync.
   Service hébergé : hostedPublishDialog. */

const pubDate = iso => { const d = new Date(iso); return isNaN(d.getTime()) ? '' : d.toLocaleString(LOCALE, { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }); };
let pubWatch = 0; // minuterie du suivi de la publication (service hébergé, voir poll)
const pubSize = n => n >= 1e6 ? decimal((n / 1e6).toFixed(1)) + tr(' Mo') : Math.max(1, Math.round(n / 1e3)) + tr(' ko');

// Publier (bouton de l'en-tête) : un assistant qui mène toujours à une seule action.
//   1. pas de git : comment l'installer ;
//   2. pas de compte (ou connexion expirée) : GitHub par code, ou une autre forge par un jeton (POST /api/forge/…) ;
//   3. sinon un seul bouton « Publier » : les données sont sauvegardées dans un dépôt privé et le site mis en
//      ligne sur GitHub Pages (POST /api/publish/all), dépôts créés et nommés par topo. Un échec dit quoi faire.
// Les réglages (dépôts, publication automatique, compte) sont rangés sous « Options ».
// o.relogin : ouverte par « Se reconnecter » : la connexion au même hébergeur commence tout de suite
async function publishDialog(o) {
  pubBadge.self = true; // ce qui s'envoie d'ici est annoncé dans la fenêtre : pas de message en plus (pubBadgeRefresh)
  let info;
  try { info = await api('/api/publish'); } catch (e) { toast(e.message, 'err'); return; }
  if (info.hosted) { hostedPublishDialog(info); return; }
  const topoKey = CTX.topo;
  const body = h('div', { class: 'pubbody', 'aria-live': 'polite' });
  let closed = false, wait = 0, check = null; // check : jeton encore accepté (null : pas encore vérifié)
  const close = () => { closed = true; clearTimeout(wait); box.remove(); document.removeEventListener('keydown', onkey, true); pubBadgeRefresh(); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.pub)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const box = h('div', { class: 'modal dlg pub', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Publier') }, h('h2', null, tr('Publier')), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, tr('Fermer')))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  let pdfOn = info.config ? !!info.config.pdf : !!info.typst;
  let justDone = false; // la publication vient de finir dans cette fenêtre : écran « C'est en ligne »
  let other = null; // connexion à une autre forge : {url, probe} (null : GitHub)
  const acc = () => (info.github || {}).account || {};
  const FN = () => acc().forge || 'GitHub'; // nom de l'hébergeur du compte

  async function reload() {
    try { Object.assign(info, await api('/api/publish')); } catch (e) { /* réessai au prochain tour */ }
  }
  // suivi : connexion en attente, publication en cours
  function follow() {
    clearTimeout(wait);
    if (closed || CTX.topo !== topoKey) return;
    const gh = info.github || {};
    const job = info.job;
    const pending = gh.login && gh.login.state === 'pending';
    const running = job && job.state === 'running';
    if (!pending && !running) return;
    wait = setTimeout(async () => {
      const was = !!(info.github && info.github.account);
      await reload();
      if (info.github && info.github.account && !was) { check = true; toast(tr('Compte ') + FN() + tr(' connecté')); accountRefresh(); }
      if (running && info.job && info.job.state !== 'running') {
        justDone = info.job.state === 'done';
        if (info.job.topo_mtime) { // topo.yaml a reçu les réglages : pas de faux conflit sur la page Topo
          if (topo) topo.topoMTime = info.job.topo_mtime;
          document.dispatchEvent(new CustomEvent('topo-mtime', { detail: info.job.topo_mtime }));
        }
      }
      paint(); follow();
    }, running ? 1500 : 2000);
  }
  async function post(path, data) {
    try { return await jsonPost(path, data || {}); } catch (e) { toast(e.message, 'err'); return null; }
  }
  async function login(code) {
    const r = await post('/api/github/login', { code: code === true });
    if (r) info.github = r;
    if (r && r.login && r.login.web) window.open(r.login.verification_uri, '_blank', 'noopener'); // application Android : pas de code
    paint(); follow();
  }
  async function relogin() {
    const a = acc();
    const r = await post('/api/github/logout');
    if (r) info.github = r;
    check = null;
    accountRefresh();
    if (a.kind === 'forgejo') { other = { url: a.url || 'codeberg.org' }; paint(); return; } // nouveau jeton
    await login();
  }
  async function probe(url) {
    let p;
    try { p = await jsonPost('/api/forge/probe', { url }); } catch (e) { toast(e.message, 'err'); return; }
    other = { url: p.url, probe: p };
    paint();
  }
  // connexion directe (OAuth) : la page « Autoriser topo » de l'hébergeur, puis retour automatique ; on attend le compte
  async function oauthLogin() {
    let r;
    try { r = await jsonPost('/api/forge/oauth/start', { url: other.url }); } catch (e) { toast(e.message, 'err'); return; }
    window.open(r.url, '_blank', 'noopener'); // application de bureau : navigateur du système
    other.waiting = Date.now();
    paint();
    const tick = async () => {
      if (closed || !other || !other.waiting) return;
      await reload();
      if (info.github && info.github.account) { other = null; check = true; toast(tr('Compte ') + FN() + tr(' connecté')); accountRefresh(); paint(); return; }
      if (info.github && info.github.login && info.github.login.state === 'error') { other = null; paint(); return; } // il dit pourquoi
      if (Date.now() - other.waiting > 10 * 60 * 1000) { other.waiting = 0; paint(); return; }
      setTimeout(tick, 2000);
    };
    setTimeout(tick, 2000);
  }
  // conflit : les deux versions de chaque fichier, côte à côte ; on garde l'une ou l'autre, puis on publie
  async function resolveConflicts() {
    let files;
    try { files = (await api('/api/github/data/conflicts')).files || []; } catch (e) { toast(e.message, 'err'); return; }
    if (!files.length) { toast(tr('Plus de conflit : publication')); publish(); return; }
    const choice = {};
    const label = p => {
      const m = /^(?:sites\/([^/]+)\/)?sectors\/([^/]+)\.ya?ml$/.exec(p);
      if (m) return tr('Secteur « {0} »', m[2]) + (m[1] ? tr(' (site {0})', m[1]) : '');
      if (/site\.yaml$/.test(p)) return tr('Informations du site ') + (p.split('/')[1] || '');
      if (/(^|\/)topo\.yaml$/.test(p)) return tr('Informations du topo');
      return p;
    };
    const pane = (txt, other) => {
      const a = (txt || '').split('\n'), b = (other || '').split('\n');
      return h('pre', { class: 'cfpane' }, a.map((l, i) => h('span', { class: l !== b[i] ? 'cfdiff' : null }, l + '\n')));
    };
    const rows = files.map(f => {
      const pick = v => { choice[f.path] = v; mine.classList.toggle('on', v === 'mine'); theirs.classList.toggle('on', v === 'theirs'); ctl && ctl.sync(); };
      const mine = h('button', { class: 'btn cfpick', onclick: () => pick('mine') }, tr('Garder ma version'));
      const theirs = h('button', { class: 'btn cfpick', onclick: () => pick('theirs') }, tr('Garder l\'autre version'));
      return { f, pick, node: h('section', { class: 'cffile' }, h('h3', null, label(f.path)), h('p', { class: 'note' }, f.path),
        f.binary ? h('p', { class: 'note' }, tr('Fichier image : pas d\'aperçu.')) : h('div', { class: 'cfcols' },
          h('div', null, h('p', { class: 'cfh' }, tr('Ma version')), pane(f.mine, f.theirs)),
          h('div', null, h('p', { class: 'cfh' }, tr('L\'autre version (dépôt)')), pane(f.theirs, f.mine))),
        h('p', { class: 'pubacts' }, mine, ' ', theirs)) };
    });
    let ctl = null;
    const ok = await dialog({ title: tr('Choisir les versions à garder'), confirm: tr('Appliquer et publier'), wide: true,
      body: c => { ctl = c; return [
        h('p', null, trn(files.length, '{0} fichier a été modifié', '{0} fichiers ont été modifiés', files.length) + tr(' ici et ailleurs. Les lignes qui diffèrent sont surlignées.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn small', onclick: () => rows.forEach(r => r.pick('mine')) }, tr('Tout garder de mon côté')), ' ',
          h('button', { class: 'btn small', onclick: () => rows.forEach(r => r.pick('theirs')) }, tr('Tout prendre de l\'autre côté'))),
        ...rows.map(r => r.node)]; },
      valid: () => files.every(f => choice[f.path]) });
    if (!ok) return;
    try { await jsonPost('/api/github/data/resolve', { choices: choice }); } catch (e) { toast(e.message, 'err'); return; }
    toast(tr('Versions fusionnées'));
    publish();
  }
  async function tokenLogin(tok) {
    let r;
    try { r = await jsonPost('/api/forge/token', { url: other.url, token: tok }); } catch (e) { toast(e.message, 'err'); return; }
    info.github = r; other = null; check = true;
    toast(tr('Compte ') + FN() + tr(' connecté')); accountRefresh();
    await reload(); paint();
  }
  async function publish() {
    let r;
    try {
      r = await api('/api/publish/all', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ pdf: pdfOn }) });
    } catch (e) {
      info.job = { state: 'error', error: e.message, fix: e.data && e.data.fix, finished: new Date().toISOString(), all: true };
      paint(); return;
    }
    info.job = r.job; justDone = false;
    paint(); follow();
  }

  function paint() {
    if (closed) return;
    const gh = info.github || {};
    const job = info.job && info.job.all ? info.job : (info.job && info.job.state === 'running' ? info.job : null);
    let kids;
    if (!gh.available) kids = [h('p', null, tr('La publication n\'est pas disponible dans cette version de croquis.')), offline()];
    else if (!info.git) kids = needGit();
    else if (job && job.state === 'running') kids = progress(job);
    else if (!gh.account) kids = other ? connectOther() : connect(gh);
    else if (check === false) kids = expired();
    else if (job && job.state === 'error') kids = failure(job);
    else if (justDone && job && job.state === 'done') kids = success(job);
    else kids = ready();
    body.replaceChildren(...kids.filter(Boolean));
    const first = body.querySelector('.btn.primary');
    if (first && !body.contains(document.activeElement)) first.focus();
  }

  // ---- étapes ----
  function stepper(n) {
    const names = [tr('Connexion'), tr('Publication')];
    return h('ol', { class: 'pubsteps' }, names.map((t, i) => h('li', { class: i + 1 < n ? 'done' : i + 1 === n ? 'cur' : '' }, t)));
  }
  // sans compte (ni git) : le PDF et le site s'obtiennent quand même, en fichiers (common.js : fullPDF, siteExport)
  function offline() {
    const pdf = fullPDFAvailable() ? h('button', { class: 'btn', onclick: () => { close(); fullPDF(); } }, tr('PDF complet')) : null;
    const site = siteExportAvailable() ? h('button', { class: 'btn', onclick: () => { close(); siteExport(); } }, tr('Télécharger le site')) : null;
    const books = bookletSites().flatMap(st => bookletLangs().map(l => h('button', { class: 'btn', onclick: () => { close(); bookletPDF(st.slug, l); } }, bookletLabel(st, l))));
    if (!pdf && !site && !books.length) return null;
    return h('div', { class: 'puboffline' }, h('h3', { class: 'dlgsub' }, tr('Sans compte')),
      h('p', { class: 'note' }, tr('Juste le PDF ou le site web en fichiers, à imprimer ou à déposer chez l\'hébergeur de votre choix ? Rien n\'est publié.')),
      h('p', { class: 'pubacts' }, pdf, pdf ? ' ' : null, ...books.flatMap(b => [b, ' ']), site));
  }
  function needGit() {
    const os = /Win/.test(navigator.platform) ? 'win' : /Mac/.test(navigator.platform) ? 'mac' : 'linux';
    const how = {
      win: [h('a', { class: 'btn primary', href: 'https://git-scm.com/download/win', target: '_blank', rel: 'noopener noreferrer' }, tr('Télécharger git pour Windows ↗')),
        h('p', { class: 'note' }, tr('Lancez l\'installateur et gardez les choix proposés, puis revenez ici.'))],
      mac: [h('p', null, tr('Ouvrez l\'application Terminal, tapez '), h('code', null, 'xcode-select --install'), tr(' puis validez. Revenez ici une fois l\'installation finie.'))],
      linux: [h('p', null, tr('Installez le paquet '), h('code', null, tr('git')), tr(' de votre distribution, par exemple '), h('code', null, 'sudo apt install git'), '.')],
    }[os];
    return [h('p', null, tr('Pour publier, croquis a besoin du logiciel libre '), h('strong', null, tr('git')), tr(', qui n\'est pas installé sur cette machine.')),
      ...how,
      h('p', { class: 'pubacts' }, h('button', { class: 'btn', onclick: async () => { await reload(); paint(); if (!info.git) toast(tr('git est toujours introuvable : redémarrez topo après l\'installation'), 'err'); } }, tr('C\'est installé, continuer'))),
      offline()];
  }
  const noSiteHere = () => tr('Le site et le PDF ne se construisent pas sur cet appareil : publiez-les depuis un ordinateur, ou utilisez un compte GitHub, qui les construit à votre place.');
  function connect(gh) {
    const l = gh.login;
    const cancel = () => h('button', { class: 'linkbtn', onclick: async () => { const r = await post('/api/github/login/cancel'); if (r) info.github = r; paint(); } }, tr('Annuler'));
    if (l && l.state === 'pending' && l.web) return [stepper(1),
      h('p', null, tr('Dans le navigateur, sur la page de '), h('strong', null, l.forge || 'GitHub'), tr(', donnez votre accord : croquis se rouvre, connecté.')),
      h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => window.open(l.verification_uri, '_blank', 'noopener') }, tr('Rouvrir la page'))),
      h('p', { class: 'note' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), tr(' En attente…'), ' ', cancel()),
      l.forge ? null : h('p', { class: 'note' }, tr('Ça ne marche pas ? '), h('button', { class: 'linkbtn', onclick: () => login(true) }, tr('Se connecter avec un code')))];
    if (l && l.state === 'pending') {
      const open = h('a', { class: 'btn primary', href: l.verification_uri, target: '_blank', rel: 'noopener noreferrer',
        onclick: () => { if (navigator.clipboard) navigator.clipboard.writeText(l.user_code).catch(() => {}); } }, tr('Copier le code et ouvrir GitHub ↗'));
      return [stepper(1),
        h('p', null, tr('Sur la page de GitHub qui s\'ouvre, collez ce code puis cliquez sur '), h('strong', null, tr('Authorize')), ' :'),
        h('p', { class: 'ghcode', 'aria-label': tr('Code de connexion') }, l.user_code),
        h('p', { class: 'pubacts' }, open),
        h('p', { class: 'note' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), tr(' croquis attend votre accord sur GitHub, cette fenêtre continuera toute seule. '),
          cancel())];
    }
    // même choix que l'assistant d'ouverture (openrepo.js) : l'hébergeur en un bouton
    return [stepper(1),
      gh.error ? h('p', { class: 'puberr' }, gh.error) : null,
      l && l.state === 'error' ? h('p', { class: 'puberr' }, tr('La connexion n\'a pas abouti (') + l.error + tr('). Recommencez :')) : null,
      h('p', null, tr('Où mettre votre topo en ligne ? Connectez votre compte une seule fois : ensuite, un clic suffit.')),
      info.remote ? h('p', { class: 'note' }, noSiteHere()) : null,
      orpHostChoice({ github: () => login(), codeberg: () => probe('codeberg.org'), other: () => { other = { url: '' }; paint(); } }),
      h('p', { class: 'note' }, tr('Pas encore de compte ? Il se crée gratuitement : '),
        h('a', { href: 'https://github.com/signup', target: '_blank', rel: 'noopener noreferrer' }, tr('GitHub ↗')), ' · ',
        h('a', { href: 'https://codeberg.org/user/sign_up', target: '_blank', rel: 'noopener noreferrer' }, tr('Codeberg ↗')),
        ', puis revenez ici.'),
      offline()];
  }
  // autre forge : l'instance (Codeberg par défaut), puis un jeton créé sur sa page
  function connectOther() {
    const back = h('button', { class: 'linkbtn', onclick: () => { other = null; paint(); } }, tr('Retour'));
    if (!other.probe) {
      const inp = h('input', { type: 'text', value: other.url, placeholder: 'git.exemple.org', autocomplete: 'off', spellcheck: false, 'aria-label': tr('Adresse de l\'hébergeur'), onkeydown: ev => { if (ev.key === 'Enter') probe(inp.value); } });
      setTimeout(() => inp.focus());
      return [stepper(1),
        h('p', null, tr('Adresse de votre serveur Forgejo ou Gitea : croquis y sauvegarde les données du topo (et y publie le site si elle le permet).')),
        h('label', { class: 'dlgfield' }, tr('Adresse de l\'hébergeur'), inp),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => probe(inp.value) }, tr('Continuer'))),
        h('p', { class: 'note' }, back)];
    }
    const p = other.probe;
    if (p.oauth && !other.token) {
      const useToken = h('button', { class: 'linkbtn', onclick: () => { other.token = true; other.waiting = 0; paint(); } }, tr('utiliser un jeton d\'accès'));
      if (other.waiting) return [stepper(1),
        h('p', { class: 'pubbig' }, tr('Autorisez croquis sur ') + p.name + '…'),
        h('p', null, tr('La page de ') + p.name + tr(' s\'est ouverte dans le navigateur : connectez-vous si besoin, puis cliquez sur « Autoriser ». Cette fenêtre continue toute seule.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn', onclick: () => oauthLogin() }, tr('Rouvrir la page'))),
        h('p', { class: 'note' }, tr('Ça ne marche pas ? Vous pouvez aussi '), useToken, '. ', back)];
      return [stepper(1),
        h('p', null, tr('croquis va ouvrir la page de '), h('strong', null, p.name), tr(' : connectez-vous, puis autorisez croquis. Aucun jeton à créer.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary big', onclick: () => oauthLogin() }, tr('Se connecter à ') + p.name)),
        p.pages ? null : h('p', { class: 'note' }, p.name + tr(' ne publie pas de site web : croquis y sauvegardera les données du topo.')),
        h('p', { class: 'note' }, tr('Ou '), useToken, tr('. Le compte reste sur cette machine. '), back)];
    }
    const tok = h('input', { type: 'password', autocomplete: 'off', spellcheck: false, 'aria-label': tr('Jeton'), onkeydown: ev => { if (ev.key === 'Enter') tokenLogin(tok.value); } });
    return [stepper(1),
      h('p', null, tr('1. Sur '), h('strong', null, p.name), tr(', créez un jeton d\'accès pour croquis :')),
      h('p', { class: 'pubacts' }, h('a', { class: 'btn primary', href: p.token_url, target: '_blank', rel: 'noopener noreferrer' }, tr('Ouvrir la page des jetons ↗'))),
      h('p', { class: 'note' }, p.token_help),
      h('p', null, tr('2. Copiez le jeton affiché et collez-le ici :')),
      h('label', { class: 'dlgfield' }, tr('Jeton'), tok),
      h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => tokenLogin(tok.value) }, tr('Connecter'))),
      p.pages ? null : h('p', { class: 'note' }, p.name + tr(' ne publie pas de site web : croquis y sauvegardera les données du topo.')),
      h('p', { class: 'note' }, tr('Le jeton reste sur cette machine. '), back)];
  }
  function expired() {
    return [h('p', null, tr('La connexion de croquis à votre compte ') + FN() + ' ', h('strong', null, acc().login), tr(' n\'est plus valable (accès retiré ou expiré).')),
      h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: relogin }, tr('Se reconnecter')))];
  }
  const siteURL = () => info.pages_url || info.pages_preview || '';
  function pdfBox() {
    const box = h('input', { type: 'checkbox', checked: pdfOn && !!info.typst, disabled: !info.typst, onchange: () => { pdfOn = box.checked; } });
    return [h('label', { class: 'pubcheck' }, box, tr(' Proposer aussi le PDF du topo en téléchargement')),
      info.typst ? null : h('p', { class: 'note' }, tr('typst est introuvable sur cette machine : le PDF ne peut pas être joint.'))];
  }
  function ready() {
    const errs = info.topo_errors || [];
    const kids = [];
    if (info.pages === false) { // hébergeur sans site : sauvegarde des données seulement
      const n = info.pending;
      kids.push(h('p', null, tr('Les données du topo (secteurs, photos, textes) sont sauvegardées sur '), h('strong', null, FN()), tr(', dans une sauvegarde privée.')),
        h('p', { class: n ? '' : 'pubok' }, n > 0 ? n + (n > 1 ? tr(' modifications ne sont pas encore sauvegardées.') : tr(' modification n\'est pas encore sauvegardée.')) : n < 0 ? tr('Pas encore sauvegardé.') : tr('✓ Tout est sauvegardé.')),
        h('p', { class: 'note' }, info.remote ? noSiteHere() : FN() + tr(' ne publie pas de site web.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary big', onclick: publish }, tr('Sauvegarder'))), options());
      return kids;
    }
    const first = !info.site_on_github;
    if (first) {
      kids.push(stepper(2),
        h('p', null, tr('Votre topo sera en ligne à l\'adresse '), h('strong', null, siteURL()), tr(', visible par tous.')),
        h('p', { class: 'note' }, tr('Vos fichiers de travail (secteurs, photos, textes) sont sauvegardés à part, dans une sauvegarde privée que vous seul voyez. croquis crée et nomme tout pour vous.')));
    } else {
      kids.push(h('p', { class: 'publive' }, tr('En ligne : '), h('a', { href: siteURL(), target: '_blank', rel: 'noopener noreferrer' }, siteURL() + ' ↗')));
      const n = info.pending;
      kids.push(h('p', { class: n ? '' : 'pubok' }, n > 0 ? (n + (n > 1 ? tr(' modifications ne sont pas encore publiées.') : tr(' modification n\'est pas encore publiée.'))) : n < 0 ? tr('Les données n\'ont pas encore été sauvegardées.') : tr('✓ Tout est publié et sauvegardé.')));
    }
    if (!first) kids.push(pullLine(info.data && info.data.pull));
    if (errs.length) {
      kids.push(h('div', { class: 'puberrs' }, h('p', null, h('strong', null, tr('À corriger avant de publier :'))), h('ul', null, errs.map(e => h('li', null, e)))));
    }
    kids.push(...pdfBox());
    if (info.remote) kids.push(h('p', { class: 'note' }, tr('GitHub construit le site et le PDF à la place de cet appareil : comptez quelques minutes.')));
    kids.push(h('p', { class: 'pubacts' }, h('button', { class: 'btn primary big', disabled: errs.length > 0, onclick: publish }, first ? tr('Publier') : (info.pending ? tr('Publier les modifications') : tr('Publier à nouveau')))));
    if (!first || info.data) kids.push(options());
    return kids;
  }
  const STEPS = [['Préparation', tr('Préparation')], ['Sauvegarde', tr('Sauvegarde des données')], ['Construction', tr('Construction du site')], ['Envoi', tr('Envoi du site')], ['Mise en ligne', tr('Mise en ligne')]];
  const runLink = j => j.run_url ? h('p', { class: 'note' }, h('a', { href: j.run_url, target: '_blank', rel: 'noopener noreferrer' }, tr('Suivre la construction sur GitHub ↗'))) : null;
  function progress(j) {
    const steps = info.remote ? STEPS.filter(([k]) => k !== 'Envoi').map(([k, t]) => [k, k === 'Construction' ? tr('Construction par GitHub') : t]) : STEPS;
    const cur = j.step || '';
    let at = steps.findIndex(([k]) => cur.startsWith(k) || (k === 'Construction' && /^(PDF|Construction)/.test(cur)) || (k === 'Envoi' && /^(Envoi|Activation)/.test(cur)));
    if (!j.all) at = -1;
    const s = Math.round((Date.now() - new Date(j.started).getTime()) / 1000);
    // détail sous l'étape (« PDF du site … », sous-étape de la sauvegarde), jamais une redite de son nom
    const detail = (k, t) => { const d = cur.replace(/^Sauvegarde des données( · )?/, ''); return stepText(d && d !== cur ? d : d && !d.startsWith(k) && d !== t ? d : ''); };
    return [
      j.all ? h('ol', { class: 'pubprog' }, steps.map(([k, t], i) => { const d = i === at ? detail(k, t) : ''; return h('li', { class: i < at ? 'done' : i === at ? 'cur' : '' }, t, d ? h('span', { class: 'note' }, ' · ' + d) : null); })) : h('p', null, stepText(cur) + '…'),
      // dernière étape : le site est envoyé, l'hébergeur le met en ligne ; il est souvent déjà visible
      j.all && at === steps.length - 1 && j.pages_url ? h('p', null, tr('Le site est envoyé : '), h('a', { href: j.pages_url, target: '_blank', rel: 'noopener noreferrer' }, tr('le voir ↗')), h('span', { class: 'note' }, ' (l\'ancienne version peut encore s\'afficher quelques instants)')) : null,
      h('p', { class: 'note' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' ' + s + ' s. ', info.remote && cur.startsWith('Construction') ? tr('GitHub construit le site : vous pouvez même fermer croquis, la publication se terminera sans lui.')
        : [pdfOn ? tr('Le PDF peut prendre quelques minutes. ') : '', tr('Vous pouvez fermer cette fenêtre et continuer à travailler : la publication se poursuit.')]),
      runLink(j)];
  }
  function success(j) {
    if (j.no_site) {
      return [h('p', { class: 'pubbig' }, tr('✓ Données sauvegardées')),
        h('p', null, tr('Dans le dépôt privé '), h('strong', null, j.data_repo || ''), tr(' sur {0}.', FN())),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn', onclick: () => { justDone = false; paint(); } }, 'OK'))];
    }
    const url = j.pages_url || siteURL();
    const r = j.result || {};
    return [h('p', { class: 'pubbig' }, j.live ? tr('✓ C\'est en ligne !') : info.remote ? tr('✓ Données sauvegardées') : tr('✓ Publié !')),
      h('p', null, h('a', { class: 'btn primary', href: url, target: '_blank', rel: 'noopener noreferrer' }, tr('Voir le site ↗')), ' ', h('code', null, url)),
      j.live ? null : info.remote ? [h('p', { class: 'note' }, tr('GitHub n\'a pas fini : le site se mettra à jour tout seul.')), runLink(j)] : h('p', { class: 'note' }, FN() + tr(' met le site à jour : la nouvelle version est visible d\'ici une à deux minutes.')),
      h('p', { class: 'note' }, tr('Vos données sont sauvegardées') + (j.data_repo ? tr(' dans le dépôt privé ') + j.data_repo : '') + '.' + (j.data && j.data.pulled ? ' ' + j.data.pulled + (j.data.pulled > 1 ? tr(' modifications faites ailleurs ont été récupérées.') : tr(' modification faite ailleurs a été récupérée.')) : '')),
      ...(r.warnings || []).map(w => h('p', { class: 'note' }, '⚠ ' + w)),
      h('p', { class: 'pubacts' }, h('button', { class: 'btn', onclick: () => { justDone = false; paint(); } }, 'OK'))];
  }
  function failure(j) {
    const again = h('button', { class: 'btn primary', onclick: publish }, tr('Réessayer'));
    const what = {
      connect: [h('p', null, FN() + tr(' a refusé l\'accès : la connexion de croquis à votre compte n\'est plus valable.')), h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: relogin }, tr('Se reconnecter')))],
      datarepo: [h('p', null, tr('Le dépôt choisi pour les données ne correspond pas à ce dossier :')), h('p', { class: 'puberr' }, j.error),
        h('p', { class: 'note' }, tr('Choisissez un autre dépôt (ou un dépôt vide). Pour reprendre sur cette machine un topo déjà sauvegardé, ouvrez plutôt une copie du dépôt (git clone) dans un dossier vide.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => chooseRepo('data') }, tr('Choisir un autre dépôt')))],
      branch: [h('p', null, tr('Ce dossier n\'est pas sur la même branche que le dépôt des données :')), h('p', { class: 'puberr' }, j.error),
        h('p', { class: 'note' }, tr('Le dépôt est le bon : ne le changez pas. Vos modifications sont dans ce dossier, rien n\'est perdu.'))],
      scope: [h('p', null, tr('Le jeton donné à croquis n\'a pas tous les droits nécessaires :')), h('p', { class: 'puberr' }, j.error),
        h('p', { class: 'note' }, tr('Créez un nouveau jeton en cochant les droits indiqués, puis collez-le à la place de l\'ancien.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: relogin }, tr('Créer un nouveau jeton')))],
      build: [h('p', null, tr('Vos données sont sauvegardées, mais le site n\'est pas à jour :')), h('p', { class: 'puberr' }, j.error), runLink(j), h('p', { class: 'pubacts' }, again)],
      git: needGit(),
      typst: [h('p', null, tr('Le PDF n\'a pas pu être construit sur cette machine :')), h('p', { class: 'puberr' }, j.error),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => { pdfOn = false; publish(); } }, tr('Publier sans le PDF')))],
      forge: [h('p', null, j.error + '.'),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: async () => { const r = await post('/api/github/logout'); if (r) info.github = r; accountRefresh(); info.job = null; check = null; paint(); } }, tr('Changer de compte')))],
      topo: [h('p', null, tr('Le topo a des erreurs à corriger avant d\'être publié :')), h('p', { class: 'puberr' }, j.error), h('p', { class: 'note' }, tr('Corrigez-les dans l\'éditeur, puis publiez à nouveau.'))],
      conflict: [h('p', null, tr('Quelqu\'un d\'autre a modifié les mêmes fichiers que vous, ailleurs : topo n\'a rien mélangé et rien n\'a été perdu.')),
        h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', onclick: () => resolveConflicts() }, tr('Choisir les versions à garder…'))),
        h('p', { class: 'note' }, tr('Pour chaque fichier, vous gardez votre version ou celle de l\'autre personne ; puis croquis publie. Le site n\'a pas encore été publié.'))],
      network: [h('p', null, FN() + tr(' ne répond pas : vérifiez la connexion à Internet de cette machine.')), h('p', { class: 'pubacts' }, again)],
    }[j.fix] || [h('p', null, tr('La publication n\'a pas abouti :')), h('p', { class: 'puberr' }, j.error), h('p', { class: 'pubacts' }, again)];
    return [h('p', null, h('strong', { class: 'puberr' }, tr('Pas publié.'))), ...what,
      h('p', { class: 'note' }, h('button', { class: 'linkbtn', onclick: () => { info.job = null; paint(); } }, tr('Retour')))];
  }
  function options() {
    const d = info.data || {};
    const acct = (info.github || {}).account || {};
    const web = acct.kind === 'forgejo' ? (acct.url || '') : 'https://github.com'; // pages des dépôts
    const cfgRepo = (() => { const m = /\/([^/]+)\/([^/]+?)(?:\.git)?$/.exec(info.site_on_github && info.config ? info.config.git : ''); return m ? m[1] + '/' + m[2] : ''; })();
    const link = r => h('a', { href: web + '/' + r, target: '_blank', rel: 'noopener noreferrer' }, r + ' ↗');
    const kids = [h('summary', null, tr('Options'))];
    kids.push(h('p', null, tr('Compte ') + FN() + ' : ', h('strong', null, acct.login || '?'), ' ',
      h('button', { class: 'btn small', onclick: async () => { if (await dialog({ title: tr('Se déconnecter de ') + FN() + ' ?', confirm: tr('Se déconnecter'), body: [h('p', null, tr('Le compte est oublié sur cet appareil. La page web et la sauvegarde déjà publiées restent en ligne.'))] })) { const r = await post('/api/github/logout'); if (r) info.github = r; accountRefresh(); paint(); } } }, tr('Se déconnecter'))));
    const pick = kind => h('button', { class: 'linkbtn', onclick: () => chooseRepo(kind) }, tr('Utiliser un dépôt existant…'));
    if (d.repo) kids.push(h('p', null, tr('Sauvegarde (privée) : '), link(d.repo), ' ', pick('data')));
    else if (d.remote) kids.push(h('p', null, tr('Sauvegarde : '), h('code', null, d.remote), ' ', pick('data')));
    else kids.push(h('p', null, tr('Sauvegarde : privée, créée par croquis à la première publication. '), pick('data')));
    if (cfgRepo) kids.push(h('p', null, tr('Page web (publique) : '), link(cfgRepo), info.pages === false ? null : [' ', pick('site')]));
    else if (info.config) kids.push(h('p', null, tr('Page web : '), h('code', null, info.config.git), info.pages === false ? null : [' ', pick('site')]));
    else if (info.pages !== false) kids.push(h('p', null, tr('Page web : publique, créée par croquis à la première publication. '), pick('site')));
    if (cfgRepo && d.repo && acct.kind === 'github' && !info.remote) {
      const box = h('input', { type: 'checkbox', checked: !!info.auto, onchange: () => setAuto(box, cfgRepo) });
      kids.push(h('label', { class: 'pubcheck' }, box, tr(' Publication automatique à plusieurs')),
        h('p', { class: 'note' }, tr('Chaque fois que quelqu\'un sauvegarde les données de ce topo, GitHub remet le site à jour tout seul, même si cette machine est éteinte.')));
    }
    return h('details', { class: 'pubadv' }, ...kids);
  }
  // dépôt existant du compte, pour les données (privé de préférence) ou le site (public)
  async function chooseRepo(kind) {
    let list;
    try { list = (await api('/api/forge/repos')).repos || []; } catch (e) { toast(e.message, 'err'); return; }
    if (kind === 'site') list = list.filter(r => !r.private);
    const sel = h('select', { size: 8, class: 'publist', 'aria-label': tr('Dépôts') });
    const fill = q => {
      sel.replaceChildren(...list.filter(r => r.repo.toLowerCase().includes(q.toLowerCase()))
        .map(r => h('option', { value: r.repo }, r.repo + (r.private ? tr(' (privé)') : tr(' (public)')))));
    };
    fill('');
    const filter = h('input', { type: 'search', placeholder: tr('Filtrer…'), 'aria-label': tr('Filtrer les dépôts'), oninput: () => fill(filter.value) });
    const warn = h('p', { class: 'note puberr' });
    const branch = FN() === 'GitHub' ? 'gh-pages' : 'pages';
    let ctl;
    sel.onchange = () => {
      const r = list.find(x => x.repo === sel.value);
      warn.textContent = kind === 'data' && r && !r.private ? tr('Ce dépôt est public : les données du topo (photos, textes) y seraient visibles par tous.') : '';
      ctl.sync();
    };
    sel.ondblclick = () => { if (sel.value) ctl.close([]); };
    const ok = await dialog({
      title: kind === 'data' ? tr('Dépôt des données') : tr('Dépôt du site'), confirm: tr('Utiliser ce dépôt'), wide: true,
      body: c => {
        ctl = c;
        return [h('p', null, kind === 'data'
          ? tr('Les données de ce dossier seront envoyées dans le dépôt choisi. S\'il contient déjà des données de topo, elles seront réunies avec les vôtres à la prochaine publication ; si elles se contredisent, rien n\'est changé.')
          : [tr('Le site sera publié dans le dépôt choisi, sur la branche '), h('code', null, branch), tr(' : son contenu y est remplacé à chaque publication. Les autres branches ne sont pas touchées.')]),
        list.length ? filter : h('p', { class: 'note' }, kind === 'site' ? tr('Aucun dépôt public où ce compte peut écrire.') : tr('Aucun dépôt où ce compte peut écrire.')),
        list.length ? sel : null, warn];
      },
      valid: () => !!sel.value,
    });
    if (!ok) return;
    const r = kind === 'data' ? await post('/api/github/data/connect', { repo: sel.value }) : await post('/api/publish/site', { repo: sel.value });
    if (!r) return;
    await reload();
    info.job = null;
    toast(kind === 'data' ? tr('Données reliées à ') + sel.value : tr('Site relié à ') + sel.value);
    paint();
  }
  async function setAuto(box, cfgRepo) {
    const on = box.checked;
    const ok = await dialog(on ? { title: tr('Publication automatique ?'), confirm: tr('Activer'), wide: true, body: [
      h('p', null, tr('Après chaque sauvegarde des données, GitHub reconstruira le site et le publiera dans '), h('code', null, cfgRepo), '.'),
      h('p', { class: 'note' }, tr('croquis crée une clé qui ne donne accès qu\'au dépôt du site et la range dans le dépôt des données.'))] }
      : { title: tr('Arrêter la publication automatique ?'), confirm: tr('Arrêter'), body: [h('p', null, tr('Le site déjà publié reste en ligne.'))] });
    if (!ok) { box.checked = !on; return; }
    const r = await post('/api/publish/auto', { enabled: on });
    if (!r) { box.checked = !on; return; }
    info.auto = r.auto;
    toast(on ? tr('Publication automatique activée') : tr('Publication automatique arrêtée'));
    publish(); // la sauvegarde qui suit met le fichier de publication en service
  }

  paint();
  follow();
  if (o && o.relogin && info.github && info.github.account) relogin();
  if (info.github && info.github.account) {
    api('/api/github/check').then(r => { check = !!r.ok; if (!check) paint(); }).catch(() => {});
  }
}

// Pastille du bouton « Publier » : modifications pas encore publiées (croquis serve, application de bureau).
// Rien en attente : une coche (.uptodate) et l'heure de la dernière vérification dans l'infobulle. Quand les
// modifications en attente partent sans passer par la fenêtre Publier (git push à la main, autre outil), un message
// le dit. pubBadge.pending : dernier nombre vu (null : pas encore lu) ; self : la fenêtre Publier a été ouverte depuis.
let pubBadgeTimer = 0;
const pubBadge = { pending: null, self: false, seq: 0 };
async function pubBadgeRefresh() {
  clearTimeout(pubBadgeTimer);
  const btn = $('.apphead .pubbtn');
  if (!btn || !CTX.topo || (WS && WS.hosted)) return;
  let info;
  const seq = ++pubBadge.seq;
  try { info = await api('/api/publish'); } catch (e) { info = null; }
  if (seq !== pubBadge.seq) return; // une lecture plus récente est partie : son état prime
  syncUpdate(info && !info.hosted && info.data && info.data.pull);
  if (info && !info.hosted && info.github && info.github.available) {
    const n = info.site_on_github || info.pages === false ? info.pending : 0; // (hébergeur sans site : données seulement)
    const running = info.job && info.job.state === 'running';
    btn.classList.toggle('haspending', n > 0 || running);
    btn.dataset.pending = running ? '…' : n > 0 ? (n > 99 ? '99+' : String(n)) : '';
    btn.title = running ? tr('Publication en cours') : n > 0 ? n + (n > 1 ? tr(' modifications pas encore publiées') : tr(' modification pas encore publiée')) + tr(' : publier') : tr('Publier le site et sauvegarder les données');
    const pull = info.data && info.data.pull;
    if (pull && pull.conflict && !running) {
      btn.classList.add('haspending');
      btn.dataset.pending = '!';
      btn.title = tr('Des modifications faites ailleurs touchent les mêmes fichiers que les vôtres : publier pour choisir quoi garder');
    } else if (pull && pull.behind > 0 && !running) {
      // versions faites ailleurs qui attendent que vos modifications soient enregistrées : Publier les prend tout de suite
      btn.classList.add('haspending');
      btn.dataset.pending = '↓' + (n > 0 ? ' ' + btn.dataset.pending : '');
      btn.title = pullWaiting(pull) + tr(' Publier ') + trn(pull.behind, 'la récupère tout de suite', 'les récupère tout de suite') + (n > 0 ? trn(n, ' et envoie votre modification', ' et envoie vos {0} modifications', n) : '') + '.';
    }
    const synced = (info.site_on_github || info.pages === false) && info.pending === 0;
    const upToDate = synced && !running && !(pull && (pull.conflict || pull.behind > 0));
    btn.classList.toggle('uptodate', upToDate);
    if (upToDate) {
      const at = pull && pull.at && !pull.error ? new Date(pull.at).toLocaleTimeString(LOCALE, { hour: '2-digit', minute: '2-digit' }) : '';
      btn.title = tr('À jour : ') + (info.pages === false ? tr('tout est sauvegardé') : tr('tout est publié et sauvegardé')) + (at ? tr(' (sauvegarde en ligne vérifiée à ') + at + ')' : '') + '. ' + tr('Publier à nouveau');
      if (pubBadge.pending > 0 && !pubBadge.self) toast(tr('Sauvegarde en ligne à jour : plus rien à envoyer.'), 'info');
    }
    if (!running) { pubBadge.pending = synced ? 0 : n; pubBadge.self = false; }
    if (pull) pullNotice(pull);
  }
  pubBadgeTimer = setTimeout(pubBadgeRefresh, document.hidden ? 300000 : SYNC.busy ? 3000 : 60000);
}

// Récupération automatique des versions faites ailleurs (internal/editor/autopull.go) : un message par fusion, avec
// qui l'a faite, même si elle a eu lieu avant l'ouverture de la page (au démarrage, la première récupération a lieu
// au bout de 5 s) ; une fois par conflit. La fusion déjà annoncée est mémorisée pour l'appareil (localStorage) : changer
// de page ou ouvrir un autre onglet ne répète rien. Le serveur prévient les pages (message « data », liveEvents).
const pullWho = by => (by && by.length ? (by.length > 2 ? by.slice(0, 2).join(', ') + trn(by.length - 2, ' et {0} autre', ' et {0} autres', by.length - 2) : by.join(tr(' et '))) : '');
// stepText : l'étape envoyée par le serveur (en français, comparée à STEPS) dans la langue de l'interface
const STEP_TEXT = [['Préparation des dépôts', tr('Préparation des dépôts')], ['Sauvegarde des données', tr('Sauvegarde des données')],
  ['Mise en ligne par ', tr('Mise en ligne par ')], ['Envoi vers le dépôt', tr('Envoi vers le dépôt')], ['Envoi du site à ', tr('Envoi du site à ')],
  ['Activation du site sur ', tr('Activation du site sur ')], ['Construction du PDF', tr('Construction du PDF')], ['PDF du site ', tr('PDF du site ')], ['Fascicule des voies choisies ', tr('Fascicule des voies choisies ')],
  ['Construction du site', tr('Construction du site')], ['Construction par GitHub', tr('Construction par GitHub')]];
const stepText = s => { for (const [fr, x] of STEP_TEXT) if (s.startsWith(fr)) return x + s.slice(fr.length); return s; };

function pullWaiting(pull) {
  const who = pullWho(pull.by);
  return trn(pull.behind, '1 version plus récente{1} attend que vos modifications soient enregistrées.', '{0} versions plus récentes{1} attendent que vos modifications soient enregistrées.', pull.behind, who ? ' (' + who + ')' : '');
}
function pullNotice(pull) {
  const store = (k, v) => { try { if (v === undefined) return localStorage.getItem(k); localStorage.setItem(k, v); } catch (e) { /* stockage indisponible */ } return null; };
  const merged = pull.merged_at || '';
  if (merged && store('croquis-pull-seen') !== merged) {
    store('croquis-pull-seen', merged);
    const n = pull.last_merged || 0, who = pullWho(pull.merged_by);
    toast(tr('Topo mis à jour : ') + trn(n, 'une version faite ailleurs récupérée', '{0} versions faites ailleurs récupérées', n) + (who ? tr(' (par {0})', who) : '') + '.', '',
      typeof histDialog === 'function' ? { label: tr('Historique'), onclick: () => histDialog() } : undefined);
  }
  let conflict = '';
  try { conflict = sessionStorage.getItem('croquis-pull-conflict') || ''; } catch (e) { /* idem */ }
  if (pull.conflict && !conflict) {
    toast(tr('Des modifications faites ailleurs touchent les mêmes fichiers que les vôtres : rien n\'a été fusionné.'), 'err',
      { label: tr('Publier'), onclick: () => publishDialog() });
  }
  try { sessionStorage.setItem('croquis-pull-conflict', pull.conflict ? '1' : ''); } catch (e) { /* idem */ }
}
// État de la copie locale face au dépôt, sous l'en-tête de chaque page du topo.
//   en cours (vérification, téléchargement, mise à jour), puis « À jour » quelques secondes : une pastille posée par-dessus
//     la page, qui ne la décale pas ;
//   à régler (pas à jour, conflit, vérification impossible) : un bandeau qui reste, avec la date des deux versions et
//     l'action. « Vérification impossible » se ferme (au pied de la falaise, sans réseau) jusqu'à la prochaine réussite.
const SYNC = { pull: null, busy: false, done: 0, lost: 0, closed: false, asked: false };
const SYNC_STALE = 5 * 60000; // au retour sur la page (téléphone sorti de la poche) : revérifier au-delà de cet âge
const syncDay = iso => (iso ? new Date(iso).toLocaleString(LOCALE, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }) : '');
function syncBar() {
  const b = h('div', { class: 'syncbar', role: 'status', hidden: true });
  syncPaint(b);
  return b;
}
// syncView : { kind, text (en gras), more, act } à montrer, ou null. kind : busy, ok (pastille) ; behind, conflict, error (bandeau).
function syncView(p) {
  if (!p) return null;
  const mine = syncDay(p.version), latest = syncDay(p.latest), who = pullWho(p.by), by = who ? tr(' par {0}', who) : '';
  const seen = mine ? tr(' Vous voyez la version du {0}.', mine) : '';
  if (p.phase === 'check') return { kind: 'busy', text: tr('Recherche d\'une version plus récente…'), more: seen };
  if (p.phase === 'download') return { kind: 'busy', text: tr('Une version plus récente existe : téléchargement…'), more: seen };
  if (p.phase === 'merge') return { kind: 'busy', text: latest ? tr('Mise à jour vers la version du {0}{1}…', latest, by) : tr('Mise à jour du topo…') };
  if (p.conflict) return { kind: 'conflict', text: tr('Ce topo n\'est pas à jour : les mêmes passages ont été modifiés ici et ailleurs.'), more: seen, act: { label: tr('Choisir quoi garder'), onclick: () => publishDialog() } };
  // compte déconnecté ou jeton refusé : rien ne se met à jour tant qu'on ne s'est pas reconnecté (« Publier » s'en charge)
  if (p.error && p.auth) return { kind: 'error', text: tr('Mise à jour impossible : reconnectez votre compte.'), more: tr(' La connexion de croquis à votre compte n\'est plus valable.') + seen, title: p.error, act: { label: tr('Se reconnecter'), onclick: () => publishDialog({ relogin: true }) } };
  // coupure passagère : croquis réessaie tout seul (autopull.go), rien à demander ; dit quelques secondes, la pastille
  // couvre le haut de la page
  if (p.error && p.retry) return SYNC.closed || Date.now() >= SYNC.lost ? null : { kind: 'busy', text: tr('Connexion interrompue : nouvel essai…'), more: seen, title: p.error };
  if (p.error) return SYNC.closed ? null : { kind: 'error', text: tr('Impossible de vérifier si ce topo est à jour.'), more: seen, title: p.error, act: { label: tr('Réessayer'), onclick: () => syncNow(false) }, close: true };
  if (p.behind > 0) return { kind: 'behind', text: tr('Ce topo n\'est pas à jour.'), more: seen + (latest ? tr(' La plus récente date du {0}{1}.', latest, by) : ''), act: { label: tr('Mettre à jour'), onclick: () => syncNow(true) } };
  if (Date.now() < SYNC.done) return { kind: 'ok', text: '✓ ' + tr('Topo à jour'), more: (mine ? tr(' : version du {0}', mine) : '') };
  return null;
}
function syncUpdate(pull) {
  const p = pull || null, was = SYNC.busy;
  if (p && p.retry && !(SYNC.pull && SYNC.pull.at === p.at)) {
    SYNC.lost = Date.now() + 4000;
    setTimeout(syncPaint, 4100);
  }
  SYNC.pull = p;
  SYNC.busy = !!(p && p.phase);
  if (p && p.at && !p.error) SYNC.closed = false;
  if (was && !SYNC.busy) {
    SYNC.done = Date.now() + 5000;
    setTimeout(syncPaint, 5100);
  }
  syncPaint();
  if (p && p.phase) SYNC.asked = false;
  else if (p && p.at && !SYNC.asked && !document.hidden && Date.now() - new Date(p.at).getTime() > SYNC_STALE) { SYNC.asked = true; syncNow(false); }
}
/** @param {Element} [el] */
function syncPaint(el) {
  const b = /** @type {HTMLElement | null} */ (el || $('.appbar .syncbar'));
  if (!b) return;
  const v = syncView(SYNC.pull);
  b.hidden = !v;
  const key = v ? v.kind + v.text + (v.more || '') : '';
  if (b.dataset.key === key) return; // rien de neuf : le bouton garde le focus, rien n'est relu à voix haute
  b.dataset.key = key;
  b.className = 'syncbar' + (v ? ' ' + v.kind : '');
  b.title = (v && v.title) || '';
  const act = v && v.act;
  b.replaceChildren(...(v ? [
    v.kind === 'busy' ? h('span', { class: 'pvdot', 'aria-hidden': 'true' }) : null,
    h('span', { class: 'synctext' }, h('strong', null, v.text), v.more || ''),
    act ? h('button', { type: 'button', class: 'btn small' + (v.kind === 'error' ? '' : ' primary'), onclick: act.onclick }, act.label) : null,
    v.close ? h('button', { type: 'button', class: 'btn small icon', 'aria-label': tr('Fermer'), title: tr('Fermer'), onclick: () => { SYNC.closed = true; syncPaint(); } }, '✕') : null,
  ].filter(x => !!x) : []));
}
// save : « Mettre à jour » : vos modifications en cours sont d'abord enregistrées (rien n'est envoyé).
async function syncNow(save) {
  SYNC.closed = false; // demandée : son échec se voit, même si le bandeau avait été fermé
  if (save && !(await flushAll())) { toast(tr('Vos modifications ne sont pas encore enregistrées : mise à jour remise à plus tard.'), 'err'); return; }
  try { await jsonPost('/api/github/data/pull', { save }); } catch (e) { if (save) toast(e.message, 'err'); }
}
// de retour sur la page (connexion faite dans le navigateur, réseau retrouvé) : une vérification qui avait échoué est refaite
document.addEventListener('visibilitychange', () => {
  if (document.hidden) return;
  pubBadgeRefresh();
  if (SYNC.pull && SYNC.pull.error && !SYNC.pull.phase && !SYNC.closed) syncNow(false);
});
// réseau retrouvé : sans attendre le prochain essai (un bandeau fermé le reste)
window.addEventListener('online', () => {
  if (SYNC.pull && SYNC.pull.error && !SYNC.pull.phase) jsonPost('/api/github/data/pull', {}).catch(() => { /* la récupération automatique suivra */ });
});

// Publier : où en est la récupération automatique (une ligne)
function pullLine(pull) {
  if (!pull || !pull.at) return null;
  const hm = t => new Date(t).toLocaleTimeString(LOCALE, { hour: '2-digit', minute: '2-digit' });
  if (pull.error) return h('p', { class: 'note' }, tr('Récupération des modifications faites ailleurs impossible (') + hm(pull.at) + ') : ' + pull.error);
  if (pull.conflict) return null; // dit plus haut
  if (pull.behind > 0) return h('p', { class: 'note' }, pullWaiting(pull));
  const last = pull.merged_at ? tr(' Dernière mise à jour reçue à ') + hm(pull.merged_at) + (pullWho(pull.merged_by) ? tr(', de ') + pullWho(pull.merged_by) : '') + '.' : '';
  return h('p', { class: 'note' }, tr('✓ À jour avec la sauvegarde en ligne (vérifié à ') + hm(pull.at) + ').' + (pull.version ? tr(' Version du {0}.', syncDay(pull.version)) : '') + last);
}

// Service hébergé (croquis-host) : le site est construit par la file de tâches du service puis servi à son adresse
// (domaine/<espace>/<topo>/, ou un domaine propre). Pas de dépôt à régler.
function hostedPublishDialog(info) {
  let st = info.hosted;
  const body = h('div', { class: 'pubbody' });
  const close = () => { clearTimeout(pubWatch); box.remove(); document.removeEventListener('keydown', onkey, true); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.pub)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const box = h('div', { class: 'modal dlg pub', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Publier le site') }, h('h2', null, tr('Publier le site')), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, tr('Fermer')))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  const withPDF = h('input', { type: 'checkbox', checked: st.state ? !!st.pdf : !!info.typst, disabled: !info.typst });
  const status = h('div', { class: 'pubstatus', role: 'status' });
  const pubBtn = h('button', { class: 'btn primary', onclick: () => go() }, tr('Publier maintenant'));
  const busy = () => st.state === 'queued' || st.state === 'running';
  async function go() {
    try {
      const r = await api('/api/publish', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ pdf: withPDF.checked }) });
      st = r.hosted;
    } catch (e) { toast(e.message, 'err'); return; }
    paint(); poll();
  }
  const topoKey = CTX.topo;
  async function poll() {
    clearTimeout(pubWatch);
    if (CTX.topo !== topoKey || !document.body.contains(box)) return;
    try { st = (await api('/api/publish')).hosted; } catch (e) { /* réessai */ }
    paint();
    if (busy()) pubWatch = setTimeout(poll, 1500);
    else if (st.state === 'done') toast(tr('Site publié'));
    else if (st.state === 'error') toast(tr('Publication échouée : ') + st.error, 'err');
  }
  function paint() {
    pubBtn.disabled = busy();
    const kids = [];
    if (busy()) {
      const s = st.started ? Math.round((Date.now() - new Date(st.started).getTime()) / 1000) : 0;
      kids.push(h('p', null, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' ', (st.state === 'queued' ? tr('En attente') : (stepText(st.step || '') || tr('Publication'))) + '… ', h('span', { class: 'note' }, s + ' s')));
    } else if (st.state === 'error') {
      kids.push(h('p', { class: 'puberr' }, h('strong', null, tr('Échec de la publication')), st.finished ? ' (' + pubDate(st.finished) + ')' : '', ' : ', st.error));
    } else if (st.state === 'done') {
      kids.push(h('p', { class: 'pubok' }, h('strong', null, tr('Publié')), tr(' le {0} : {1} fichiers, {2}.', pubDate(st.finished), st.files, pubSize(st.bytes))));
    }
    if (st.published) {
      kids.push(h('p', null, h('a', { href: st.url, target: '_blank', rel: 'noopener noreferrer' }, tr('Voir le site publié ↗')), ' ', h('code', null, st.url)));
      for (const d of st.domains || []) kids.push(h('p', null, h('a', { href: 'https://' + d + '/', target: '_blank', rel: 'noopener noreferrer' }, d + ' ↗')));
    } else {
      kids.push(h('p', { class: 'note' }, tr('Pas encore publié. Adresse du site : '), h('code', null, st.url)));
    }
    status.replaceChildren(...kids);
  }
  body.append(...[
    h('p', null, tr('Le site du topo est construit à neuf puis mis en ligne : la version publiée ne change qu\'à la prochaine publication.')),
    h('label', { class: 'pubcheck' }, withPDF, tr(' Joindre le PDF (lien de téléchargement sur l\'accueil du site)')),
    !info.typst ? h('p', { class: 'note' }, tr('typst est introuvable sur le service : le PDF ne peut pas être joint.')) : null,
    h('p', { class: 'note' }, tr('La construction du PDF peut prendre quelques minutes ; vous pouvez fermer cette fenêtre.')),
    h('p', { class: 'pubacts' }, pubBtn),
    status].filter(Boolean));
  paint();
  if (busy()) poll();
  pubBtn.focus();
}
