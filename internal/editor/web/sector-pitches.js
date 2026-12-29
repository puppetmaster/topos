'use strict';
/* Éditeur de secteur : départ commun (line.from) et grande voie (l'« échelle » des longueurs).
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initPitches(), appelée par editorPage()
   dans l'ordre des fichiers. */

// ----- départ commun (line.from) -----
// Le tracé propre d'une voie (une variante, par exemple) commence sur une autre voie (line.from = { route, belay|point,
// rid }) : à son relais k (belay, dans l'ordre de son tracé effectif) ou à son point j (point, indice dans son tracé
// propre, relais ou non) ; son premier point coïncide avec cet endroit ; son chemin effectif est celui de la
// référence jusque-là, puis le tracé propre (même règle que model.EffectiveLine).
// `rid` (identifiant interne de la référence, jamais écrit) fait suivre un changement de numéro ; le serveur l'ignore.
const routeByNum = n => S.routes.find(r => String(r.num) === String(n)) || null;

// référence du départ (key 'from') ou de l'arrivée commune ('join') de r : { ref }, null si inutilisable
function refOf(r, key) {
  const f = r.line && r.line[key];
  if (!f) return null;
  const ref = f.rid != null ? route(f.rid) : routeByNum(f.route);
  return ref && ref !== r && ref.line && ref.line.photo === r.line.photo ? { ref } : null;
}
const fromRef = r => refOf(r, 'from');
const joinRef = r => refOf(r, 'join');

// tracé effectif { points, ends, off } (ends : relais triés, sommet en dernier ; off : indice du premier point propre) ;
// null si le départ commun est inutilisable. Une arrivée commune (line.join) inutilisable est ignorée ; utilisable, la
// suite de la référence après le point de jonction prolonge le tracé, avec ses relais.
function effLine(r, depth = 0) {
  const l = r.line;
  if (!l || l.points.length < 2 || depth > 8) return null;
  let out = { points: l.points, ends: belayEnds(l), off: 0 };
  if (l.from) {
    const fr = fromRef(r), re = fr && effLine(fr.ref, depth + 1), j = re && junctionIn(re, fr.ref, l.from);
    if (!j) return null;
    out = { points: re.points.slice(0, j.idx).concat(l.points), ends: re.ends.slice(0, j.k).concat(belayEnds(l).map(e => e + j.idx)), off: j.idx };
  }
  if (l.join) {
    const jr = joinRef(r), re = jr && effLine(jr.ref, depth + 1), j = re && junctionIn(re, jr.ref, l.join);
    if (j) {
      const last = out.points.length - 1;
      out = { points: out.points.concat(re.points.slice(j.idx + 1)), ends: out.ends.slice(0, -1).concat(re.ends.filter(e => e >= j.idx).map(e => e - j.idx + last)), off: out.off };
    }
  }
  return out;
}

// endroit de départ f (relais ou point) sur la référence ref de tracé effectif re : { idx (indice dans re), k (relais
// intermédiaires de re jusque-là inclus : longueurs communes) }, null s'il n'existe pas (model.junction)
function junctionIn(re, ref, f) {
  const inner = re.ends.slice(0, -1);
  if (f.point) {
    const own = ref.line.points.length;
    if (f.belay || !(f.point >= 1 && f.point <= own - 1)) return null;
    const idx = re.off + f.point;
    return { idx, k: inner.filter(e => e <= idx).length };
  }
  return f.belay >= 1 && f.belay <= inner.length ? { idx: inner[f.belay - 1], k: f.belay } : null;
}

// départ commun utilisable de r : { ref, idx, k } (voir junctionIn), sinon null
function fromAt(r) {
  const fr = r.line && r.line.from && fromRef(r), re = fr && effLine(r) && effLine(fr.ref);
  const j = re && junctionIn(re, fr.ref, r.line.from);
  return j ? { ref: fr.ref, idx: j.idx, k: j.k } : null;
}

// arrivée commune utilisable de r : { ref, idx (indice du point de jonction dans le tracé effectif de ref), pos }, sinon null
function joinAt(r) {
  const jr = r.line && r.line.join && r.line.points.length >= 2 && joinRef(r), re = jr && effLine(jr.ref);
  const j = re && junctionIn(re, jr.ref, r.line.join);
  return j ? { ref: jr.ref, idx: j.idx, pos: re.points[j.idx] } : null;
}

// nombre de longueurs que la voie partage avec sa référence (0 sans départ commun utilisable)
const fromOff = r => { const j = fromAt(r); return j ? j.k : 0; };

// endroit de départ, en mots : « relais 2 » ou « point 4 »
const fromWhere = f => (f.point ? tr('point {0}', f.point) : tr('relais {0}', f.belay));

// longueurs attendues : celles du tracé effectif (une par relais, sommet compris)
const nPitches = r => { const e = r.line && effLine(r); return e ? e.ends.length : r.line ? fromOff(r) + belayEnds(r.line).length : 0; };

function fromPoint(r) {
  const fr = fromRef(r), re = fr && effLine(fr.ref), j = re && junctionIn(re, fr.ref, r.line.from);
  return j ? re.points[j.idx] : null;
}

// départ d'un point (from.point) : l'indice suit le point de la référence sur lequel est posé le premier point propre
// (points ajoutés ou retirés avant lui sur la référence) ; point retiré : ramené dans le tracé
function followFromPoint(r) {
  const f = r.line.from, fr = f && f.point && fromRef(r);
  if (!fr || !fr.ref.line) return;
  const pts = fr.ref.line.points, q = r.line.points[0];
  const j = pts.findIndex((p, i) => i >= 1 && p[0] === q[0] && p[1] === q[1]);
  if (j >= 1) f.point = j;
  else if (pts.length >= 2 && f.point > pts.length - 1) f.point = pts.length - 1;
}

// arrivée en un point (join.point) : l'indice suit le point de la référence sur lequel est posé le dernier point propre
function followJoinPoint(r) {
  const f = r.line.join, jr = f && f.point && joinRef(r);
  if (!jr || !jr.ref.line) return;
  const pts = jr.ref.line.points, q = r.line.points[r.line.points.length - 1];
  const j = pts.findIndex((p, i) => i >= 1 && p[0] === q[0] && p[1] === q[1]);
  if (j >= 1) f.point = j;
  else if (pts.length >= 2 && f.point > pts.length - 1) f.point = pts.length - 1;
}

