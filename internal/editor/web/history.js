'use strict';
/* Historique Git de l'espace de travail (API /api/history/…, voir internal/editor/history_api.go) : bouton de
   l'en-tête avec le nombre de modifications non versionnées, fenêtre « Historique » (versions du secteur ouvert ou
   de tout l'espace, détail des changements d'un secteur, « Enregistrer une version », retour à une version).
   Une page de secteur renseigne HIST.path (fichier du secteur) et HIST.beforeRestore (enregistrer d'abord). */

const HIST = { path: '', beforeRestore: null, status: null, btn: null, timer: 0 };

const histDate = iso => { const d = new Date(iso); return isNaN(d.getTime()) ? '' : d.toLocaleString('fr-FR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }); };

async function histRefresh() {
  try { HIST.status = await api('/api/history/status'); } catch (e) { HIST.status = null; }
  histPaint();
}

// horloge : seule visible quand l'en-tête est étroit (téléphone)
const histIco = () => sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'stroke-linecap': 'round', 'aria-hidden': 'true', focusable: 'false' },
  sv('circle', { cx: 8, cy: 8, r: 5.8 }), sv('path', { d: 'M8 4.8V8l2.2 1.6' }));

function histPaint() {
  const b = HIST.btn;
  if (!b) return;
  const st = HIST.status, n = st && st.enabled ? st.changes.length : 0;
  b.replaceChildren(...[histIco(), h('span', { class: 'lb' }, 'Historique'), n ? h('span', { class: 'histbadge', title: n + ' fichier(s) modifié(s) depuis la dernière version' }, String(n)) : null].filter(Boolean));
  b.title = !st ? 'Historique' : !st.enabled ? 'Historique désactivé : ' + st.reason
    : n ? n + ' modification(s) pas encore versionnée(s) — une version est créée automatiquement après quelques minutes de calme'
      : 'Tout est versionné' + (st.last ? ' (dernière version : ' + histDate(st.last.time) + ')' : '');
}

// Bouton de l'en-tête (appHeader) : rafraîchi toutes les 20 s et au retour sur la page.
function histButton() {
  // service hébergé : pas d'historique Git (révisions en base) ; liens du compte et des membres à la place
  if (WS && WS.hosted) {
    return h('span', { class: 'hostlinks' },
      WS.hosted.members ? h('a', { class: 'btn', href: WS.hosted.members }, 'Membres') : null,
      WS.hosted.home ? h('a', { class: 'btn', href: WS.hosted.home }, 'Mes espaces') : null);
  }
  HIST.btn = h('button', { class: 'btn ib histbtn', type: 'button', 'aria-label': 'Historique', onclick: () => histDialog() }, histIco(), h('span', { class: 'lb' }, 'Historique'));
  histRefresh();
  clearInterval(HIST.timer);
  HIST.timer = setInterval(() => { if (!document.hidden) histRefresh(); }, 20000);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) histRefresh(); });
  return HIST.btn;
}

function histDiffList(d) {
  const ul = h('ul', { class: 'histdiff' });
  const li = (cls, label, text) => ul.append(h('li', { class: cls }, h('strong', null, label), ' ', text));
  for (const r of d.added || []) li('add', '+', r.num + ' – ' + r.name);
  for (const r of d.removed || []) li('del', '−', r.num + ' – ' + r.name);
  for (const r of d.renumbered || []) li('mod', '↦', r.from + ' → ' + r.to + ' – ' + r.name);
  for (const r of d.changed || []) li('mod', '~', r.num + ' – ' + r.name + ' : ' + r.what.join(', '));
  if ((d.fields || []).length) li('mod', '~', 'secteur : ' + d.fields.join(', '));
  if ((d.photos || []).length) li('mod', '~', 'photos : ' + d.photos.join(', '));
  if ((d.annotations || []).length) li('mod', '~', 'annotations : ' + d.annotations.join(', '));
  if (!ul.children.length) ul.append(h('li', { class: 'note' }, 'Aucun changement de contenu (mise en forme seulement).'));
  return ul;
}

