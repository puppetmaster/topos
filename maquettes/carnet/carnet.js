// Carnet de croix, maquette. Tout reste dans ce navigateur : aucun compte, aucun envoi.
'use strict';
{
  const CLE = 'croquis.carnet.maquette';
  const STYLES = { avue: 'À vue', flash: 'Flash', travail: 'Après travail', refaite: 'Refaite', moulinette: 'Moulinette', essai: 'Essai' };
  const ENCHAINEE = ['avue', 'flash', 'travail', 'refaite'];   // ce qui allume la voie sur la paroi
  const $ = id => document.getElementById(id);
  const fiche = $('fiche'), vue = $('vue');

  // --- petits outils ---
  // Tout le contenu passe par du texte (textContent), jamais par du HTML : un topo ou un carnet importé vient d'ailleurs.
  const poser = (e, attrs, enfants) => {
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
      else if (k === 'style') for (const [p, x] of Object.entries(v)) e.style.setProperty(p, x);
      else if (k === 'value') e.value = v;
      else e.setAttribute(k, v === true ? '' : v);
    }
    e.append(...enfants.flat(9).filter(x => x !== null && x !== undefined && x !== false));
    return e;
  };
  const h = (nom, attrs, ...enfants) => poser(document.createElement(nom), attrs, enfants);
  const s = (nom, attrs, ...enfants) => poser(document.createElementNS('http://www.w3.org/2000/svg', nom), attrs, enfants);
  const pl = (n, un, des) => `${n} ${n > 1 ? des : un}`;
  // jour local (toISOString donnerait la veille ou le lendemain selon le fuseau)
  const jourDe = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const ilYa = n => { const d = new Date(); d.setDate(d.getDate() - n); return jourDe(d); };
  const enClair = (j, long) => {
    const [a, m, d] = j.split('-').map(Number);
    return new Intl.DateTimeFormat('fr', long ? { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' } : { day: 'numeric', month: 'short', year: 'numeric' }).format(new Date(a, m - 1, d));
  };

  // --- le carnet ---
  const estObjet = x => !!x && typeof x === 'object' && !Array.isArray(x);
  const txt = (x, max = 2000) => typeof x === 'string' ? x.slice(0, max) : '';
  const estJour = j => { const m = /^(\d{4})-(\d\d)-(\d\d)$/.exec(j); return !!m && jourDe(new Date(+m[1], m[2] - 1, +m[3])) === j; };
  // Une croix garde sa copie du nom, de la cotation et du lieu : elle reste lisible si le topo change ou disparaît.
  const lireCroix = c => estObjet(c) && txt(c.id) && txt(c.nom) && estJour(txt(c.date)) && Object.hasOwn(STYLES, c.style)
    ? { id: txt(c.id, 80), voie: txt(c.voie, 300), date: c.date, style: c.style, note: txt(c.note), nom: txt(c.nom, 200), cotation: txt(c.cotation, 20), lieu: txt(c.lieu, 300), maj: Number(c.maj) || 0 } : null;
  const lireCarnet = o => {
    if (!estObjet(o) || o.carnet !== 1 || !Array.isArray(o.croix)) return null;
    return {
      carnet: 1, topo: o.topo === true, croix: o.croix.map(lireCroix).filter(Boolean),
      afaire: Array.isArray(o.afaire) ? [...new Set(o.afaire.filter(x => typeof x === 'string'))] : [],
      sauve: estObjet(o.sauve) && estJour(txt(o.sauve.date)) ? { date: o.sauve.date } : null, modifs: Number(o.modifs) || 0,
    };
  };
  const vierge = () => ({ carnet: 1, topo: false, croix: [], afaire: [], sauve: null, modifs: 0 });
  let carnet = vierge(), durable = true, illisible = false;
  const charger = () => {
    try {
      const brut = localStorage.getItem(CLE);
      if (!brut) { carnet = vierge(); return; }
      let lu = null;
      try { lu = lireCarnet(JSON.parse(brut)); } catch { /* abîmé */ }
      if (lu) { carnet = lu; return; }
      localStorage.setItem(CLE + '.illisible', brut);   // jamais écrasé en silence
      illisible = true;
    } catch { durable = false; }
  };
  const garder = (n = 1) => {
    carnet.modifs = n ? carnet.modifs + n : 0;
    try { localStorage.setItem(CLE, JSON.stringify(carnet)); durable = true; } catch { durable = false; }
  };
  const nouvelId = () => Date.now().toString(36) + Math.random().toString(36).slice(2, 8);

  // --- le topo ---
  let topo = null, voies = new Map(), secteur = 0, neuve = '';
  const croixDe = id => carnet.croix.filter(c => c.voie === id).sort(recent);
  const recent = (a, b) => b.date.localeCompare(a.date) || b.maj - a.maj;
  const etat = id => croixDe(id).some(c => ENCHAINEE.includes(c.style)) ? 'faite' : carnet.afaire.includes(id) ? 'a-faire' : '';

  // La paroi : la photo, un tracé par voie. allumees : les voies d'une journée ; sans elle, l'état du carnet et des voies à toucher.
  const paroi = (sec, allumees) => {
    const classe = v => allumees ? (allumees.has(v.id) ? 'faite' : '') : etat(v.id);
    return h('div', { class: 'paroi' + (sec.h > sec.l ? ' haute' : '') },
      h('img', { src: 'demo/' + sec.photo, width: sec.l, height: sec.h, alt: allumees ? `${sec.nom}, voies de la journée` : sec.nom }),
      s('svg', { viewBox: sec.vue, preserveAspectRatio: 'none', 'aria-hidden': 'true' }, sec.voies.map(v =>
        s('g', { class: `trace ${classe(v)}${!allumees && v.id === neuve ? ' neuve' : ''}` },
          v.traces.map(t => s('path', { class: 'halo', d: t.d })),
          v.traces.map(t => s('path', { d: t.d, style: { '--c': t.c } })),
          !allumees && v.traces.map(t => s('path', { class: 'zone', d: t.d, onclick: () => ouvrirVoie(v.id) }))))),
      !allumees && sec.voies.map(v => h('button', { type: 'button', class: 'num ' + classe(v), tabindex: '-1', 'aria-hidden': 'true',
        style: { left: v.pastille[0] + '%', top: v.pastille[1] + '%', '--c': v.couleur, '--t': v.encre }, onclick: () => ouvrirVoie(v.id) }, v.num)));
  };
  const cote = (c, v) => h('span', { class: 'cote', style: v ? { '--c': v.couleur, '--t': v.encre } : {} }, c || '?');

  // --- pages ---
  const pageFalaises = () => {
    if (!carnet.topo) return h('section', { class: 'vide' },
      h('h2', {}, 'Vos voies, sur la photo de la falaise'),
      h('p', {}, 'Ajoutez un topo, touchez une voie, dites comment vous l\'avez faite : son tracé s\'allume. Tout reste sur cet appareil, sans compte et sans réseau.'),
      h('div', { class: 'rang' },
        h('button', { type: 'button', class: 'plein', onclick: () => { carnet.topo = true; garder(0); afficher(); } }, 'Ajouter le topo de démonstration'),
        !carnet.croix.length && h('button', { type: 'button', onclick: exemple }, 'Voir un carnet déjà rempli')),
      h('p', { class: 'petit doux' }, `Le topo : ${topo.secteurs.length} secteurs, ${voies.size} voies. Dans cette maquette, c'est le seul que l'on puisse ajouter.`));
    const sec = topo.secteurs[secteur];
    const faites = sec.voies.filter(v => etat(v.id) === 'faite').length;
    return h('section', {},
      h('div', { class: 'secteurs', role: 'group', 'aria-label': 'Secteurs' }, topo.secteurs.map((x, i) =>
        h('button', { type: 'button', id: 'secteur-' + i, 'aria-pressed': String(i === secteur), onclick: () => { secteur = i; afficher(); $('secteur-' + i).focus(); } }, x.nom))),
      h('div', { class: 'falaise' }, paroi(sec), h('div', {},
        h('p', { class: 'compte' }, faites ? `${pl(faites, 'voie faite', 'voies faites')} sur ${sec.voies.length}` : `${sec.voies.length} voies. Touchez-en une pour la cocher.`),
        h('ul', { class: 'voies' }, sec.voies.map(v => ligne(v))))));
  };
  const ligne = v => {
    const e = etat(v.id), c = croixDe(v.id), belle = c.find(x => ENCHAINEE.includes(x.style) && x.style !== 'refaite') || c[0];
    return h('li', {}, h('button', { type: 'button', class: 'ligne', id: 'l-' + v.id, onclick: () => ouvrirVoie(v.id) },
      cote(v.cotation, v), h('span', { class: 'nom' }, `${v.num}. ${v.nom}`),
      h('span', { class: 'etat ' + e }, c.length ? STYLES[belle.style] : e ? 'À faire' : '')));
  };

  const pageCarnet = () => {
    if (!carnet.croix.length) return h('section', { class: 'vide' },
      h('h2', {}, 'Encore aucune croix'),
      h('p', {}, 'Vos journées s\'écriront ici, avec la photo de la paroi et les voies du jour.'),
      h('div', { class: 'rang' }, h('a', { class: 'btn', href: '#falaises' }, 'Choisir une voie'),
        h('button', { type: 'button', onclick: () => ouvrirCroix(null) }, 'Noter une voie hors topo')));
    const jours = Map.groupBy ? Map.groupBy([...carnet.croix].sort(recent), c => c.date)
      : [...carnet.croix].sort(recent).reduce((m, c) => m.set(c.date, [...(m.get(c.date) || []), c]), new Map());
    return h('section', {},
      h('div', { class: 'tete' }, h('p', { class: 'compte' }, `${pl(carnet.croix.length, 'croix', 'croix')} en ${pl(jours.size, 'journée', 'journées')}`),
        h('button', { type: 'button', onclick: () => ouvrirCroix(null) }, 'Noter une voie hors topo')),
      [...jours].map(([j, cs]) => {
        const ids = new Set(cs.map(c => c.voie));
        const secs = topo.secteurs.filter(x => x.voies.some(v => ids.has(v.id)));
        return h('article', { class: 'jour' }, h('h2', {}, enClair(j, true)),
          h('div', { class: 'vues' }, secs.map(x => paroi(x, ids))),
          h('ul', { class: 'liste' }, cs.map(c => h('li', {}, h('button', { type: 'button', class: 'ligne', onclick: () => ouvrirCroix(c) },
            cote(c.cotation, voies.get(c.voie)),
            h('span', {}, h('span', { class: 'nom' }, c.nom), h('span', { class: 'petit doux' }, c.lieu), c.note && h('span', { class: 'note' }, c.note)),
            h('span', { class: 'etat' }, STYLES[c.style]))))));
      }));
  };

  const pageAFaire = () => {
    const prevues = new Set(carnet.afaire.filter(id => voies.has(id)));
    if (!prevues.size) return h('section', { class: 'vide' },
      h('h2', {}, 'Rien de prévu pour l\'instant'),
      h('p', {}, 'Ouvrez une voie et choisissez « Mettre à faire » : elle apparaîtra ici, et en pointillés sur la paroi.'),
      h('a', { class: 'btn', href: '#falaises' }, 'Choisir une voie'));
    return h('section', {}, topo.secteurs.map((x, i) => {
      const vs = x.voies.filter(v => prevues.has(v.id));
      return vs.length > 0 && h('div', { class: 'bloc' }, h('div', { class: 'titre' }, h('h2', {}, x.nom),
        h('button', { type: 'button', class: 'lien', onclick: () => { secteur = i; aller('falaises'); } }, 'Voir la paroi')),
        h('ul', { class: 'voies' }, vs.map(v => ligne(v))));
    }));
  };

  // --- sauvegarde ---
  const contenu = () => JSON.stringify({ carnet: 1, topo: carnet.topo, croix: carnet.croix, afaire: carnet.afaire }, null, 1);
  const sauve = () => { carnet.sauve = { date: ilYa(0) }; garder(0); afficher(); };
  const cadre = self !== self.top || location.hostname.endsWith('claudeusercontent.com');   // aperçu en ligne : téléchargements bloqués
  const pageSauvegarde = () => {
    const aGarder = carnet.croix.length + carnet.afaire.length > 0;
    const entree = h('input', { type: 'file', id: 'fichier', accept: '.json,application/json', onchange: async e => { const f = e.target.files[0]; if (f) importer(await f.text()); } });
    const colle = h('textarea', { id: 'colle', rows: 3 });
    return h('section', {},
      h('div', { class: 'bloc' }, h('h2', {}, 'Mettre le carnet à l\'abri'),
        h('p', {}, 'Le carnet n\'existe que dans ce navigateur. Si vous effacez ses données ou changez de téléphone, seule une copie permet de le retrouver.'),
        h('p', {}, h('strong', {}, !aGarder ? 'Le carnet est vide.' : !carnet.sauve ? 'Aucune copie pour l\'instant.'
          : `Dernière copie : ${enClair(carnet.sauve.date)}. ` + (carnet.modifs ? `${pl(carnet.modifs, 'changement', 'changements')} depuis.` : 'Rien n\'a changé depuis.'))),
        aGarder && h('div', { class: 'rang' },
          !cadre && h('button', { type: 'button', class: 'plein', onclick: () => {
            const url = URL.createObjectURL(new Blob([contenu()], { type: 'application/json' }));
            h('a', { href: url, download: `carnet-${ilYa(0)}.json` }).click();
            setTimeout(() => URL.revokeObjectURL(url), 10000); sauve();
          } }, 'Enregistrer un fichier'),
          h('button', { type: 'button', class: cadre && 'plein', onclick: async () => {
            try { await navigator.clipboard.writeText(contenu()); sauve(); avis('Carnet copié. Collez-le dans une note ou un message à vous-même.'); } catch { avis('La copie a été refusée par le navigateur.'); }
          } }, 'Copier le carnet')),
        cadre && h('p', { class: 'petit doux' }, 'L\'enregistrement en fichier ne marche pas dans cet aperçu en ligne.')),
      h('div', { class: 'bloc' }, h('h2', {}, 'Reprendre une copie'),
        h('p', {}, 'Les croix de la copie s\'ajoutent aux vôtres. Rien n\'est effacé.'),
        h('label', {}, 'Fichier du carnet', entree),
        h('label', {}, 'Ou texte copié', colle),
        h('div', { class: 'rang' }, h('button', { type: 'button', onclick: () => importer(colle.value) }, 'Reprendre le texte'))),
      (aGarder || carnet.topo) && h('div', { class: 'bloc' }, h('h2', {}, 'Repartir de zéro'),
        h('div', { class: 'rang' }, h('button', { type: 'button', onclick: e => {
          const b = e.currentTarget;
          if (!b.dataset.sur) { b.dataset.sur = '1'; b.textContent = 'Toucher encore pour tout effacer'; return; }
          const avant = carnet; carnet = vierge(); garder(0); aller('falaises');
          avis('Carnet effacé.', ['Annuler', () => { carnet = avant; garder(0); afficher(); }]);
        } }, 'Effacer le carnet'))));
  };
  const importer = brut => {
    let o = null;
    try { o = lireCarnet(JSON.parse(brut)); } catch { /* pas du JSON */ }
    if (!o) { avis('Ce n\'est pas une copie de carnet. Vérifiez que le texte est complet.'); return; }
    const par = new Map(carnet.croix.map(c => [c.id, c]));
    let n = 0;
    for (const c of o.croix) { const a = par.get(c.id); if (!a) n++; if (!a || c.maj > a.maj) par.set(c.id, c); }
    carnet.croix = [...par.values()];
    carnet.afaire = [...new Set([...carnet.afaire, ...o.afaire])];
    carnet.topo ||= o.topo;
    garder(); afficher();
    avis(n ? `${pl(n, 'croix ajoutée', 'croix ajoutées')}.` : 'Toutes ces croix étaient déjà dans le carnet.');
  };

  // --- fiches ---
  const ouvrir = (...contenu) => { fiche.replaceChildren(...contenu.filter(Boolean)); if (!fiche.open) fiche.showModal(); fiche.scrollTop = 0; };
  const entete = (titre, sous) => h('div', { class: 'titre' }, h('div', {}, h('h2', { id: 'fiche-titre' }, titre), sous && h('p', { class: 'doux' }, sous)),
    h('button', { type: 'button', onclick: () => fiche.close() }, 'Fermer'));
  fiche.addEventListener('click', e => { if (e.target === fiche) fiche.close(); });   // toucher à côté ferme

  const ouvrirVoie = id => {
    const v = voies.get(id), cs = croixDe(id), deja = cs.some(c => ENCHAINEE.includes(c.style)), prevue = carnet.afaire.includes(id);
    const choix = deja ? ['refaite', 'moulinette', 'essai'] : ['avue', 'flash', 'travail', 'moulinette', 'essai'];
    ouvrir(entete(v.nom, [v.longueurs ? v.longueurs.join(' → ') : v.cotation, v.metres && `${v.metres} m`, v.secteur].filter(Boolean).join(', ')),
      v.texte && h('p', {}, v.texte),
      cs.length > 0 && h('ul', { class: 'liste' }, cs.map(c => h('li', {}, h('button', { type: 'button', class: 'lien', onclick: () => ouvrirCroix(c) }, `${STYLES[c.style]}, ${enClair(c.date)}`), c.note && h('span', { class: 'note' }, c.note)))),
      h('h3', {}, deja ? 'Encore aujourd\'hui ?' : 'Aujourd\'hui, je l\'ai faite…'),
      h('div', { class: 'styles' }, choix.map(k => h('button', { type: 'button', class: ENCHAINEE.includes(k) && 'plein', onclick: () => cocher(v, k) }, STYLES[k]))),
      h('div', { class: 'rang' }, h('button', { type: 'button', class: 'lien', onclick: () => ouvrirCroix(null, v) }, 'Un autre jour'),
        (!deja || prevue) && h('button', { type: 'button', class: 'lien', onclick: () => {
          carnet.afaire = prevue ? carnet.afaire.filter(x => x !== id) : [...carnet.afaire, id];
          garder(); fiche.close(); afficher(); avis(prevue ? 'Retirée des voies à faire.' : 'Ajoutée aux voies à faire.');
        } }, prevue ? 'Retirer de « À faire »' : 'Mettre à faire')));
  };
  const depuis = v => ({ voie: v.id, nom: v.nom, cotation: v.cotation, lieu: `${v.secteur}, ${topo.falaise}` });
  // enregistre une croix ; une voie enchaînée n'est plus à faire. Rend de quoi annuler.
  const inscrire = c => {
    const avant = { croix: carnet.croix, afaire: carnet.afaire }, etait = c.voie && etat(c.voie);
    carnet.croix = [...carnet.croix.filter(x => x.id !== c.id), { ...c, maj: Date.now() }];
    if (ENCHAINEE.includes(c.style)) carnet.afaire = carnet.afaire.filter(x => x !== c.voie);
    garder(); fiche.close();
    neuve = c.voie && etait !== 'faite' && etat(c.voie) === 'faite' ? c.voie : '';
    afficher(); neuve = '';
    navigator.storage?.persist?.().catch(() => {});   // demande au navigateur de ne pas effacer le carnet
    return () => { Object.assign(carnet, avant); garder(); afficher(); };
  };
  const cocher = (v, style) => {
    const c = { id: nouvelId(), date: ilYa(0), style, note: '', ...depuis(v) };
    const annuler = inscrire(c);
    avis(`${v.nom} : ${STYLES[style].toLowerCase()}.`, ['Ajouter une note', () => ouvrirCroix(carnet.croix.find(x => x.id === c.id))], ['Annuler', annuler]);
  };
  // c : la croix à modifier ; sans elle, une nouvelle, sur la voie v du topo ou hors topo
  const ouvrirCroix = (c, v) => {
    const base = c || (v ? depuis(v) : { voie: '', nom: '', cotation: '', lieu: '' }), libre = !base.voie;
    const champ = (nom, id, attrs) => h('label', {}, nom, h('input', { id, name: id, ...attrs }));
    const f = h('form', { onsubmit: e => {
      e.preventDefault();
      const d = Object.fromEntries(new FormData(f));
      const annuler = inscrire({ id: c ? c.id : nouvelId(), voie: base.voie, date: d.date, style: d.style, note: d.note.trim(),
        nom: libre ? d.nom.trim() : base.nom, cotation: libre ? d.cotation.trim() : base.cotation, lieu: libre ? d.lieu.trim() : base.lieu });
      avis(c ? 'Croix modifiée.' : 'Croix ajoutée.', ['Annuler', annuler]);
    } },
      libre && champ('Nom de la voie', 'nom', { value: base.nom, required: true, pattern: '.*\\S.*', maxlength: 200 }),
      libre && h('div', { class: 'deux' }, champ('Cotation', 'cotation', { value: base.cotation, maxlength: 20 }), champ('Lieu', 'lieu', { value: base.lieu, maxlength: 300 })),
      h('div', { class: 'deux' }, champ('Date', 'date', { type: 'date', value: c ? c.date : ilYa(v ? 1 : 0), max: ilYa(0), required: true }),
        h('label', {}, 'Style', h('select', { id: 'style', name: 'style' }, Object.entries(STYLES).map(([k, n]) => h('option', { value: k, selected: k === (c ? c.style : 'avue') }, n))))),
      h('label', {}, 'Note', h('textarea', { id: 'note', name: 'note', maxlength: 2000, value: c ? c.note : '' })),
      h('div', { class: 'rang' }, h('button', { class: 'plein' }, c ? 'Enregistrer' : 'Ajouter la croix'),
        c && h('button', { type: 'button', class: 'lien', onclick: () => {
          const avant = carnet.croix;
          carnet.croix = avant.filter(x => x.id !== c.id); garder(); fiche.close(); afficher();
          avis('Croix supprimée.', ['Annuler', () => { carnet.croix = avant; garder(); afficher(); }]);
        } }, 'Supprimer')));
    ouvrir(entete(libre && !c ? 'Une voie hors topo' : base.nom, libre ? '' : [base.cotation, base.lieu].filter(Boolean).join(', ')), f);
  };

  let minuterie = 0;
  const avis = (texte, ...actions) => {
    clearTimeout(minuterie);
    $('avis').replaceChildren(h('span', {}, texte), ...(actions.length ? [h('span', { class: 'rang' }, actions.map(([n, f]) => h('button', { type: 'button', onclick: () => { $('avis').replaceChildren(); f(); } }, n)))] : []));
    minuterie = setTimeout(() => $('avis').replaceChildren(), actions.length ? 9000 : 5000);
  };

  // Un carnet fictif, pour voir l'ensemble sans tout saisir.
  const exemple = () => {
    const x = (id, jours, style, note = '') => ({ id: nouvelId(), date: ilYa(jours), style, note, maj: Date.now(), ...depuis(voies.get('demo/' + id)) });
    const M = 'mur-echauffement/voie-', P = 'pilier-vigie/voie-';
    carnet = { ...vierge(), topo: true, afaire: ['demo/' + M + 6, 'demo/' + P + 3], croix: [
      x(M + 1, 34, 'avue'), x(M + 2, 34, 'avue'), x(M + 3, 34, 'flash', 'La fissure avale les mains.\nCamille m\'a tout soufflé d\'en bas.'),
      x(M + 5, 34, 'essai', 'Le petit toit, encore lui.'),
      x(P + 1, 20, 'avue', 'Première grande voie en tête sur les trois longueurs. Vent au deuxième relais.'), x(P + 4, 20, 'avue'),
      { id: nouvelId(), voie: '', date: ilYa(12), style: 'travail', nom: 'La voie du club', cotation: '6b', lieu: 'Salle, mur de 15 m', note: '', maj: Date.now() },
      x(M + 5, 6, 'travail', 'Cinquième essai. Il fallait monter le pied droit plus tôt.'), x(M + 4, 6, 'flash')] };
    garder(0); afficher(); avis('Carnet d\'exemple. Il s\'efface depuis « Sauvegarde ».');
  };

  // --- pages et démarrage ---
  const PAGES = { falaises: pageFalaises, carnet: pageCarnet, 'a-faire': pageAFaire, sauvegarde: pageSauvegarde };
  const aller = p => { if (location.hash === '#' + p) afficher(); else location.hash = p; };
  let derniere = '';
  const afficher = () => {
    const p = Object.hasOwn(PAGES, location.hash.slice(1)) ? location.hash.slice(1) : 'falaises';
    for (const a of document.querySelectorAll('nav a')) if (a.hash === '#' + p) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    const focus = document.activeElement?.id;
    vue.replaceChildren(...[
      illisible && h('p', { class: 'alerte' }, 'Le carnet enregistré n\'a pas pu être lu. Il est gardé à part dans ce navigateur, et un nouveau carnet commence.'),
      !durable && h('p', { class: 'alerte' }, 'Ce navigateur refuse d\'enregistrer : le carnet disparaîtra à la fermeture. Faites une copie depuis « Sauvegarde ».'),
      PAGES[p]()].filter(Boolean));
    if (p !== derniere) { scrollTo(0, 0); derniere = p; } else if (focus) $(focus)?.focus({ preventScroll: true });
  };
  addEventListener('hashchange', () => { if (fiche.open) fiche.close(); if (topo) afficher(); });
  addEventListener('storage', e => { if (e.key === CLE && topo) { charger(); if (!fiche.open) afficher(); } });   // autre onglet

  charger();
  fetch('demo/topo.json').then(r => { if (!r.ok) throw new Error(r.status); return r.json(); }).then(t => {
    topo = t;
    voies = new Map(t.secteurs.flatMap(x => x.voies.map(v => [v.id, { ...v, secteur: x.nom }])));
    afficher();
  }).catch(e => {
    console.error(e);
    vue.replaceChildren(h('p', { class: 'alerte' }, 'Le topo n\'a pas pu être chargé. Le carnet doit être servi par un serveur web (voir README.md), pas ouvert comme un fichier.'));
  });
  if ('serviceWorker' in navigator && !cadre) navigator.serviceWorker.register('sw.js').catch(() => {});
}