// suit les numéros et colle le premier point propre sur le relais de la référence, et le dernier sur le point de
// jonction d'une arrivée commune (le serveur fait de même à l'enregistrement)
// Photo par photo : un départ commun s'appuie sur le tracé de la référence sur la même photo.
function syncFrom() {
  for (const p of S.photos) withPhoto(p.id, () => {
    Renum.followFrom(S.routes); // numéros suivis, référence supprimée : détachée
    for (let pass = 0; pass < 3; pass++) {
      for (const r of S.routes) {
        if (!r.line || !r.line.from || !r.line.points.length) continue;
        followFromPoint(r);
        const pt = fromPoint(r), q = r.line.points[0];
        if (pt && (q[0] !== pt[0] || q[1] !== pt[1])) r.line.points[0] = [pt[0], pt[1]];
      }
      for (const r of S.routes) {
        if (!r.line || !r.line.join || r.line.points.length < 2) continue;
        followJoinPoint(r);
        const ja = joinAt(r), n = r.line.points.length - 1, q = r.line.points[n];
        if (ja && (q[0] !== ja.pos[0] || q[1] !== ja.pos[1])) r.line.points[n] = [ja.pos[0], ja.pos[1]];
      }
    }
  });
}

// la voie `o` dépend-elle de `r` (directement ou par une chaîne) ? Refusé pour éviter les cycles.
function dependsOn(o, r, depth = 0) {
  return depth < 9 && [fromRef(o), joinRef(o)].some(fr => fr && (fr.ref === r || dependsOn(fr.ref, r, depth + 1)));
}

// choisit (ou retire, val vide) le départ commun de la voie choisie
function chooseFrom(r, val) {
  pushHistory(); S.typing = false; startPick = null;
  if (!val) {
    if (r.line) r.line.from = null;
    renderForm(); renderSvg(); renderList(); updateStatus();
    return toast(tr('Départ commun retiré : le tracé part de son premier point'));
  }
  const [rid, k] = val.split('|'), ref = route(+rid);
  if (!ref) return;
  if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], nodes: [], top: '', label: null, grade_pos: null };
  const l = r.line;
  l.from = k[0] === 'p' ? { route: ref.num, point: +k.slice(1), rid: ref.id } : { route: ref.num, belay: +k, rid: ref.id };
  const p = fromPoint(r);
  if (!p) { l.from = null; return toast(tr('Cet endroit n\'existe pas sur la voie ') + ref.num, 'warn'); }
  let dropped = 0;
  if (!l.points.length) l.points.push([p[0], p[1]]);
  else {
    // le point propre le plus proche du relais, s'il en est tout près, marque la fin de la partie commune : ce qui précède est retiré
    let j = -1, best = 0.04 * S.W;
    l.points.forEach((q, i) => { const d = Math.hypot((q[0] - p[0]) * S.W, (q[1] - p[1]) * S.H); if (d < best) { best = d; j = i; } });
    if (j > 0) {
      dropped = j;
      l.points.splice(0, j);
      l.belays = (l.belays || []).filter(b => b.at > j).map(b => ({ ...b, at: b.at - j }));
      if (l.starts) l.starts = l.starts.filter(s => s.at > j).map(s => ({ ...s, at: s.at - j })); // jonction dans la partie retirée : départ retiré
      l.nodes = (l.nodes || []).filter(n => n.at >= j).map(n => (n.at === j ? { ...n, at: 0, type: 'corner', in: null } : { ...n, at: n.at - j })); // le nouveau premier point n'a plus de poignée d'entrée
      S.selPt = null; S.selPts = [];
    }
    l.points[0] = [p[0], p[1]];
  }
  renderForm(); renderSvg(); renderList(); updateStatus();
  toast(tr('Départ commun : {0} de la voie {1}', fromWhere(l.from), ref.num) + (dropped ? trn(dropped, ' ({0} point de la partie commune retiré)', ' ({0} points de la partie commune retirés)', dropped) : ''));
}

// chemin dessiné de la voie `r` du pied jusqu'au point e de son tracé effectif : segments des références (récursif),
// null si inconnu
function commonSegs(r, e, depth = 0) {
  if (depth > 8 || !r.line) return null;
  let pre = [];
  if (r.line.from) {
    const j = fromAt(r);
    if (!j) return null;
    if (e <= j.idx) return commonSegs(j.ref, e, depth + 1);
    pre = commonSegs(j.ref, j.idx, depth + 1);
    if (!pre) return null;
    e -= j.idx;
  }
  const own = freshSegs(r);
  if (!own || !own.every(q => q.to !== undefined)) return null;
  return pre.concat(own.filter(q => q.to <= e));
}

// chemin dessiné de la voie `r` à partir du point e de son tracé effectif jusqu'à son sommet (suite comprise si elle
// rejoint elle-même une autre voie) ; null si inconnu ou si e tombe dans sa partie commune de départ
function tailSegs(r, e, depth = 0) {
  if (depth > 8 || !r.line) return null;
  if (r.line.from) {
    const j = fromAt(r);
    if (!j) return null;
    e -= j.idx;
  }
  const own = e >= 0 && freshSegs(r);
  if (!own || !own.every(q => q.to !== undefined)) return null;
  const ja = joinAt(r), more = ja && tailSegs(ja.ref, ja.idx, depth + 1);
  return own.filter(q => q.to > e).concat(more || []);
}

// point j (≥ 1) de la voie ref glissé (aimant) sur le premier point d'autres voies sans départ commun : elles partent de
// ce point (l'inverse d'autoFrom : on amène la voie d'origine sur le pied de la variante)
function adoptFrom(ref, j, key) {
  if (j < 1 || !ref.line) return;
  const got = [];
  for (const o of S.routes) {
    if (o === ref || !o.line || o.line.from || o.line.photo !== ref.line.photo || !o.line.points.length || ptKey(o.line.points[0]) !== key || dependsOn(ref, o)) continue;
    o.line.from = { route: ref.num, point: j, rid: ref.id };
    if (fromPoint(o)) got.push(o.num); else o.line.from = null;
  }
  if (got.length) toast(tr('Départ commun : {0} du point {1} de la voie {2} (Ctrl+Z pour annuler).', got.length > 1 ? tr('les voies ') + got.join(', ') + ' partent' : tr('la voie ') + got[0] + ' part', j, ref.num));
}

