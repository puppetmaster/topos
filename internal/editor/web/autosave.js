'use strict';
/* Enregistrement automatique, commun à toutes les pages d'édition (secteur, informations du site,
   informations du topo, apparence). Chargé après common.js, avant les pages.

   Une page décrit son état par Autosave.create({ snapshot, saved, send, onState, readOnly }) :
   - snapshot() : { key, problems } — key est le texte (JSON) de ce qui serait écrit ; problems la liste des
     raisons pour lesquelles une partie de la page ne peut pas être enregistrée pour l'instant (champ
     invalide, tracé à un seul point…). La page y remplace ces parties par leur dernière valeur enregistrée :
     le reste s'enregistre quand même, jamais un état invalide ;
   - saved() : la clé de ce que le serveur a déjà ;
   - send(snap, { keepalive }) : écrit snap (POST) et, en cas de succès, mémorise sa clé (jamais celle de l'état
     courant : la page a pu changer pendant l'envoi). keepalive : vrai seulement au départ de la page (arrière-plan,
     fermeture) ; la page ne le pose sur sa requête que si le corps réel tient (Autosave.keepalive(o, corps)).
     Une erreur porte .status (409 : fichier changé ailleurs) ;
   - onState(info) : { state, text } à afficher (voir STATUS_TEXT dans common.js).

   Règles : ~1 s après la dernière modification (10 s au plus pendant une saisie continue) ; tout de suite
   (flush) au changement de page, de voie ou d'onglet, au passage en arrière-plan et à la fermeture
   (requête « keepalive », au départ seulement : elle survit à la page tant que son corps tient dans 64 Kio,
   octets UTF-8 comptés ; plus gros, une requête ordinaire, que la fermeture peut interrompre) ; une seule requête à la fois,
   les modifications arrivées entre-temps sont fusionnées dans la suivante ; serveur injoignable : nouveaux
   essais espacés (2, 4, 8, 15 s), rien n'est perdu tant que la page est ouverte ; conflit (409) : plus aucun
   enregistrement jusqu'au choix de l'utilisateur ; refus du serveur (400) : la même version n'est pas
   renvoyée en boucle. */
