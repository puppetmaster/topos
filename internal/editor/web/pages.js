'use strict';
/* Pages libres d'un site (API …/site/<site>/pages, voir internal/editor/pages_api.go) et éditeur de textes longs.

   - docEditor : composant d'écriture partagé (pages des sites, introduction du topo) : barre de mise en forme
     (gras, italique, titres, liste, lien, image), texte et aperçu côte à côte qui défilent ensemble, nombre de mots,
     mode plein écran (Échap pour sortir).
   - PAGES['site-pages'] : onglet « Pages » d'un site (/edit/site/<site>/_pages[/<page>]) : liste des pages à gauche
     (créer, ordonner par glisser-déposer, supprimer), page choisie à droite en pleine largeur, enregistrée toute
     seule (1,5 s après la frappe, au changement de page, Ctrl+S), aperçu PDF de la page (P).
     Conflit (page modifiée ailleurs) : bandeau « Garder ma version » / « Reprendre la version du disque » ; jamais de
     texte perdu sans le demander.
   - sitePagesCard : résumé dans la fiche du site, avec le lien vers l'onglet.
   Une image se place seule sur sa ligne : ![légende](images/photo.jpg), chemin relatif au dossier du site. */

// La fiche du site suit la date de site.yaml (conflits) : créer, ordonner, supprimer ou renommer une page la change ;
// la fiche ouverte reçoit la nouvelle date ici (site.js), sans quoi elle croirait à une modification extérieure.
/** @type {((mtime: string) => void) | null} */
let siteMTimeSink = null;
const siteMTimeFrom = r => { if (r && r.site_mtime && siteMTimeSink) siteMTimeSink(r.site_mtime); };

// image seule sur sa ligne, réglage facultatif : ![légende](images/x.jpg "titre"){moyenne droite} (voir model/pages.go)
const PAGE_IMG_RE = /^!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)(?:\{([^{}]*)\})?$/;
const pagesURL = (slug, page) => siteURL(slug, '_pages' + (page ? '/' + enc(page) : ''));