// premier point d'un tracé (posé sur un tracé neuf, ou glissé) accroché par l'aimant à un point d'une autre voie, hors
// de son pied : la voie en part (départ commun depuis ce point, une variante le plus souvent). Une voie de même base
// (23 → 23b) est préférée.
function autoFrom(r, key) {
  const l = r.line;
  if (!l || l.from || !l.points.length) return;
  const base = (Renum.parse(r.num) || {}).base;
  const cands = (otherPoints(r.id).get(key) || []).filter(o => o.j >= 1 && o.r.line.points.length >= 2 && !dependsOn(o.r, r));
  if (!cands.length) return;
  const o = cands.find(c => (Renum.parse(c.r.num) || {}).base === base) || cands[0];
  l.from = { route: o.r.num, point: o.j, rid: o.r.id };
  if (!fromPoint(r)) { l.from = null; return; }
  toast(tr('Départ commun : la voie {0} part du point {1} de la voie {2} (carte « Départ » de la fiche pour le changer).', r.num, o.j, o.r.num));
}

// dernier point d'un tracé (posé, glissé ou fin d'un trait) accroché à un point d'une autre voie, hors de son pied : la
// voie la rejoint (arrivée commune : un départ variant qui finit sur la voie). Une voie de même base (23b → 23) est
// préférée. Renvoie vrai si l'arrivée est posée.
function autoJoin(r, key) {
  const l = r.line;
  if (!l || l.points.length < 2) return false;
  const base = (Renum.parse(r.num) || {}).base;
  const cands = (otherPoints(r.id).get(key) || []).filter(o => o.j >= 1 && o.r.line.points.length >= 2 && !dependsOn(o.r, r));
  if (!cands.length) return false;
  const o = cands.find(c => (Renum.parse(c.r.num) || {}).base === base) || cands[0];
  const old = l.join;
  l.join = { route: o.r.num, point: o.j, rid: o.r.id };
  if (!joinAt(r)) { l.join = old; return false; }
  toast(tr('Arrivée commune : la voie {0} rejoint la voie {1} au point {2}, sans relais à cet endroit (menu ⋯ du tracé pour la retirer).', r.num, o.r.num, o.j));
  return true;
}

// retire l'arrivée commune de la voie choisie : son dernier point redevient son sommet, avec un relais
function clearJoin() {
  const r = selRoute(), l = r && r.line;
  if (!l || !l.join) return;
  pushHistory(); l.join = null;
  renderForm(); renderSvg(); renderList(); updateStatus();
  toast(tr('Arrivée commune retirée : le tracé finit sur son propre relais (Ctrl+Z pour annuler).'));
}

// ----- grande voie : l'« échelle » des longueurs -----
// La longueur i s'étend du relais i-1 (ou du pied) au relais i (le dernier relais est le sommet) : le lien avec le tracé
// est implicite, par l'ordre (relais triés par position le long du tracé). Même règle que model.Line.PitchEnds.
function belayEnds(l) {
  if (!l || l.points.length < 2) return [];
  const last = l.points.length - 1, seen = new Set(), ends = [];
  for (const b of l.belays || []) if (b.at > 0 && b.at < last && !seen.has(b.at)) { seen.add(b.at); ends.push(b.at); }
  return ends.sort((a, b) => a - b).concat(last);
}

const pitchFilled = pi => !!(pi.length || pi.bolts || (pi.name || '').trim() || (pi.description || '').trim());

const newPitch = (grade, c) => ({ pid: uid++, grade, length: 0, bolts: 0, name: '', description: '', band: c && c.band, color: c && c.color, text: c && c.text });

function ensureGrade(pi) {
  if (!pi.grade) return;
  fetchGrade(pi.grade).then(info => {
    Object.assign(pi, { band: info.band, color: info.color, text: info.text });
    const b = el.form.querySelector('.bwcard[data-pid="' + pi.pid + '"] .gradebadge'); if (b) b.style.background = badgeBg(info.color, pi.grade);
    renderSvg(); syncCalc();
  }).catch(() => { /* ignoré */ });
}

// valeurs calculées : cotation maximale des longueurs, somme des mètres (jamais écrites sans « Utiliser »)
function calcOf(r) {
  const list = r.pitches || [];
  let best = null;
  for (const pi of list) {
    const c = grades.get(pi.grade);
    if (c && c.rank !== undefined && c.rank >= 0 && (!best || c.rank > best.rank)) best = { grade: pi.grade, rank: c.rank };
  }
  return { grade: best ? best.grade : '', length: list.reduce((a, p) => a + (p.length || 0), 0), unknown: list.filter(pi => pi.grade && (grades.get(pi.grade) || {}).rank === undefined) };
}

// cotation effective : celle de la voie, à défaut le maximum des longueurs (jamais écrite sans « Utiliser »)
function effGrade(r) { return r.grade || (r.pitches && r.pitches.length ? calcOf(r).grade : ''); }

// la couleur d'une grande voie sans cotation propre suit ses longueurs : rafraîchit liste et photo si elle change
function syncEffColor(r) {
  if (r.grade) return;
  const old = r.color;
  applyGrade(r);
  if (r.color !== old) { renderList(); renderSvg(); }
}

function syncCalc() {
  const box = el.calc, r = selRoute();
  if (!box || !box.isConnected || !r) return;
  const list = r.pitches || [];
  const cc = calcOf(r);
  syncEffColor(r);
  if (cc.unknown.length) { // rangs pas encore connus : on les demande, puis on recalcule
    Promise.all(cc.unknown.map(pi => fetchGrade(pi.grade).catch(() => null))).then(() => { if (selRoute() === r && !calcOf(r).unknown.some(pi => grades.get(pi.grade) === undefined)) syncCalc(); });
  }
  // cotation laissée vide : la case montre en gris celle qui sera affichée (la plus dure des longueurs)
  const own = $('#f-grade');
  if (own) own.placeholder = list.length >= 2 && cc.grade ? cc.grade : '';
  const parts = [];
  if (list.length >= 2 && cc.grade && cc.grade !== r.grade) parts.push(h('span', { class: 'calcitem' }, tr('{0} (max des longueurs)', cc.grade),
    h('button', { class: 'btn sm', id: 'f-use-grade', type: 'button', onclick: () => useCalc(r, 'grade') }, tr('Utiliser'))));
  if (list.length >= 2 && cc.length > 0 && cc.length !== (r.length || 0)) parts.push(h('span', { class: 'calcitem' }, `Σ ${cc.length} m`,
    h('button', { class: 'btn sm', id: 'f-use-length', type: 'button', onclick: () => useCalc(r, 'length') }, tr('Utiliser'))));
  box.replaceChildren(...parts);
  box.hidden = !parts.length;
}