async function histDialog() {
  await histRefresh();
  const st = HIST.status;
  const body = h('div', { class: 'histbody' });
  const close = () => { box.remove(); document.removeEventListener('keydown', onkey, true); };
  const onkey = ev => { if (ev.key === 'Escape' && !$('.modal.dlg:not(.hist)')) { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const box = h('div', { class: 'modal dlg hist', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Historique' }, h('h2', null, 'Historique'), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);

  if (!st || !st.enabled) {
    body.append(h('p', null, st ? (st.can_init ? 'L\'historique n\'est pas activé pour ce dossier.' : 'Historique indisponible : ' + st.reason + '.') : 'Historique indisponible.'));
    if (st && st.can_init) {
      body.append(h('p', { class: 'note' }, 'Chaque modification sera conservée : qui a changé quoi et quand, avec retour possible à une version précédente (dépôt Git créé dans le dossier).'),
        h('button', { class: 'btn primary', onclick: async () => {
          try { await api('/api/history/init', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }); close(); toast('Historique activé'); histRefresh(); } catch (e) { toast(e.message, 'err'); }
        } }, 'Activer l\'historique'));
    }
    return;
  }

  // enregistrer une version
  const msg = h('input', { type: 'text', maxlength: 500, placeholder: 'ex. Ajout des voies de La Cloche', 'aria-label': 'Message de la version' });
  const n = st.changes.length;
  body.append(h('div', { class: 'histsave' },
    h('p', null, n ? h('strong', null, n + ' fichier' + (n > 1 ? 's' : '') + ' modifié' + (n > 1 ? 's' : '') + ' depuis la dernière version.') : 'Tout est versionné.',
      ' ', h('span', { class: 'note' }, 'Une version est aussi créée automatiquement après quelques minutes sans modification.')),
    n ? h('div', { class: 'histsaverow' }, msg, h('button', { class: 'btn primary', onclick: async () => {
      if (HIST.beforeRestore) { try { await HIST.beforeRestore(); } catch (e) { /* enregistrement : signalé par la page */ } }
      try {
        const r = await api('/api/history/version', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ message: msg.value.trim() }) });
        toast(r.version ? 'Version enregistrée : ' + r.version.subject : 'Rien à versionner');
        close(); histRefresh();
      } catch (e) { toast(e.message, 'err'); }
    } }, 'Enregistrer une version')) : null));

  // journal : le secteur ouvert, ou tout l'espace
  const tabs = h('div', { class: 'seg histtabs', role: 'group', 'aria-label': 'Portée' });
  const list = h('ol', { class: 'histlist' });
  const show = async (path, label) => {
    for (const b of tabs.children) b.setAttribute('aria-pressed', String(b.dataset.label === label));
    list.replaceChildren(h('li', { class: 'note' }, 'Chargement…'));
    let r;
    try { r = await api('/api/history/log?limit=100&path=' + encodeURIComponent(path)); } catch (e) { list.replaceChildren(h('li', { class: 'note' }, e.message)); return; }
    if (!r.versions.length) { list.replaceChildren(h('li', { class: 'note' }, 'Aucune version pour l\'instant.')); return; }
    list.replaceChildren(...r.versions.map((v, i) => {
      const det = h('div', { class: 'histdet', hidden: true });
      return h('li', null,
        h('div', { class: 'histhead' }, h('span', { class: 'histwhen' }, histDate(v.time)), h('span', { class: 'histwho' }, v.author)),
        h('div', { class: 'histmsg' }, v.subject), v.summary ? h('div', { class: 'note' }, v.summary) : null,
        path ? h('div', { class: 'histacts' },
          h('button', { class: 'btn sm', onclick: async () => {
            if (!det.hidden) { det.hidden = true; return; }
            try { const d = await api('/api/history/diff?path=' + encodeURIComponent(path) + '&hash=' + v.hash); det.replaceChildren(histDiffList(d.diff)); det.hidden = false; } catch (e) { toast(e.message, 'err'); }
          } }, 'Détails'),
          i > 0 ? h('button', { class: 'btn sm', onclick: async () => {
            const ok = await dialog({ title: 'Revenir à cette version ?', confirm: 'Revenir', danger: true, body: [
              h('p', null, 'Le secteur reprend son contenu du ' + histDate(v.time) + ' (« ' + v.subject + ' »).'),
              h('p', { class: 'note' }, 'Rien n\'est perdu : l\'état actuel est d\'abord versionné, et ce retour devient lui-même une version (annulable de la même façon).')] });
            if (!ok) return;
            try {
              if (HIST.beforeRestore) await HIST.beforeRestore();
              await api('/api/history/restore', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ hash: v.hash, path }) });
              location.reload();
            } catch (e) { toast(e.message, 'err'); }
          } }, 'Revenir à cette version') : null) : null,
        det);
    }));
  };
  if (HIST.path) tabs.append(h('button', { class: 'btn sm', 'data-label': 'sec', onclick: () => show(HIST.path, 'sec') }, 'Ce secteur'));
  tabs.append(h('button', { class: 'btn sm', 'data-label': 'all', onclick: () => show('', 'all') }, 'Tout'));
  body.append(tabs, list);
  show(HIST.path || '', HIST.path ? 'sec' : 'all');
}