// ---------- composant d'écriture ----------
// Deux modes : visuel (par défaut : on écrit dans le texte mis en forme, comme dans un traitement de texte) et avancé
// (le Markdown avec ses symboles, aperçu à côté). Le texte enregistré est toujours du Markdown (mdser.js le réécrit
// depuis le mode visuel, dans le sous-ensemble que le site et le PDF affichent). Le mode choisi se garde.
// o : { value, label, placeholder, oninput(), images (chemin -> adresse, pour montrer les images ; absent : pas
// d'images), insertImage (async () => chemin relatif ou null ; absent : pas de bouton), readOnly (texte montré,
// non modifiable : pas de barre de mise en forme), compact (champ court d'une fiche : gras, italique, liste, lien ;
// ni plein écran, ni titres, ni compte des mots), inline (avec compact : un seul paragraphe, sans liste, comme la
// description d'une voie), id (de la zone d'écriture) }.
// Renvoie { root, value(), set(text), preview(), exitFS(), mode() }.
const DOC_MODE_KEY = 'topo.docmode';
function docEditor(o) {
  let mode = 'visual';
  try { if (localStorage.getItem(DOC_MODE_KEY) === 'source') mode = 'source'; } catch (e) { /* stockage indisponible */ }
  let md = o.value || '', visDirty = false, loading = 0;
  // ----- mode avancé : Markdown + aperçu -----
  const ta = h('textarea', { class: 'mdedit docta', spellcheck: true, 'aria-label': o.label + ' (Markdown)', placeholder: o.placeholder || '' });
  const prev = h('div', { class: 'mdprev docprev', 'aria-label': 'Aperçu : ' + o.label });
  // ----- mode visuel : zone éditable -----
  const vis = h('div', { class: 'docvis', id: o.id, role: 'textbox', 'aria-multiline': String(!o.inline), 'aria-label': o.label, spellcheck: 'true', 'data-placeholder': o.compact && o.placeholder ? o.placeholder : 'Écrivez ici…' });
  // la feuille (page claire, comme le PDF) posée sur un fond : ses bords se voient, quel que soit le thème
  const desk = h('div', { class: 'docdesk' }, vis);
  desk.addEventListener('mousedown', ev => { if (ev.target === desk) { ev.preventDefault(); vis.focus(); } }); // clic à côté de la feuille : on écrit
  const words = h('span', { class: 'note docwords', 'aria-live': 'off' });
  const fsBtn = h('button', { class: 'btn sm icon docfsbtn', type: 'button', 'aria-pressed': 'false', 'aria-label': 'Plein écran', title: 'Écrire en plein écran (Échap pour sortir)' });
  fsBtn.innerHTML = '<svg viewBox="0 0 16 16" width="15" height="15" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M2 6V2h4M10 2h4v4M14 10v4h-4M6 14H2v-4"/></svg>';
  const modeBtn = h('button', { class: 'btn sm docmode', type: 'button', 'aria-pressed': 'false', title: 'Mode avancé : les symboles Markdown (**gras**, ## titre…), avec l\'aperçu à côté' }, 'Markdown');
  let root;
  const value = () => {
    if (mode === 'source') return ta.value;
    if (visDirty) { md = MdSer.toMarkdown(MdSer.fromElement(vis)); visDirty = false; }
    return md;
  };
  const changed = () => { countWords(); if (o.oninput) o.oninput(); };
  const countWords = () => { const n = ((mode === 'source' ? ta.value : vis.textContent).match(/[\p{L}\p{N}]+/gu) || []).length; words.textContent = n + (n > 1 ? ' mots' : ' mot'); };

  // texte -> morceaux (images seules sur leur ligne à part) -> arbres (même analyseur que le site)
  async function parse(text) {
    const parts = [];
    let cur = [];
    const flush = () => { if (cur.join('\n').trim()) parts.push({ text: cur.join('\n') }); cur = []; };
    for (const l of text.split('\n')) {
      const m = o.images ? PAGE_IMG_RE.exec(l.trim()) : null;
      if (m) { flush(); parts.push({ img: m[2], cap: m[3] || m[1], opts: MdSer.imageOpts(m[4]) }); } else cur.push(l);
    }
    flush();
    const out = [];
    for (const x of parts) {
      if (x.img) { out.push({ t: 'img', src: x.img, cap: x.cap, size: x.opts.size, pos: x.opts.pos }); continue; }
      const r = await jsonPost('/api/markdown', { text: x.text });
      out.push(...(r.blocks || []));
    }
    return out;
  }
  // arbre -> nœuds de la zone visuelle (liens non suivis : data-href)
  function visNode(n) {
    const kids = () => (n.c || []).flatMap(visNode).filter(Boolean);
    switch (n.t) {
      // passage aligné : ses blocs portent l'alignement (Entrée le reprend dans le paragraphe suivant)
      case 'al': return kids().map(e => { if (e.nodeType === 1) e.dataset.align = n.x; return e; });
      case 'img': return imgBlock(n.src, n.cap, n.size, n.pos);
      case 'a': return h('a', { 'data-href': n.href || n.to || '', title: n.href || n.to || '' }, kids());
      case 'pre': return h('pre', null, n.x || '');
      default: { const e = mdNode(n.t === 'code' || n.t === 't' ? n : { ...n, c: [] }); if (e && e.nodeType === 1 && n.c) e.append(...kids()); return e; }
    }
  }
  // Image (pages des sites) : bloc non éditable, déplaçable à la souris (glisser-déposer entre deux blocs). Choisie
  // (clic, Tab), elle remplace la barre de texte par la sienne (imgBar) : taille, position, légende, monter, descendre,
  // retirer. Taille et position : comme sur le site (fig-*).
  const SIZES = [['small', 'Petite', 'Un tiers de la largeur'], ['medium', 'Moyenne', 'La moitié de la largeur'], ['large', 'Grande', 'Toute la largeur']];
  // positions, chacune avec un petit schéma (l'image en plein, le texte en traits) et ce qu'elle fait dans le PDF
  const POSES = [['left', 'Gauche', 'À gauche : le texte qui suit l\'habille à droite (petite ou moyenne)'], ['center', 'Centre', 'Centrée, seule sur sa ligne'],
    ['middle', 'Milieu', 'Au milieu : dans le PDF, le texte qui suit l\'entoure (petite ou moyenne)'], ['right', 'Droite', 'À droite : le texte qui suit l\'habille à gauche (petite ou moyenne)']];
  const POSE_ICON = {
    left: '<rect x="1" y="2" width="7" height="7" rx="1"/><path d="M10 3h9M10 6h9M10 9h9M1 12h18"/>',
    center: '<path d="M1 2h18"/><rect x="6" y="4" width="8" height="6" rx="1"/><path d="M1 12h18"/>',
    middle: '<rect x="7" y="3" width="6" height="7" rx="1"/><path d="M1 1h18M1 4h4M1 7h4M1 10h4M15 4h4M15 7h4M15 10h4M1 13h18"/>',
    right: '<rect x="12" y="2" width="7" height="7" rx="1"/><path d="M1 3h9M1 6h9M1 9h9M1 12h18"/>',
  };
  const poseIcon = v => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); s.setAttribute('viewBox', '0 0 20 14'); s.setAttribute('class', 'poseicon'); s.setAttribute('aria-hidden', 'true'); s.innerHTML = POSE_ICON[v]; return s; };
  function figClass(fig) {
    fig.className = 'docimg' + (fig.dataset.size ? ' fig-' + fig.dataset.size : '') + (fig.dataset.pos ? ' fig-' + fig.dataset.pos : '') + (fig === curFig ? ' sel' : '');
    if (fig === curFig) syncImgBar();
  }
  function imgBlock(src, cap, size, pos) {
    const fig = h('figure', { class: 'docimg', contenteditable: 'false', draggable: 'true', 'data-src': src, 'data-cap': cap || '', 'data-size': size || '', 'data-pos': pos || '',
      tabindex: 0, 'aria-label': 'Image ' + (cap || src) + ' : glisser pour la déplacer' });
    const caption = h('figcaption', null, cap || 'Sans légende');
    const touch = () => { figClass(fig); visDirty = true; changed(); };
    const editCap = async () => {
      const r = await dialog({ title: 'Légende de l\'image', confirm: 'OK', fields: [{ label: 'Légende', value: fig.dataset.cap, maxlength: 300 }] });
      if (!r) return;
      fig.dataset.cap = r[0].trim(); caption.textContent = fig.dataset.cap || 'Sans légende'; touch();
    };
    // monter / descendre : passe de l'autre côté du bloc voisin
    const move = d => {
      const sib = d < 0 ? fig.previousElementSibling : fig.nextElementSibling;
      if (!sib) return;
      if (d < 0) sib.before(fig); else sib.after(fig);
      touch(); fig.scrollIntoView({ block: 'nearest' }); fig.focus();
    };
    const url = o.images && o.images[src];
    fig.append(url ? h('img', { src: mediaAt(url, 800), alt: cap || '', draggable: 'false', decoding: 'async' }) : h('p', { class: 'note warn' }, 'Image introuvable dans le site : ' + src), caption,
      h('span', { class: 'docimg-pdf', 'aria-hidden': 'true' }, 'PDF : entourée'));
    // actions de la barre de l'image (imgBar)
    fig._img = {
      set: (k, v) => { fig.dataset[k] = fig.dataset[k] === v ? '' : v; touch(); },
      cap: t => { fig.dataset.cap = t; caption.textContent = t || 'Sans légende'; visDirty = true; changed(); },
      move, editCap,
      remove: () => { const next = fig.nextElementSibling; fig.remove(); visDirty = true; changed(); hideImgBar(); if (next && next.focus) vis.focus(); },
    };
    fig.addEventListener('dblclick', editCap);
    fig.addEventListener('dragstart', ev => { dragFig = fig; fig.classList.add('dragging'); ev.dataTransfer.effectAllowed = 'move'; ev.dataTransfer.setData('application/x-topo-figure', '1'); });
    fig.addEventListener('dragend', () => { fig.classList.remove('dragging'); dragFig = null; dropMark.remove(); });
    figClass(fig);
    return fig;
  }
  // glisser-déposer d'une image : une ligne montre où elle ira (avant ou après le bloc sous le pointeur)
  let dragFig = null;
  const dropMark = h('div', { class: 'docdrop', contenteditable: 'false', 'aria-hidden': 'true' });
  function dropTarget(ev) {
    /** @type {any} */
    let n = document.elementFromPoint(ev.clientX, ev.clientY);
    while (n && n.parentNode !== vis) n = n.parentNode;
    if (!n || n === dropMark || n === dragFig) return null;
    const r = n.getBoundingClientRect();
    return { block: n, after: ev.clientY > r.top + r.height / 2 };
  }
  async function loadVisual(text) {
    const seq = ++loading;
    vis.contentEditable = 'false'; vis.classList.add('loading');
    let tree = [];
    try { tree = await parse(text); } catch (e) { toast('Mise en forme impossible : ' + e.message, 'err'); }
    if (seq !== loading) return;
    const nodes = tree.flatMap(visNode).filter(Boolean);
    vis.replaceChildren(...(nodes.length ? nodes : [h('p', null, h('br'))]));
    vis.contentEditable = o.readOnly ? 'false' : 'true'; vis.classList.remove('loading');
    md = text; visDirty = false; countWords();
  }
  // aperçu du mode avancé
  let pseq = 0, ptimer = 0;
  async function renderPreview() {
    if (mode !== 'source') return;
    const seq = ++pseq;
    let tree;
    try { tree = await parse(ta.value); } catch (e) { prev.replaceChildren(h('p', { class: 'note warn' }, e.message)); return; }
    if (seq !== pseq) return;
    const out = tree.map(n => n.t === 'img'
      ? h('figure', { class: 'pagefig' + (n.size ? ' fig-' + n.size : '') + (n.pos ? ' fig-' + n.pos : '') }, o.images && o.images[n.src] ? h('img', { src: mediaAt(o.images[n.src], 800), alt: n.cap, decoding: 'async' }) : h('p', { class: 'note warn' }, 'Image introuvable dans le site : ' + n.src), n.cap ? h('figcaption', null, n.cap) : null)
      : mdNode(n)).filter(Boolean);
    prev.replaceChildren(...(out.length ? out : [h('p', { class: 'note' }, 'L\'aperçu apparaît ici.')]));
  }
  const schedulePreview = () => { clearTimeout(ptimer); ptimer = setTimeout(renderPreview, 250); };
  ta.addEventListener('input', () => { md = ta.value; schedulePreview(); changed(); });

  // ----- commandes du mode visuel -----
  const keep = ev => ev.preventDefault(); // un bouton ne prend pas le focus : la sélection reste dans le texte
  const exec = (cmd, arg) => {
    vis.focus(); document.execCommand(cmd, false, arg);
    if (cmd === 'insertUnorderedList' || cmd === 'insertOrderedList') unnestLists();
    visDirty = true; changed(); syncTools();
  };
  // Chromium crée parfois une liste DANS le paragraphe (<p><ul>…</ul></p>) : la liste en sort, le texte autour
  // reste en paragraphes, le curseur ne bouge pas (sans quoi aligner ce paragraphe alignerait aussi la liste)
  function unnestLists() {
    const sel = getSelection();
    const keepNode = sel && sel.rangeCount ? sel.anchorNode : null, keepOff = sel && sel.rangeCount ? sel.anchorOffset : 0;
    for (const p of [...vis.children]) {
      if (!/^(P|DIV)$/.test(p.tagName) || !p.querySelector(':scope > ul, :scope > ol')) continue;
      const parts = [];
      let run = null;
      for (const c of [...p.childNodes]) {
        if (c.nodeType === 1 && /^(UL|OL)$/.test(/** @type {Element} */ (c).tagName)) { run = null; parts.push(c); continue; }
        if (!run) { run = h('p'); if (p.dataset.align) run.dataset.align = p.dataset.align; parts.push(run); }
        run.append(c);
      }
      p.replaceWith(...parts.filter(x => x.tagName !== 'P' || x.textContent.trim() || x.querySelector('img, br')));
    }
    if (keepNode && vis.contains(keepNode)) { try { sel.collapse(keepNode, keepOff); } catch (e) { /* position perdue : le curseur reste où il est */ } }
  }
  /** @returns {HTMLElement | null} bloc (paragraphe, titre, élément de liste…) du curseur */
  const blockOf = () => {
    const sel = getSelection();
    let n = sel && sel.rangeCount ? sel.getRangeAt(0).startContainer : null;
    while (n && n !== vis && !(n.nodeType === 1 && /^(P|DIV|H[1-6]|LI|BLOCKQUOTE|PRE)$/.test(/** @type {Element} */ (n).tagName))) n = n.parentNode;
    return n && n !== vis ? /** @type {HTMLElement} */ (n) : null;
  };
  /** @returns {HTMLElement | null} élément tag qui contient le curseur */
  const inTag = tag => {
    const sel = getSelection();
    let n = sel && sel.rangeCount ? sel.getRangeAt(0).startContainer : null;
    while (n && n !== vis) { if (n.nodeType === 1 && /** @type {Element} */ (n).tagName === tag) return /** @type {HTMLElement} */ (n); n = n.parentNode; }
    return null;
  };
  const fmt = tag => { const b = blockOf(); exec('formatBlock', b && b.tagName === tag.toUpperCase() ? 'P' : tag); };
  // alignement des blocs de premier niveau touchés par la sélection ; le sens déjà actif l'enlève (retour au défaut)
  const topBlocks = () => {
    const sel = getSelection();
    if (!sel || !sel.rangeCount || !vis.contains(sel.anchorNode)) return [];
    const r = sel.getRangeAt(0);
    const top = n => { while (n && n.parentNode !== vis) n = n.parentNode; return n; };
    // curseur seul : son bloc (une position en limite « toucherait » aussi le bloc voisin) ; sélection : les blocs touchés
    const hit = r.collapsed ? [] : [...vis.children].filter(c => r.intersectsNode(c));
    if (!hit.length) { const b = top(r.startContainer); if (b && b.nodeType === 1) hit.push(b); }
    return hit.filter(c => !c.classList.contains('docimg'));
  };
  function align(word) {
    const bs = topBlocks();
    if (!bs.length) return;
    const off = bs.every(b => b.dataset.align === word);
    for (const b of bs) { if (off) delete b.dataset.align; else b.dataset.align = word; }
    visDirty = true; changed(); syncTools(); vis.focus();
  }
  async function link() {
    const sel = getSelection();
    const range = sel && sel.rangeCount && vis.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
    const a = inTag('A');
    const r = await dialog({ title: a ? 'Modifier le lien' : 'Ajouter un lien', confirm: 'OK', fields: [{ label: 'Adresse (https://…)', value: a ? a.dataset.href : 'https://', maxlength: 500 }],
      body: a ? [h('p', { class: 'note' }, 'Videz l\'adresse pour retirer le lien.')] : [] });
    if (!r) return;
    vis.focus();
    if (range) { sel.removeAllRanges(); sel.addRange(range); }
    const href = r[0].trim();
    if (a) { if (href) { a.dataset.href = href; a.title = href; } else a.replaceWith(...a.childNodes); visDirty = true; changed(); return; }
    if (!href || href === 'https://') return;
    if (!/^(https?:|mailto:)/i.test(href)) { toast('Adresse en http://, https:// ou mailto: seulement', 'err'); return; }
    if (range && !range.collapsed) {
      const el = h('a', { 'data-href': href, title: href });
      el.append(range.extractContents()); range.insertNode(el);
    } else {
      const el = h('a', { 'data-href': href, title: href }, href);
      (range || document.createRange()).insertNode(el);
    }
    visDirty = true; changed();
  }
  async function insertImg() {
    const sel = getSelection();
    const after = blockOf() || vis.lastElementChild;
    const rel = await o.insertImage();
    if (!rel) return;
    const fig = imgBlock(rel, 'Légende de la photo');
    if (after && after.parentNode === vis) after.after(fig); else if (after) after.closest('ul,ol,blockquote').after(fig); else vis.append(fig);
    if (!fig.nextElementSibling) fig.after(h('p', null, h('br')));
    visDirty = true; changed(); vis.focus(); if (sel) sel.collapse(fig.nextElementSibling, 0);
  }
  // ----- barre de l'image choisie : à la place de la barre de texte (sur téléphone, en bas de l'écran) -----
  let curFig = null;
  const imgBar = h('div', { class: 'docimgbar', role: 'toolbar', 'aria-label': 'Image choisie', hidden: true });
  const segBtn = (label, title, k, v) => h('button', { class: 'btn sm', type: 'button', title, 'aria-label': title, 'data-k': k, 'data-v': v, onmousedown: ev => ev.preventDefault(),
    onclick: () => { if (curFig) curFig._img.set(k, v); } }, label);
  const capIn = h('input', { type: 'text', class: 'docimgcap', placeholder: 'Légende', maxlength: 300, 'aria-label': 'Légende de l\'image',
    oninput: () => { if (curFig) curFig._img.cap(capIn.value.trim()); } });
  const barBtn = (label, title, fn, cls) => h('button', { class: 'btn sm' + (cls ? ' ' + cls : ''), type: 'button', title, 'aria-label': title, onmousedown: ev => ev.preventDefault(), onclick: () => { if (curFig) fn(curFig); } }, label);
  imgBar.append(
    h('div', { class: 'imggrp' }, h('span', { class: 'imglbl' }, 'Taille'),
      h('div', { class: 'seg' }, ...SIZES.map(([v, l, t]) => segBtn(l, t, 'size', v)))),
    h('div', { class: 'imggrp' }, h('span', { class: 'imglbl' }, 'Position'),
      h('div', { class: 'seg' }, ...POSES.map(([v, l, t]) => { const b = segBtn('', t, 'pos', v); b.append(poseIcon(v), h('span', null, l)); return b; }))),
    h('div', { class: 'imggrp imgcapgrp' }, capIn),
    h('div', { class: 'imggrp' },
      barBtn('↑ Monter', 'Monter l\'image (avant le bloc précédent)', f => f._img.move(-1)),
      barBtn('↓ Descendre', 'Descendre l\'image (après le bloc suivant)', f => f._img.move(1)),
      barBtn('Retirer', 'Retirer l\'image du texte (le fichier reste dans le site)', f => f._img.remove(), 'danger')));
  function syncImgBar() {
    if (!curFig) return;
    for (const b of imgBar.querySelectorAll('[data-k]')) b.setAttribute('aria-pressed', String(curFig.dataset[b.dataset.k] === b.dataset.v));
    if (document.activeElement !== capIn) capIn.value = curFig.dataset.cap || '';
    // la position n'a d'effet que sur une petite ou moyenne image : dit quand elle n'en a pas
    imgBar.classList.toggle('poswide', !['small', 'medium'].includes(curFig.dataset.size || '') && ['left', 'right', 'middle'].includes(curFig.dataset.pos || ''));
  }
  function showImgBar(fig) {
    if (curFig === fig) return;
    if (curFig) curFig.classList.remove('sel');
    curFig = fig; fig.classList.add('sel');
    imgBar.hidden = false; visTools.hidden = true; if (root) root.classList.add('docimgon');
    syncImgBar();
  }
  function hideImgBar() {
    if (!curFig) return;
    curFig.classList.remove('sel'); curFig = null;
    imgBar.hidden = true; visTools.hidden = !!o.readOnly || mode !== 'visual'; if (root) root.classList.remove('docimgon');
  }
  const tb = (label, title, onclick, o2) => {
    const b = h('button', { class: 'btn sm mdbtn' + (o2 && o2.cls ? ' ' + o2.cls : ''), type: 'button', title, 'aria-label': title, onmousedown: keep, onclick });
    if (o2 && o2.state) b.setAttribute('aria-pressed', 'false');
    b.append(label);
    return b;
  };
  const tools = {
    bold: tb(h('b', null, 'G'), 'Gras (Ctrl+B)', () => exec('bold'), { state: 1 }),
    italic: tb(h('i', null, 'I'), 'Italique (Ctrl+I)', () => exec('italic'), { state: 1 }),
    h2: tb('Titre', 'Titre de partie', () => fmt('H2'), { state: 1 }),
    h3: tb('Sous-titre', 'Sous-titre', () => fmt('H3'), { state: 1 }),
    ul: tb('• Liste', 'Liste à puces', () => exec('insertUnorderedList'), { state: 1 }),
    ol: tb('1. Liste', 'Liste numérotée', () => exec('insertOrderedList'), { state: 1 }),
    bq: tb('« Citation »', 'Citation', () => fmt('BLOCKQUOTE'), { state: 1 }),
    link: tb('Lien', 'Lien (Ctrl+K)', link),
    hr: tb('—', 'Séparateur', () => exec('insertHorizontalRule')),
    left: tb('⇤', 'Aligner à gauche', () => align('left'), { state: 1 }),
    center: tb('↔', 'Centrer', () => align('center'), { state: 1 }),
    right: tb('⇥', 'Aligner à droite', () => align('right'), { state: 1 }),
    justify: tb('☰', 'Justifier', () => align('justify'), { state: 1 }),
    undo: tb('↶', 'Annuler (Ctrl+Z)', () => exec('undo')),
    redo: tb('↷', 'Rétablir (Ctrl+Maj+Z)', () => exec('redo')),
  };
  function syncTools() {
    if (mode !== 'visual' || !vis.contains(getSelection().anchorNode)) return;
    const b = blockOf(), tag = b ? b.tagName : '';
    const on = (k, v) => tools[k].setAttribute('aria-pressed', String(!!v));
    on('bold', document.queryCommandState('bold')); on('italic', document.queryCommandState('italic'));
    on('h2', tag === 'H2'); on('h3', tag === 'H3'); on('ul', inTag('UL')); on('ol', inTag('OL')); on('bq', inTag('BLOCKQUOTE'));
    const tops = topBlocks(), al = tops.length ? tops[0].dataset.align || '' : '';
    for (const w of ['left', 'center', 'right', 'justify']) on(w, al === w);
  }
  document.addEventListener('selectionchange', syncTools);
  vis.addEventListener('focus', () => { try { document.execCommand('defaultParagraphSeparator', false, 'p'); } catch (e) { /* ignoré */ } });
  vis.addEventListener('input', () => { visDirty = true; if (!vis.firstChild) vis.append(h('p', null, h('br'))); changed(); });
  // collage et dépôt : texte brut seulement (la mise en forme d'ailleurs n'entre pas : on la refait avec les boutons)
  vis.addEventListener('paste', ev => {
    ev.preventDefault();
    const t = (ev.clipboardData && ev.clipboardData.getData('text/plain')) || '';
    if (t) document.execCommand('insertText', false, t);
  });
  vis.addEventListener('dragover', ev => {
    if (!dragFig) return;
    ev.preventDefault(); ev.dataTransfer.dropEffect = 'move';
    const t = dropTarget(ev);
    if (t) { if (t.after) t.block.after(dropMark); else t.block.before(dropMark); }
  });
  vis.addEventListener('drop', ev => {
    ev.preventDefault();
    if (dragFig) {
      if (dropMark.parentNode === vis) dropMark.replaceWith(dragFig);
      dragFig.classList.remove('dragging'); dragFig = null; dropMark.remove();
      visDirty = true; changed();
      return;
    }
    const t = ev.dataTransfer && ev.dataTransfer.getData('text/plain');
    if (t) document.execCommand('insertText', false, t);
  });
  vis.addEventListener('keydown', ev => {
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && !ev.altKey && ev.key.toLowerCase() === 'k') { ev.preventDefault(); link(); }
    if (o.inline && ev.key === 'Enter') ev.preventDefault(); // description d'une voie : une seule ligne de texte
    // un clic sur un lien ne l'ouvre pas : Ctrl+clic l'ouvre dans un onglet
  });
  vis.addEventListener('click', ev => {
    const a = ev.target.closest && ev.target.closest('a');
    if (a && (ev.ctrlKey || ev.metaKey) && /^(https?:|mailto:)/i.test(a.dataset.href || '')) window.open(a.dataset.href, '_blank', 'noopener');
  });
  // en vue : les mises en forme courantes ; le reste dans ⋯ (la sélection du texte est gardée pendant le menu)
  let savedRange = null;
  const saveSel = () => { const sl = getSelection(); savedRange = sl.rangeCount && vis.contains(sl.anchorNode) ? sl.getRangeAt(0).cloneRange() : null; };
  const withSel = fn => () => { vis.focus(); if (savedRange) { const sl = getSelection(); sl.removeAllRanges(); sl.addRange(savedRange); } fn(); };
  const more = kebab('Autres mises en forme', () => [
    { label: 'Sous-titre', onclick: withSel(() => fmt('H3')) },
    { label: 'Liste numérotée', onclick: withSel(() => exec('insertOrderedList')) },
    { label: 'Citation', onclick: withSel(() => fmt('BLOCKQUOTE')) },
    { label: 'Séparateur', onclick: withSel(() => exec('insertHorizontalRule')) },
    '-',
    { label: 'Aligner à gauche', checked: tools.left.getAttribute('aria-pressed') === 'true', onclick: withSel(() => align('left')) },
    { label: 'Centrer', checked: tools.center.getAttribute('aria-pressed') === 'true', onclick: withSel(() => align('center')) },
    { label: 'Aligner à droite', checked: tools.right.getAttribute('aria-pressed') === 'true', onclick: withSel(() => align('right')) },
    { label: 'Justifier', checked: tools.justify.getAttribute('aria-pressed') === 'true', onclick: withSel(() => align('justify')) },
    '-',
    { label: 'Annuler', note: 'Ctrl+Z', onclick: withSel(() => exec('undo')) },
    { label: 'Rétablir', note: 'Ctrl+Maj+Z', onclick: withSel(() => exec('redo')) },
  ], { cls: 'btn sm icon mdbtn', title: 'Sous-titre, liste numérotée, citation, alignement, annuler…' });
  more.addEventListener('mousedown', saveSel);
  more.addEventListener('touchstart', saveSel, { passive: true });
  const visTools = o.compact ? h('div', { class: 'doctools-vis' }, tools.bold, tools.italic, o.inline ? null : tools.ul, tools.link)
    : h('div', { class: 'doctools-vis' }, tools.bold, tools.italic, tools.h2, tools.ul, tools.link,
      o.insertImage ? tb('Image…', 'Insérer une image du site', insertImg) : null, more);
  // une image choisie (clic, Tab) prend la barre ; le texte (ou ailleurs dans la page) la rend
  vis.addEventListener('focusin', ev => {
    const f = ev.target.closest && ev.target.closest('.docimg');
    if (f && vis.contains(f)) showImgBar(f); else hideImgBar();
  });
  if (o.images) document.addEventListener('pointerdown', ev => { // fiche refaite à chaque voie : pas d'écouteur sans images
    if (curFig && !curFig.contains(ev.target) && !imgBar.contains(ev.target) && !(ev.target.closest && ev.target.closest('.modal'))) hideImgBar();
  });
  imgBar.addEventListener('keydown', ev => { if (ev.key === 'Escape' && curFig) { ev.preventDefault(); ev.stopPropagation(); const f = curFig; hideImgBar(); f.focus(); } });
  // barre du mode avancé : celle du Markdown (gras, italique, lien, liste) + titres + image
  const heading = lvl => {
    const st = ta.value.lastIndexOf('\n', ta.selectionStart - 1) + 1;
    let e = ta.value.indexOf('\n', ta.selectionStart); if (e < 0) e = ta.value.length;
    const line = ta.value.slice(st, e).replace(/^#{1,6}\s*/, '');
    const want = '#'.repeat(lvl) + ' ';
    const cur = (ta.value.slice(st, e).match(/^#{1,6}\s/) || [''])[0];
    ta.setRangeText((cur === want ? '' : want) + (line || 'Titre'), st, e, 'select');
    ta.focus(); ta.dispatchEvent(new Event('input', { bubbles: true }));
  };
  const srcTools = o.compact ? h('div', { class: 'doctools-src' }, mdToolbar(ta, () => {})) : h('div', { class: 'doctools-src' }, mdToolbar(ta, () => {}),
    h('button', { class: 'btn sm mdbtn', type: 'button', title: 'Grand titre (## en début de ligne)', onclick: () => heading(2) }, 'Titre'),
    h('button', { class: 'btn sm mdbtn', type: 'button', title: 'Sous-titre (### en début de ligne)', onclick: () => heading(3) }, 'Sous-titre'),
    o.insertImage ? h('button', { class: 'btn sm', type: 'button', onclick: async () => {
      const rel = await o.insertImage();
      if (!rel) return;
      const st = ta.selectionStart, before = ta.value.slice(0, st);
      const line = (before && !before.endsWith('\n') ? '\n\n' : before.endsWith('\n\n') || !before ? '' : '\n') + '![Légende de la photo](' + rel + ')\n\n';
      ta.setRangeText(line, st, ta.selectionEnd, 'end');
      ta.focus(); ta.dispatchEvent(new Event('input', { bubbles: true }));
    } }, 'Insérer une image…') : null);

  // ----- bascule visuel / avancé -----
  const split = h('div', { class: 'docsplit' }, ta, prev);
  async function setMode(m, first) {
    if (!first && m === mode) return;
    if (!first) { const v = value(); mode = m; if (m === 'source') { ta.value = v; } else { await loadVisual(v); } }
    try { localStorage.setItem(DOC_MODE_KEY, mode); } catch (e) { /* ignoré */ }
    modeBtn.setAttribute('aria-pressed', String(mode === 'source'));
    hideImgBar();
    visTools.hidden = !!o.readOnly || mode !== 'visual'; srcTools.hidden = !!o.readOnly || mode !== 'source';
    desk.hidden = mode !== 'visual'; split.hidden = mode !== 'source';
    if (mode === 'source') renderPreview();
    countWords();
    if (!first) (mode === 'source' ? ta : vis).focus(); // à l'ouverture, la page ne saute pas jusqu'à l'éditeur
  }
  modeBtn.addEventListener('click', () => setMode(mode === 'source' ? 'visual' : 'source'));

  // défilement lié (mode avancé) : l'aperçu suit la position relative du texte
  let syncing = false;
  const linkScroll = (a, b) => a.addEventListener('scroll', () => {
    if (syncing) { syncing = false; return; }
    const r = a.scrollTop / Math.max(1, a.scrollHeight - a.clientHeight);
    syncing = true; b.scrollTop = r * (b.scrollHeight - b.clientHeight);
  });
  linkScroll(ta, prev); linkScroll(prev, ta);
  // plein écran : la zone d'écriture recouvre la page ; Échap ou le bouton en sort
  // (déplacé dans <body> : un conteneur de la page enfermerait sinon la position fixe ; un repère garde sa place)
  const spot = document.createComment('docEditor');
  const setFS = on => {
    if (on && !root.classList.contains('docfs')) { root.replaceWith(spot); document.body.append(root); }
    if (!on && root.classList.contains('docfs') && spot.parentNode) spot.replaceWith(root);
    root.classList.toggle('docfs', on); fsBtn.setAttribute('aria-pressed', String(on)); fsBtn.setAttribute('aria-label', on ? 'Quitter le plein écran' : 'Plein écran');
    document.body.classList.toggle('docfs-on', on); (mode === 'source' ? ta : vis).focus();
  };
  fsBtn.addEventListener('click', () => setFS(!root.classList.contains('docfs')));
  if (o.readOnly) { ta.readOnly = true; visTools.hidden = true; srcTools.hidden = true; }
  root = h('div', { class: 'doced' + (o.readOnly ? ' docro' : '') + (o.compact ? ' doccompact' : '') },
    h('div', { class: 'doctools', role: 'toolbar', 'aria-label': 'Mise en forme' }, visTools, imgBar, srcTools, h('span', { class: 'sp' }), o.compact ? null : words, modeBtn, o.compact ? null : fsBtn),
    desk, split);
  root.addEventListener('keydown', ev => { if (ev.key === 'Escape' && root.classList.contains('docfs') && !$('.modal')) { ev.preventDefault(); ev.stopPropagation(); setFS(false); } });
  ta.value = md;
  loadVisual(md);
  setMode(mode, true);
  return {
    root, value, mode: () => mode,
    set(text) { md = text; ta.value = text; if (mode === 'visual') loadVisual(text); else renderPreview(); countWords(); },
    preview: renderPreview, exitFS: () => { if (root.classList.contains('docfs')) setFS(false); },
  };
}

// ---------- fiche du site : résumé des pages ----------
function sitePagesCard(slug) {
  const list = h('ul', { class: 'pg-sum' }, h('li', { class: 'note' }, 'Chargement…'));
  (async () => {
    let pages;
    try { pages = (await api(siteAPI(slug) + '/pages')).pages; } catch (e) { list.replaceChildren(h('li', { class: 'note' }, e.message)); return; }
    list.replaceChildren(...(pages.length ? pages.map(p => h('li', null, h('a', { href: pagesURL(slug, p.slug) }, p.title)))
      : [h('li', { class: 'note' }, 'Aucune page pour l\'instant.')]));
  })();
  return card('Pages', h('p', { class: 'note' }, 'Histoire du site, anecdotes, conseils… Chaque page est publiée sur le site web (lien « À lire » de la page du site) et dans les PDF, avant les secteurs du site.'),
    list, h('p', null, h('a', { class: 'btn accent', id: 'open-pages', href: pagesURL(slug) }, 'Écrire les pages →')));
}

// ---------- espace des pages : onglet Pages d'un topo (introduction + pages de ses sites) ou d'un site ----------
// o : { intro (vrai : l'introduction du topo en tête), sites ([{ slug, name }] : leurs pages, groupées par site
// s'il y en a plusieurs), want (entrée à ouvrir : 'intro' ou '<site>/<page>'), urlOf(clé ou null),
// header({ pv, status, guard }) : en-tête de la page }.
// Une entrée : { key, kind ('intro' | 'page'), site, slug, title, file }. L'introduction est une page comme une
// autre (même éditeur, enregistrement, conflit, aperçu PDF), toujours en tête : ni déplacée ni supprimée.
async function pagesWorkspace(o) {
  const app = $('#app');
  app.className = '';
  const groups = []; // [{ site, name, entries }]
  async function loadAll() {
    groups.length = 0;
    if (o.intro) groups.push({ site: null, name: 'Topo', entries: [{ key: 'intro', kind: 'intro', title: 'Introduction' }] });
    for (const st of o.sites) {
      const ps = (await api(siteAPI(st.slug) + '/pages')).pages;
      groups.push({ site: st.slug, name: st.name, entries: ps.map(p => ({ key: st.slug + '/' + p.slug, kind: 'page', site: st.slug, slug: p.slug, title: p.title, file: p.file })) });
    }
  }
  try { await loadAll(); } catch (e) { errorPage('Pages indisponibles', e.message); return; }
  const all = () => groups.flatMap(g => g.entries);
  const find = key => all().find(e => e.key === key) || null;
  let cur = null; // entrée ouverte : { entry, url, mtime, saved, conflict, error }
  let timer = 0, saving = null, ed = null;
  const el = {};
  el.status = statusEl();
  el.nav = h('div', { class: 'pg-navs' });
  el.main = h('div', { class: 'pg-main' });

  const first = (o.want && find(o.want) ? o.want : (all()[0] || {}).key) || null;
  const scopeOf = e => (!e ? 'front' : e.kind === 'intro' ? 'front' : 'page:' + e.site + '/' + e.slug);
  const pv = PV.attach({ scope: () => scopeOf(cur ? cur.entry : find(first)), empty: () => !cur,
    draft: () => (!cur || !ed ? null : cur.entry.kind === 'intro' ? { intro: ed.value() } : { page: { text: ed.value() } }) });

  // ----- enregistrement -----
  const titleVal = () => (el.title ? el.title.value : '');
  const unsaved = () => !!(cur && ed && JSON.stringify([titleVal(), ed.value()]) !== cur.saved);
  function showStatus() {
    if (!cur) { setStatus(el.status, 'ok'); return; }
    if (cur.conflict) setStatus(el.status, 'conflict', 'Conflit : la page a été modifiée ailleurs');
    else if (saving) setStatus(el.status, 'saving');
    else if (cur.error) setStatus(el.status, 'blocked', 'Non enregistré : ' + cur.error);
    else setStatus(el.status, unsaved() ? 'dirty' : 'ok');
  }
  // force : écrase la version du disque (après conflit) ; leaving : départ de la page (arrière-plan, fermeture) : requête
  // keepalive, qui survit à la page si son corps tient. Vrai si tout est enregistré.
  async function save(force, leaving) {
    clearTimeout(timer);
    if (!cur || !unsaved()) return true;
    if (cur.conflict && !force) return false;
    if (saving) { await saving; return save(force, leaving); }
    const page = cur, snap = JSON.stringify([titleVal(), ed.value()]), e = page.entry;
    const title = titleVal().trim() || e.title;
    saving = (async () => {
      showStatus();
      try {
        if (force) page.mtime = (await api(page.url)).mtime;
        const body = JSON.stringify(e.kind === 'intro' ? { text: ed.value(), mtime: page.mtime } : { title, text: ed.value(), mtime: page.mtime });
        const r = await api(page.url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: Autosave.keepalive({ keepalive: leaving }, body), body });
        page.mtime = r.mtime; page.saved = snap; page.conflict = false; page.error = ''; siteMTimeFrom(r);
        if (e.kind === 'intro' && r.topo_mtime && topo) topo.topoMTime = r.topo_mtime;
        if (e.kind === 'page' && e.title !== title) { e.title = title; paintNav(); }
        el.banner.hidden = true;
      } catch (err) {
        if (err.status === 409) { page.conflict = true; showConflict(); } else { page.error = err.message; toast(err.message, 'err'); }
      } finally { saving = null; showStatus(); }
    })();
    await saving;
    return !unsaved();
  }
  const schedule = () => { showStatus(); clearTimeout(timer); timer = setTimeout(save, 1500); PV.notify(); };
  // quitter la page ouverte (autre page, autre écran) : jamais de texte perdu sans le demander
  async function leaveOK() {
    if (await save() || !unsaved()) return true;
    return !!await dialog({ title: 'Quitter sans enregistrer ?', confirm: 'Quitter et perdre mon texte', danger: true,
      body: [h('p', null, cur.conflict ? 'La page a été modifiée ailleurs : votre texte n\'est pas enregistré. Choisissez « Garder ma version » pour l\'enregistrer.'
        : 'Votre texte n\'a pas pu être enregistré (' + (cur.error || 'erreur') + ').')] });
  }
  function showConflict() {
    el.banner.replaceChildren(
      h('strong', null, 'Cette page a été modifiée ailleurs'), ' (autre onglet, autre éditeur). Votre texte est toujours ici. ',
      h('button', { class: 'btn sm primary', type: 'button', id: 'page-keep-mine', onclick: () => save(true) }, 'Garder ma version'), ' ',
      h('button', { class: 'btn sm', type: 'button', id: 'page-take-disk', onclick: async () => {
        const ok = await dialog({ title: 'Reprendre la version du disque ?', confirm: 'Reprendre et perdre mon texte', danger: true,
          body: [h('p', null, 'Votre texte non enregistré sera remplacé. Copiez-le d\'abord si vous voulez en garder une partie.')] });
        if (ok) await open(cur.entry.key, true);
      } }, 'Reprendre la version du disque'));
    el.banner.hidden = false;
  }

  // ----- liste des pages (par groupe : le topo, puis chaque site) -----
  const multi = groups.length > 1;
  function paintNav() {
    el.nav.replaceChildren(...groups.map(g => {
      const ol = h('ol', { class: 'pg-nav', 'aria-label': g.site ? 'Pages du site ' + g.name : 'Pages du topo' });
      ol.replaceChildren(...g.entries.map(e => h('li', { class: 'pg-item' + (e.kind === 'intro' ? ' pg-intro' : '') + (cur && cur.entry.key === e.key ? ' on' : ''), 'data-key': e.key },
        e.kind === 'page' && g.entries.length > 1 ? sortHandle('la page ' + e.title) : null,
        h('a', { href: o.urlOf(e.key), 'aria-current': cur && cur.entry.key === e.key ? 'page' : null, onclick: ev => { ev.preventDefault(); goPage(e.key); } }, e.title),
        e.kind === 'page' ? kebab('Actions de la page ' + e.title, [{ label: 'Supprimer…', danger: true, onclick: () => del(e) }]) : null)));
      if (g.site && !g.entries.length) ol.append(h('li', { class: 'note' }, 'Aucune page pour l\'instant.'));
      if (g.site && g.entries.length > 1) sortable(ol, {
        itemSel: '.pg-item', key: x => x.dataset.key, label: x => (find(x.dataset.key) || {}).title || '',
        onMove: async (from, to) => {
          const s = g.entries.map(x => x.slug); const [m] = s.splice(from, 1); s.splice(to, 0, m);
          siteMTimeFrom(await jsonPost(siteAPI(g.site) + '/pages/order', { slugs: s }));
          g.entries = s.map(x => g.entries.find(e => e.slug === x)); paintNav();
        },
      });
      return h('section', { class: 'pg-group' },
        multi || !g.site ? h('h3', null, g.site ? g.name : 'Topo') : null, ol,
        g.site ? h('button', { class: 'btn sm pg-add', 'data-site': g.site, onclick: () => add(g) }, '+ Nouvelle page') : null);
    }));
  }
  async function add(g) {
    const r = await dialog({ title: 'Nouvelle page' + (multi ? ' (' + g.name + ')' : ''), confirm: 'Créer', fields: [{ label: 'Titre', placeholder: 'ex. Histoire du site', maxlength: 120 }], valid: v => v[0].trim() !== '' });
    if (!r || !await leaveOK()) return;
    try {
      const c = await jsonPost(siteAPI(g.site) + '/pages', { title: r[0].trim() }); siteMTimeFrom(c);
      await loadAll(); await open(g.site + '/' + c.slug); el.title.focus(); el.title.select();
    } catch (e) { toast(e.message, 'err'); }
  }
  async function del(e) {
    const ok = await dialog({ title: 'Supprimer la page ?', confirm: 'Supprimer', danger: true, body: [
      h('p', null, 'La page « ', h('strong', null, e.title), ' » ne sera plus publiée (site web et PDF).'),
      h('p', { class: 'note' }, 'Son fichier (' + e.file + ') est mis dans la corbeille du site, d\'où il peut être récupéré.')] });
    if (!ok) return;
    try {
      siteMTimeFrom(await jsonPost(siteAPI(e.site) + '/page/' + enc(e.slug) + '/delete', {})); toast('Page supprimée');
      await loadAll();
      if (cur && cur.entry.key === e.key) { cur = null; await open((all()[0] || {}).key || null); } else paintNav();
    } catch (err) { toast(err.message, 'err'); }
  }

  // ----- page ouverte -----
  async function open(key, discard) {
    clearTimeout(timer);
    if (ed) ed.exitFS();
    const e = key ? find(key) : null;
    if (!e) {
      cur = null; ed = null; el.title = null; paintNav(); showStatus();
      el.main.replaceChildren(h('div', { class: 'pg-empty' }, h('h2', null, 'Pages'),
        h('p', null, 'Racontez l\'histoire du site, ses anecdotes, vos conseils… Chaque page est publiée sur le site web et dans les PDF, avant les secteurs du site.')));
      history.replaceState(null, '', o.urlOf(null)); return;
    }
    const url = e.kind === 'intro' ? '/api/topo/intro' : siteAPI(e.site) + '/page/' + enc(e.slug);
    let p;
    try { p = await api(url); } catch (err) { toast(err.message, 'err'); return; }
    const title0 = e.kind === 'intro' ? 'Introduction' : p.title;
    if (e.kind === 'intro') {
      el.title = null;
    } else {
      el.title = h('input', { type: 'text', class: 'pg-title-in', value: p.title, maxlength: 120, 'aria-label': 'Titre de la page', oninput: schedule });
    }
    cur = { entry: e, url, mtime: p.mtime, saved: JSON.stringify([e.kind === 'intro' ? '' : p.title, p.text]), conflict: false, error: '' };
    el.banner = h('div', { class: 'banner warn pageconflict', role: 'alert', hidden: true });
    const images = Object.assign({}, p.images || {});
    ed = docEditor(e.kind === 'intro'
      ? { value: p.text, label: 'Introduction', placeholder: 'Présentez votre topo : la région, l\'esprit, les conseils…', oninput: schedule }
      : { value: p.text, label: 'Texte de la page', images,
        placeholder: 'Racontez… Titres, listes, **gras**, *italique*, liens. Une image se place seule sur sa ligne.', oninput: schedule,
        insertImage: async () => {
          const r = await pickImage('page', '', e.site);
          if (!r || r === 'none') return null;
          const dir = (p.site_dir || '').replace(/\/$/, '');
          let rel = r.path;
          if (dir && rel.startsWith(dir + '/')) rel = rel.slice(dir.length + 1);
          else if (dir) { toast('Choisissez une image du dossier du site', 'err'); return null; }
          images[rel] = r.url;
          return rel;
        } });
    // téléphone : la liste des pages passe sous l'éditeur ; ce menu, en haut, change de page
    const pick = h('select', { class: 'pg-pick', 'aria-label': 'Page à modifier', onchange: ev => { const k = ev.target.value; ev.target.value = e.key; goPage(k); } },
      ...groups.map(g => h('optgroup', { label: g.site ? g.name : 'Topo' }, ...g.entries.map(x => h('option', { value: x.key, selected: x.key === e.key }, x.title)))));
    el.main.replaceChildren(pick, el.banner,
      e.kind === 'intro'
        ? h('div', { class: 'pg-title-lbl' }, h('h2', { class: 'pg-title-fixed' }, title0), h('p', { class: 'note' }, 'Au début du topo, sur la page web et dans le PDF (page de présentation).'))
        : h('label', { class: 'pg-title-lbl' }, h('span', { class: 'lbl' }, 'Titre'), el.title),
      ed.root,
      h('p', { class: 'note' }, (p.file ? 'Fichier : ' + p.file + ' · ' : e.kind === 'intro' ? 'Le fichier intro.md sera créé au premier enregistrement · ' : '') +
        'enregistré tout seul (Ctrl+S pour tout de suite) · P : aperçu PDF' + (e.kind === 'intro' ? ' des premières pages.' : ' de la page.')));
    paintNav(); showStatus();
    history.replaceState(null, '', o.urlOf(e.key));
    if (discard) toast('Version du disque reprise');
    PV.notify();
  }
  async function goPage(key) {
    if (cur && cur.entry.key === key) return;
    if (cur && !await leaveOK()) return;
    await open(key);
  }

  // ----- clavier, sortie -----
  document.addEventListener('keydown', ev => {
    if (!document.body.contains(el.nav) || $('.modal')) return;
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.key.toLowerCase() === 's') {
      ev.preventDefault(); save().then(ok => { if (ok) toast('Page enregistrée'); });
    }
  });
  const guard = href => { if (!unsaved()) return true; leaveOK().then(ok => { if (ok) { cur = null; location.href = href; } }); return false; };
  // départ : on envoie tout de suite, en keepalive (un téléphone peut tuer l'onglet passé en arrière-plan sans
  // beforeunload ; le délai de 1,5 s n'aurait pas couru)
  const leave = () => { if (document.body.contains(el.nav)) save(false, true); }; // rien en attente, ou en conflit : save() ne fait rien
  document.addEventListener('visibilitychange', () => { if (document.hidden) leave(); });
  window.addEventListener('pagehide', leave);
  window.addEventListener('beforeunload', ev => { if (document.body.contains(el.nav) && unsaved()) { save(false, true); ev.preventDefault(); } });

  app.replaceChildren(h('div', { class: 'shell' }, o.header({ pv, status: el.status, guard }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pgwrap' },
      h('nav', { class: 'pg-side', 'aria-label': 'Pages' }, h('h2', null, 'Pages'), el.nav,
        h('p', { class: 'note pgorder' }, 'Glissez ⠿ pour changer l\'ordre : c\'est celui du site web et du PDF.')),
      el.main))));
  paintNav();
  await open(first);
}