function useCalc(r, what) {
  const cc = calcOf(r);
  pushHistory(); S.typing = false;
  if (what === 'grade' && cc.grade) {
    r.grade = cc.grade; applyGrade(r);
    const g = $('#f-grade'); if (g) g.value = r.grade;
    fetchGrade(r.grade).then(() => { applyGrade(r); renderList(); renderSvg(); renderForm(); }).catch(() => { /* ignoré */ });
  }
  if (what === 'length') { r.length = cc.length; const f = $('#f-length'); if (f) f.value = r.length; }
  renderList(); renderSvg(); updateStatus(); syncCalc();
}

// résumé de la carte « Grande voie » (à droite de son titre) : nombre de longueurs, total, ⚠ si les relais ne collent pas
function bigwallSummary(r) {
  const list = r.pitches || [], n = nPitches(r), P = list.length;
  if (!P) return tr('une longueur');
  const total = list.reduce((a, p) => a + (p.length || 0), 0);
  return trn(P, '{0} longueur', '{0} longueurs', P) + (total && P > 1 ? ` · Σ ${total} m` : '') + (r.line && n !== P ? ' ⚠' : '');
}

function pitchBanner(r) {
  const list = r.pitches || [], l = r.line, n = nPitches(r);
  if (!l || n === 0 || list.length === n || (!list.length && n < 2)) return null;
  const few = list.length < n, d = Math.abs(n - list.length);
  return h('div', { class: 'bwbanner', role: 'status', id: 'f-bw-banner' },
    h('p', null, trn(list.length, '{0} longueur pour {1} relais sur le tracé (sommet compris) : il faut une longueur par relais.', '{0} longueurs pour {1} relais sur le tracé (sommet compris) : il faut une longueur par relais.', list.length, n)),
    h('button', { class: 'btn sm', id: 'f-bw-fix', type: 'button', onclick: () => few ? addMissingPitches(r) : removeExtraPitches(r) },
      few ? tr('Ajouter les longueurs manquantes') : tr('Retirer les longueurs en trop')),
    h('span', { class: 'note' }, few ? trn(d, 'Ajoute {0} longueur en haut, ou placez les relais avec l\'outil Relais.', 'Ajoute {0} longueurs en haut, ou placez les relais avec l\'outil Relais.', d) : trn(d, 'Retire {0} longueur en haut, ou ajoutez des relais au tracé.', 'Retire {0} longueurs en haut, ou ajoutez des relais au tracé.', d)));
}

// ----- carte « Départ » : au pied, ou depuis une autre voie (départ commun, variante) -----
// Pour toute voie (simple ou grande voie). « Part d'une autre voie » : choisir la voie, puis l'endroit (un relais, ou un
// point de son tracé). Une voie déjà tracée reçoit d'office l'endroit où son tracé quitte l'autre voie (le plus haut
// point de l'autre voie sur lequel elle passe) ; chooseFrom retire alors la partie tracée en double.
const startOpen = new Map(); // carte ouverte ou repliée, par voie (à défaut : ouverte avec un départ commun)
let startPick = null; // voie dont on a demandé « Part d'une autre voie » sans encore choisir l'autre voie

// voies dont `r` peut partir : tracées (2 points au moins) sur la photo, sans cycle
function fromRoutes(r) {
  return S.routes.filter(o => o !== r && o.line && o.line.photo === S.photoId && o.line.points.length >= 2 && !dependsOn(o, r) && effLine(o));
}

// endroits de départ sur la voie o : ses relais propres (hors ceux qu'elle partage déjà), puis les points de son tracé
function fromSpots(o) {
  const e = effLine(o), out = [];
  if (!e) return out;
  for (let k = fromOff(o) + 1; k <= e.ends.length - 1; k++) out.push({ value: o.id + '|' + k, label: tr('relais {0}', k) });
  const n = o.line.points.length;
  for (let j = 1; j < n; j++) out.push({ value: o.id + '|p' + j, label: j === n - 1 ? `point ${j} (sommet)` : 'point ' + j });
  return out;
}

// endroit proposé pour faire partir r de o : le plus haut point de o sur lequel passe le tracé de r (la voie s'en
// sépare là) ; à défaut, le point de o le plus proche du premier point de r ; sans tracé, le premier relais de o
function suggestSpot(r, o) {
  const pts = o.line.points, mine = r.line ? r.line.points : [], near = 0.04 * S.W;
  const d = (p, q) => Math.hypot((p[0] - q[0]) * S.W, (p[1] - q[1]) * S.H);
  if (!mine.length) { const sp = fromSpots(o); return sp.length ? sp[0].value : null; }
  let top = 0;
  for (let j = 1; j < pts.length; j++) if (mine.some(q => d(q, pts[j]) < near)) top = j;
  if (!top) {
    let best = Infinity;
    for (let j = 1; j < pts.length; j++) { const x = d(mine[0], pts[j]); if (x < best) { best = x; top = j; } }
  }
  if (top >= pts.length - 1 && pts.length > 2 && mine.length > 1) top = pts.length - 2; // jamais tout le tracé de o
  return top ? o.id + '|p' + top : null;
}

function startSummary(r) {
  const f = r.line && r.line.from, fr = f && fromRef(r);
  if (!f) return tr('au pied');
  return fr ? tr('depuis la voie {0} · {1}', fr.ref.num, fromWhere(f)) : 'raccord perdu ⚠';
}

