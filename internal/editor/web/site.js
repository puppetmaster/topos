'use strict';
/* Page « Site » (/edit/_site/<site>) : nom, description (Markdown), accès, position, panorama et
   ordre des secteurs d'un site d'escalade (sites/<site>/site.yaml). Chargée après topo.js (qui
   fournit fld, card, mount, pickImage, mdNode, orderList, parseCoord, thumb…) ; s'inscrit dans PAGES.
   Lecture : GET /api/site/<site>. Écriture : POST /api/site/<site> (JSON), date en chaîne.
   Topo hérité (un site implicite) : les métadonnées sont dans topo.yaml (page Topo) ; la page est en
   lecture seule, avec le bouton « Convertir au format à sites ».
   Aucun innerHTML : tout le DOM est construit par h(). */

// Numéros des secteurs placés sur l'image de l'affiche (at : identifiant -> [x, y] en fractions), dans l'ordre du site.
function posterPins(sectors, at, cur) {
  return sectors.map((s, i) => at[s.slug] ? h('span', { class: 'posterpin' + (s.slug === cur ? ' cur' : ''), style: `left:${at[s.slug][0] * 100}%;top:${at[s.slug][1] * 100}%`, 'aria-hidden': 'true' }, String(i + 1)) : null).filter(Boolean);
}
// Fenêtre « Placer les secteurs » : on choisit un secteur, on touche la falaise ; le suivant sans place vient tout seul.
// L'image, plus large que l'écran, défile. Résout les places, ou null (annulé).
async function placeSectors(url, sectors, from) {
  const at = JSON.parse(JSON.stringify(from));
  for (const k of Object.keys(at)) if (!sectors.some(s => s.slug === k)) delete at[k]; // secteur disparu du site
  let cur = (sectors.find(s => !at[s.slug]) || sectors[0] || {}).slug;
  const pins = h('div', { class: 'posterpins' }), chips = h('div', { class: 'posterchips', role: 'radiogroup', 'aria-label': tr('Secteur à placer') }), hint = h('p', { class: 'note', 'aria-live': 'polite' });
  const paint = () => {
    pins.replaceChildren(...posterPins(sectors, at, cur));
    chips.replaceChildren(...sectors.map((s, i) => h('button', { class: 'btn sm' + (at[s.slug] ? ' done' : ''), type: 'button', role: 'radio', 'aria-checked': String(s.slug === cur), onclick: () => { cur = s.slug; paint(); } },
      h('b', null, String(i + 1)), ' ' + s.name)));
    const s = sectors.find(x => x.slug === cur);
    hint.textContent = s ? tr('Touchez la falaise au milieu du secteur « {0} ».', s.name) : '';
    const c = chips.querySelector('[aria-checked=true]'); if (c) c.scrollIntoView({ block: 'nearest', inline: 'center' });
  };
  const img = h('img', { src: coverImgURL(url, 2048), alt: tr('Vue de la falaise'), draggable: false });
  const pic = h('div', { class: 'posterpic', onclick: ev => {
    const b = img.getBoundingClientRect(), v = (x, o, n) => Math.round(Math.max(0, Math.min(1, (x - o) / n)) * 1e4) / 1e4;
    if (!cur || !b.width) return;
    at[cur] = [v(ev.clientX, b.left, b.width), v(ev.clientY, b.top, b.height)];
    const i = sectors.findIndex(s => s.slug === cur), next = [...sectors.slice(i + 1), ...sectors.slice(0, i)].find(s => !at[s.slug]);
    if (next) cur = next.slug;
    paint();
  } }, img, pins);
  paint();
  const ok = await dialog({ title: tr('Placer les secteurs'), wide: true, sticky: true, cls: 'posterdlg', confirm: tr('Terminé'), body: [hint, chips, h('div', { class: 'posterscroll' }, pic),
    h('button', { class: 'btn sm', type: 'button', onclick: () => { delete at[cur]; paint(); } }, tr('Retirer ce numéro'))] });
  return ok ? at : null;
}

