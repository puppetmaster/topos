'use strict';
/* Pages libres d'un site (API …/site/<site>/pages, voir internal/editor/pages_api.go) : carte « Pages » de la fiche du
   site (liste, création, ordre, suppression) et fenêtre d'écriture (titre, texte Markdown, images, aperçu), enregistrée
   toute seule. Une image se place seule sur sa ligne : ![légende](images/photo.jpg), chemin relatif au dossier du site. */

// La fiche du site suit la date de site.yaml (conflits) : créer, ordonner, supprimer ou renommer une page la change ;
// la fiche ouverte reçoit la nouvelle date ici (site.js), sans quoi elle croirait à une modification extérieure.
/** @type {((mtime: string) => void) | null} */
let siteMTimeSink = null;
const siteMTimeFrom = r => { if (r && r.site_mtime && siteMTimeSink) siteMTimeSink(r.site_mtime); };

const PAGE_IMG_RE = /^!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)$/;

// Carte de la fiche du site. slug : le site.
function sitePagesCard(slug) {
  const base = siteAPI(slug);
  const list = h('ol', { class: 'pg-list' });
  const box = h('div', null, list);
  let pages = [];
  async function load() {
    try { pages = (await api(base + '/pages')).pages; } catch (e) { list.replaceChildren(h('li', { class: 'note' }, e.message)); return; }
    paint();
  }
  const move = async (i, d) => {
    const s = pages.map(p => p.slug), j = i + d;
    if (j < 0 || j >= s.length) return;
    [s[i], s[j]] = [s[j], s[i]];
    try { siteMTimeFrom(await jsonPost(base + '/pages/order', { slugs: s })); await load(); } catch (e) { toast(e.message, 'err'); }
  };
  const del = async p => {
    const ok = await dialog({ title: 'Supprimer la page ?', confirm: 'Supprimer', danger: true, body: [
      h('p', null, 'La page « ', h('strong', null, p.title), ' » ne sera plus publiée (site web et PDF).'),
      h('p', { class: 'note' }, 'Son fichier (' + p.file + ') est mis dans la corbeille du site, d\'où il peut être récupéré.')] });
    if (!ok) return;
    try { siteMTimeFrom(await jsonPost(base + '/page/' + enc(p.slug) + '/delete', {})); toast('Page supprimée'); await load(); } catch (e) { toast(e.message, 'err'); }
  };
  function paint() {
    list.replaceChildren(...pages.map((p, i) => h('li', null,
      h('span', { class: 'pg-title' }, p.title),
      h('span', { class: 'pg-btns' },
        h('button', { class: 'btn sm', onclick: () => pageEditor(slug, p.slug, load) }, 'Écrire…'),
        h('button', { class: 'btn sm ib', title: 'Monter', 'aria-label': 'Monter ' + p.title, disabled: i === 0, onclick: () => move(i, -1) }, '↑'),
        h('button', { class: 'btn sm ib', title: 'Descendre', 'aria-label': 'Descendre ' + p.title, disabled: i === pages.length - 1, onclick: () => move(i, 1) }, '↓'),
        h('button', { class: 'btn sm', 'aria-label': 'Supprimer ' + p.title, onclick: () => del(p) }, 'Supprimer')))));
    if (!pages.length) list.append(h('li', { class: 'note' }, 'Aucune page pour l\'instant.'));
  }
  const add = h('button', { class: 'btn', onclick: async () => {
    const r = await dialog({ title: 'Nouvelle page', confirm: 'Créer', fields: [{ label: 'Titre', placeholder: 'ex. Histoire du site', maxlength: 120 }],
      valid: v => v[0].trim() !== '' });
    if (!r) return;
    try { const c = await jsonPost(base + '/pages', { title: r[0].trim() }); siteMTimeFrom(c); await load(); pageEditor(slug, c.slug, load); } catch (e) { toast(e.message, 'err'); }
  } }, '+ Nouvelle page');
  load();
  return card('Pages', h('p', { class: 'note' }, 'Histoire du site, anecdotes, conseils… Chaque page est publiée sur le site web (lien « À lire » de la page du site) et dans les PDF, avant les secteurs du site.'),
    box, h('p', null, add));
}