function startCard(r) {
  const f = r.line && r.line.from, fr = f && fromRef(r), ok = !!(fr && effLine(r)), routes = fromRoutes(r);
  if (!f && !routes.length) return null; // aucune autre voie tracée sur cette photo
  const other = !!f || startPick === r.id;
  const seg = h('div', { class: 'seg', id: 'f-start', role: 'group', 'aria-label': tr('Départ de la voie') },
    h('button', { type: 'button', class: 'btn sm', 'aria-pressed': String(!other), id: 'f-start-foot', onclick: () => {
      startPick = null; if (f) chooseFrom(r, ''); else renderForm();
    } }, tr('Au pied')),
    h('button', { type: 'button', class: 'btn sm', 'aria-pressed': String(other), id: 'f-start-other',
      title: tr('Départ commun depuis un relais, ou variante qui quitte une voie en cours de route'), onclick: () => {
        if (other) return;
        startPick = r.id; startOpen.set(r.id, true);
        if (routes.length === 1) { const v = suggestSpot(r, routes[0]); if (v) return chooseFrom(r, v); }
        renderForm(); const s = $('#f-from-route'); if (s) s.focus();
      } }, tr('Part d\'une autre voie')));
  const body = [seg];
  if (other) {
    const refId = fr ? fr.ref.id : f && f.rid != null ? f.rid : '';
    const list = routes.slice();
    if (fr && !list.includes(fr.ref)) list.unshift(fr.ref);
    const rsel = h('select', { id: 'f-from-route', 'aria-label': tr('Voie de départ'), onchange: ev => {
      const o = route(+ev.target.value), v = o && suggestSpot(r, o);
      if (v) chooseFrom(r, v);
    } }, refId === '' ? h('option', { value: '' }, tr('Choisir une voie…')) : null,
      list.map(o => h('option', { value: o.id }, `${o.num} · ${o.name || tr('sans nom')}`)));
    rsel.value = String(refId);
    body.push(h('label', null, tr('Voie'), rsel));
    if (fr) {
      const spots = fromSpots(fr.ref), cur = fr.ref.id + '|' + (f.point ? 'p' + f.point : f.belay);
      if (!spots.some(o => o.value === cur)) spots.unshift({ value: cur, label: fromWhere(f) });
      const wsel = h('select', { id: 'f-from', 'aria-label': tr('Endroit du départ'), onchange: ev => chooseFrom(r, ev.target.value) },
        spots.map(o => h('option', { value: o.value }, o.label)));
      wsel.value = cur;
      body.push(h('label', null, tr('Depuis'), wsel));
    }
    body.push(f && !ok ? h('p', { class: 'note warn', id: 'f-from-bad' }, tr('La voie de départ ou son point de départ n\'existe plus : le tracé n\'est pas raccordé.'))
      : f ? h('p', { class: 'note', id: 'f-from-note' }, tr('Partie commune dessinée par la voie {0} (pointillé sur la photo). Une grande voie : décrivez-la aussi dans les longueurs.', fr.ref.num))
        : h('p', { class: 'note' }, tr('Choisissez la voie : croquis propose l\'endroit où le tracé s\'en sépare et retire la partie tracée en double.')));
  }
  const open = startOpen.has(r.id) ? startOpen.get(r.id) : other;
  return h('details', { class: 'card' + (f && !ok ? ' bad' : ''), id: 'f-startcard', open: open || null, ontoggle: ev => { startOpen.set(r.id, ev.target.open); } },
    h('summary', null, h('span', { class: 'cardtitle' }, tr('Départ')), h('span', { class: 'cardsum', id: 'f-start-sum' }, startSummary(r))),
    h('div', { class: 'cardbody frombox' }, body));
}

