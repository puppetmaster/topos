'use strict';
/* Publication du site sur GitHub Pages (API /api/publish…, voir internal/editor/publish_api.go) : menu Aperçu ›
   « Publier le site… ». Réglages du topo (dépôt, branche, PDF joint), publication en un clic, état de la dernière
   publication. L'accès au dépôt est celui de git sur la machine : aucun jeton n'est saisi ici. */

const pubDate = iso => { const d = new Date(iso); return isNaN(d.getTime()) ? '' : d.toLocaleString('fr-FR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }); };
let pubWatch = 0; // minuterie du suivi de la publication en cours (voir poll)
const pubSize = n => n >= 1e6 ? (n / 1e6).toFixed(1).replace('.', ',') + ' Mo' : Math.max(1, Math.round(n / 1e3)) + ' ko';

async function publishDialog() {
  let info;
  try { info = await api('/api/publish'); } catch (e) { toast(e.message, 'err'); return; }
  if (info.hosted) { hostedPublishDialog(info); return; }
  const body = h('div', { class: 'pubbody' });
  const close = () => { box.remove(); document.removeEventListener('keydown', onkey, true); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.pub)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const box = h('div', { class: 'modal dlg pub', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Publier le site' }, h('h2', null, 'Publier le site'), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);

  const cfg = info.config || { git: '', branch: 'gh-pages', pdf: true };
  const git = h('input', { type: 'text', value: cfg.git, maxlength: 500, placeholder: 'https://github.com/moi/mon-topo.git', autocomplete: 'off', spellcheck: false, 'aria-label': 'Dépôt' });
  const branch = h('input', { type: 'text', value: cfg.branch || 'gh-pages', maxlength: 100, autocomplete: 'off', spellcheck: false, 'aria-label': 'Branche' });
  const withPDF = h('input', { type: 'checkbox', checked: !!cfg.pdf });
  const changed = () => git.value.trim() !== (info.config ? info.config.git : '') || branch.value.trim() !== (info.config ? info.config.branch : 'gh-pages') ||
    withPDF.checked !== !!(info.config && info.config.pdf);
  const status = h('div', { class: 'pubstatus', role: 'status' });
  const pubBtn = h('button', { class: 'btn primary', onclick: () => go() }, 'Publier maintenant');
  const saveBtn = h('button', { class: 'btn', onclick: () => save().then(ok => { if (ok) toast('Réglages enregistrés'); }) }, 'Enregistrer les réglages');

  async function save() {
    try {
      const r = await api('/api/publish/config', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ git: git.value.trim(), branch: branch.value.trim(), pdf: withPDF.checked }) });
      info = Object.assign(info, r);
      if (topo && r.topo_mtime) topo.topoMTime = r.topo_mtime;
      document.dispatchEvent(new CustomEvent('topo-mtime', { detail: r.topo_mtime }));
      paint();
      return true;
    } catch (e) { toast('Réglages : ' + e.message, 'err'); return false; }
  }

  async function go() {
    if (!git.value.trim()) { toast('Indiquez le dépôt où publier', 'err'); git.focus(); return; }
    if (changed() && !(await save())) return;
    const c = info.config;
    const ok = await dialog({ title: 'Publier le site ?', confirm: 'Publier', wide: true, body: [
      h('p', null, 'Le site du topo', c.pdf ? ' (avec le PDF)' : '', ' est construit puis envoyé sur la branche ', h('code', null, c.branch), ' du dépôt ', h('code', null, c.git), '.'),
      h('p', { class: 'note' }, 'Le site est publié par un nouveau commit sur cette branche, qui ne contient ensuite que le site : les fichiers qu\'il ne produit plus en disparaissent, l\'historique et le fichier CNAME sont gardés. N\'indiquez jamais la branche de votre code.'),
      c.pdf ? h('p', { class: 'note' }, 'La construction du PDF peut prendre quelques minutes.') : null] });
    if (!ok) return;
    try {
      await api('/api/publish', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
    } catch (e) { toast(e.message, 'err'); return; }
    poll();
  }

  // Suivi de la publication : continue quand la fenêtre est fermée (plus lentement), tant que la page reste sur ce
  // topo, pour annoncer la fin ; un seul suivi à la fois (pubWatch).
  const topoKey = CTX.topo;
  async function poll() {
    clearTimeout(pubWatch);
    if (CTX.topo !== topoKey) return;
    try { Object.assign(info, await api('/api/publish')); } catch (e) { /* réessai au prochain tour */ }
    const open = document.body.contains(box);
    if (open) paint();
    const j = info.job;
    if (j && j.state === 'running') pubWatch = setTimeout(poll, open ? 1500 : 4000);
    else if (j && j.state === 'done') toast('Site publié' + (j.pages_url ? ' : ' + j.pages_url : ''));
    else if (j && j.state === 'error') toast('Publication échouée : ' + j.error, 'err');
  }

  function paint() {
    const j = info.job;
    const running = !!(j && j.state === 'running');
    pubBtn.disabled = running || !info.git;
    saveBtn.disabled = running;
    const kids = [];
    if (j && running) {
      const s = Math.round((Date.now() - new Date(j.started).getTime()) / 1000);
      kids.push(h('p', null, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), ' ', (j.step || 'Publication') + '… ', h('span', { class: 'note' }, s + ' s')));
    } else if (j && j.state === 'error') {
      kids.push(h('p', { class: 'puberr' }, h('strong', null, 'Échec de la publication'), ' (' + pubDate(j.finished) + ') : ', j.error));
    } else if (j && j.state === 'done' && j.result) {
      const r = j.result;
      kids.push(h('p', { class: 'pubok' }, h('strong', null, 'Publié'), ' le ' + pubDate(j.finished) + ' sur ', h('code', null, j.branch),
        ' : ' + r.files + ' fichiers, ' + pubSize(r.bytes) + ' (commit ' + r.commit + ').'));
      for (const w of r.warnings || []) kids.push(h('p', { class: 'note' }, '⚠ ' + w));
    }
    const url = (j && j.pages_url) || info.pages_url;
    if (url) kids.push(h('p', null, h('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, 'Voir le site publié ↗'),
      ' ', h('span', { class: 'note' }, 'GitHub met en ligne la nouvelle version en une à deux minutes.')));
    status.replaceChildren(...kids);
  }

  body.append(...[
    !info.git ? h('p', { class: 'puberr' }, 'git est introuvable sur cette machine : installez-le pour publier.') : null,
    h('label', { class: 'dlgfield' }, 'Dépôt', git),
    h('p', { class: 'note' }, 'Adresse du dépôt GitHub (ou autre) qui héberge le site. git utilise les accès de cette machine : une clé SSH, ou ',
      h('code', null, 'gh auth login'), ' puis ', h('code', null, 'gh auth setup-git'), '. Aucun mot de passe ni jeton ne se saisit ici.'),
    h('label', { class: 'dlgfield' }, 'Branche du site', branch),
    h('p', { class: 'note' }, 'Branche dédiée au site (gh-pages en général), à choisir comme source dans les réglages Pages du dépôt. Jamais main ni master.'),
    h('label', { class: 'pubcheck' }, withPDF, ' Joindre le PDF (lien de téléchargement sur l\'accueil du site)'),
    !info.typst ? h('p', { class: 'note' }, 'typst est introuvable : le PDF ne peut pas être joint.') : null,
    h('p', { class: 'pubacts' }, pubBtn, ' ', saveBtn),
    status].filter(Boolean));
  if (!info.typst && !cfg.pdf) withPDF.disabled = true;
  paint();
  if (info.job && info.job.state === 'running') poll();
  (info.config ? pubBtn : git).focus();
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