const Autosave = (function () {
  // KEEPALIVE_MAX : octets d'une clé au-delà desquels le départ est signalé (le corps envoyé est un peu plus gros que
  // la clé : positions dans le fichier) ; KEEPALIVE_BODY : plafond du corps réel d'une requête keepalive (le navigateur
  // refuse au-delà de 64 Kio en vol : la requête échouerait comme un serveur injoignable)
  const DELAY = 1000, MAXWAIT = 10000, KEEPALIVE_MAX = 55000, KEEPALIVE_BODY = 63000, RETRY = [2000, 4000, 8000, 15000];
  const bytes = s => new TextEncoder().encode(s).length;
  /* option keepalive d'une requête d'enregistrement : demandée (o.keepalive) et corps assez petit (body : texte) */
  const keepalive = (o, body) => !!(o && o.keepalive) && bytes(body) <= KEEPALIVE_BODY;

  function create(cfg) {
    let timer = 0, firstTouch = 0, loop = null, again = false, saving = false, inflight = null;
    let conflict = null, paused = 0, offline = null, refused = null, dropped = false;
    let exiting = false; // page en partance (arrière-plan, fermeture) : les envois sont en keepalive
    const stats = { requests: 0 };
    const inert = () => !!(cfg.readOnly && cfg.readOnly());

    function info(snap0) {
      if (inert()) return { state: 'ro', text: tr('Lecture seule') };
      if (conflict) return { state: 'conflict', text: tr('Conflit : modifié ailleurs') };
      if (saving) return { state: 'saving', text: tr('Enregistrement…') };
      const snap = snap0 || cfg.snapshot();
      if (offline) return { state: 'offline', text: tr('Non enregistré : serveur injoignable (nouvel essai dans ') + Math.ceil(offline.in / 1000) + ' s)' };
      if (refused && refused.key === snap.key) return { state: 'blocked', text: tr('Non enregistré : ') + refused.msg };
      if (snap.problems.length) return { state: 'blocked', text: tr('Non enregistré : ') + snap.problems[0] };
      if (snap.key !== cfg.saved()) return { state: 'pending', text: tr('Enregistrement…') };
      return { state: 'ok', text: tr('Enregistré') };
    }
    const emit = snap => { const i = info(snap); api.state = i; if (cfg.onState) cfg.onState(i); return i; };

    function schedule() {
      const now = Date.now();
      if (!firstTouch) firstTouch = now;
      clearTimeout(timer);
      timer = setTimeout(() => { run(); }, Math.max(0, Math.min(DELAY, firstTouch + MAXWAIT - now)));
    }

    async function step() {
      clearTimeout(timer); timer = 0; firstTouch = 0;
      if (inert() || conflict || paused) return;
      const snap = cfg.snapshot();
      if (snap.key === cfg.saved() || (refused && refused.key === snap.key)) return;
      saving = true; inflight = snap.key; stats.requests++; emit();
      try {
        await cfg.send(snap, { keepalive: exiting });
        offline = null; refused = null;
      } catch (e) {
        if (e && e.status === 409) { conflict = e.message || tr('Le fichier a changé ailleurs.'); if (cfg.onConflict) cfg.onConflict(conflict); }
        else if (e && e.status >= 400 && e.status < 500 && e.status !== 408 && e.status !== 429) refused = { key: snap.key, msg: (e.message || tr('refusé par le serveur')) };
        else {
          const n = offline ? offline.n + 1 : 1, wait = RETRY[Math.min(n - 1, RETRY.length - 1)];
          if (offline) clearInterval(offline.tick);
          offline = { n, in: wait, tick: 0, msg: e && e.message };
          const t0 = Date.now();
          offline.tick = setInterval(() => { if (offline) { offline.in = Math.max(0, wait - (Date.now() - t0)); emit(); } }, 1000);
          clearTimeout(timer); timer = setTimeout(() => { if (offline) clearInterval(offline.tick); run(); }, wait);
        }
      } finally { saving = false; inflight = null; emit(); }
    }
    function run() {
      if (loop) { again = true; return loop; }
      loop = (async () => {
        try { do { again = false; await step(); } while (again); } finally { loop = null; emit(); }
      })();
      return loop;
    }

    const api = {
      state: { state: 'ok', text: tr('Enregistré') }, stats,
      /* la page a changé (ou peut-être changé) : planifie l'enregistrement et met l'état à jour */
      touch() {
        if (inert() || dropped) return emit();
        const snap = cfg.snapshot();
        if (snap.key !== cfg.saved() && !conflict && !paused && !offline && !(refused && refused.key === snap.key)) schedule();
        return emit(snap);
      },
      /* enregistre tout de suite ; résout vrai si tout est enregistré (rien en attente, rien d'impossible) */
      async flush() {
        clearTimeout(timer); timer = 0; firstTouch = 0;
        if (offline) { clearInterval(offline.tick); offline = null; }
        for (let i = 0; i < 4; i++) {
          await run();
          const snap = cfg.snapshot();
          if (snap.key === cfg.saved() || conflict || paused || (refused && refused.key === snap.key) || offline) break;
        }
        emit();
        return api.ok();
      },
      ok() {
        if (inert()) return true;
        if (conflict || offline) return false;
        const snap = cfg.snapshot();
        return !snap.problems.length && snap.key === cfg.saved() && !(refused && refused.key === snap.key);
      },
      /* reste-t-il quelque chose de non enregistré (en attente, en cours ou impossible) ? */
      hasUnsaved() {
        if (inert()) return false;
        const snap = cfg.snapshot();
        return snap.key !== cfg.saved() || snap.problems.length > 0 || saving;
      },
      /* raison lisible de ce qui ne s'enregistre pas (chaîne vide si rien) */
      reason() { const i = info(); return i.state === 'ok' || i.state === 'pending' || i.state === 'saving' ? '' : i.text.replace(tr('Non enregistré : '), ''); },
      /* au départ : reste-t-il du non enregistrable (à signaler) ? Lance l'envoi de ce qui peut l'être. */
      leaving() {
        if (inert() || dropped) return false;
        exiting = true;
        if (!conflict && !paused) { clearTimeout(timer); run(); }
        const snap = cfg.snapshot();
        if (conflict || offline || snap.problems.length) return true;
        if (refused && refused.key === snap.key) return true;
        if (inflight !== null && inflight !== snap.key) return true; // envoi en cours d'une version plus ancienne : la suite n'aurait plus le temps de partir
        return (saving || snap.key !== cfg.saved()) && bytes(snap.key) >= KEEPALIVE_MAX; // trop gros pour survivre à la page
      },
      pause() { paused++; },
      resume() { if (paused) paused--; if (!paused) api.touch(); },
      /* conflit réglé par l'utilisateur : reprend l'enregistrement (après Recharger ou Garder ma version) */
      clearConflict() { conflict = null; refused = null; if (offline) { clearInterval(offline.tick); offline = null; } api.touch(); },
      inConflict: () => !!conflict,
      /* un conflit découvert ailleurs qu'à l'enregistrement (le fichier a changé pendant l'édition) */
      setConflict(msg) { if (conflict) return; clearTimeout(timer); conflict = msg || tr('Le fichier a changé ailleurs.'); if (cfg.onConflict) cfg.onConflict(conflict); emit(); },
      /* plus aucun avertissement ni envoi (navigation décidée par l'utilisateur) */
      drop() { dropped = true; clearTimeout(timer); },
    };
    // arrière-plan, fermeture : on envoie sans attendre
    document.addEventListener('visibilitychange', () => { if (!document.hidden) exiting = false; else if (!dropped) api.leaving(); });
    window.addEventListener('pageshow', () => { exiting = false; }); // retour par l'historique (cache de pages)
    window.addEventListener('pagehide', () => { if (!dropped) api.leaving(); });
    window.addEventListener('beforeunload', ev => { if (api.leaving()) { ev.preventDefault(); ev.returnValue = ''; } });
    onFlush(() => api.flush()); // changement de dossier dans l'application de bureau (common.js)
    window.addEventListener('online', () => { if (offline) { clearTimeout(timer); clearInterval(offline.tick); offline = null; run(); } });
    return api;
  }

  /* Garde de navigation d'une page : renvoie guard(href) -> bool pour les liens internes. Tout est enregistré
     d'abord ; s'il reste du non enregistrable, l'utilisateur choisit de rester ou de quitter. */
  function guardFor(as, what) {
    return href => {
      if (!as.hasUnsaved()) return true;
      as.flush().then(async ok => {
        if (ok) { as.drop(); location.href = href; return; }
        const why = as.reason();
        const r = await dialog({ title: tr('Quitter sans tout enregistrer ?'), confirm: tr('Quitter quand même'), danger: true,
          body: [h('p', null, tr('Une partie des modifications ') + what + tr(' n\'est pas enregistrée') + (why ? ' : ' + why + '.' : '.'))] });
        if (r) { as.drop(); location.href = href; }
      });
      return false;
    };
  }

  /* Bandeau de conflit : « Ce <quoi> a changé ailleurs » + Recharger / Garder ma version. */
  function conflictBar(what, onReload, onKeep) {
    return h('div', { class: 'banner conflict', role: 'alert' },
      h('span', null, h('strong', null, tr('Ce {0} a changé ailleurs.', what)), tr(' L\'enregistrement automatique est suspendu : rien n\'est écrasé tant que vous n\'avez pas choisi.')),
      h('button', { class: 'btn sm', id: 'conflict-reload', onclick: onReload }, tr('Recharger')),
      h('button', { class: 'btn sm', id: 'conflict-keep', onclick: onKeep }, tr('Garder ma version')));
  }

  /* « Garder ma version » : montre ce que le disque contient de différent (lignes) et demande confirmation. */
  async function keepDialog(lines) {
    return dialog({ title: tr('Garder votre version ?'), confirm: tr('Remplacer par ma version'), danger: true, wide: true,
      body: [h('p', null, tr('La version qui est sur le disque sera remplacée par la vôtre. Voici ce qui est différent :')),
        lines.length ? h('ul', { class: 'difflist' }, lines.slice(0, 40).map(x => h('li', null, x))) : h('p', { class: 'note' }, tr('Aucune différence visible : seule la date du fichier a changé.')),
        lines.length > 40 ? h('p', { class: 'note' }, tr('… et ') + (lines.length - 40) + tr(' autres différences.')) : null].filter(Boolean) });
  }

  /* Différences champ par champ entre deux objets simples (disque, ma version), libellés dans labels. */
  function diffFields(disk, mine, labels) {
    const out = [];
    for (const [k, label] of Object.entries(labels)) {
      const a = JSON.stringify(disk[k]), b = JSON.stringify(mine[k]);
      if (a === b) continue;
      const show = v => { const s = typeof v === 'string' ? v : JSON.stringify(v); return s == null || s === '' ? '(vide)' : (s.length > 60 ? s.slice(0, 57) + '…' : s); };
      out.push(label + tr(' : sur le disque « ') + show(disk[k]) + tr(' », chez vous « ') + show(mine[k]) + ' »');
    }
    return out;
  }

  /* Annuler / rétablir par instantanés (JSON) de l'état d'une page de formulaire : une séance de saisie
     (modifications à moins de 600 ms d'intervalle) donne un seul point, 100 points au plus.
     - get() : instantané de l'état courant ;
     - restore(snap) : remplace l'état par snap et reconstruit la page ;
     - onCommit() : après chaque point (boutons annuler / rétablir). */
  function history({ get, restore, onCommit }) {
    let undos = [], redos = [], pending = null, last = '', timer = 0;
    const go = snap => { last = snap; pending = null; restore(snap); };
    const H = {
      reset(snap) { last = snap; pending = null; undos = []; redos = []; },
      commit() {
        clearTimeout(timer);
        const now = get();
        if (pending !== null && pending !== now) { undos.push(pending); if (undos.length > 100) undos.shift(); redos = []; }
        pending = null; last = now;
        onCommit();
      },
      changed(now) {
        if (pending === null) pending = last;
        clearTimeout(timer);
        if (now) H.commit(); else timer = setTimeout(H.commit, 600);
      },
      undo() { H.commit(); if (!undos.length) return; redos.push(get()); go(undos.pop()); },
      redo() { H.commit(); if (!redos.length) return; undos.push(get()); go(redos.pop()); },
      canUndo: () => undos.length > 0 || (pending !== null && pending !== get()),
      canRedo: () => redos.length > 0,
    };
    return H;
  }

  /* Fichier modifié ailleurs (pages de formulaire) : bandeau « Recharger » / « Garder ma version », surveillance
     de la date du fichier (toutes les 4 s et au retour sur l'onglet), sans jamais confondre avec nos écritures.
     - AS : l'Autosave de la page ; banner() : élément du bandeau ; name : « topo »… (conflictBar) ;
     - mine : « de ce topo »… (dialogue de rechargement) ; reloaded : message après rechargement ;
     - load() : lit l'état du disque ; reload(m) : l'adopte ; rebuild() : redessine la page ;
     - diff(m) : différences entre le disque et la page ; keep(m) : la page devient la version à écrire ;
     - external(m) : lecture du disque pendant la surveillance (AS.setConflict si elle a changé…) ;
     - token() : null pendant un envoi, sinon un compteur changé par chaque envoi ;
     - idle() : vrai si la page ne surveille rien (lecture seule) ; refresh() : après l'affichage du bandeau.
     Rend show(), à appeler par onConflict, et poll() (surveillance, aussi sur événement). */
  function conflicts(o) {
    async function reloadFromDisk() {
      if (o.AS.hasUnsaved() && !await dialog({ title: tr('Recharger depuis le disque ?'), confirm: tr('Abandonner mes modifications'), danger: true,
        body: [h('p', null, tr('Vos modifications ') + o.mine + tr(' qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.'))] })) return;
      try {
        await o.reload(await o.load());
        o.banner().replaceChildren(); o.AS.clearConflict(); o.rebuild(); toast(o.reloaded);
      } catch (e) { toast(tr('Rechargement impossible : ') + e.message, 'err'); }
    }
    async function keepMine() {
      let m;
      try { m = await o.load(); } catch (e) { return toast(tr('Lecture du disque impossible : ') + e.message, 'err'); }
      if (!await keepDialog(o.diff(m))) return;
      o.keep(m);
      o.banner().replaceChildren(); o.AS.clearConflict(); toast(tr('Votre version remplace celle du disque'));
    }
    async function poll() {
      if (document.hidden || o.idle() || o.AS.inConflict()) return;
      const t0 = o.token();
      if (t0 === null) return;
      try {
        const m = await o.load();
        if (o.token() !== t0 || o.AS.inConflict()) return;
        await o.external(m);
      } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
    }
    setInterval(poll, 4000);
    window.addEventListener('focus', poll);
    return { poll, show() { o.banner().replaceChildren(conflictBar(o.name, reloadFromDisk, keepMine)); o.refresh(); } };
  }

  /* Messages d'erreur des champs d'un formulaire : slot(key, ...inputs) crée l'emplacement du message errs[key]
     (inputs : champs marqués .bad en cas d'erreur) ; paint(errs) les met à jour ; clear() les oublie (page redessinée). */
  function fieldErrors() {
    const slots = [];
    return {
      slot(key, ...inputs) {
        const node = h('div', { class: 'fielderr', role: 'alert', hidden: true });
        slots.push({ key, node, inputs });
        return node;
      },
      paint(errs) {
        for (const e of slots) {
          const msg = errs[e.key] || '';
          e.node.textContent = msg;
          e.node.hidden = !msg;
          for (const i of e.inputs) i.classList.toggle('bad', !!msg);
        }
      },
      clear() { slots.length = 0; },
    };
  }

  return { create, guardFor, conflictBar, conflicts, keepDialog, diffFields, fieldErrors, history, keepalive, DELAY, MAXWAIT, KEEPALIVE_MAX, KEEPALIVE_BODY };
})();