function bigwall(r) {
  const list = r.pitches || (r.pitches = []), l = r.line, P = list.length;
  const ends = belayEnds(l), last = l && l.points.length - 1, off = fromOff(r), fr = off ? fromRef(r) : null;
  const open = S.bw.has(r.id) ? S.bw.get(r.id) : P >= 2;
  const ladder = h('div', { class: 'ladder', id: 'f-ladder' });
  const relayRow = k => { // relais qui termine la longueur k (du bas vers le haut)
    if (k < off) return h('div', { class: 'bwrelay common' }, h('span', { class: 'bwrl' }, tr('Relais ') + (k + 1)), h('span', { class: 'note' }, tr('commun avec la voie ') + fr.ref.num));
    if (!l || l.points.length < 2) return h('div', { class: 'bwrelay none' }, h('span', { class: 'note' }, k === P - 1 ? tr('Sommet') : tr('Relais')));
    if (k - off >= ends.length) {
      return h('div', { class: 'bwrelay missing' }, h('span', { class: 'note' }, tr('Relais à placer sur le tracé')),
        h('button', { class: 'btn sm', type: 'button', onclick: () => { setMode('belay'); toast(tr('Outil Relais : cliquez sur le tracé pour poser le relais')); } }, tr('Outil Relais')));
    }
    const at = ends[k - off], top = at === last;
    const cur = (belayAt(l, at) || '');
    const icon = sv('svg', { class: 'belayicon', width: 22, height: 22, viewBox: '0 0 22 22', 'aria-hidden': 'true' }, belaySymbol(cur || S.belayDefault, 1, 1, 20));
    const sel = h('select', { class: 'f-bw-relay', 'aria-label': top ? tr('Type du relais du sommet') : tr('Type du relais ') + (k + 1),
      onchange: ev => { field(() => setBelayType(l, at, ev.target.value)); icon.replaceChildren(belaySymbol(ev.target.value || S.belayDefault, 1, 1, 20)); } },
      h('option', { value: '' }, tr('Par défaut (') + belayLabel(S.belayDefault) + ')'), S.belayTypes.map(b => h('option', { value: b.id, selected: b.id === cur }, b.label)));
    sel.value = cur;
    return h('div', { class: 'bwrelay' + (top ? ' summit' : '') }, icon, h('span', { class: 'bwrl' }, top ? tr('Sommet') : tr('Relais ') + (k + 1)), sel);
  };
  const card = (pi, i) => {
    const badge = h('span', { class: 'gradebadge', style: { background: badgeBg(pi.color, pi.grade) } });
    const mark = bad => { gin.classList.toggle('bad', !!bad); gin.title = bad ? tr('Cotation illisible pour ce système de cotation') : ''; };
    const gin = h('input', { type: 'text', class: 'f-pitch-grade', value: pi.grade, maxlength: 20, 'aria-label': tr('Cotation de la longueur {0}', i + 1),
      oninput: async ev => {
        field(() => { pi.grade = ev.target.value.trim(); const c = grades.get(pi.grade); if (c) Object.assign(pi, { band: c.band, color: c.color, text: c.text }); badge.style.background = badgeBg(pi.color, pi.grade); });
        syncCalc();
        const asked = pi.grade;
        mark(!asked);
        if (!asked) return;
        try {
          const info = await fetchGrade(asked);
          if (pi.grade !== asked) return; // saisie plus récente
          Object.assign(pi, { band: info.band, color: info.color, text: info.text });
          badge.style.background = badgeBg(info.color, pi.grade); mark(info.valid === false); syncCalc();
        } catch (e) { /* ignoré */ }
      } });
    mark(!pi.grade);
    // champ numérique suivi de son unité (« m », « dég. ») : lisible même rempli
    const num = (cls, label, ph, prop, max) => h('label', { class: 'bwnum', title: label },
      h('input', { type: 'number', class: cls, min: 0, max, step: 1, value: pi[prop] || '', 'aria-label': tr('{0} de la longueur {1}', label, i + 1),
        oninput: ev => { field(() => { pi[prop] = Math.max(0, parseInt(ev.target.value, 10) || 0); }); syncCalc(); } }),
      h('span', { class: 'unit', 'aria-hidden': 'true' }, ph));
    const desc = h('input', { type: 'text', class: 'f-pitch-desc', value: pi.description || '', maxlength: 200, placeholder: tr('Description courte (Markdown)'), 'aria-label': tr('Description de la longueur {0}', i + 1),
      oninput: ev => field(() => { pi.description = ev.target.value; }) });
    const pname = h('input', { type: 'text', class: 'f-pitch-name', value: pi.name || '', maxlength: 60, placeholder: tr('Ex. : Le pilier'), 'aria-label': tr('Nom de la longueur {0}', i + 1),
      oninput: ev => field(() => { pi.name = ev.target.value; }) });
    return h('div', { class: 'bwcard' + (i < off ? ' common' : '') + (S.pitchSel === pi.pid ? ' sel' : ''), 'data-pid': pi.pid, 'data-n': i + 1, 'data-pitch': i, tabindex: -1,
      onfocusin: () => { if (S.pitchSel !== pi.pid) selectPitch(pi.pid); }, onclick: () => { if (S.pitchSel !== pi.pid) selectPitch(pi.pid); } },
      h('div', { class: 'bwline' },
        P > 1 ? sortHandle(tr('la longueur ') + (i + 1)) : h('span'), // une seule longueur : la colonne reste, vide
        h('span', { class: 'pitchn' }, 'L' + (i + 1)),
        h('span', { class: 'pitchg' }, badge, gin),
        num('f-pitch-len', tr('Mètres'), 'm', 'length', 5000),
        num('f-pitch-bolts', tr('Dégaines'), tr('dég.'), 'bolts', 200),
        h('button', { class: 'btn sm icon danger', type: 'button', title: tr('Retirer cette longueur'), 'aria-label': tr('Retirer la longueur ') + (i + 1), onclick: ev => { ev.stopPropagation(); removePitch(r, i); } }, '×')),
      i < off ? h('div', { class: 'bwcommon', title: tr('Cette longueur est dessinée par la voie {0} ; sa cotation reste modifiable ici.', fr.ref.num) }, tr('commune avec la voie ') + fr.ref.num) : null,
      h('div', { class: 'bwtext' }, pname, desc));
  };
  for (let i = P - 1; i >= 0; i--) { ladder.append(relayRow(i), card(list[i], i)); }
  if (P) ladder.append(h('div', { class: 'bwfoot note' }, tr('Pied de la voie')));
  if (P > 1) {
    sortable(ladder, { itemSel: '.bwcard', key: e => e.dataset.pid, label: e => tr('Longueur ') + e.dataset.n, undo: false, enabled: () => true,
      onMove: (from, to) => movePitchTo(r, P - 1 - from, P - 1 - to) });
  }
  const add = h('button', { class: 'btn sm', id: 'f-pitch-add', type: 'button', onclick: () => addPitch(r) }, P ? tr('+ Longueur') : tr('+ Décrire les longueurs'));
  return h('details', { class: 'card bigwall', id: 'f-bigwall', open: open || null, ontoggle: ev => { S.bw.set(r.id, ev.target.open); } },
    h('summary', null, h('span', { class: 'cardtitle' }, tr('Grande voie')), h('span', { class: 'cardsum' }, bigwallSummary(r))),
    h('div', { class: 'cardbody' },
      pitchBanner(r),
      P ? ladder : null,
      h('div', { class: 'bwactions' }, add, P ? null : h('span', { class: 'note' }, tr('une par relais, du pied au sommet')))));
}

function selectPitch(pid, o) {
  S.pitchSel = pid;
  for (const c of el.form.querySelectorAll('.bwcard')) c.classList.toggle('sel', +c.dataset.pid === pid);
  renderSvg();
  if (o && o.scroll) {
    const r = selRoute(), det = $('#f-bigwall');
    if (det && !det.open) { det.open = true; S.bw.set(r.id, true); }
    const c = el.form.querySelector('.bwcard[data-pid="' + pid + '"]');
    if (c) c.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }
}

// clic sur un morceau du tracé de la voie choisie : sélectionne la longueur correspondante
function pickPitchAt(d) {
  const r = selRoute();
  if (!r || !r.line || (r.pitches || []).length < 2) return;
  const [x, y] = toNorm(d.ev);
  segsOf(r).then(segs => {
    if (!segs || selRoute() !== r) return;
    const hit = nearestOnCurve(segs, x * S.W, y * S.H);
    if (!hit || hit.dist * S.view.s > 24) return;
    const to = segs[hit.k].to, i = belayEnds(r.line).findIndex(e => to <= e) + fromOff(r);
    if (i >= fromOff(r) && i < r.pitches.length) selectPitch(r.pitches[i].pid, { scroll: true });
  });
}

