'use strict';
/* Renumérotation des voies d'un secteur — fonctions pures, sans DOM (testées avec node, voir renum_node_test.go).

   Un numéro est une chaîne : base entière + suffixe (« 12 », « 11b », « 12bis », « 5' »). Un numéro sans base
   (« A », « L1 », vide) n'est jamais touché. On renumérote PAR VALEUR de base, jamais par position dans la liste
   (l'ordre de la liste peut différer de l'ordre des numéros). Décaler une base décale aussi ses variantes.

   Toutes les fonctions reçoivent la liste des voies ([{ id, num, … }]) sans la modifier et renvoient des
   changements [{ id, avant, apres }] (ou null quand l'opération produirait un doublon : on ne change alors rien). */
const Renum = (() => {
  // « 11b » → { base: 11, suffix: 'b' } ; null s'il n'y a pas de base entière en tête.
  function parse(num) {
    const m = /^(\d+)([^]*)$/.exec(String(num == null ? '' : num));
    return m ? { base: parseInt(m[1], 10), suffix: m[2] } : null;
  }
  const fmt = (base, suffix) => String(base) + (suffix || '');
  const baseOf = num => { const p = parse(num); return p ? p.base : null; };

  // Ensemble des bases prises (variantes comprises), hors les voies d'identifiant `skip`.
  function bases(routes, skip) {
    const s = new Set();
    for (const r of routes) { if (skip != null && r.id === skip) continue; const b = baseOf(r.num); if (b != null) s.add(b); }
    return s;
  }
  const maxBase = routes => { let m = null; for (const r of routes) { const b = baseOf(r.num); if (b != null && (m == null || b > m)) m = b; } return m; };

  // Décale de `delta` toutes les voies de base dans [from, to] (to facultatif) ; `skip` : identifiant ignoré.
  function shift(routes, from, delta, to, skip) {
    const out = [];
    for (const r of routes) {
      if (skip != null && r.id === skip) continue;
      const p = parse(r.num);
      if (!p || p.base < from || (to != null && p.base > to)) continue;
      out.push({ id: r.id, avant: r.num, apres: fmt(p.base + delta, p.suffix) });
    }
    return out;
  }

  // Les numéros obtenus après `changes` sont-ils tous distincts (et les bases jamais négatives) ?
  function conflicts(routes, changes) {
    const by = new Map(changes.map(c => [c.id, c.apres]));
    const seen = new Set();
    for (const r of routes) {
      const n = by.has(r.id) ? by.get(r.id) : r.num;
      if (n === '' || n == null) continue;
      const p = parse(n);
      if (p && p.base < 0) return true;
      if (seen.has(n)) return true;
      seen.add(n);
    }
    return false;
  }
  const safe = (routes, changes) => (conflicts(routes, changes) ? null : changes);

  // Premier suffixe libre pour la base N : b, c, d… (puis ba, bb… au-delà de z, par sécurité).
  function freeVariant(routes, base) {
    const used = new Set(routes.filter(r => baseOf(r.num) === base).map(r => r.num));
    for (let i = 0; i < 26 * 27; i++) {
      const s = i < 25 ? String.fromCharCode(98 + i) : 'b' + String.fromCharCode(97 + (i - 25) % 26);
      if (!used.has(fmt(base, s))) return s;
    }
    return null;
  }

  // Résume des changements pour un message : « 11 à 25 deviennent 12 à 26 » (bases, sans doublons).
  function describe(changes) {
    const a = [...new Set(changes.map(c => baseOf(c.avant)))].sort((x, y) => x - y);
    const b = [...new Set(changes.map(c => baseOf(c.apres)))].sort((x, y) => x - y);
    if (!a.length) return '';
    const span = v => (v.length === 1 ? String(v[0]) : v[0] + (typeof tr === 'function' ? tr(' à ') : ' à ') + v[v.length - 1]);
    return span(a) + (a.length === 1 ? ' devient ' : ' deviennent ') + span(b);
  }

  /* 1. Insertion après la voie de numéro `selNum` : { num, changes, alt }.
        N+1 libre → pas de décalage ; sinon les bases ≥ N+1 font +1. `alt` : variante « plutôt N + suffixe »
        (sans décalage), proposée seulement quand il y a eu décalage. Sans base, ou décalage qui produirait un doublon
        (« 012 » et « 12 » deviendraient tous deux « 13 ») : null (appelant : max+1). */
  function planInsert(routes, selNum) {
    const n = baseOf(selNum);
    if (n == null) return null;
    const taken = bases(routes);
    if (!taken.has(n + 1)) return { num: String(n + 1), changes: [], alt: null };
    const changes = safe(routes, shift(routes, n + 1, 1));
    if (!changes) return null;
    const s = freeVariant(routes, n);
    return { num: String(n + 1), changes, alt: s == null ? null : fmt(n, s) };
  }

  /* 2. Suppression de la voie `route` : base N sans suffixe, plus aucune variante de N, des bases > N : −1. */
  function planDelete(routes, route) {
    const p = parse(route.num);
    if (!p || p.suffix !== '') return [];
    const rest = routes.filter(r => r.id !== route.id);
    if (bases(rest).has(p.base)) return [];
    return safe(rest, shift(rest, p.base + 1, -1)) || [];
  }

  /* 3. Changement manuel de numéro (avant → apres) de la voie `id`, vers une base déjà prise par une autre voie :
        un déplacement. B<A : bases [B, A−1] +1 ; B>A : [A+1, B] −1. Si la base A reste occupée (variantes) ou si
        l'ancien numéro n'avait pas de base, la voie compte comme une insertion en B : bases ≥ B +1.
        Un nouveau numéro à suffixe (« 23bis », « 12' ») est une variante : elle rejoint la base B sans rien décaler ;
        si elle libère une base A > B (plus aucune voie en A), les bases > A font −1 (« 22, 23, 24, 25 » : la 24
        devenue 23bis donne « 22, 23, 23bis, 24 » ; de même pour une variante orpheline : « 23, 24bis, 25 » sans 24,
        la 24bis devenue 23bis donne « 23, 23bis, 24 »).
        La voie elle-même n'est jamais dans les changements (l'appelant garde le numéro saisi). */
  function planMove(routes, id, avant, apres) {
    const nb = parse(apres), ob = parse(avant);
    if (!nb) return [];
    const others = routes.filter(r => r.id !== id);
    let changes;
    if (!bases(others).has(nb.base) || (ob && ob.base === nb.base)) changes = [];
    else if (nb.suffix !== '') changes = ob && ob.base > nb.base && !bases(others).has(ob.base) ? shift(others, ob.base + 1, -1) : [];
    else if (!ob || bases(others).has(ob.base)) changes = shift(others, nb.base, 1);
    else if (nb.base < ob.base) changes = shift(others, nb.base, 1, ob.base - 1);
    else changes = shift(others, ob.base + 1, -1, nb.base);
    // la voie déplacée prend son nouveau numéro : contrôle du résultat complet (null : doublon, rien à faire)
    const full = changes.concat([{ id, avant, apres }]);
    return safe(routes, full) ? changes : null;
  }

  /* 5. Déplacement dans la liste (glisser, ↑↓) : `routes` est la liste APRÈS le déplacement, la voie `id` est à
        l'indice `to` et vient du haut (up = false) ou du bas (up = true). Elle prend la base de la voie qu'elle a
        dépassée (sa nouvelle voisine : la suivante si elle monte, la précédente si elle descend) et les autres se
        décalent comme pour une saisie (planMove). Rien (null) si la voie ou sa voisine n'a pas de base, si la voie
        est une variante (11b suit sa base), ou si la liste n'est pas en ordre à cet endroit (monter vers un numéro
        plus grand) : les numéros ne bougent pas. Renvoie { num, changes } (changes sans la voie elle-même). */
  function planReorder(routes, id, to, up) {
    const r = routes[to], nb = routes[up ? to + 1 : to - 1];
    if (!r || r.id !== id || !nb) return null;
    const a = parse(r.num), b = parse(nb.num);
    if (!a || !b || a.suffix !== '' || a.base === b.base) return null;
    if (up ? b.base > a.base : b.base < a.base) return null;
    const num = String(b.base), changes = planMove(routes, id, r.num, num);
    return changes && changes.length ? { num, changes } : null;
  }

  /* 4. Renumérotation dans l'ordre de la liste : bases séquentielles à partir de la plus petite base existante ;
        une voie à suffixe reprend la base de la voie sans suffixe qui la précède (sinon, ou si ce numéro existe
        déjà : nouvelle base) ; les numéros sans base sont laissés. Idempotent. */
  function planOrder(routes) {
    const min = routes.reduce((m, r) => { const b = baseOf(r.num); return b != null && (m == null || b < m) ? b : m; }, null);
    if (min == null) return [];
    let counter = min - 1, anchor = null;
    const assigned = new Set(), changes = [];
    for (const r of routes) {
      const p = parse(r.num);
      if (!p) continue;
      let base;
      if (p.suffix !== '' && anchor != null && !assigned.has(fmt(anchor, p.suffix))) base = anchor;
      else { base = ++counter; anchor = base; }
      const num = fmt(base, p.suffix);
      assigned.add(num);
      if (num !== r.num) changes.push({ id: r.id, avant: r.num, apres: num });
    }
    return changes;
  }

  /* 6. Un texte cite-t-il l'un des numéros changés ? Motifs : « voie(s) 12 », « voies 12, 13 et 14 », « n° 12 »,
        « 12 à 14 ». Ne cherche que parmi les bases concernées (avant ou après). */
  function citesChanged(texts, changes) {
    if (!changes.length) return false;
    const hot = new Set();
    for (const c of changes) { hot.add(baseOf(c.avant)); hot.add(baseOf(c.apres)); }
    const found = new Set();
    const ctx = /(?:\bvoies?|\bn[°º]|\bno\.?|\bnos\.?)\s*((?:\d+[a-z']*(?:\s*(?:,|;|et|à|au|-|–)\s*)?)+)/gi;
    const range = /\b(\d+)\s*(?:à|au|-|–)\s*(\d+)\b/gi;
    for (const t of texts) {
      if (!t) continue;
      let m;
      ctx.lastIndex = 0; range.lastIndex = 0;
      while ((m = ctx.exec(t))) for (const d of m[1].match(/\d+/g) || []) found.add(parseInt(d, 10));
      while ((m = range.exec(t))) { found.add(parseInt(m[1], 10)); found.add(parseInt(m[2], 10)); }
    }
    for (const n of found) if (hot.has(n)) return true;
    return false;
  }

  /* 7. Départ commun (line.from = { route, belay, rid }) : la référence est suivie par identifiant (`rid`, interne,
        jamais écrit) ; son numéro d'après renumérotation est recopié dans `route`. Référence disparue : départ commun
        détaché (from = null, le tracé propre reste). Modifie les voies en place ; renvoie les numéros des voies détachées. */
  function followFrom(routes) {
    const by = new Map(routes.map(r => [r.id, r])), detached = [];
    for (const r of routes) for (const key of ['from', 'join']) { // départ et arrivée commune
      const f = r.line && r.line[key];
      if (!f || f.rid == null) continue;
      const ref = by.get(f.rid);
      if (ref) f.route = ref.num; else { r.line[key] = null; if (!detached.includes(r.num)) detached.push(r.num); }
    }
    return detached;
  }

  return { followFrom, parse, fmt, bases, maxBase, shift, conflicts, freeVariant, describe, planInsert, planDelete, planMove, planReorder, planOrder, citesChanged };
})();
if (typeof module !== 'undefined') module.exports = Renum;