// Fenêtre d'écriture d'une page : enregistrement automatique (1,5 s après la frappe, et à la fermeture), Ctrl+S.
// Conflit (page modifiée ailleurs) : bandeau avec « Garder ma version » ou « Reprendre celle du disque » ; la fenêtre
// ne se ferme jamais en perdant un texte non enregistré sans le demander.
async function pageEditor(site, page, onClose) {
  const url = siteAPI(site) + '/page/' + enc(page);
  let p;
  try { p = await api(url); } catch (e) { toast(e.message, 'err'); return; }
  let mtime = p.mtime, saved = JSON.stringify([p.title, p.text]), timer = 0, saving = null, conflict = false;
  const imgs = Object.assign({}, p.images || {});
  const title = h('input', { type: 'text', value: p.title, maxlength: 120, 'aria-label': 'Titre de la page', class: 'pagetitle-in', oninput: () => schedule() });
  const ta = h('textarea', { class: 'mdedit pageedit', value: p.text, spellcheck: true, 'aria-label': 'Texte de la page',
    placeholder: 'Racontez… Titres (## Titre), listes (- élément), **gras**, *italique*, liens. Une image se place seule sur sa ligne.',
    oninput: () => { schedule(); schedulePreview(); } });
  const status = h('span', { class: 'note pagestatus', role: 'status' }, 'Enregistré');
  const banner = h('div', { class: 'banner warn pageconflict', role: 'alert', hidden: true });
  const unsaved = () => JSON.stringify([title.value, ta.value]) !== saved;
  const preview = h('div', { class: 'mdprev pageprev', 'aria-label': 'Aperçu de la page' });
  const insertImage = h('button', { class: 'btn sm', type: 'button', onclick: async () => {
    const r = await pickImage('page', '', site);
    if (!r || r === 'none') return;
    const dir = (p.site_dir || '').replace(/\/$/, '');
    let rel = r.path;
    if (dir && rel.startsWith(dir + '/')) rel = rel.slice(dir.length + 1);
    else if (dir) { toast('Choisissez une image du dossier du site', 'err'); return; }
    imgs[rel] = r.url;
    const s = ta.selectionStart, before = ta.value.slice(0, s);
    const line = (before && !before.endsWith('\n') ? '\n\n' : before.endsWith('\n\n') || !before ? '' : '\n') + '![Légende de la photo](' + rel + ')\n\n';
    ta.setRangeText(line, s, ta.selectionEnd, 'end');
    ta.focus();
    ta.dispatchEvent(new Event('input', { bubbles: true }));
  } }, 'Insérer une image…');

  // Enregistre (force : écrase la version du disque, après conflit). Renvoie vrai si tout est enregistré.
  async function save(force) {
    clearTimeout(timer);
    const cur = JSON.stringify([title.value, ta.value]);
    if (cur === saved) return true;
    if (conflict && !force) return false;
    if (saving) { await saving; return save(force); }
    status.textContent = 'Enregistrement…';
    saving = (async () => {
      try {
        if (force) mtime = (await api(url)).mtime;
        const r = await jsonPost(url, { title: title.value, text: ta.value, mtime });
        mtime = r.mtime; saved = cur; siteMTimeFrom(r);
        conflict = false; banner.hidden = true;
        status.textContent = unsaved() ? 'Modifications non enregistrées' : 'Enregistré';
      } catch (e) {
        if (e.status === 409) { conflict = true; showConflict(); status.textContent = 'Non enregistré : modifiée ailleurs'; }
        else { status.textContent = 'Non enregistré : ' + e.message; toast(e.message, 'err'); }
      } finally { saving = null; }
    })();
    await saving;
    return !unsaved();
  }
  // La page a changé sur le disque pendant l'écriture : l'utilisateur choisit, rien n'est perdu sans son accord.
  function showConflict() {
    banner.replaceChildren(
      h('strong', null, 'Cette page a été modifiée ailleurs'), ' (autre onglet, autre éditeur). Votre texte est toujours ici. ',
      h('button', { class: 'btn sm primary', type: 'button', id: 'page-keep-mine', onclick: () => save(true) }, 'Garder ma version'), ' ',
      h('button', { class: 'btn sm', type: 'button', id: 'page-take-disk', onclick: async () => {
        const ok = await dialog({ title: 'Reprendre la version du disque ?', confirm: 'Reprendre et perdre mon texte', danger: true,
          body: [h('p', null, 'Votre texte non enregistré sera remplacé. Copiez-le d\'abord si vous voulez en garder une partie.')] });
        if (!ok) return;
        try {
          const q = await api(url);
          mtime = q.mtime; title.value = q.title; ta.value = q.text; saved = JSON.stringify([q.title, q.text]);
          conflict = false; banner.hidden = true; status.textContent = 'Enregistré'; schedulePreview();
        } catch (e) { toast(e.message, 'err'); }
      } }, 'Reprendre la version du disque'));
    banner.hidden = false;
  }
  function schedule() { status.textContent = 'Modifications non enregistrées'; clearTimeout(timer); timer = setTimeout(save, 1500); }

  let pseq = 0, ptimer = 0;
  function schedulePreview() {
    clearTimeout(ptimer);
    ptimer = setTimeout(async () => {
      const seq = ++pseq;
      // texte et images (lignes seules) : le texte passe par l'analyseur du site, les images sont montrées telles quelles
      const parts = [];
      let cur = [];
      const flush = () => { if (cur.join('\n').trim()) parts.push({ text: cur.join('\n') }); cur = []; };
      for (const l of ta.value.split('\n')) {
        const m = PAGE_IMG_RE.exec(l.trim());
        if (m) { flush(); parts.push({ img: m[2], cap: m[3] || m[1] }); } else cur.push(l);
      }
      flush();
      const out = [];
      for (const x of parts) {
        if (x.img) {
          out.push(h('figure', { class: 'pagefig' }, imgs[x.img] ? h('img', { src: imgs[x.img], alt: x.cap }) : h('p', { class: 'note warn' }, 'Image introuvable dans le site : ' + x.img),
            x.cap ? h('figcaption', null, x.cap) : null));
          continue;
        }
        try { const r = await jsonPost('/api/markdown', { text: x.text }); out.push(...(r.blocks || []).map(mdNode).filter(Boolean)); } catch (e) { out.push(h('p', { class: 'note warn' }, e.message)); }
      }
      if (seq === pseq) preview.replaceChildren(...(out.length ? out : [h('p', { class: 'note' }, 'L\'aperçu apparaît ici.')]));
    }, 300);
  }

  const close = async () => {
    if (!await save() && unsaved()) {
      const ok = await dialog({ title: 'Fermer sans enregistrer ?', confirm: 'Fermer et perdre mon texte', danger: true,
        body: [h('p', null, conflict ? 'La page a été modifiée ailleurs : votre texte n\'est pas enregistré. Choisissez « Garder ma version » pour l\'enregistrer.'
          : 'Votre texte n\'a pas pu être enregistré (' + status.textContent + ').')] });
      if (!ok) return;
    }
    clearTimeout(timer); clearTimeout(ptimer);
    boxEl.remove(); document.removeEventListener('keydown', onkey, true); if (onClose) onClose();
  };
  const onkey = ev => {
    if ($('.modal.dlg:not(.pageed)')) return; // une boîte de dialogue au-dessus : elle a la main
    if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); close(); return; }
    // Ctrl+S (⌘S) : enregistrer tout de suite (jamais la fenêtre « Enregistrer la page » du navigateur)
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.key.toLowerCase() === 's') {
      ev.preventDefault(); ev.stopPropagation();
      save().then(ok => { if (ok) toast('Page enregistrée'); });
    }
  };
  const boxEl = h('div', { class: 'modal dlg pageed' },
    h('div', { class: 'box wide', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Écrire la page' },
      h('h2', null, 'Page du site'),
      banner,
      h('label', { class: 'dlgfield' }, 'Titre', title),
      h('div', { class: 'pagetools' }, mdToolbar(ta, () => {}), insertImage, status),
      h('div', { class: 'mdsplit' }, ta, preview),
      h('p', { class: 'note' }, 'Fichier : ' + p.file + '. Une image se place seule sur sa ligne : ![légende](images/photo.jpg), chemin relatif au dossier du site.'),
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn primary', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(boxEl);
  schedulePreview();
  ta.focus();
}