// chemin du morceau sélectionné (et centres des étiquettes « L1 »… de la voie choisie)
function pitchGeom(r) {
  const l = r.line, list = r.pitches || [];
  if (!l || l.points.length < 2 || list.length < 2) return null;
  const ends = belayEnds(l), segs = freshSegs(r), off = fromOff(r);
  const fr = off ? fromRef(r) : null, refPg = fr ? pitchGeom(fr.ref) : null;
  const out = list.map((pi, i) => {
    if (i < off) { // longueur commune : géométrie de la référence (pour le surlignage), jamais redessinée
      const x = refPg && refPg[i];
      return x ? { pid: pi.pid, n: i + 1, d: x.d, mid: x.mid, color: pi.color, common: true } : null;
    }
    if (i - off >= ends.length) return null;
    const a = i - off ? ends[i - off - 1] : 0, b = ends[i - off];
    const sub = segs && segs.every(q => q.to !== undefined) ? segs.filter(q => q.from >= a && q.to <= b) : null;
    let d, mid;
    if (sub && sub.length) {
      d = sub.map((q, j) => (j ? '' : `M${q.p0[0] * S.W} ${q.p0[1] * S.H} `) + `C${q.c1[0] * S.W} ${q.c1[1] * S.H} ${q.c2[0] * S.W} ${q.c2[1] * S.H} ${q.p1[0] * S.W} ${q.p1[1] * S.H}`).join(' ');
      const q = sub[sub.length >> 1], t = sub.length % 2 ? 0.5 : 0, u = 1 - t, A = u * u * u, B = 3 * u * u * t, C = 3 * u * t * t, D = t * t * t;
      mid = [(A * q.p0[0] + B * q.c1[0] + C * q.c2[0] + D * q.p1[0]) * S.W, (A * q.p0[1] + B * q.c1[1] + C * q.c2[1] + D * q.p1[1]) * S.H];
    } else {
      const pts = l.points.slice(a, b + 1);
      d = 'M' + pts.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L');
      const m = pts[pts.length >> 1]; mid = [m[0] * S.W, m[1] * S.H];
    }
    return { pid: pi.pid, n: i + 1, d, mid, color: pi.color };
  });
  return out;
}

function addPitch(r) {
  pushHistory();
  const list = r.pitches || (r.pitches = []);
  const g = (list.length ? list[list.length - 1].grade : r.grade) || '?';
  const pi = newPitch(g, grades.get(g));
  list.push(pi);
  S.pitchSel = pi.pid; S.bw.set(r.id, true);
  renderForm(); renderSvg(); updateStatus(); ensureGrade(pi);
  const c = el.form.querySelector('.bwcard[data-pid="' + pi.pid + '"] .f-pitch-grade'); if (c) { c.focus(); c.select(); }
  const l = r.line, n = nPitches(r);
  if (l && l.points.length >= 2 && list.length > n) {
    toast(tr('Longueur L{0} ajoutée : placez son relais sur le tracé (outil Relais).', list.length), '', { label: tr('Ajouter le relais'), onclick: () => {
      const v = liveRoute(r);
      if (!v) return;
      if (S.sel !== v.id) selectRoute(v.id);
      addBelayForPitch(v);
    } });
  }
}

// pose un relais au milieu du dernier morceau du tracé (celui de la longueur du haut)
async function addBelayForPitch(r) {
  const l = r.line; if (!l || l.points.length < 2) return;
  const segs = await segsOf(r);
  if (!segs || selRoute() !== r || r.line !== l) return;
  const ends = belayEnds(l), a = ends.length > 1 ? ends[ends.length - 2] : 0;
  const k = segs.findIndex(q => q.from >= a && q.to <= l.points.length - 1);
  if (k < 0) return;
  const sub = segs.map((q, i) => [q, i]).filter(([q]) => q.from >= a);
  const [, kk] = sub[sub.length >> 1];
  pushHistory();
  insertOnCurve(r, segs, { k: kk, t: 0.5, dist: 0 });
  const at = S.selPt;
  if (at != null && at > 0 && at < l.points.length - 1) l.belays = [...l.belays, { at, type: '' }].sort((p, q) => p.at - q.at);
  renderSvg(); renderForm(); updateStatus(); toast(tr('Relais ajouté au tracé'));
}

function addMissingPitches(r) {
  const list = r.pitches || (r.pitches = []), n = nPitches(r);
  if (list.length >= n) return;
  pushHistory();
  const g = (list.length ? list[list.length - 1].grade : r.grade) || '?';
  const added = [];
  while (list.length < n) { const pi = newPitch(g, grades.get(g)); list.push(pi); added.push(pi); }
  S.bw.set(r.id, true); S.pitchSel = added[added.length - 1].pid;
  renderForm(); renderSvg(); updateStatus(); added.forEach(ensureGrade);
}

async function removeExtraPitches(r) {
  const list = r.pitches || [], n = nPitches(r);
  if (list.length <= n) return;
  const extra = list.slice(n);
  if (extra.some(pitchFilled)) {
    const ok = await dialog({ title: tr('Retirer des longueurs ?'), confirm: tr('Retirer'), danger: true,
      body: [h('p', null, trn(extra.length, '{0} longueur en haut sera retirée, avec sa saisie (mètres, dégaines, description).', '{0} longueurs en haut seront retirées, avec leur saisie (mètres, dégaines, description).', extra.length)),
        h('p', { class: 'note' }, tr('Ctrl+Z permet de revenir en arrière.'))] });
    if (!ok) return;
  }
  pushHistory();
  r.pitches.splice(n);
  if (!r.pitches.some(p => p.pid === S.pitchSel)) S.pitchSel = null;
  renderForm(); renderSvg(); updateStatus();
}

function movePitchTo(r, from, to) {
  const list = r.pitches;
  if (from === to || from < 0 || to < 0 || from >= list.length || to >= list.length) return;
  pushHistory(); list.splice(to, 0, list.splice(from, 1)[0]);
  renderForm(); renderSvg(); updateStatus();
}

async function removePitch(r, i) {
  const pi = r.pitches[i];
  if (pitchFilled(pi)) {
    const ok = await dialog({ title: tr('Retirer la longueur L{0} ?', i + 1), confirm: tr('Retirer'), danger: true,
      body: [h('p', null, tr('Sa saisie (mètres, dégaines, description) sera perdue.')), h('p', { class: 'note' }, tr('Ctrl+Z permet de revenir en arrière.'))] });
    if (!ok) return;
  }
  pushHistory(); r.pitches.splice(i, 1);
  if (S.pitchSel === pi.pid) S.pitchSel = null;
  renderForm(); renderSvg(); updateStatus();
}


// ----- section Photos : vignettes, ajout ; réglages de la photo affichée (légende, crédit, ordre, retrait, remplacement) -----
// nombre de voies tracées sur la photo (tenu à jour par renderTabs, à chaque modification)
function photoUsed(p) {
  const n = S.routes.filter(r => r.line && r.line.photo === p.id).length;
  return trn(n, '{0} tracé', '{0} tracés', n);
}

