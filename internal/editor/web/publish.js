'use strict';
/* GitHub (menu Aperçu › « Envoyer sur GitHub… ») : compte connecté par code (API /api/github, voir
   internal/editor/github_api.go), données du dossier ouvert dans un dépôt privé (/api/github/data, github_data.go) et
   site du topo publié sur GitHub Pages (/api/publish…, publish_api.go). Aucun jeton n'est saisi ici. Les réglages
   manuels (autre hébergeur, clé SSH) restent dans topo.yaml (publish:) et les tâches publish:pages / publish:rsync.
   Service hébergé : hostedPublishDialog. */

const pubDate = iso => { const d = new Date(iso); return isNaN(d.getTime()) ? '' : d.toLocaleString('fr-FR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }); };
let pubWatch = 0; // minuterie du suivi de la publication en cours (voir poll)
const pubSize = n => n >= 1e6 ? (n / 1e6).toFixed(1).replace('.', ',') + ' Mo' : Math.max(1, Math.round(n / 1e3)) + ' ko';

async function publishDialog() {
  let info;
  try { info = await api('/api/publish'); } catch (e) { toast(e.message, 'err'); return; }
  if (info.hosted) { hostedPublishDialog(info); return; }
  const close = () => { box.remove(); document.removeEventListener('keydown', onkey, true); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.pub)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const body = h('div', { class: 'pubbody' });
  const box = h('div', { class: 'modal dlg pub', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'GitHub' }, h('h2', null, 'Envoyer sur GitHub'), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  if (!info.github || !info.github.available) {
    body.append(h('p', { class: 'puberr' }, 'La connexion à GitHub est indisponible dans cette version de topo.'));
    return;
  }
  if (!info.git) body.append(h('p', { class: 'puberr' }, 'git est introuvable sur cette machine : installez-le pour envoyer les données et publier le site.'));
  const acct = githubAccount(info.github, () => { data.paint(); site.paint(); });
  const data = githubData(acct, () => site.paint());
  const site = githubSite(info, acct, data);
  body.append(acct.el, data.el, site.el);
  acct.focus();
}

// nom de dépôt proposé d'après un titre (« Topo du Beaunois » -> topo-du-beaunois)
const repoSlug = t => (t || '').normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/œ/g, 'oe').replace(/æ/g, 'ae').toLowerCase()
  .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80).replace(/-+$/, '') || 'topo';
const REPO_RE = /^(?:[A-Za-z0-9._-]{1,100}\/)?[A-Za-z0-9._-]{1,100}$/;

// Compte GitHub : connexion par code (l'éditeur attend la validation en arrière-plan), déconnexion.
// changed : appelé quand le compte change (les autres parties se redessinent).
function githubAccount(st0, changed) {
  const el = h('section', { class: 'pubsec' });
  const self = { st: st0, el, focusEl: null };
  let wait = 0;
  async function call(path, post) {
    const was = self.st.account && self.st.account.login;
    try { self.st = post ? await jsonPost(path, {}) : await api(path); } catch (e) { toast(e.message, 'err'); }
    paint();
    if ((self.st.account && self.st.account.login) !== was) changed();
  }
  function watch() {
    clearTimeout(wait);
    // (premier appel : la section n'est pas encore dans la page, d'où le test dans le délai)
    if (self.st.login && self.st.login.state === 'pending') wait = setTimeout(async () => { if (!document.body.contains(el)) return; await call('/api/github'); watch(); }, 2000);
  }
  function paint() {
    const st = self.st;
    const kids = [h('h3', null, 'Compte GitHub')];
    if (st.error) kids.push(h('p', { class: 'puberr' }, st.error));
    if (st.account) {
      kids.push(h('p', { class: 'pubacct' }, 'Connecté : ', h('strong', null, st.account.login), ' ',
        h('button', { class: 'btn small', onclick: async () => { if (await dialog({ title: 'Se déconnecter de GitHub ?', confirm: 'Se déconnecter', body: [h('p', null, 'Le compte est oublié sur cette machine. Les dépôts et le site déjà publiés restent en ligne.')] })) call('/api/github/logout', true); } }, 'Se déconnecter')));
      self.focusEl = null;
    } else if (st.login && st.login.state === 'pending') {
      const code = st.login.user_code;
      const open = h('a', { class: 'btn primary', href: st.login.verification_uri, target: '_blank', rel: 'noopener noreferrer',
        onclick: () => { if (navigator.clipboard) navigator.clipboard.writeText(code).catch(() => {}); } }, 'Copier le code et ouvrir GitHub ↗');
      self.focusEl = open;
      kids.push(
        h('p', null, '1. Ouvrez la page de GitHub et saisissez ce code :'),
        h('p', { class: 'ghcode', 'aria-label': 'Code de connexion' }, code),
        h('p', { class: 'pubacts' }, open, ' ', h('button', { class: 'btn', onclick: () => call('/api/github/login/cancel', true) }, 'Annuler')),
        h('p', null, '2. Validez l\'accès de topo sur GitHub. ', h('span', { class: 'note' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' en attente de la validation…')));
    } else {
      if (st.login && st.login.state === 'error') kids.push(h('p', { class: 'puberr' }, 'Connexion interrompue : ' + st.login.error));
      const btn = h('button', { class: 'btn primary', onclick: async () => { await call('/api/github/login', true); watch(); } }, 'Se connecter à GitHub');
      self.focusEl = btn;
      kids.push(
        h('p', null, 'Connectez votre compte une fois : topo y range les données du topo (dépôt privé) et publie le site (GitHub Pages). Pas de clé SSH ni de jeton à copier.'),
        h('p', { class: 'pubacts' }, btn),
        h('p', { class: 'note' }, 'Pas encore de compte ? Il est gratuit : ', h('a', { href: 'https://github.com/signup', target: '_blank', rel: 'noopener noreferrer' }, 'créer un compte GitHub ↗'), '.'));
    }
    el.replaceChildren(...kids);
  }
  paint();
  watch();
  self.focus = () => { if (self.focusEl) self.focusEl.focus(); };
  return self;
}

// État d'une tâche (envoi, publication) : en cours, échec, réussite.
function jobLine(j, okText) {
  if (!j) return null;
  if (j.state === 'running') {
    const s = Math.round((Date.now() - new Date(j.started).getTime()) / 1000);
    return h('p', null, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' ', (j.step || 'En cours') + '… ', h('span', { class: 'note' }, s + ' s'));
  }
  if (j.state === 'error') return h('p', { class: 'puberr' }, h('strong', null, 'Échec'), ' (' + pubDate(j.finished) + ') : ', j.error);
  return h('p', { class: 'pubok' }, okText(j));
}

// Données (dossier ouvert : bibliothèque ou topo) : dépôt privé relié, envoi des versions.
// changed : appelé quand l'état des données change (la partie Site en dépend).
function githubData(acct, changed) {
  const el = h('section', { class: 'pubsec' });
  let st = null, watch = 0, name = '';
  async function load() { try { st = await api('/api/github/data'); } catch (e) { toast(e.message, 'err'); } paint(); changed(); }
  function poll() {
    clearTimeout(watch);
    if (st && st.job && st.job.state === 'running') watch = setTimeout(async () => {
      if (!document.body.contains(el)) return;
      await load();
      if (st.job && st.job.state === 'done') toast('Données envoyées');
      else if (st.job && st.job.state === 'error') toast('Envoi échoué : ' + st.job.error, 'err');
      poll();
    }, 1500);
  }
  async function connect(repo) {
    if (!REPO_RE.test(repo)) { toast('Nom de dépôt : lettres, chiffres, . _ - (ou compte/nom)', 'err'); return; }
    if (st.remote && !(await dialog({ title: 'Changer de dépôt ?', confirm: 'Changer', body: [h('p', null, 'Les données sont reliées à ', h('code', null, st.remote), '. Les envois iront désormais dans ', h('code', null, repo), '.')] }))) return;
    try { st = await jsonPost('/api/github/data/connect', { repo }); } catch (e) { toast(e.message, 'err'); return; }
    if (st.public) toast('Attention : ce dépôt est public, tout le monde peut lire vos fichiers', 'err');
    name = '';
    paint();
    changed();
  }
  async function send() {
    try { await jsonPost('/api/github/data/sync', {}); } catch (e) { toast(e.message, 'err'); return; }
    await load();
    poll();
  }
  function paint() {
    const what = WS && WS.standalone ? 'du topo' : 'de la bibliothèque';
    const kids = [h('h3', null, 'Données ' + what)];
    if (!st) { el.replaceChildren(...kids, h('p', { class: 'note' }, 'Chargement…')); return; }
    const running = !!(st.job && st.job.state === 'running');
    const logged = !!acct.st.account;
    if (st.remote) {
      kids.push(h('p', null, 'Dépôt : ', st.repo ? h('a', { href: 'https://github.com/' + st.repo, target: '_blank', rel: 'noopener noreferrer' }, st.repo + ' ↗') : h('code', null, st.remote)));
      const pend = [];
      if (st.changes) pend.push(st.changes + (st.changes > 1 ? ' fichiers modifiés' : ' fichier modifié'));
      if (st.ahead > 0) pend.push(st.ahead + (st.ahead > 1 ? ' versions' : ' version') + ' à envoyer');
      if (st.ahead < 0) pend.push('jamais envoyé');
      const ps = pend.join(', ');
      kids.push(h('p', { class: 'note' }, ps ? ps[0].toUpperCase() + ps.slice(1) + '.' : 'À jour avec le dernier envoi.',
        ' L\'envoi crée une version des modifications en cours, récupère celles faites ailleurs, puis envoie.'));
      const btn = h('button', { class: 'btn primary', disabled: running || !st.git || (st.repo && !logged), onclick: send }, 'Envoyer les données');
      kids.push(h('p', { class: 'pubacts' }, btn));
      if (st.repo && !logged) kids.push(h('p', { class: 'note' }, 'Connectez le compte GitHub pour envoyer.'));
    } else {
      kids.push(h('p', null, 'Rangez les fichiers ' + what + ' (secteurs, photos, textes) dans un dépôt GitHub privé : une sauvegarde, et le moyen de travailler à plusieurs ou sur plusieurs machines.'));
    }
    if (logged && !running) {
      if (!name) name = st.repo || repoSlug(WS && WS.standalone && topo ? topo.title : (WS && WS.name) || (WS && WS.folder));
      const inp = h('input', { type: 'text', value: name, maxlength: 201, autocomplete: 'off', spellcheck: false, 'aria-label': 'Dépôt des données', oninput: () => { name = inp.value.trim(); } });
      const relink = h('div', null, h('label', { class: 'dlgfield' }, st.remote ? 'Changer de dépôt' : 'Dépôt des données (privé)', inp),
        h('p', { class: 'note' }, 'Créé privé s\'il n\'existe pas. « nom » : votre compte ; « organisation/nom » : celui d\'une organisation.'),
        h('p', { class: 'pubacts' }, h('button', { class: st.remote ? 'btn' : 'btn primary', disabled: !st.git, onclick: () => connect(inp.value.trim()) }, st.remote ? 'Changer' : 'Relier ce dépôt')));
      kids.push(st.remote ? h('details', { class: 'pubadv' }, h('summary', null, 'Changer de dépôt'), relink) : relink);
    }
    const j = jobLine(st.job, j => { const r = j.result; return ['Envoyé le ' + pubDate(j.finished), r.pushed ? ' : ' + r.pushed + (r.pushed > 1 ? ' versions envoyées' : ' version envoyée') : ' : rien de neuf à envoyer', r.pulled ? ', ' + r.pulled + ' récupérée' + (r.pulled > 1 ? 's' : '') : '', '.'].join(''); });
    if (j) kids.push(h('div', { class: 'pubstatus' }, j));
    el.replaceChildren(...kids);
  }
  paint();
  load().then(poll);
  return { el, paint, state: () => st, send };
}

// Site du topo : dépôt public, publication sur la branche gh-pages, GitHub Pages activé.
// data : partie Données (publication automatique : dépôt des données sur GitHub requis).
function githubSite(info, acct, data) {
  const el = h('section', { class: 'pubsec' });
  let name = '';
  const cfgRepo = () => { const m = /^https:\/\/github\.com\/([^/]+)\/([^/]+?)(?:\.git)?$/i.exec(info.config ? info.config.git : ''); return m ? m[1] + '/' + m[2] : ''; };
  const pdf = h('input', { type: 'checkbox', checked: info.config ? !!info.config.pdf : !!info.typst, disabled: !info.typst });
  const topoKey = CTX.topo;
  async function poll() {
    clearTimeout(pubWatch);
    if (CTX.topo !== topoKey) return;
    try { Object.assign(info, await api('/api/publish')); } catch (e) { /* réessai au prochain tour */ }
    const open = document.body.contains(el);
    if (open) paint();
    const j = info.job;
    if (j && j.state === 'running') pubWatch = setTimeout(poll, open ? 1500 : 4000);
    else if (j && j.state === 'done') toast('Site publié' + (j.pages_url ? ' : ' + j.pages_url : ''));
    else if (j && j.state === 'error') toast('Publication échouée : ' + j.error, 'err');
  }
  async function publish(repo, viaConfig) {
    if (!viaConfig && !REPO_RE.test(repo)) { toast('Nom de dépôt : lettres, chiffres, . _ - (ou compte/nom)', 'err'); return; }
    const ok = await dialog({ title: 'Publier le site ?', confirm: 'Publier', wide: true, body: [
      h('p', null, 'Le site du topo', pdf.checked ? ' (avec le PDF)' : '', ' est construit puis envoyé dans le dépôt ', h('code', null, viaConfig ? info.config.git : repo), '.'),
      viaConfig ? null : h('p', { class: 'note' }, 'S\'il n\'existe pas, ce dépôt est créé, public (GitHub Pages l\'exige pour un compte gratuit). Il ne contient que le site publié, jamais vos fichiers de travail.'),
      h('p', { class: 'note' }, 'Le site est en ligne une à deux minutes après l\'envoi.'),
      pdf.checked ? h('p', { class: 'note' }, 'La construction du PDF peut prendre quelques minutes.') : null] });
    if (!ok) return;
    let r;
    try {
      if (viaConfig) {
        if (!!info.config.pdf !== pdf.checked) {
          const c = await jsonPost('/api/publish/config', { git: info.config.git, branch: info.config.branch, pdf: pdf.checked });
          if (c.topo_mtime) r = c;
        }
        await jsonPost('/api/publish', {});
      } else {
        r = await jsonPost('/api/publish/github', { repo, pdf: pdf.checked });
        info.config = { git: 'https://github.com/' + (repo.includes('/') ? repo : acct.st.account.login + '/' + repo) + '.git', branch: 'gh-pages', pdf: pdf.checked };
        name = '';
      }
    } catch (e) { toast(e.message, 'err'); return; }
    if (r && r.topo_mtime) { // topo.yaml a reçu les réglages : la page Topo ouverte ne doit pas y voir un conflit
      if (topo) topo.topoMTime = r.topo_mtime;
      document.dispatchEvent(new CustomEvent('topo-mtime', { detail: r.topo_mtime }));
    }
    poll();
  }
  function paint() {
    const kids = [h('h3', null, 'Site web du topo')];
    const j = info.job;
    const running = !!(j && j.state === 'running');
    const logged = !!acct.st.account;
    const cur = cfgRepo();
    const url = (j && j.pages_url) || info.pages_url;
    if (info.config) {
      kids.push(h('p', null, 'Publié dans ', cur ? h('a', { href: 'https://github.com/' + cur, target: '_blank', rel: 'noopener noreferrer' }, cur + ' ↗') : h('code', null, info.config.git),
        url ? [' · ', h('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, 'voir le site ↗')] : null));
      kids.push(h('label', { class: 'pubcheck' }, pdf, ' Joindre le PDF (lien de téléchargement sur l\'accueil du site)'));
      // dépôt réglé : publication avec le compte (dépôt GitHub en https) ou l'accès de git sur la machine
      kids.push(h('p', { class: 'pubacts' }, h('button', { class: 'btn primary', disabled: running || !info.git || (cur && !logged), onclick: () => publish('', true) }, 'Publier le site')));
    } else {
      kids.push(h('p', null, 'Le site du topo est publié gratuitement par GitHub Pages, dans un dépôt public à part : vos fichiers de travail n\'y sont pas.'));
    }
    // publication automatique par GitHub Actions : site déjà publié dans un dépôt GitHub, données reliées à GitHub
    const ds = data.state();
    if (logged && cur && ds && ds.repo) {
      const box = h('input', { type: 'checkbox', checked: !!info.auto, disabled: running, onchange: () => setAuto(box) });
      kids.push(h('label', { class: 'pubcheck' }, box, ' Publier automatiquement à chaque envoi des données (GitHub Actions)'),
        h('p', { class: 'note' }, info.auto
          ? ['GitHub reconstruit et publie le site après chaque envoi des données, sans cette machine : ', h('a', { href: 'https://github.com/' + ds.repo + '/actions', target: '_blank', rel: 'noopener noreferrer' }, 'suivre les publications ↗'), '.']
          : 'Utile à plusieurs : le site suit les données envoyées par chacun, sans que personne n\'ait à le publier.'));
    }
    if (logged && !running) {
      if (!name) name = cur || repoSlug(info.title) + '-site';
      const inp = h('input', { type: 'text', value: name, maxlength: 201, autocomplete: 'off', spellcheck: false, 'aria-label': 'Dépôt du site', oninput: () => { name = inp.value.trim(); show(); } });
      const where = h('code');
      const show = () => { const p = name.split('/'); const o = p.length > 1 ? p[0] : acct.st.account.login; where.textContent = 'https://' + o.toLowerCase() + '.github.io/' + p[p.length - 1] + '/'; };
      show();
      const form = h('div', null, h('label', { class: 'dlgfield' }, 'Dépôt du site (public)', inp),
        h('p', { class: 'note' }, 'Adresse du site : ', where, ' Le dépôt est créé s\'il n\'existe pas.'),
        info.config ? null : h('label', { class: 'pubcheck' }, pdf, ' Joindre le PDF (lien de téléchargement sur l\'accueil du site)'),
        h('p', { class: 'pubacts' }, h('button', { class: info.config ? 'btn' : 'btn primary', disabled: !info.git, onclick: () => publish(inp.value.trim(), false) }, info.config ? 'Publier dans ce dépôt' : 'Publier sur GitHub')));
      kids.push(info.config ? h('details', { class: 'pubadv' }, h('summary', null, 'Changer de dépôt'), form) : form);
    }
    if (!info.typst) kids.push(h('p', { class: 'note' }, 'typst est introuvable : le PDF ne peut pas être joint.'));
    const line = jobLine(j, jj => { const r = jj.result; return r ? ['Publié le ' + pubDate(jj.finished) + ' : ' + r.files + ' fichiers, ' + pubSize(r.bytes) + ' (commit ' + r.commit + ').'] : 'Publié.'; });
    if (line) {
      const st = h('div', { class: 'pubstatus' }, line);
      for (const w of (j && j.result && j.result.warnings) || []) st.append(h('p', { class: 'note' }, '⚠ ' + w));
      kids.push(st);
    }
    el.replaceChildren(...kids);
  }
  async function setAuto(box) {
    const on = box.checked;
    const ok = await dialog(on ? { title: 'Publication automatique ?', confirm: 'Activer', wide: true, body: [
      h('p', null, 'À chaque envoi des données, GitHub reconstruira le site et le publiera dans ', h('code', null, cfgRepo()), '.'),
      h('p', { class: 'note' }, 'topo crée une clé réservée à ce dépôt du site, rangée comme secret dans le dépôt des données, et y ajoute le fichier de publication (.github/workflows). Les données sont ensuite envoyées pour le mettre en service.')] }
      : { title: 'Arrêter la publication automatique ?', confirm: 'Arrêter', body: [h('p', null, 'Le fichier de publication, la clé et le secret sont retirés. Le site déjà publié reste en ligne.')] });
    if (!ok) { box.checked = !on; return; }
    try { info.auto = (await jsonPost('/api/publish/auto', { enabled: on })).auto; } catch (e) { box.checked = !on; toast(e.message, 'err'); return; }
    paint();
    toast(on ? 'Publication automatique activée : envoi des données…' : 'Publication automatique arrêtée : envoi des données…');
    data.send();
  }
  paint();
  if (info.job && info.job.state === 'running') poll();
  return { el, paint };
}

// Service hébergé (topo-host) : le site est construit par la file de tâches du service puis servi à son adresse
// (domaine/<espace>/<topo>/, ou un domaine propre). Pas de dépôt à régler.
function hostedPublishDialog(info) {
  let st = info.hosted;
  const body = h('div', { class: 'pubbody' });
  const close = () => { clearTimeout(pubWatch); box.remove(); document.removeEventListener('keydown', onkey, true); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.pub)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const box = h('div', { class: 'modal dlg pub', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Publier le site' }, h('h2', null, 'Publier le site'), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  const withPDF = h('input', { type: 'checkbox', checked: st.state ? !!st.pdf : !!info.typst, disabled: !info.typst });
  const status = h('div', { class: 'pubstatus', role: 'status' });
  const pubBtn = h('button', { class: 'btn primary', onclick: () => go() }, 'Publier maintenant');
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
    else if (st.state === 'done') toast('Site publié');
    else if (st.state === 'error') toast('Publication échouée : ' + st.error, 'err');
  }
  function paint() {
    pubBtn.disabled = busy();
    const kids = [];
    if (busy()) {
      const s = st.started ? Math.round((Date.now() - new Date(st.started).getTime()) / 1000) : 0;
      kids.push(h('p', null, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' ', (st.state === 'queued' ? 'En attente' : (st.step || 'Publication')) + '… ', h('span', { class: 'note' }, s + ' s')));
    } else if (st.state === 'error') {
      kids.push(h('p', { class: 'puberr' }, h('strong', null, 'Échec de la publication'), st.finished ? ' (' + pubDate(st.finished) + ')' : '', ' : ', st.error));
    } else if (st.state === 'done') {
      kids.push(h('p', { class: 'pubok' }, h('strong', null, 'Publié'), ' le ' + pubDate(st.finished) + ' : ' + st.files + ' fichiers, ' + pubSize(st.bytes) + '.'));
    }
    if (st.published) {
      kids.push(h('p', null, h('a', { href: st.url, target: '_blank', rel: 'noopener noreferrer' }, 'Voir le site publié ↗'), ' ', h('code', null, st.url)));
      for (const d of st.domains || []) kids.push(h('p', null, h('a', { href: 'https://' + d + '/', target: '_blank', rel: 'noopener noreferrer' }, d + ' ↗')));
    } else {
      kids.push(h('p', { class: 'note' }, 'Pas encore publié. Adresse du site : ', h('code', null, st.url)));
    }
    status.replaceChildren(...kids);
  }
  body.append(...[
    h('p', null, 'Le site du topo est construit à neuf puis mis en ligne : la version publiée ne change qu\'à la prochaine publication.'),
    h('label', { class: 'pubcheck' }, withPDF, ' Joindre le PDF (lien de téléchargement sur l\'accueil du site)'),
    !info.typst ? h('p', { class: 'note' }, 'typst est introuvable sur le service : le PDF ne peut pas être joint.') : null,
    h('p', { class: 'note' }, 'La construction du PDF peut prendre quelques minutes ; vous pouvez fermer cette fenêtre.'),
    h('p', { class: 'pubacts' }, pubBtn),
    status].filter(Boolean));
  paint();
  if (busy()) poll();
  pubBtn.focus();
}