PAGES['site-infos'] = async function siteInfosPage(slug) {
  const app = $('#app');
  app.className = '';
  const fail = msg => errorPage(tr('Site indisponible'), msg, null, { active: 'sites', label: tr('Sites'), href: '/edit/sites' });
  if (!slug) { fail(tr('Site non précisé')); return; }
  let meta;
  try { meta = await api(siteAPI(slug)); } catch (e) { fail(tr('Site introuvable : ') + slug + ' (' + e.message + ')'); return; }

  // ----- état -----
  let F, savedJSON = '', savedKey = '', savedF = null, sending = false, seq = 0;
  let mtime = '';
  const lim = meta.limits;
  const el = {};
  const FE = Autosave.fieldErrors(), errSlot = FE.slot; // messages d'erreur des champs (clés de errs)
  const hist = Autosave.history({ get: () => JSON.stringify(F), restore, onCommit: () => refreshUI() });
  const errs = {};
  const implicit = () => meta.implicit;

  const formFrom = m => ({
    name: m.name, description: m.description || '', approach: m.approach || '', warning: m.warning || '', draft: !!m.draft,
    lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
    parking: geoText(m.parking), foot: geoText(m.foot), trail: m.trail || [],
    panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
    panoAnnots: m.panorama ? m.panorama.annotations || [] : [],
    thumbImage: m.thumb ? m.thumb.image : '', thumbURL: m.thumb ? m.thumb.url : '',
    coverImage: m.cover ? m.cover.image : '', coverURL: m.cover ? m.cover.url : '', coverDesign: m.cover_design || {},
    poster: m.poster ? { image: m.poster.image, url: m.poster.url, credit: m.poster.credit, style: m.poster.style, sectors: m.poster.sectors || {} } : null,
  });
  siteMTimeSink = d => { mtime = d; if (meta) meta.mtime = d; }; // pages du site (pages.js)
  function adopt(m) {
    meta = m; mtime = m.mtime;
    F = formFrom(m);
    savedJSON = JSON.stringify(F); hist.reset(savedJSON);
    savedF = JSON.parse(savedJSON); savedKey = JSON.stringify(bodyFrom(savedF));
  }
  // Contenu de la page tel qu'envoyé à l'enregistrement (sans la date) à partir de f : sert aussi à l'aperçu PDF du brouillon.
  function bodyFrom(f) {
    return {
      name: f.name, description: f.description, approach: f.approach, warning: f.warning, draft: !!f.draft,
      location: f.lat.trim() !== '' ? { lat: parseCoord(f.lat), lon: parseCoord(f.lon) } : null,
      parking: geoBody(f.parking), foot: geoBody(f.foot), trail: f.trail,
      panorama: f.panoImage ? { image: f.panoImage, caption: f.panoCaption, annotations: annotClean(f.panoAnnots) } : null,
      thumb: f.thumbImage, cover: f.coverImage, cover_design: f.coverDesign || {},
      poster: f.poster ? { image: f.poster.image, credit: f.poster.credit, style: f.poster.style, sectors: f.poster.sectors } : null,
    };
  }
  adopt(meta);

  // ----- historique (instantanés ; une séance de saisie = un point) -----
  function commit() { hist.commit(); }
  function changed(now) {
    hist.changed(now);
    validate(); refreshUI();
  }
  function restore(snap) {
    F = JSON.parse(snap);
    buildBody(); validate(); refreshUI();
  }
  const undo = () => hist.undo(), redo = () => hist.redo();

  // ----- validation (miroir de model.SiteEdit ; le serveur reste l'autorité) -----
  function validate() {
    for (const k of Object.keys(errs)) delete errs[k];
    if (F.name.trim() === '') errs.name = tr('Le nom du site est obligatoire.');
    const la = F.lat.trim(), lo = F.lon.trim();
    if (la !== '' || lo !== '') {
      const a = parseCoord(la), b = parseCoord(lo);
      if (la === '' || lo === '') errs.lat = tr('Renseignez la latitude et la longitude, ou videz les deux.');
      else if (!(a >= -90 && a <= 90)) errs.lat = tr('Latitude : un nombre entre −90 et 90.');
      else if (!(b >= -180 && b <= 180)) errs.lon = tr('Longitude : un nombre entre −180 et 180.');
    }
    for (const k of ['parking', 'foot']) { const e = geoErr(F[k]); if (e) errs[k] = e; }
    FE.paint(errs);
  }
  function textField(key, label, o) {
    o = o || {};
    // o.note : sous le champ (ce qui évite une erreur) ; o.tip : en infobulle (le reste)
    const inp = h('input', { type: 'text', value: F[key], maxlength: o.max, placeholder: o.placeholder || '', title: o.tip || null, autocomplete: 'off', spellcheck: o.spell !== false, disabled: implicit(),
      oninput: () => { F[key] = inp.value; changed(); } });
    return h('div', null, fld(label, inp), errSlot(key, inp), o.note ? h('p', { class: 'note' }, o.note) : null);
  }

  // ----- cartes -----
  const convertNote = () => h('p', { class: 'note' }, tr('Disponible après la conversion au format à sites.'));
  // Site en construction : publié seulement nommé, grisé, sans aucune de ses pages (l'aperçu le montre en entier)
  function draftField() {
    if (implicit()) return null;
    const cb = h('input', { type: 'checkbox', id: 'site-draft', checked: !!F.draft, onchange: () => { F.draft = cb.checked; changed(true); el.draftNote.update(); } });
    el.draftNote = mount(() => h('p', { class: 'note' + (F.draft ? ' warn' : '') }, F.draft
      ? tr('Ce site est en construction : le site web et les PDF publiés le nomment, grisé, sans lien ni aucune de ses pages. L\'aperçu de l\'éditeur le montre en entier.')
      : tr('Cochez pour préparer ce site sans le publier : il reste nommé, grisé et non consultable.')));
    return h('div', { class: 'draftfield' }, h('label', { class: 'chk' }, cb, tr(' Site en construction (brouillon)')), el.draftNote);
  }
  function identityCard() {
    return card(tr('Identité'), draftField(),
      implicit()
        ? h('div', null, fld(tr('Nom du site'), h('input', { type: 'text', value: F.name, disabled: true })),
          h('p', { class: 'note' }, tr('Un topo de l\'ancien format n\'a qu\'un site, qui porte le titre du topo : '), h('a', { href: topoURL(CTX.topo, '_infos') }, tr('le modifier dans les informations du topo')), '.'))
        : textField('name', tr('Nom du site'), { max: lim.name, tip: tr('Le nom change à l\'écran, pas l\'adresse de la page.') }),
      implicit()
        ? h('div', null, fld(tr('Accès'), h('input', { type: 'text', disabled: true })), convertNote())
        : textField('approach', tr('Accès'), { max: lim.approach, placeholder: tr('ex. 5 min depuis le parking du Moulin'), tip: tr('Marche d\'approche, parking.') }),
      implicit()
        ? h('div', null, fld(tr('Interdiction / avertissement'), h('input', { type: 'text', disabled: true })), h('p', { class: 'note' }, tr('Ce topo est dans l\'ancien format : l\'avertissement du site est disponible après la conversion. Écrivez-le en attendant sur le secteur.')))
        : textField('warning', tr('Interdiction / avertissement'), { max: lim.warning, placeholder: tr('ex. Falaise fermée pour travaux jusqu\'au 30/06.'), note: tr('Affiché en rouge en haut de chaque secteur, dans le PDF et la page web.') }));
  }
  function locationCard() {
    const mk = (key, label, ph) => {
      const i = h('input', { type: 'text', inputMode: 'decimal', value: F[key], placeholder: ph, autocomplete: 'off', 'aria-label': label, disabled: implicit(),
        oninput: () => { F[key] = i.value; changed(); el.osm.update(); } });
      return i;
    };
    const lat = mk('lat', tr('Latitude'), 'ex. 47.10'), lon = mk('lon', tr('Longitude'), 'ex. 4.78');
    el.osm = mount(() => {
      const a = parseCoord(F.lat), b = parseCoord(F.lon);
      if (errs.lat || errs.lon || !(a >= -90 && a <= 90) || !(b >= -180 && b <= 180)) return h('span', { class: 'note' }, tr('Renseignez les deux coordonnées pour voir le lieu.'));
      return h('a', { class: 'btn sm', href: `https://www.openstreetmap.org/?mlat=${a.toFixed(5)}&mlon=${b.toFixed(5)}#map=14/${a.toFixed(5)}/${b.toFixed(5)}`, target: '_blank', rel: 'noopener noreferrer' }, tr('Voir sur OpenStreetMap ↗'));
    });
    return card(tr('Position'),
      h('div', { class: 'row2' }, fld(tr('Latitude (°)'), lat), fld(tr('Longitude (°)'), lon)),
      errSlot('lat', lat), errSlot('lon', lon),
      implicit()
        ? h('p', { class: 'note' }, tr('La position de ce topo se règle dans la '), h('a', { href: topoURL(CTX.topo, '_infos') }, tr('informations du topo')), '.')
        : h('p', { class: 'note' }, tr('Degrés décimaux (ex. 47.10). Videz les deux champs pour retirer la position.')),
      h('div', { class: 'geobtns' }, latLonMapButton(() => F, lat, lon, changed, () => el.osm.update(), implicit()), el.osm));
  }
  // sentier d'approche : tracé sur la carte, ou importé d'une trace GPX (application de randonnée) allégée dans la page ; le
  // fichier n'est pas envoyé
  function trailField() {
    const file = h('input', { type: 'file', accept: '.gpx,application/gpx+xml', hidden: true, id: 'f-trail-file', onchange: async () => {
      const f = file.files[0]; file.value = '';
      if (!f) return;
      try {
        const pts = GeoMath.simplify(gpxPoints(await f.text()), TRAIL_MAX);
        if (pts.length < 2) throw new Error(tr('aucune trace dans ce fichier'));
        F.trail = pts; changed(true); box.update();
      } catch (e) { toast(tr('Sentier non importé : ') + e.message, 'err'); }
    } });
    const box = mount(() => [
      h('p', { class: 'note', id: 'f-trail-state' }, F.trail.length ? tr('Sentier : {0}, {1} points.', fmtDist(GeoMath.length(F.trail)), F.trail.length)
        : tr('Tracez la marche du parking à la falaise sur la carte, ou importez le fichier GPX d\'une application de randonnée. Les visiteurs la retrouvent dans le fichier GPX du site.')),
      h('div', { class: 'geobtns' },
        h('button', { class: 'btn sm', type: 'button', id: 'f-trail-map', onclick: async () => {
          const pts = await drawTrailOnMap({ trail: F.trail, near: knownPoints(F, ''), max: TRAIL_MAX });
          if (pts) { F.trail = pts; changed(true); box.update(); }
        } }, F.trail.length ? tr('Modifier sur la carte…') : tr('Tracer sur la carte…')),
        h('button', { class: 'btn sm', type: 'button', id: 'f-trail-add', onclick: () => file.click() }, F.trail.length ? tr('Remplacer par un GPX…') : tr('Importer un fichier GPX…')),
        F.trail.length ? h('button', { class: 'btn sm', type: 'button', id: 'f-trail-rev', title: tr('Du parking vers la falaise'), onclick: () => { F.trail = F.trail.slice().reverse(); changed(true); box.update(); } }, tr('Inverser le sens')) : null,
        F.trail.length ? h('button', { class: 'btn sm', type: 'button', id: 'f-trail-del', onclick: () => { F.trail = []; changed(true); box.update(); } }, tr('Retirer')) : null)]);
    return h('div', { class: 'trailfield' }, h('div', { class: 'fld' }, h('span', { class: 'lbl' }, tr('Sentier d\'approche'))), box, file);
  }
  // accès : parking de départ et pied de la falaise (un champ « latitude, longitude » chacun)
  function accessCard() {
    const mk = (key, label, note) => geoField({ get: () => F, key, label, changed, errSlot, disabled: implicit(), note, near: () => knownPoints(F, key) });
    return card(tr('Accès'),
      mk('parking', tr('Parking'), tr('Point de départ de l\'approche : « latitude, longitude », choisi sur la carte ou collé. Videz le champ pour le retirer.')),
      mk('foot', tr('Pied de la falaise'), tr('Point d\'accès au pied de la falaise ; même format. Le PDF et la page web en tirent un itinéraire.')),
      implicit() ? null : trailField(),
      implicit() ? h('p', { class: 'note' }, tr('Le parking et le pied de ce topo se règlent dans les '), h('a', { href: topoURL(CTX.topo, '_infos') }, tr('informations du topo')), '.') : null);
  }
  // Vignette : l'image des cartes du site (accueil du topo) ; aucune = la première photo de ses secteurs
  function thumbCard() {
    el.thumb = mount(() => {
      const has = F.thumbImage !== '';
      return [
        h('div', { class: 'imgrow' },
          h('div', { class: 'imgprev' }, has && F.thumbURL ? h('img', { src: thumb(F.thumbURL), alt: tr('Vignette du site') }) : h('span', { class: 'note' }, tr('automatique'))),
          h('div', { class: 'imginfo' },
            h('strong', null, tr('Vignette')),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm', id: 'thumb-pick', onclick: async () => {
                const r = await pickImage('thumb', F.thumbImage, slug);
                if (r === null) return;
                if (r === 'none') { F.thumbImage = ''; F.thumbURL = ''; } else { F.thumbImage = r.path; F.thumbURL = r.url; }
                changed(true); el.thumb.update();
              } }, has ? tr('Changer…') : tr('Choisir…')),
              has ? h('button', { class: 'btn sm', onclick: () => { F.thumbImage = ''; F.thumbURL = ''; changed(true); el.thumb.update(); } }, tr('Automatique')) : null))),
        h('p', { class: 'note' }, has ? tr('Image des cartes du site sur l\'accueil du topo et dans son en-tête.') : tr('Sans choix, la première photo de ses secteurs. Choisissez n\'importe quelle image du site (photo, illustration, panorama…).')),
      ];
    });
    return card(tr('Vignette'), el.thumb);
  }
  // Couverture du site : image (rien n'y est écrit) et textes composés (coverEditor). Elle ouvre le site dans le PDF du
  // topo complet et fait la couverture du PDF du site seul ; sans elle, le PDF du site a une couverture générée.
  function coverCard() {
    el.cover = mount(() => {
      const d = F.coverDesign || {};
      const has = F.coverImage !== '' || (d.texts || []).length > 0 || !!d.color;
      const compose = async () => {
        const r = await coverEditor({ title: tr('Couverture du site'), image: F.coverImage ? { path: F.coverImage, url: coverImgURL(F.coverURL, 1600) } : null,
          aspect: meta.cover_aspect, design: F.coverDesign, defaultText: F.name, site: slug });
        if (r === null) return;
        F.coverDesign = r.design;
        if (!r.image) { F.coverImage = ''; F.coverURL = ''; } else if (r.image.path !== F.coverImage) { F.coverImage = r.image.path; F.coverURL = r.image.url; }
        changed(true); el.cover.update();
      };
      return [
        h('div', { class: 'imgrow covrow' },
          h('button', { class: 'cvprevbtn', title: tr('Composer la couverture'), 'aria-label': tr('Composer la couverture du site'), onclick: compose },
            coverThumb({ design: d, image: coverImgURL(F.coverURL, 480), aspect: meta.cover_aspect, generated: h('span', { class: 'note' }, tr('aucune')) })),
          h('div', { class: 'imginfo' },
            h('strong', null, tr('Couverture du site')),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm primary', onclick: compose }, tr('Composer…')),
              h('button', { class: 'btn sm', id: 'cover-pick', onclick: async () => {
                const r = await pickImage('cover', F.coverImage, slug);
                if (r === null) return;
                if (r === 'none') { F.coverImage = ''; F.coverURL = ''; } else { F.coverImage = r.path; F.coverURL = r.url; }
                changed(true); el.cover.update();
              } }, F.coverImage ? tr('Changer l\'image…') : tr('Image…')),
              has ? h('button', { class: 'btn sm danger', onclick: () => { F.coverImage = ''; F.coverURL = ''; F.coverDesign = {}; changed(true); el.cover.update(); } }, tr('Aucune')) : null))),
        h('p', { class: 'note' }, has ? tr('Elle ouvre le site dans le PDF du topo complet (une page pleine) et fait la couverture du PDF du site seul. Rien n\'est écrit sur l\'image : vos textes s\'ajoutent avec « Composer… ».')
          : tr('Aucune : le site s\'ouvre directement sur sa page de présentation ; son PDF à part a une couverture générée (ses photos et son nom).')),
      ];
    });
    return card(tr('Couverture'), el.cover);
  }
  function panoramaCard() {
    el.pano = mount(() => {
      const has = F.panoImage !== '';
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: !has || implicit(), placeholder: tr('Légende du panorama'), autocomplete: 'off', 'aria-label': tr('Légende du panorama'),
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      const clear = () => { F.panoImage = ''; F.panoURL = ''; F.panoCaption = ''; F.panoAnnots = []; changed(true); el.pano.update(); };
      return [
        h('div', { class: 'imgrow' },
          h('div', { class: 'imgprev' }, has && F.panoURL ? h('img', { src: thumb(F.panoURL), alt: tr('Panorama du site') }) : h('span', { class: 'note' }, tr('aucune'))),
          h('div', { class: 'imginfo' },
            h('strong', null, tr('Panorama')),
            implicit() ? null : h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm', id: 'pano-pick', onclick: async () => {
                const r = await pickImage('panorama', F.panoImage, slug);
                if (r === null) return;
                if (r === 'none') { clear(); return; }
                F.panoImage = r.path; F.panoURL = r.url; changed(true); el.pano.update();
              } }, has ? tr('Changer…') : tr('Choisir…')),
              has && F.panoURL ? annotPanoramaButton(F.panoURL, F.panoAnnots, l => { F.panoAnnots = l; changed(true); el.pano.update(); }) : null,
              has ? h('button', { class: 'btn sm danger', onclick: clear }, tr('Aucune')) : null))),
        fld(tr('Légende'), cap),
        implicit() ? h('p', { class: 'note' }, tr('Le panorama de ce topo se règle dans la '), h('a', { href: topoURL(CTX.topo, '_infos') }, tr('informations du topo')), '.') : null,
      ];
    });
    return card(tr('Panorama'), el.pano);
  }
  // Affiche du site : une page A3 à imprimer (parking, gîte, club). Rien n'est obligatoire : sans image, celle du panorama ;
  // les secteurs se placent sur l'image, au doigt.
  function posterCard() {
    el.poster = mount(() => {
      const p = F.poster, set = fn => { fn(); changed(true); el.poster.update(); };
      if (!p) return [h('p', { class: 'note' }, tr('Une page A3 à imprimer pour le parking, le gîte ou le club : la falaise et ses secteurs numérotés, leurs voies et cotations, les interdictions, l\'accès et le code QR du topo.')),
        h('button', { class: 'btn', id: 'poster-add', onclick: () => set(() => { F.poster = { image: '', url: '', credit: '', style: '', sectors: {} }; }) }, tr('Préparer une affiche'))];
      const url = p.url || F.panoURL, placed = meta.sectors.filter(s => p.sectors[s.slug]).length;
      const credit = h('input', { type: 'text', value: p.credit, maxlength: lim.caption, placeholder: tr('Auteur de l\'image'), autocomplete: 'off', oninput: () => { p.credit = credit.value; changed(); } });
      const style = h('select', { id: 'poster-style', onchange: () => set(() => { p.style = style.value; }) },
        h('option', { value: '', selected: p.style === '' }, tr('Photo, aux couleurs du topo')), h('option', { value: '1955', selected: p.style === '1955' }, tr('1955, pour un dessin à l\'encre')));
      return [
        url ? h('div', { class: 'posterview' }, h('img', { src: coverImgURL(url, 900), alt: tr('Image de l\'affiche') }), posterPins(meta.sectors, p.sectors)) : h('p', { class: 'note warn' }, tr('Aucune image : choisissez une vue d\'ensemble de la falaise. Sans elle, l\'affiche n\'a que la liste des secteurs.')),
        h('div', { class: 'imgbtns' },
          h('button', { class: 'btn sm', id: 'poster-pick', onclick: async () => {
            const r = await pickImage('page', p.image, slug);
            if (r === null) return;
            set(() => { if (r === 'none') { p.image = ''; p.url = ''; } else { p.image = r.path; p.url = r.url; } });
          } }, p.image ? tr('Changer l\'image…') : tr('Autre image…')),
          url ? h('button', { class: 'btn sm primary', id: 'poster-place', onclick: async () => {
            const r = await placeSectors(url, meta.sectors, p.sectors);
            if (r) set(() => { p.sectors = r; });
          } }, tr('Placer les secteurs…')) : null),
        h('p', { class: 'note' }, url ? tr('{0} sur {1} placés.', placed, meta.sectors.length) + (p.image ? '' : ' ' + tr('Image du panorama du site : préférez une vue sans texte écrit dessus.')) : null),
        fld(tr('Crédit de l\'image'), credit), fld(tr('Style'), style),
        h('div', { class: 'imgbtns' },
          fullPDFAvailable() && topo.typst ? h('button', { class: 'btn sm', id: 'poster-build', onclick: async () => { commit(); if (await AS.flush()) posterPDF(slug); else toast(tr('Pas enregistré : ') + (AS.reason() || tr('voir le bandeau')), 'warn'); } }, tr('Voir l\'affiche')) : null,
          h('button', { class: 'btn sm danger', id: 'poster-del', onclick: () => set(() => { F.poster = null; }) }, tr('Retirer'))),
        h('p', { class: 'note' }, tr('Publiée avec les PDF du topo, sur la page du site.')),
      ];
    });
    return card(tr('Affiche'), el.poster);
  }
  function convertCard() {
    return h('section', { class: 'tcard convert' }, h('h2', null, tr('Format du topo')),
      h('p', null, tr('Ce topo est dans l\'ancien format : il n\'a qu\'un seul site. Pour en décrire plusieurs, convertissez-le.')),
      h('div', { class: 'convertacts' },
        h('button', { class: 'btn primary', id: 'convert', onclick: async () => {
          const sl = await convertFlow({ isDirty: () => false });
          if (sl) { dropGuard(); location.href = siteURL(sl); }
        } }, tr('Convertir au format à sites')),
        h('span', { class: 'note' }, tr('Le plan est montré avant toute modification ; rien n\'est converti sans votre accord.'))));
  }

  // ----- description : même éditeur que les pages (mode visuel, mode avancé ; pages.js : docEditor) -----
  function descriptionCard() {
    el.desc = docEditor({ value: F.description, label: tr('Description du site'), readOnly: implicit(),
      placeholder: tr('Présentez le site : l\'ambiance, le rocher, les conseils…'),
      oninput: () => { F.description = el.desc.value(); changed(); } });
    return h('section', { class: 'tcard intro sitedesc' }, h('h2', null, tr('Description')),
      implicit() ? convertNote() : h('p', { class: 'note' }, tr('Affichée sur la page du site et dans le PDF. Même éditeur que les pages : « Mode avancé » montre le Markdown.')),
      el.desc.root);
  }

  function buildBody() {
    FE.clear();
    el.body.replaceChildren(
      // les pages ont leur onglet ; ordre et suppression du site : menu ⋯ de sa carte (page du topo, ou liste des sites)
      h('div', { class: 'tcol' }, implicit() ? convertCard() : null, identityCard(), implicit() ? null : thumbCard(), implicit() ? null : coverCard(), implicit() ? null : posterCard(),
        moreFold(tr('Position, accès et panorama…'), 'site.more', tr('Lieu sur la carte, parking et pied de la falaise, vue d\'ensemble.'), locationCard(), accessCard(), panoramaCard()),
        h('p', { class: 'note secmgmt', id: 'site-mgmt' }, tr('Ordre et suppression du site : '),
          h('a', { href: WS.standalone ? topoURL(CTX.topo) : '/edit/sites' }, WS.standalone ? tr('page du topo') : tr('liste des sites')), tr(' (menu ⋯ de sa carte).'))),
      descriptionCard());
  }

  // ----- enregistrement automatique (voir autosave.js) -----
  // Les champs invalides gardent leur dernière valeur enregistrée : le reste de la page s'enregistre quand même.
  function snapshot() {
    const f = { ...F }, problems = Object.values(errs);
    if (errs.name) f.name = savedF.name;
    if (errs.lat || errs.lon) { f.lat = savedF.lat; f.lon = savedF.lon; }
    if (errs.parking) f.parking = savedF.parking;
    if (errs.foot) f.foot = savedF.foot;
    const body = bodyFrom(f);
    return { key: JSON.stringify(body), body, problems, f };
  }
  async function send(snap, o) {
    sending = true; seq++;
    try {
      const body = JSON.stringify({ mtime, ...snap.body });
      const m = await api(siteAPI(slug), { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: Autosave.keepalive(o, body), body });
      mtime = m.mtime; meta = { ...meta, name: m.name, mtime: m.mtime };
      savedKey = snap.key; savedF = snap.f; savedJSON = JSON.stringify(snap.f);
      setBanner('');
      refreshTopo().catch(() => {}); // nom du site dans les listes
      api('/api/workspace').then(w => { WS = w; }).catch(() => {});
    } finally { sending = false; seq++; }
  }
  const AS = Autosave.create({
    readOnly: implicit, snapshot, saved: () => savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok' && i.state !== 'ro', tr('Informations'), meta.name, tr('Sites')); } },
    onConflict: () => CF.show(),
  });

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    el.undo.disabled = implicit() || !hist.canUndo();
    el.redo.disabled = implicit() || !hist.canRedo();
    el.titleName.textContent = meta.name;
    const cn = $('.crumbs li.lv-site .cname, .crumbs li.lv-site select option:checked'); if (cn) cn.textContent = meta.name;
    AS.touch();
  }
  function setBanner(msg, ...buttons) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, h('span', null, msg), ...buttons)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  const rebuild = () => { buildBody(); validate(); refreshUI(); };
  const CF = Autosave.conflicts({
    AS, banner: () => el.banner, name: 'site', mine: tr('de ce site'), reloaded: tr('Site rechargé'),
    load: () => api(siteAPI(slug)),
    reload: async m => { await refreshTopo(); adopt(m); },
    rebuild,
    diff: m => Autosave.diffFields(formFrom(m), F, { name: tr('Nom'), approach: tr('Accès'), warning: tr('Interdiction'), lat: tr('Latitude'), lon: tr('Longitude'), parking: tr('Parking'), foot: tr('Pied de la falaise'), trail: tr('Sentier d\'approche'), poster: tr('Affiche'), description: tr('Description'), panoImage: tr('Image du panorama'), panoCaption: tr('Légende du panorama'), thumbImage: tr('Vignette') }),
    keep: m => { mtime = m.mtime; savedKey = ''; },
    // sans modification en cours, la page suit le disque ; sinon l'utilisateur choisit
    external: async m => {
      if (m.mtime === mtime) return;
      if (!AS.hasUnsaved()) { await refreshTopo(); adopt(m); rebuild(); toast(tr('Site mis à jour : modifié ailleurs'), 'info'); } else AS.setConflict(tr('Le site a été modifié en dehors de cet écran.'));
    },
    token: () => (sending ? null : seq), idle: implicit, refresh: () => refreshUI(),
  });
  liveEvents('site:' + slug, CF.poll);

  const draftBody = () => bodyFrom(F);
  function pvDraft() {
    if (implicit()) return {};
    if (Object.keys(errs).length) return null;
    return { site: { slug, ...draftBody() } };
  }

  // ----- navigation et clavier -----
  const leave = Autosave.guardFor(AS, tr('de ce site'));
  const guard = href => { commit(); return leave(href); };
  const dropGuard = () => AS.drop();
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); commit(); AS.flush().then(ok => toast(ok ? tr('Enregistré') : tr('Pas enregistré : ') + (AS.reason() || tr('voir le bandeau')), ok ? '' : 'warn')); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); if (ev.shiftKey) redo(); else undo(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'y') { ev.preventDefault(); redo(); }
  });

  // ----- page -----
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.banner = h('div');
  el.body = h('div', { class: 'topobody sitebody' });
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'sites', guard, status: el.status, undo: el.undo, redo: el.redo, web: previewSitePath(slug),
      crumbs: siteCrumbs(slug, meta.name, tr('Informations'), guard), crumbExtra: previewWith(slug, guard), tabs: siteTabs(slug, 'infos'), tabsLabel: tr('Sections du site'),
      pv: PV.attach({ scope: () => 'front', draft: pvDraft }) }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? buildBanner(topo.buildError) : null,
      sharedBanner(slug),
      h('div', { class: 'pagehead lv-site sr' }, h('h1', null, el.titleName = h('span', { class: 'ptitle' }, meta.name))),
      el.body))));
  buildBody(); validate(); refreshUI();
  setTitle(false, tr('Informations'), meta.name, tr('Sites'));
};