function renderPhotosPanel() {
  const n = S.photos.length, p = photo();
  const wasOpen = !!(el.photosBody.querySelector('.photoopts') || {}).open;
  const thumbs = h('div', { class: 'thumbs' },
    ...S.photos.map((q, i) => h('div', { class: 'thumbitem', 'data-photo': q.id },
      h('button', { class: 'thumbbtn big' + (q.id === S.photoId ? ' cur' : ''), 'data-photo': q.id, type: 'button', 'aria-pressed': String(q.id === S.photoId),
        title: q.caption || tr('Photo ') + (i + 1), 'aria-label': tr('Afficher la photo ') + (i + 1) + (q.caption ? ' : ' + q.caption : ''), onclick: () => { if (q.id !== S.photoId) setPhoto(q.id); } },
      h('img', { src: mediaAt(q.url, 320, q.w), alt: '', decoding: 'async' }), h('span', { class: 'thumbn', 'aria-hidden': 'true' }, String(i + 1))),
      n > 1 ? sortHandle(tr('la photo ') + (i + 1), 'x') : null)),
    h('button', { class: 'thumbadd', id: 'f-photo-add', type: 'button', title: tr('Ajouter une photo (ou la déposer n\'importe où sur la page)'), 'aria-label': tr('Ajouter une photo'), onclick: () => el.upload.click() },
      h('span', { class: 'plus', 'aria-hidden': 'true' }, '+'), h('span', { class: 'lb' }, tr('Ajouter'))));
  sortable(thumbs, { itemSel: '.thumbitem', axis: 'x', undo: false, key: e => e.dataset.photo,
    label: e => tr('Photo ') + (S.photos.findIndex(q => q.id === e.dataset.photo) + 1), enabled: () => n > 1, onMove: (from, to) => movePhotoTo(from, to, true) });
  let item = null;
  if (p) {
    const i = S.photos.indexOf(p);
    item = h('details', { class: 'photoopts', open: wasOpen || null }, h('summary', null, tr('Réglages de la photo ') + (i + 1)),
      h('div', { class: 'item cur', 'data-photo': p.id },
        h('div', { class: 'itemhead' },
          h('div', { class: 'iteminfo' }, h('strong', null, tr('Photo {0}', i + 1)), h('span', { class: 'muted' }, `${p.w}×${p.h} · `, h('span', { class: 'f-photo-used' }, photoUsed(p)))),
          h('div', { class: 'itemtools' },
            h('button', { class: 'btn sm icon f-photo-up', title: tr('Monter'), 'aria-label': tr('Monter la photo ') + (i + 1), disabled: i === 0, onclick: () => movePhoto(i, -1) }, '↑'),
            h('button', { class: 'btn sm icon f-photo-down', title: tr('Descendre'), 'aria-label': tr('Descendre la photo ') + (i + 1), disabled: i === n - 1, onclick: () => movePhoto(i, 1) }, '↓'),
            h('button', { class: 'btn sm icon danger f-photo-del', title: tr('Retirer la photo du secteur (le fichier image est conservé)'), 'aria-label': tr('Retirer la photo ') + (i + 1), onclick: () => deletePhoto(p.id) }, '×'))),
        h('input', { type: 'text', class: 'f-photo-caption', placeholder: tr('Légende'), maxlength: 500, 'aria-label': tr('Légende de la photo ') + (i + 1), value: p.caption || '',
          oninput: ev => field(() => { p.caption = ev.target.value; renderPhotoSel(); }) }),
        h('input', { type: 'text', class: 'f-photo-part', placeholder: tr('Sous-secteur (vide : vue d\'ensemble)'), maxlength: 60, list: 'f-partnames',
          'aria-label': tr('Sous-secteur dont la photo ') + (i + 1) + tr(' est la vue'), title: tr('Nommer la zone que montre cette photo : le PDF et le site en font un sous-secteur, avec les voies tracées sur elle. Vide : vue d\'ensemble du secteur.'),
          value: p.part || '', oninput: ev => field(() => { p.part = ev.target.value; renderPhotoSel(); syncZoneBar(); }), onblur: () => setTimeout(maybeMontage, 0) }),
        h('datalist', { id: 'f-partnames' }, [...new Set(S.photos.map(q => (q.part || '').trim()).filter(Boolean))].map(v => h('option', { value: v }))),
        h('input', { type: 'text', class: 'f-photo-credit', placeholder: tr('Crédit (auteur de la photo)'), maxlength: 200, 'aria-label': tr('Crédit de la photo ') + (i + 1), value: p.credit || '',
          oninput: ev => field(() => { p.credit = ev.target.value; }) }),
        h('div', { class: 'itemfoot' },
          h('label', { class: 'inline' }, h('input', { type: 'checkbox', class: 'f-photo-notitle', checked: !!p.no_title, onchange: ev => field(() => { p.no_title = ev.target.checked; }) }), tr('Titre déjà dans la photo')),
          (() => { const pl = montagePlan(); return pl && (p.id === pl.mid || (p.zoom && p.zoom.of === pl.mid)) ? h('button', { class: 'btn sm f-photo-montage', title: tr('Refaire la vue d\'ensemble avec les photos des sous-secteurs, côte à côte (après un changement de photo ou d\'ordre)'), onclick: () => runMontage() }, tr('Recomposer la vue d\'ensemble')) : null; })(),
          p.zoom || p.id === montageId() ? null : h('button', { class: 'btn sm f-photo-zoom', title: tr('Tirer un cadre sur cette photo : la zone devient une vue zoomée nommée (sous-secteur), découpée dans l\'image d\'origine'), onclick: () => startZoomFrame(p.id) }, tr('Créer un sous-secteur…')),
          h('button', { class: 'btn sm f-photo-replace', title: tr('Remplacer l\'image en gardant les tracés et les références'), onclick: () => { S.replaceId = p.id; el.replaceFile.click(); } }, tr('Remplacer l\'image…')))));
  }
  el.photosBody.replaceChildren(thumbs, ...(n ? [] : [h('p', { class: 'note' }, tr('Aucune photo : ajoutez-en une, ou déposez-la sur la page.'))]), item);
}