// Onglet « Pages » d'un site : ses pages (/edit/site/<site>/_pages[/<page>]).
PAGES['site-pages'] = async function sitePagesPage(slug, want) {
  const sc = WS.sites.find(x => x.slug === slug);
  const name = sc ? sc.name : slug;
  await pagesWorkspace({
    intro: false, sites: [{ slug, name }], want: want ? slug + '/' + want : '',
    urlOf: key => pagesURL(slug, key ? key.split('/')[1] : ''),
    header: ({ pv, status, guard }) => appHeader({ active: 'sites', guard, status, web: previewSitePath(slug), pv,
      crumbs: siteCrumbs(slug, name, 'Pages'), crumbExtra: previewWith(slug, guard), tabs: siteTabs(slug, 'pages'), tabsLabel: 'Sections du site' }),
  });
};

// Onglet « Pages » d'un topo : son introduction puis les pages de ses sites
// (/edit/topo/<topo>/_pages[/intro | /<site>/<page>]).
PAGES['topo-pages'] = async function topoPagesPage(key, want) {
  const sites = (topo.sites || []).filter(st => !st.implicit).map(st => ({ slug: st.slug, name: st.name }));
  await pagesWorkspace({
    intro: true, sites, want: want || 'intro',
    urlOf: k => topoURL(key, '_pages' + (k ? '/' + k.split('/').map(enc).join('/') : '')),
    header: ({ pv, status, guard }) => appHeader({ active: 'topos', guard, status, pv,
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: 'Pages' }], tabs: topoTabs(key, 'pages'), tabsLabel: 'Sections du topo' }),
  });
};
