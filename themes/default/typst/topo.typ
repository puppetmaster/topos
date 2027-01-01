// Gabarit Typst du thème par défaut : lit data.json (écrit par `croquis build`).
#let data = json("data.json")

// ---- format et mesures -------------------------------------------------
#let a5 = data.paper == "a5"
#let land = data.orientation == "landscape"
#let (short, long) = if a5 { (148mm, 210mm) } else { (210mm, 297mm) }
#let pw = if land { long } else { short }
#let ph = if land { short } else { long }
// Allure du thème (theme.yaml, section pdf) ; valeurs par défaut pour un data.json ancien.
#let style = data.at("style", default: (:))
#let st-scale = style.at("scale", default: 1.0)
#let st-corners = style.at("corners", default: 4.5) * 1mm
#let st-ill-corners = style.at("illustration_corners", default: 0) * 1mm
#let st-titles = style.at("titles", default: "plain")
#let st-footer = style.at("footer", default: "pages")
#let k0 = if a5 { 0.78 } else { 1.0 }
#let k = k0 * st-scale                          // échelle des tailles de texte et des espacements
#let mg = style.at("margin", default: 12) * 1mm * k0
#let mg-bottom = mg + 3mm
// ---- impression (croquis build --print) ----------------------------------------
// data.print absent : PDF à l'écran. Sinon, part = "interior" (pages intérieures : fond perdu, marge de
// reliure côté dos, nombre de pages pair, sans couverture) ou "cover" (couverture à plat : 4e, dos, 1re).
#let print = data.at("print", default: none)
#let print-part = if print == none { "" } else { print.part }
#let bleed = if print == none { 0pt } else { print.bleed * 1mm }
#let bind = if print == none { 0pt } else { print.binding * 1mm }   // marge de reliure ajoutée côté dos
#let cw = pw - 2 * mg - bind                    // largeur utile
#let ch = ph - mg - mg-bottom                   // hauteur utile
#let gut = 8mm * k                              // gouttière entre colonnes
#let colw = (cw - gut) / 2

// ---- pages portrait dans un document paysage (pdf.portrait) ----------------
// Certaines pages (pdf.portrait : cover, intro, site, pages, stats, index) passent en vraies pages portrait quand le document
// est en paysage : la page elle-même change de format (le texte reste droit à l'écran, l'imprimante tourne la
// feuille) et son contenu continue sur autant de pages portrait qu'il faut (rien n'est jamais coupé).
#let portrait-kinds = style.at("portrait", default: none)
#let portrait-kinds = if portrait-kinds == none or print != none { () } else { portrait-kinds }   // imprimé : un seul format
#let want-portrait(kind) = land and kind in portrait-kinds
// zone utile d'une page portrait
#let cw-p = short - 2 * mg - bind
#let ch-p = long - mg - mg-bottom
// contenu sur des pages portrait (en-tête et pied de la page courante)
#let portrait-pages(body) = page(width: short, height: long, body)

// ---- couleurs et polices ----------------------------------------------
// Encre d'un texte : à l'imprimé, un gris ou un noir s'écrit en gris (la seule encre noire une fois en CMJN) et non en RVB,
// qui donnerait un mélange de quatre encres, flou au moindre décalage des plaques. Un presque noir devient noir plein.
#let ink(hex) = {
  let c = rgb(hex)
  if print == none { return c }
  let v = c.components(alpha: false).map(x => x / 100%)
  if calc.max(..v) - calc.min(..v) > 0.03 { return c }
  if calc.max(..v) < 0.25 { luma(0) } else { luma(v.at(1) * 100%) }
}
#let c-text = ink(data.colors.text)
#let c-muted = ink(data.colors.muted)
// Liseré d'un tracé ou d'un texte de couleur hex sur une photo : blanc pour une couleur foncée,
// presque noir pour une couleur claire (luminance WCAG > 0,45 : jaune, vert pomme, lilas, gris).
// Même règle que theme.HaloOn (site) et l'éditeur.
#let halo-of(hex) = {
  let lin(c) = { let v = c / 100%; if v <= 0.03928 { v / 12.92 } else { calc.pow((v + 0.055) / 1.055, 2.4) } }
  let (r, g, b, ..) = rgb(hex).components()
  if 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b) > 0.45 { rgb("#1a1a1a") } else { white }
}
#let c-accent = rgb(data.colors.accent)
#let c-badge = rgb(data.colors.badge)
// Interdictions et avertissements : couleur du thème (absente : data.json sans avertissement).
#let c-warn = rgb(data.colors.at("warning", default: "#b3001b"))
#let f-title = data.fonts.title
#let f-body = data.fonts.body
#let L = data.labels
// « 1 secteur », « 2 secteurs » : zéro est au singulier en français et en portugais (comme i18n.Plural).
#let counted(n, one, many) = str(n) + " " + if n == 1 or (n == 0 and data.lang in ("fr", "pt")) { one } else { many }
#let n-routes(n) = counted(n, L.at("route_one", default: "voie"), L.routes)

// Périmètre : absent = document complet ; sinon aperçu partiel de l'éditeur
// (`front` : couverture, présentation, crédits ; `sector` et `sample` : les
// pages du ou des secteurs fournis, sans numérotation).
#let scope = data.at("scope", default: "")
#let show-front = scope in ("", "front")
#let booklet = scope == "choices"                // fascicule des voies choisies : couverture et fiches seules
#let show-sectors = scope not in ("front", "page", "cover", "choices")
#let show-cover = (show-front or booklet) and print == none   // imprimé : la couverture est un fichier à part
#let show-index = scope == ""
// Topo à plusieurs sites : data.sites est présent (absent avec un seul site, le
// document est alors celui d'avant les sites).
#let sites = data.at("sites", default: ())
#let multi = sites.len() > 0
#let sec-key(e) = e.at("key", default: e.slug)   // ancre d'un secteur (unique dans le document)

#set document(title: data.title)
#set text(font: f-body, size: 9pt * k, lang: data.lang, fill: c-text)
#set par(justify: false, leading: 0.55em)
// imprimé : pas de liens cliquables (inutiles sur papier, interdits dans un PDF/X)
#show link: it => if print == none { it } else { it.body }

// ---- briques -----------------------------------------------------------
#let md(s) = eval(s, mode: "markup")
// meander (vendor/, voir vendor/README.md) : texte qui habille les images des pages, comme dans un journal
#import "vendor/meander/src/lib.typ" as meander

// mark : repère de position (voir el-mark), posé au début du texte du titre.
// Style (pdf.titles) : rule, filets de part et d'autre ; plain, texte seul ; band, bandeau d'accent ; frame, cadre noir et son ombre.
// Le titre est un vrai titre (balisé H1 dans le PDF, signet) ; son aspect reste celui du thème.
#let title-text(title, size, fill: none) = {
  show heading: it => it.body
  let t = text(font: f-title, weight: "bold", size: size * k, title)
  heading(level: 1, numbering: none, if fill == none { t } else { text(fill: fill, t) })
}
#let title-rule(title, size: 20pt, mark: none) = if st-titles == "plain" {
  align(center, { mark; title-text(title, size) })
} else if st-titles == "trail" {
  // marque des sentiers de grande randonnée : un trait blanc sur un trait rouge, devant le titre
  let bar(fill, sd) = polygon(fill: fill, stroke: if fill == white { 0.5pt + c-muted.transparentize(40%) } else { none },
    ..((0pt, 0.3mm), (5mm, 0pt), (10.5mm, 0.4mm), (10.8mm, 2.4mm), (5.5mm, 2.7mm), (0.2mm, 2.5mm)).map(((x, y)) => (x * k, y * k + calc.rem(sd, 3) * 0.1mm)))
  grid(columns: (auto, 1fr), column-gutter: 4mm * k, align: left + horizon,
    stack(spacing: 1.1mm * k, bar(white, 1), bar(c-accent, 2)),
    { mark; title-text(title, size * 1.15) })
} else if st-titles == "map" {
  block(width: 100%, stroke: (bottom: 1.2pt + c-text), inset: (bottom: 1.6mm * k), align(left, { mark; title-text(title, size * 1.1) }))
} else if st-titles == "poster" {
  // grand bandeau de la couleur d'accent, un disque (couleur des pastilles) qui en déborde à droite
  block(width: 100%, fill: c-accent, inset: (x: 5mm * k, top: 3.6mm * k, bottom: 3.2mm * k), clip: true, {
    place(top + right, dx: 5mm * k + 6mm * k, dy: -3.6mm * k - 12mm * k, circle(radius: 15mm * k, fill: c-badge))
    align(left, { mark; title-text(title, size * 1.2, fill: white) })
  })
} else if st-titles == "frame" {
  // cadre noir et son ombre portée, à gauche, comme le cartouche d'un vieux topo
  align(left, box(inset: (left: 1.3mm * k, top: 1.3mm * k), box(fill: c-text, move(dx: -1.3mm * k, dy: -1.3mm * k,
    box(fill: rgb(data.colors.background), stroke: 1.5pt * k + c-text, inset: (x: 4mm * k, top: 2.2mm * k, bottom: 2mm * k),
      { mark; title-text(upper(title), size * 0.95) })))))
} else if st-titles == "band" {
  block(width: 100%, fill: c-accent, radius: calc.min(st-corners, 2mm), inset: (x: 4mm * k, y: 1.6mm * k),
    align(center, { mark; title-text(title, size, fill: white) }))
} else {
  grid(
    columns: (1fr, auto, 1fr), column-gutter: 4mm, align: horizon,
    line(length: 100%, stroke: 0.9pt + c-accent),
    { mark; title-text(title, size) },
    line(length: 100%, stroke: 0.9pt + c-accent),
  )
}

// tracé à cheval sur deux niveaux (« 8c+/9a ») : de sa couleur, au pied, à celle du niveau du dessus ; les positions
// f.a et f.b sont des fractions de la photo (le parent du tracé), le long d'un seul de ses axes
#let fade-paint(c, f) = {
  let pos(v) = calc.max(0, calc.min(1, v)) * 100%
  let (lo, hi) = if f.a <= f.b { ((rgb(c), pos(f.a)), (rgb(f.color), pos(f.b))) } else { ((rgb(f.color), pos(f.b)), (rgb(c), pos(f.a))) }
  gradient.linear((lo.at(0), 0%), lo, hi, (hi.at(0), 100%), angle: if f.at("horizontal", default: false) { 0deg } else { 90deg }, relative: "parent", space: rgb)
}

// cotation écrite sur la photo : t(couleur, texte) dessine un bout de texte ; à cheval sur deux niveaux (to non none),
// « 8c+/ » est dans la première couleur et « 9a » dans la seconde
#let grade-ink(t, grade, c, to) = if to == none or not grade.contains("/") { t(c, grade) } else {
  let i = grade.position("/") + 1
  box({ t(c, grade.slice(0, i)); t(to, grade.slice(i)) })
}

// liseré d'une pastille de voie : sa couleur, ou pour une grande voie à plusieurs tranches de couleur, un dégradé de
// la longueur la plus facile (en bas) à la plus dure (en haut), de même pour une cotation à cheval sur deux niveaux ; le fond reste blanc
#let badge-paint(ln) = {
  let e = ln.at("badge_easy", default: none)
  if e == none { rgb(ln.color) } else { gradient.linear(rgb(ln.badge_hard), rgb(e), angle: 90deg, relative: "self") }
}

// cotation à cheval sur deux niveaux (« 8c+/9a », color_to) : dégradé d'une couleur à l'autre, de from à to ; sinon la
// couleur du niveau. angle : 0deg vers la droite, 270deg vers le haut
#let level-paint(r, from: 30%, to: 70%, angle: 0deg) = {
  let c2 = r.at("color_to", default: none)
  if c2 == none { rgb(r.color) } else {
    gradient.linear((rgb(r.color), 0%), (rgb(r.color), from), (rgb(c2), to), (rgb(c2), 100%), angle: angle, relative: "self", space: rgb)
  }
}
// la cotation écrite : t(couleur, texte) ; chaque moitié d'une cotation à cheval est lisible sur sa couleur
#let level-ink(r, t) = grade-ink(t, r.grade, ink(r.text), if r.at("text_to", default: none) == none { none } else { ink(r.text_to) })

// tab : posée sur un trait de sa couleur, dans lequel elle se fond (coins du bas droits)
#let grade-badge(r, size: 7.8pt, tab: false) = box(
  fill: level-paint(r), radius: if tab { (top: 1.1mm) } else { 1.1mm }, inset: (x: 1.6mm, y: 0.7mm),
  level-ink(r, (c, body) => text(fill: c, weight: "bold", size: size * k, body)),
)

// ---- accès : coordonnées et code QR ---------------------------------------
// Code QR dessiné en vectoriel : `rows` (data.json) est la matrice de modules
// (« 1 » sombre), `w` la largeur du symbole sans sa zone de silence (4 modules, blanche).
#let qr-draw(rows, w) = {
  let n = rows.len()
  let u = w / n
  box(width: w + 8 * u, height: w + 8 * u, fill: white, {
    for (y, row) in rows.enumerate() {
      for (x, ch) in row.clusters().enumerate() {
        if ch == "1" {
          // léger débord : pas de filet blanc entre modules voisins
          place(top + left, dx: (x + 4) * u, dy: (y + 4) * u,
            rect(width: u + 0.08pt, height: u + 0.08pt, fill: black, stroke: none))
        }
      }
    }
  })
}
// Bloc d'accès : QR de l'itinéraire à gauche, à droite son titre, les coordonnées
// du parking et du pied de la falaise, et la consigne.
#let access-block(a) = block(breakable: false, inset: 0pt,
  grid(columns: (auto, auto), column-gutter: 4mm * k, align: horizon + left,
    qr-draw(a.qr, 22mm * k),
    stack(spacing: 1.6mm * k,
      text(size: 9pt * k, weight: "bold", a.route_label),
      ..a.points.map(p => text(size: 8.5pt * k)[#strong(p.label + L.colon) #p.coords]),
      text(size: 7.5pt * k, fill: c-muted, style: "italic", a.hint))))

// ---- interdictions et avertissements ------------------------------------
// Sens interdit dessiné (disque plein, barre blanche) : ni émoji ni police. `ring` :
// liseré blanc, pour qu'il reste visible sur la photo et sur le bandeau.
#let no-entry(d, ring: false) = box(width: d, height: d, {
  place(top + left, circle(radius: d / 2, fill: c-warn, stroke: if ring { 0.7pt + white } else { none }))
  place(center + horizon, rect(width: d * 0.62, height: d * 0.2, fill: white, radius: d * 0.04))
})
#let warn-word = L.at("warning", default: "Attention")
// Une ligne sobre, sous la photo du secteur ou, sans photo sur la page, sous le titre : le sens interdit dessiné et le texte en rouge gras (le symbole porte le sens,
// pas la couleur seule), dans un fin cadre rouge à la mesure du texte. `items` : lignes de data.json.
// Côté des titres : à gauche pour les styles qui les y alignent, sinon centrés.
#let title-side = if st-titles in ("trail", "map", "poster", "frame") { left } else { center }
#let warn-size = 9.5pt * (if a5 { 0.9 } else { 1.0 })
// full : à toute la largeur w (sous une photo, à la sienne), sinon à la mesure du texte.
#let warn-banner(items, w, full: false) = if items.len() == 0 { none } else {
  let one(it) = text(fill: c-warn, weight: "bold", size: warn-size, {
    set par(leading: 0.42em, spacing: 0pt)
    [#if it.at("prefix", default: "") != "" [#it.prefix#L.colon ]#md(it.text)]
  })
  block(width: w, breakable: false, above: 0pt, below: 0pt, align(if full { center } else { title-side },
    block(width: if full { 100% } else { auto }, stroke: 0.8pt + c-warn, radius: 1.4mm, inset: (x: 2.4mm, y: 1.3mm),
      grid(columns: (auto, auto), column-gutter: 1.8mm, align: left + horizon,
        no-entry(4.4mm), stack(spacing: 1.1mm, ..items.map(one))))))
}
#let warn-gap = 2.5mm
// Hauteur (bandeau + espace dessous) à réserver ; 0 sans avertissement. À lire dans un contexte.
#let warn-h(items, w) = if items.len() == 0 { 0pt } else { measure(warn-banner(items, w)).height + warn-gap }
// sous une photo de largeur w
#let warn-under(items, w) = if items.len() > 0 { v(warn-gap); warn-banner(items, w, full: true) }
#let warn-top(items, w) = if items.len() > 0 { warn-banner(items, w); v(warn-gap) }
// Petit sens interdit dans une ligne de texte.
#let inline-no-entry(d) = box(baseline: 12%, no-entry(d))

// Une longueur dit-elle autre chose que sa cotation (mètres, dégaines, nom, description) ?
#let pitch-detailed(p) = p.at("length", default: 0) > 0 or p.at("bolts", default: 0) > 0 or p.at("name", default: "") != "" or p.at("desc", default: "") != ""
// Cotations des longueurs, sur la ligne du nom : « L1 4a → L2 6a ».
#let pitch-grades(r, s) = {
  let ps = r.at("pitches", default: ())
  ps.enumerate().map(((i, p)) => box({
    if i > 0 { text(size: 7pt * k * s, fill: c-muted)[→]; h(1.2mm * k) }
    text(size: 7pt * k * s, weight: "bold", fill: c-muted, p.n)
    if p.grade != "" { h(0.8mm * k); grade-badge(p, size: 7pt * s) }
  })).join(h(1.2mm * k))
}
// Tableau des longueurs d'une grande voie : seules celles qui disent autre chose
// que leur cotation (déjà sur la ligne du nom) : L, mètres, dégaines, description.
#let pitch-table(r, s) = if r.at("pitches", default: ()).any(pitch-detailed) {
  v(0.9mm * s)
  set text(size: 7.3pt * k * s)
  grid(columns: (auto, auto, auto, 1fr), column-gutter: 2mm * k, row-gutter: 0.8mm * k * s,
    align: (left + horizon, right + horizon, right + horizon, left + horizon),
    ..r.pitches.filter(pitch-detailed).map(p => (
      text(weight: "bold", p.n),
      if p.at("length", default: 0) > 0 [#p.length#sym.space.nobreak m] else [],
      if p.at("bolts", default: 0) > 0 [#p.bolts#sym.space.nobreak#L.bolts] else [],
      {
        if p.at("name", default: "") != "" { strong(p.name); if p.at("desc", default: "") != "" [ — ] }
        text(style: "italic", md(p.at("desc", default: "")))
      },
    )).flatten())
}

// Mention « Fermée » d'une voie fermée, dans la liste : petite étiquette blanche sur
// fond rouge (couleur des avertissements).
#let closed-tag(s) = box(fill: c-warn, radius: 0.6mm, inset: (x: 1mm * k * s, y: 0.5mm * k * s), baseline: 0.5mm * k * s,
  text(font: f-title, style: "normal", weight: "bold", size: 6.2pt * k * s, fill: white, upper(L.closed)))

// ---- liste des voies : dispositions (thème, routes.layout) -----------------------
// classic | trail | legend | poster | typed ; voir theme.RouteLayouts.
#let route-layout = data.at("route_layout", default: "classic")
// Espace entre deux voies de la liste, selon la disposition.
#let route-gap-of(lay) = (if lay == "trail" { 3mm } else if lay == "legend" { 2.6mm } else if lay == "poster" { 2.2mm } else if lay == "typed" { 0.8mm } else { 2.4mm }) * k
#let route-gap = route-gap-of(route-layout)
// Nom de la voie : sens interdit, « numéro - nom » (barré si fermée), étiquette « Fermée ».
// num: false : sans le numéro (dispositions qui le mettent dans sa marque).
#let route-title(r, s, sep: " - ", num: true) = [#if r.at("warn", default: false) { inline-no-entry(3.4mm * k * s); h(1mm) }#if num [#r.num#sep]#if r.status == "closed" { strike(r.name) } else { r.name }#if r.status == "closed" { h(1.2mm); closed-tag(s) }]
#let has-pitches(r) = r.at("pitches", default: ()).len() > 0
// Avertissement propre à la voie, en rouge.
#let route-warn(r, s) = if r.at("warn_text", default: "") != "" {
  v(0.8mm * s)
  text(size: 8.4pt * k * s, weight: "bold", fill: c-warn, md(r.warn_text))
}
// Entrée de voie : numéro - nom et cotation, soulignés d'un trait de la couleur du niveau qui se fond dans
// l'étiquette de la cotation, puis description et ouvreur à droite en italique. `s` = échelle du texte.
#let route-entry-classic(r, s) = block(width: 100%, breakable: false, inset: (bottom: 0.6mm * k * s), {
  set par(spacing: 0pt, leading: 0.5em)
  set block(spacing: 0pt)
  let pitched = has-pitches(r)
  grid(columns: (1fr, auto), column-gutter: 2mm, align: (left + bottom, right + bottom),
    pad(bottom: 0.8mm * k * s, text(weight: "bold", style: "italic", size: 9.4pt * k * s)[#if r.at("warn", default: false) { inline-no-entry(3.4mm * k * s); h(1mm) }#r.num - #if r.status == "closed" { strike(r.name) } else { r.name }#if r.status == "closed" { h(1.2mm); closed-tag(s) }#if r.meta != "" { text(weight: "regular", size: 7pt * k * s, fill: c-muted)[ #h(1mm) #r.meta] }]),
    if pitched { pad(bottom: 0.8mm * k * s, pitch-grades(r, s)) } else if r.grade != "" { grade-badge(r, size: 8.6pt * s, tab: true) })
  // à cheval sur deux niveaux : le trait garde la première couleur, l'étiquette finit dans la seconde
  context block(width: 100%, height: 1.2pt * k * s, fill: if pitched { level-paint(r) } else { rgb(r.color) },
    if not pitched and r.at("color_to", default: none) != none {
      place(top + right, rect(width: measure(grade-badge(r, size: 8.6pt * s, tab: true)).width, height: 1.2pt * k * s, fill: level-paint(r)))
    })
  v(1.1mm * k * s)
  // ouvreurs à droite de la description ; s'ils prennent plus de 40 % de la largeur (plusieurs noms longs),
  // la description garde toute la largeur et ils passent dessous, à droite, sur autant de lignes qu'il faut
  let desc = text(size: 7.9pt * k * s, style: "italic", md(r.desc))
  let ops = text(size: 7.9pt * k * s, style: "italic", weight: "bold", r.openers)
  if r.openers != "" {
    layout(sz => if measure(ops).width <= sz.width * 0.4 {
      grid(columns: (1fr, auto), column-gutter: 2mm, align: (left + top, right + bottom), desc, ops)
    } else {
      desc
      v(0.6mm * s)
      align(right, ops)
    })
  } else { desc }
  route-warn(r, s)
  pitch-table(r, s)
})

// Marque peinte (style Balisage) : un rectangle aux bords irréguliers, comme la peinture des marques de
// sentier ; le dessin dépend de seed (le numéro de la voie), toujours le même pour une voie.
#let seed-of(t) = calc.rem(str(t).codepoints().map(str.to-unicode).sum(default: 7), 97)
#let blaze-pts(w, h, seed) = {
  let e = calc.min(w, h) * 0.11
  let j(i) = (calc.rem(seed * 37 + i * 53, 11) / 10 - 0.5) * e
  ((j(1), j(2)), (w * 0.5, j(3)), (w + j(4), j(5)), (w + j(6), h * 0.5), (w + j(7), h + j(8)), (w * 0.5, h + j(9)), (j(10), h + j(11)), (j(12), h * 0.5))
}
#let blaze(body, w, h, fill, seed: 1, stroke: none) = box(width: w, height: h, baseline: 20%, {
  place(top + left, polygon(fill: fill, stroke: stroke, ..blaze-pts(w, h, seed)))
  place(center + horizon, body)
})
// Texte du numéro dans une marque, un disque ou un pavé.
#let mark-num(r, size) = text(font: f-title, weight: "bold", size: size, fill: ink(r.text), top-edge: "cap-height", bottom-edge: "baseline", r.num)
// Corps commun des dispositions trail, legend, poster : ligne d'informations, description, ouvreurs,
// avertissement, tableau des longueurs.
// byline : ouvreurs en gras au bout de la description, à droite (trail) ; sinon dessous, discrets.
#let route-body(r, s, desc-style: "normal", desc-font: none, byline: false) = {
  set par(leading: 0.62em)
  if r.meta != "" { block(above: 0.8mm * s, text(size: 7pt * k * s, fill: c-muted, r.meta)) }
  let desc = text(size: 7.9pt * k * s, style: desc-style, ..if desc-font != none { (font: desc-font) }, md(r.desc))
  let by = byline and r.openers != ""
  if by {
    let ops = text(size: 8.2pt * k * s, style: "italic", weight: "bold", r.openers)
    block(above: 1mm * s, width: 100%, layout(sz => {
      let w = measure(ops).width
      // assez court : sur la dernière ligne de la description s'il y tient, sinon à droite de la suivante (la boîte vide
      // passe à la ligne avec lui, et garde l'espace élastique à sa gauche) ; plusieurs noms longs : dessous
      if r.desc != "" and w <= sz.width * 0.6 { [#desc #box()#sym.wj#h(3mm * k)#sym.wj#h(1fr)#sym.wj#box(ops)] }
      else { if r.desc != "" { desc; v(1.4mm * k * s) }; align(right, ops) }
    }))
  } else if r.desc != "" { block(above: 1mm * s, desc) }
  if r.openers != "" and not by { block(above: 1.1mm * s, text(size: 7.4pt * k * s, style: "italic", fill: c-muted, r.openers)) }
  route-warn(r, s)
  pitch-table(r, s)
}
// trail (Balisage) : la marque peinte de la voie, reliée à la suivante par un pointillé, comme un
// parcours balisé ; le nom en gras, un pointillé qui mène à la cotation, à droite, dans son étiquette de la couleur du
// niveau ; les ouvreurs en gras, à droite de la description.
#let route-entry-trail(r, s, last) = block(width: 100%, breakable: false, {
  set par(spacing: 0pt, leading: 0.5em)
  set block(spacing: 0pt)
  let mw = 8.6mm * k * s
  let mh = 6.2mm * k * s
  // étiquette sans effet sur la hauteur de la ligne (son retrait dépasse de part et d'autre du texte)
  let grade = if has-pitches(r) { pitch-grades(r, s) } else if r.grade != "" { box(inset: (y: -0.7mm), grade-badge(r, size: 9.4pt * s)) }
  let body = {
    // une seule ligne de texte : un nom long passe à la ligne, le pointillé remplit ce qui reste ; aucune coupure entre le
    // dernier mot et la cotation (wj), qui reste ainsi toujours à droite, au bout de son pointillé
    text(font: f-title, weight: "bold", size: 10.6pt * k * s, route-title(r, s, num: false))
    if grade != none {
      let leader = box(width: 1fr, move(dy: -1mm * k * s, line(length: 100%, stroke: (paint: c-muted.transparentize(30%), thickness: 0.9pt * k * s, dash: "dotted", cap: "round"))))
      [#sym.wj#h(1.8mm * k * s)#sym.wj#leader#sym.wj#h(1.8mm * k * s)#sym.wj#grade]
    }
    v(0.9mm * k * s)
    route-body(r, s, byline: true)
  }
  layout(sz => {
    let bh = measure(block(width: sz.width - mw - 4mm * k, body)).height
    grid(columns: (mw, 1fr), column-gutter: 4mm * k, align: (center + top, left + top),
      box(width: mw, height: mh, {
        blaze(mark-num(r, 9.6pt * k * s), mw, mh, level-paint(r, from: 50%, to: 100%), seed: seed-of(r.num))
        // pointillé jusqu'à la marque suivante (placé : sans effet sur la mise en page)
        if not last {
          place(top + center, dy: mh + 1.2mm * s,
            line(angle: 90deg, length: calc.max(bh - mh - 1.2mm * s, 0pt) + route-gap-of("trail") * s * 0.85,
              stroke: (paint: c-muted.transparentize(35%), thickness: 1.3pt * k, dash: "dotted", cap: "round")))
        }
      }),
      body)
  })
})
// legend (Relief) : légende de carte ; pavé de la couleur du niveau portant le numéro, nom, points de
// conduite, cotation dans un pavé de la même couleur ; description en italique, ouvreurs en gras à droite.
#let route-entry-legend(r, s) = block(width: 100%, breakable: false, {
  set par(spacing: 0pt, leading: 0.52em)
  set block(spacing: 0pt)
  let sw = 6.4mm * k * s
  grid(columns: (sw, 1fr), column-gutter: 3mm * k, align: (left + top, left + top),
    box(width: sw, height: sw, fill: level-paint(r, from: 50%, to: 100%), stroke: 0.5pt + black.transparentize(72%), align(center + horizon, mark-num(r, 8.8pt * k * s))),
    {
      grid(columns: (auto, 1fr, auto), column-gutter: 1.5mm, align: (left + bottom, left + bottom, right + bottom),
        text(font: f-title, weight: "bold", size: 10.4pt * k * s, route-title(r, s, num: false)),
        box(width: 100%, inset: (bottom: 0.9mm * s), line(length: 100%, stroke: (paint: c-muted.transparentize(30%), thickness: 0.9pt * s, dash: "dotted", cap: "round"))),
        if has-pitches(r) { pitch-grades(r, s) } else if r.grade != "" {
          // pavé sans effet sur la hauteur de la ligne, comme l'étiquette de trail
          box(inset: (y: -0.9mm * k * s), box(fill: level-paint(r), stroke: 0.5pt + black.transparentize(72%), inset: (x: 1.5mm * k * s, y: 0.9mm * k * s),
            level-ink(r, (c, body) => text(font: f-title, weight: "bold", size: 10.4pt * k * s, fill: c, top-edge: "cap-height", bottom-edge: "baseline", body))))
        })
      v(0.8mm * k * s)
      route-body(r, s, desc-style: "italic", byline: true)
    })
})
// poster (Affiche) : au programme d'une affiche ; un filet fin sépare les voies, la cotation en grand dans la couleur
// du niveau, au milieu de la hauteur de la voie, les ouvreurs en gras au bout de la ligne du nom.
#let route-entry-poster(r, s) = block(width: 100%, breakable: false, {
  set par(spacing: 0pt, leading: 0.5em)
  set block(spacing: 0pt)
  let u = k * s
  let gw = 16.5mm * u
  let ns = 11.4pt * u
  // écrite sur le papier : une couleur claire (celles qui portent un texte noir : jaune, orange) est foncée davantage
  let ink(c, t) = rgb(c).darken(if rgb(t) == rgb("#000000") { 22% } else { 6% })
  let gc = ink(r.color, r.text)
  let g2 = if r.at("color_to", default: none) == none { none } else { ink(r.color_to, r.text_to) }
  let grade(sz) = box(grade-ink((c, body) => text(font: f-title, weight: "bold", size: sz, fill: c, tracking: -0.015em, top-edge: "cap-height", bottom-edge: "baseline", body), r.grade, gc, g2))
  let ops = text(size: 8.2pt * u, style: "italic", weight: "bold", top-edge: "cap-height", bottom-edge: "baseline", r.openers)
  line(length: 100%, stroke: 0.5pt * k + c-muted.transparentize(55%))
  v(1.9mm * u)

  layout(sz => {
    // une seule taille pour toutes, entières sur une ligne : la colonne tient « 6a+/6b » ; plus longue (« 5.11a/5.11b »),
    // la cotation rétrécit ; au milieu de la hauteur de la voie
    let gs = 13.6pt * u
    let fit = if r.grade == "" { 1 } else { calc.min(1, gw / measure(grade(gs)).width) }
    let col = sz.width - gw - 2.5mm * u
    let title = [#text(weight: "bold", size: ns, top-edge: "cap-height", bottom-edge: "baseline", fill: c-muted, r.num)#h(1.8mm * u)#text(font: f-title, weight: "bold", size: ns, top-edge: "cap-height", bottom-edge: "baseline", route-title(r, s, num: false))]
    let one = r.openers != "" and measure(title).width + measure(ops).width + 4mm * u < col
    grid(columns: (gw, 1fr), column-gutter: 2.5mm * u, align: (left + horizon, left + horizon),
      if r.grade != "" { grade(gs * fit) },
      block(width: 100%, {
        title
        if one { h(1fr); ops }
        if has-pitches(r) { v(1mm * u); pitch-grades(r, s) }
        v(1.5mm * u)
        if one { route-body((..r, openers: ""), s) } else { route-body(r, s, byline: true) }
      }))
  })
})
// typed (1955) : tapée à la machine ; chaque voie en un paragraphe, comme dans les topos ronéotypés : numéro en gras,
// nom souligné, cotation (celle de la voie : le dessin porte celles des longueurs), description, ouvreurs entre parenthèses.
#let f-list = (data.at("list_font", default: f-body), f-body)
#let route-entry-typed(r, s) = block(width: 100%, breakable: false, inset: (bottom: 1.1mm * k * s), {
  set par(spacing: 0pt, leading: 0.58em, justify: false)
  set block(spacing: 0pt)
  let u = k * s
  let sz = 7.6pt * u
  // les descriptions finissent rarement par un point ; la parenthèse des ouvreurs suit alors une phrase close
  let desc = r.desc.trim()
  let stop = if desc == "" or desc.ends-with(regex("[.!?…»)]")) { "" } else { "." }
  text(font: f-list, size: sz, {
    if r.at("warn", default: false) { inline-no-entry(3mm * u); h(1mm * u) }
    text(weight: "bold")[#r.num.]
    [ ]
    let name = underline(offset: 0.16em, stroke: 0.5pt * u, r.name)
    if r.status == "closed" { strike(name); h(1mm * u); closed-tag(s) } else { name }
    if r.grade != "" [, #r.grade]
    if r.meta != "" [, #r.meta]
    [.]
    if desc != "" [ #md(desc)#stop]
    if r.openers != "" [ (#r.openers)]
  })
  route-warn(r, s)
  if r.at("pitches", default: ()).any(pitch-detailed) { text(font: f-list, pitch-table(r, s * 0.95)) }
})
// Profil de la paroi (legend) : sous chaque pied, une barre d'autant plus haute que la voie est dure,
// de la couleur de son niveau ; bars : Photo.profile (render.Profile).
#let wall-profile(bars, w, s) = {
  let hh = 20mm * k * s
  // pieds trop proches : les barres s'écartent, dans l'ordre, au lieu de se recouvrir
  let gap = calc.min(4.4mm * k * s, w / calc.max(bars.len(), 1))
  let bw = gap * 0.9
  let xs = ()
  for b in bars.sorted(key: b => b.x) { xs.push(calc.max(b.x * w, if xs.len() > 0 { xs.last() + gap } else { gap / 2 })) }
  let edge = w - gap / 2
  for i in range(xs.len()).rev() { if xs.at(i) > edge { xs.at(i) = edge }; edge = xs.at(i) - gap }
  let bars = bars.sorted(key: b => b.x)
  let tip = bw * 0.45
  // place pour la cotation de la barre la plus haute, même décalée d'un cran
  block(width: w, breakable: false, above: 0pt, below: 4.5mm * k * s, inset: (top: 3.5mm * k * s), {
    block(width: w, height: hh, {
      for i in range(1, 5) { place(top + left, dy: hh * i / 5, line(length: w, stroke: 0.35pt + c-muted.transparentize(78%))) }
      // cotations voisines trop proches : la suivante monte d'un cran
      let prev-x = -100mm
      let up = false
      for (i, b) in bars.enumerate() {
        let x0 = xs.at(i)
        up = if x0 - prev-x < 7mm * k * s { not up } else { false }
        prev-x = x0
        let bh = calc.max(hh * 0.78 * b.level, tip + 3.6mm * k * s)
        let x = x0
        place(top + left, dx: x - bw / 2, dy: hh - bh,
          polygon(fill: level-paint(b, from: 30%, to: 100%, angle: 270deg), stroke: 0.4pt + black.transparentize(80%), (0pt, tip), (bw / 2, 0pt), (bw, tip), (bw, bh), (0pt, bh)))
        place(top + left, dx: x - 9mm, dy: hh - bh - 3.4mm * k * s - if up { 3mm * k * s } else { 0pt },
          box(width: 18mm, align(center, text(font: f-title, weight: "bold", size: 6.6pt * k * s, b.grade))))
        place(top + left, dx: x - bw / 2, dy: hh - 3.2mm * k * s,
          box(width: bw, align(center, text(font: f-title, weight: "bold", size: 6.2pt * k * s, fill: rgb(b.text), b.num))))
      }
      place(bottom + left, line(length: w, stroke: 0.9pt + c-text))
    })
    v(1mm * k)
    text(size: 6.6pt * k * s, style: "italic", fill: c-muted, L.at("profile", default: "Profil de la paroi : chaque voie à son pied, plus haute quand elle est plus dure."))
  })
}
// Entrée de voie selon la disposition du thème ; last : dernière voie de la liste.
#let route-entry(r, s, last: false) = {
  if route-layout == "trail" { route-entry-trail(r, s, last) }
  else if route-layout == "legend" { route-entry-legend(r, s) }
  else if route-layout == "poster" { route-entry-poster(r, s) }
  else if route-layout == "typed" { route-entry-typed(r, s) }
  else { route-entry-classic(r, s) }
}
// Entrées d'une liste de voies ; profile : barres du profil de la paroi (legend), posé en tête de la
// première entrée.
#let route-entries(routes, s, profile: none) = {
  let n = routes.len()
  routes.enumerate().map(((i, r)) => {
    let e = route-entry(r, s, last: i == n - 1)
    if i == 0 and route-layout == "legend" and profile != none and profile.len() > 1 {
      block(width: 100%, breakable: false, { layout(sz => wall-profile(profile, sz.width, s)); e })
    } else { e }
  })
}
// Profil de la paroi d'un secteur : celui de sa première photo (legend).
#let sec-profile(sec) = if sec.at("photos", default: ()).len() > 0 { sec.photos.first().at("profile", default: none) } else { none }

// Symboles de relais (types de internal/belay) : boîte d × d, géométrie en
// unités de 1/24 comme les symboles SVG du site et de l'éditeur ; trait noir,
// fond blanc, formes natives (aucune police).
#let bel-ink = rgb("#222222")
#let relay-symbol(t, d) = {
  let u = d / 24
  let sw = 2.2 * u
  let st = (paint: bel-ink, thickness: sw, join: "round", cap: "round")
  let disc(cx, cy, r, fill: white, stroke: st) = place(top + left, dx: (cx - r) * u, dy: (cy - r) * u,
    circle(radius: r * u, fill: fill, stroke: stroke))
  let seg(pts, stroke: st) = place(top + left, curve(stroke: stroke,
    curve.move((pts.at(0).at(0) * u, pts.at(0).at(1) * u)),
    ..pts.slice(1).map(q => curve.line((q.at(0) * u, q.at(1) * u)))))
  let poly(pts, fill: white, stroke: st) = place(top + left, polygon(fill: fill, stroke: stroke,
    ..pts.map(q => (q.at(0) * u, q.at(1) * u))))
  box(width: d, height: d, {
    if t == "moulinette" {
      disc(12, 12, 10)
      seg(((12, 6.5), (12, 17)))
      seg(((7.8, 12.8), (12, 17), (16.2, 12.8)))
    } else if t == "rappel" {
      disc(12, 12, 10)
      place(center + horizon, text(font: f-body, weight: "bold", size: 14.5 * u, fill: bel-ink,
        top-edge: "cap-height", bottom-edge: "baseline", "R"))
    } else if t == "chaine" {
      disc(12, 12, 10, fill: bel-ink)
      disc(12, 12, 4.8, fill: none, stroke: (paint: white, thickness: sw))
    } else if t == "non_relie" {
      disc(6.6, 12, 3.8)
      disc(17.4, 12, 3.8)
    } else if t == "arbre" {
      poly(((12, 1.8), (17.4, 9.6), (14.6, 9.6), (20, 17.6), (4, 17.6), (9.4, 9.6), (6.6, 9.6)))
      place(top + left, dx: 10.4 * u, dy: 17.6 * u, rect(width: 3.2 * u, height: 4.6 * u, fill: bel-ink, stroke: none))
    } else if t == "sommet" {
      poly(((12, 3), (21.4, 20.4), (2.6, 20.4)))
    } else if t == "a_equiper" {
      disc(12, 12, 10, stroke: (paint: bel-ink, thickness: sw, dash: (array: (3.6 * u, 2.9 * u), phase: 0pt)))
    } else if t == "aucun" {
      // pas de relais : rien (le Go ne transmet déjà pas ces relais)
    } else {
      disc(12, 12, 10)
    }
  })
}

// Annotations libres (internal/render/annot.go) sur une image w × h : layer
// "shapes" (tracés, zones : sous les voies) ou "marks" (textes, pictogrammes :
// au-dessus). Épaisseurs proportionnelles à l'image, comme les tracés.
#let annot-red = rgb("#d40000")
#let annot-hatch-of(c) = tiling(size: (4.2pt, 4.2pt), place(top + left,
  line(start: (0%, 100%), end: (100%, 0%), stroke: 1.5pt + c.transparentize(40%))))
#let annot-hatch = annot-hatch-of(annot-red)
// remplissage d'une zone : hachures (défaut), teinte (aplat transparent), contour (rien)
#let annot-fill(c, f) = if f == "teinte" { c.transparentize(72%) } else if f == "contour" { none } else { annot-hatch-of(c) }
#let annot-col(a, dflt) = { let c = a.at("color", default: ""); if c == "" or c == none { dflt } else { rgb(c) } }
#let picto-img(id, d) = {
  let svg = data.at("pictos", default: (:)).at(id, default: none)
  if svg == none { box(width: d, height: d) } else { image(bytes(svg), format: "svg", width: d, height: d) }
}
#let draw-annots(list, w, h, layer) = {
  if list == none or list.len() == 0 { return }
  let pt(x, y) = (x * w, y * h)
  let lw = calc.max(1.2pt, calc.min(2.6pt * k * (w / cw), 3pt))
  for a in list {
    if layer == "shapes" and a.kind == "path" {
      let cv(stroke) = place(top + left, curve(stroke: stroke, curve.move(pt(..a.start)),
        ..a.segs.map(s => curve.cubic(pt(s.at(0), s.at(1)), pt(s.at(2), s.at(3)), pt(s.at(4), s.at(5))))))
      let st = a.at("style", default: "sentier")
      let lw = lw * a.at("size", default: 1)
      let (col, th, dash) = if st == "fleche" or st == "double" { (rgb("#111111"), lw * 1.15, none) } else if st == "limite" { (annot-red, lw * 1.15, (array: (lw * 3.6, lw * 2), phase: 0pt)) } else if st == "rappel" { (rgb("#1565c0"), lw * 1.15, (array: (lw * 4, lw * 1.6, lw * 0.6, lw * 1.6), phase: 0pt)) } else if st == "linkup" { (rgb("#8e24aa"), lw * 1.5, (array: (0pt, lw * 3.2), phase: 0pt)) } else if st == "trait" { (rgb("#111111"), lw * 1.15, none) } else { (rgb("#7a4a12"), lw, (array: (lw * 2.6, lw * 2), phase: 0pt)) }
      let col = annot-col(a, col)
      // tracé fléché : épaisseur à l'échelle de l'image (line_w), comme ses pointes ; le trait finit sous la pointe
      let heads = a.at("heads", default: ())
      let th = if heads.len() > 0 { a.line_w * w } else { th }
      let dash = if heads.len() > 0 and dash != none { (array: dash.array.map(v => v / lw / (if st == "linkup" { 1.5 } else { 1.15 }) * th), phase: 0pt) } else { dash }
      let halo = white.transparentize(15%)
      cv((paint: halo, thickness: th * 2.1, cap: "round", join: "round"))
      for hd in heads {
        for p in hd.at("fill", default: ()) { place(top + left, polygon(fill: halo, stroke: (paint: halo, thickness: th * 1.3, join: "round"), ..p.map(q => pt(..q)))) }
        let o = hd.at("open", default: ())
        if o.len() > 0 { place(top + left, curve(stroke: (paint: halo, thickness: th * 2.1, cap: "round", join: "round"), curve.move(pt(..o.at(0))), ..o.slice(1).map(q => curve.line(pt(..q))))) }
      }
      cv((paint: col, thickness: th, cap: "round", join: "round", dash: dash))
      for hd in heads {
        for p in hd.at("fill", default: ()) { place(top + left, polygon(fill: col, stroke: (paint: col, thickness: th * 0.25, join: "round"), ..p.map(q => pt(..q)))) }
        let o = hd.at("open", default: ())
        if o.len() > 0 { place(top + left, curve(stroke: (paint: col, thickness: th, cap: "round", join: "round"), curve.move(pt(..o.at(0))), ..o.slice(1).map(q => curve.line(pt(..q))))) }
      }
      let dot = a.at("dot", default: none)
      if dot != none {
        let r = th * 1.5
        place(top + left, dx: dot.at(0) * w - r, dy: dot.at(1) * h - r, circle(radius: r, fill: col, stroke: (paint: white, thickness: th * 0.8)))
      }
    } else if layer == "shapes" and a.kind == "zone" {
      let pts = a.poly.map(q => pt(..q))
      place(top + left, polygon(fill: none, stroke: (paint: white.transparentize(20%), thickness: lw * 1.8, join: "round"), ..pts))
      let col = annot-col(a, annot-red)
      place(top + left, polygon(fill: annot-fill(col, a.at("fill", default: "hachures")), stroke: (paint: col, thickness: lw * 0.9, join: "round", dash: (array: (lw * 3, lw * 1.8), phase: 0pt)), ..pts))
    } else if layer == "marks" and a.kind == "picto" {
      let d = calc.max(4.2mm * k, w * 0.045) * a.size
      place(top + left, dx: a.at.at(0) * w - d / 2, dy: a.at.at(1) * h - d / 2, picto-img(a.picto, d))
    } else if layer == "marks" and a.kind == "belay" {
      let d = calc.max(3.4mm * k, w * 0.03) * a.size
      place(top + left, dx: a.at.at(0) * w - d / 2, dy: a.at.at(1) * h - d / 2, relay-symbol(a.belay, d))
    } else if layer == "marks" and a.kind == "text" {
      // texte : police (celle des titres à défaut), gras, italique, plusieurs lignes, alignement ; fond étiquette
      // (défaut), contour (lettres cernées de blanc) ou aucun ; rotation autour du centre ; trait de rappel
      // de l'étiquette à un point (leader)
      let sz = calc.max(5.6pt * k, calc.min(w * 0.0175, 10.5pt * k)) * a.size
      let col = annot-col(a, rgb("#111111"))
      let fnt = if a.at("font", default: "") != "" { (a.font, f-title) } else { f-title }
      let bg = a.at("bg", default: "etiquette")
      let al = a.at("align", default: "center")
      let alg = if al == "left" { left } else if al == "right" { right } else { center }
      let halo = if col == rgb("#ffffff") { rgb("#111111") } else { white }
      let body(fill, stroke) = align(alg, {
        set par(leading: 0.28em, spacing: 0.28em)
        set text(font: fnt, size: sz, weight: if a.at("bold", default: true) { "bold" } else { "regular" },
          style: if a.at("italic", default: false) { "italic" } else { "normal" }, fill: fill, stroke: stroke, hyphenate: false)
        a.text.split("\n").join(linebreak())
      })
      let b = if bg == "contour" {
        let ow = (paint: halo, thickness: sz * 0.2, join: "round")
        box(inset: (x: 0.12em, y: 0.1em), { place(top + left, body(halo, ow)); body(col, none) })
      } else if bg == "aucun" {
        box(body(col, none))
      } else {
        box(fill: halo.transparentize(8%), inset: (x: 0.45em, y: 0.22em), radius: 0.35em, body(col, none))
      }
      let m = measure(b)
      let (x, y) = pt(..a.at)
      let ld = a.at("leader", default: none)
      if ld != none {
        let lc = if col == rgb("#ffffff") { rgb("#111111") } else { col }
        let tip = pt(..ld)
        place(top + left, line(start: (x, y), end: tip, stroke: (paint: white.transparentize(15%), thickness: lw * 2, cap: "round")))
        place(top + left, line(start: (x, y), end: tip, stroke: (paint: lc, thickness: lw * 0.9, cap: "round")))
        place(top + left, dx: tip.at(0) - lw * 1.6, dy: tip.at(1) - lw * 1.6, circle(radius: lw * 1.6, fill: lc, stroke: (paint: white, thickness: lw * 0.6)))
      }
      let r = a.at("rotate", default: 0)
      place(top + left, dx: x - m.width / 2, dy: y - m.height / 2, if r != 0 { rotate(r * 1deg, origin: center + horizon, b) } else { b })
    }
  }
}
// Panorama w de large, arrondi, avec ses annotations.
#let pano-box(pano, w) = box(width: w, radius: st-corners * k0, clip: true, {
  image(pano.file, width: w, alt: if pano.at("caption", default: "") != "" { pano.caption } else { data.title })
  let hh = w * pano.h / pano.w
  let an = pano.at("annots", default: ())
  if an.len() > 0 { place(top + left, box(width: w, height: hh, { draw-annots(an, w, hh, "shapes"); draw-annots(an, w, hh, "marks") })) }
})

// texte alternatif d'une photo de secteur : le nom du secteur, suivi de la légende s'il y en a une
#let photo-alt(sec, p) = {
  let c = p.at("caption", default: "")
  if c == "" { sec.name } else { sec.name + " : " + c }
}

// Photo arrondie avec tracés : contour blanc sous le trait coloré, relais
// (symbole selon leur type), pastille numérotée au pied de chaque ligne.
// meta : publier la largeur de la photo (faux pour un gros plan, plus large que la photo dans la page)
// corners : coins arrondis du thème (faux : photo à angles vifs, pour un gros plan fondu)
// alt : texte alternatif de la photo (accessibilité du PDF) ; vide, la photo reste sans texte
// Pastille numérotée d'une voie sur la photo, selon look.badge : square (carré arrondi blanc, liseré de la
// couleur de la voie), blaze (marque peinte), ring (anneau), disc (disque plein). Les voies voisines et les
// voies fermées gardent la pastille blanche : leur sens ne dépend pas du style.
#let badge-shape = data.at("look", default: (:)).at("badge", default: "square")
#let photo-badge(ln, lw, bw, bsc, num, num-of) = {
  let plain = ln.at("border", default: false) or ln.at("closed", default: false)
  let ink = rgb(ln.at("text", default: "#000000"))
  // marque pleine : à cheval sur deux niveaux, elle finit dans la seconde couleur au-dessus du numéro
  let two = ln.at("badge_easy", default: none) == ln.color
  let full = level-paint((color: ln.color, color_to: if two { ln.badge_hard }), from: 50%, to: 100%, angle: 270deg)
  if plain or badge-shape == "square" {
    box(width: lw, height: bw, fill: white, radius: 1.2mm * k * bsc, stroke: 1.2pt + badge-paint(ln), align(center + horizon, num))
  } else if badge-shape == "blaze" {
    blaze(num-of(ink), lw, bw * 0.9, full, seed: seed-of(ln.num), stroke: 1pt * k * bsc + white)
  } else if badge-shape == "ring" {
    box(width: lw, height: bw, fill: white, radius: bw / 2, stroke: 1.9pt * k * bsc + badge-paint(ln), align(center + horizon, num))
  } else {
    box(width: lw, height: bw, fill: full, radius: bw / 2, stroke: 1.1pt * k * bsc + white, align(center + horizon, num-of(ink)))
  }
}
#let draw-photo(ph, w, h, meta: true, corners: true, alt: none) = {
  let pt(x, y) = (x * w, y * h)
  let path(ln, stroke) = place(top + left, curve(
    stroke: stroke,
    curve.move(pt(..ln.start)),
    ..ln.segs.map(s => curve.cubic(pt(s.at(0), s.at(1)), pt(s.at(2), s.at(3)), pt(s.at(4), s.at(5)))),
  ))
  let lw = 2.9pt * k * (w / cw)       // épaisseur proportionnelle à la photo
  let lw = calc.max(1.8pt, calc.min(lw, 3.3pt))
  // largeur de la photo dans le document, lue par l'éditeur (typst query) pour dessiner aux mêmes tailles
  if meta { [#metadata((id: ph.at("id", default: ""), file: ph.file, w: w / 1pt)) <topo-photo-w>] }
  box(width: w, height: h, radius: if corners { st-corners * k0 } else { 0pt }, clip: true, {
    image(ph.file, width: w, height: h, alt: alt)
    draw-annots(ph.at("annots", default: ()), w, h, "shapes")
    // sous-secteurs de la vue d'ensemble : cadre en tirets, sans trait sur le bord de la photo
    let zones = ph.at("zones", default: ())
    for z in zones {
      let (x, y, zw, zh) = z.rect
      let e = 0.001
      let dash = (paint: white, thickness: 1.2pt * k, dash: (3pt * k, 2pt * k))
      let side(on, a, b) = if not on { place(top + left, line(start: pt(..a), end: pt(..b), stroke: (paint: black.transparentize(50%), thickness: 2pt * k))); place(top + left, line(start: pt(..a), end: pt(..b), stroke: dash)) }
      side(y < e, (x, y), (x + zw, y))
      side(y + zh > 1 - e, (x, y + zh), (x + zw, y + zh))
      side(x < e, (x, y), (x, y + zh))
      side(x + zw > 1 - e, (x + zw, y), (x + zw, y + zh))
    }
    // overlay : full (tout) | lines (tracés seuls) | badges (pastilles seules) | none (photo nue) ;
    // absent = full (anciens data.json)
    let ov = ph.at("overlay", default: "full")
    if ov == "full" or ov == "lines" {
      // style du tracé (thème × photo × voie) : facteur d'épaisseur, trait, liseré
      let lw-of(ln) = lw * ln.at("width", default: 1.0)
      let warned(ln) = ln.at("warn_own", default: false)
      // grande voie : halo translucide continu (du pied au sommet) sous les contours
      // blancs, donc sans jamais masquer un trait voisin ; réglé par le thème (pitch_halo)
      let ph-halo = data.at("pitch_halo", default: none)
      if ph-halo != none {
        for ln in ph.lines.filter(l => l.at("pieces", default: ()).len() > 0) {
          path(ln, (paint: rgb(ph-halo.color).transparentize((1 - ph-halo.opacity) * 100%), thickness: lw-of(ln) * ph-halo.width, cap: "round", join: "round"))
        }
      }
      // voies concernées par un avertissement : liseré rouge entre le halo blanc et le trait
      // voie d'un secteur voisin (border) : tirets
      // pointillés (dotted, projets) ; tirets (dashed, voies d'un secteur voisin)
      let dash-of(ln) = {
        let f = ln.at("width", default: 1.0)
        let d = ln.at("dash", default: if ln.dotted { "dotted" } else { "solid" })
        if d == "dotted" { (array: (0pt, lw-of(ln) * 2.4), phase: 0pt) } else if ln.at("border", default: false) { (3pt * k * f, 2pt * k * f) } else if d == "dashed" { (array: (lw-of(ln) * 2.6, lw-of(ln) * 2.8), phase: 0pt) } else { none }
      }
      // liseré : auto (blanc, presque noir sous une couleur claire) | none | #rrggbb
      let halo-paint(ln) = {
        let h = ln.at("halo", default: "auto")
        if h == "none" { none } else if h == "auto" { halo-of(ln.color) } else { rgb(h) }
      }
      // autres départs d'une voie (starts) : chacun de son pied à la jonction, dessiné comme le tracé
      let starts-of(ln) = ln.at("starts", default: ())
      for ln in ph.lines {
        let hp = halo-paint(ln)
        if hp == none and not warned(ln) { continue }
        let f = ln.at("width", default: 1.0)
        let hs = (paint: if hp == none { white } else { hp }, thickness: lw-of(ln) + if warned(ln) { 4.8pt * f } else { 1.8pt * f }, cap: "round", join: "round", dash: dash-of(ln))
        for s in starts-of(ln) { path(s, hs) }
        path(ln, hs)
      }
      for ln in ph.lines.filter(warned) {
        let ws = (paint: c-warn, thickness: lw-of(ln) + 3pt * ln.at("width", default: 1.0), cap: "round", join: "round", dash: dash-of(ln))
        for s in starts-of(ln) { path(s, ws) }
        path(ln, ws)
      }
      for ln in ph.lines {
        let st(c, fade: none) = (paint: if fade == none { rgb(c) } else { fade-paint(c, fade) }, thickness: lw-of(ln), cap: "round", join: "round", dash: dash-of(ln))
        for s in starts-of(ln) { path(s, st(s.color)) }
        // grande voie : chaque morceau (entre deux relais) à la couleur de sa cotation
        let pcs = ln.at("pieces", default: ())
        if pcs.len() > 0 { for pc in pcs { path(pc, st(pc.color, fade: pc.at("fade", default: none))) } } else { path(ln, st(ln.color, fade: ln.at("fade", default: none))) }
      }
      // tronçon commun avec une voie d'une autre couleur : la voie y repasse en tirets
      // de sa couleur, alternés avec ceux de la référence (au-dessus de tous les tracés)
      for ln in ph.lines {
        for s in ln.at("shared", default: ()) {
          path(s, (paint: rgb(s.color), thickness: lw-of(ln), cap: "butt", dash: (array: (lw-of(ln) * 3, lw-of(ln) * 3), phase: 0pt)))
        }
      }
    }
    if ov == "full" {
      // cotations écrites sur le tracé, à la couleur de la voie, avec un halo blanc
      // facteurs de taille du texte (thème × photo) : appliqués après les bornes
      let tsc = ph.at("text_scale", default: (:))
      let gs = calc.max(8pt, calc.min(13pt * k * (w / cw), 13pt)) * tsc.at("grade", default: 1.0)
      for ln in ph.lines {
        if ln.grade == "" { continue } // grande voie étiquetée : ses étiquettes de longueurs la remplacent
        let fade = ln.at("fade", default: none)
        let to = if fade == none { none } else { fade.color }
        let g(fill, stroke) = grade-ink((c, body) => text(font: f-title, weight: "bold", size: gs, fill: fill(c), stroke: stroke(c),
          top-edge: "cap-height", bottom-edge: "baseline", body), ln.grade, ln.color, to)
        let halo = g(halo-of, c => (paint: halo-of(c), thickness: gs * 0.22, join: "round"))
        let sz = measure(halo)
        let at(body) = place(top + left, dx: ln.grade_pos.at(0) * w - sz.width / 2,
          dy: ln.grade_pos.at(1) * h - sz.height / 2, body)
        at(halo)
        at(g(c => rgb(c), c => none))
      }
      // nom de la voie écrit le long du tracé : Typst n'a pas de texte sur chemin,
      // chaque lettre est donc posée (et tournée) sur la polyligne name_path ; halo
      // blanc sous toutes les lettres, puis la couleur de la voie.
      for ln in ph.lines {
        if ln.at("name_path", default: ()).len() < 2 { continue }
        let sz = calc.max(6pt, ln.name_size * w) * ln.at("name_factor", default: 1.0)
        let pts = ln.name_path.map(p => (p.at(0) * w / 1pt, p.at(1) * h / 1pt))
        let cum = (0.0,)
        for i in range(1, pts.len()) {
          cum.push(cum.last() + calc.sqrt(calc.pow(pts.at(i).at(0) - pts.at(i - 1).at(0), 2) + calc.pow(pts.at(i).at(1) - pts.at(i - 1).at(1), 2)))
        }
        let plen = cum.last()
        let chars = ln.name_text.clusters()
        let glyph(c, fill, stroke) = text(font: f-title, weight: "bold", size: sz, fill: fill, stroke: stroke,
          top-edge: "cap-height", bottom-edge: "baseline", c)
        let gw = chars.map(c => measure(glyph(c, black, none)).width / 1pt)
        let capsz = measure(glyph("H", black, none)).height
        let start = plen / 2 - gw.sum() / 2
        // point et tangente à l'abscisse curviligne s (prolongées au-delà des extrémités)
        let at-len(s) = {
          let i = 1
          while i < pts.len() - 1 and cum.at(i) < s { i += 1 }
          let (x0, y0) = pts.at(i - 1)
          let (x1, y1) = pts.at(i)
          let seg = cum.at(i) - cum.at(i - 1)
          let u = if seg > 0 { (s - cum.at(i - 1)) / seg } else { 0 }
          (x0 + (x1 - x0) * u, y0 + (y1 - y0) * u, calc.atan2(x1 - x0, y1 - y0))
        }
        let items = ()
        let off = start
        for (c, cwid) in chars.zip(gw) {
          let (x, y, a) = at-len(off + cwid / 2)
          items.push((c, cwid, x, y, a))
          off += cwid
        }
        for pass in (0, 1) {
          for (c, cwid, x, y, a) in items {
            if c.trim() == "" { continue }
            let body = if pass == 0 { glyph(c, halo-of(ln.color), (paint: halo-of(ln.color), thickness: sz * 0.22, join: "round")) } else { glyph(c, rgb(ln.color), none) }
            place(top + left, dx: x * 1pt - cwid * 1pt / 2, dy: y * 1pt - capsz,
              rotate(a, origin: bottom + center, body))
          }
        }
      }
      // étiquettes des longueurs d'une grande voie, posées à côté du trait par le Go
      // (pitch_labels) : « L2 » en petit au-dessus de la cotation de la longueur, dans
      // la couleur de cette cotation, comme une cotation normale (halo blanc) ; « L2 »
      // seul, un peu plus petit, si la longueur n'a pas de cotation. Elles remplacent
      // la cotation de la voie.
      for ln in ph.lines {
        for pl in ln.at("pitch_labels", default: ()) {
          let g(fill, stroke) = {
            let t(sz, c, body) = text(font: f-title, weight: "bold", size: sz, fill: fill(c), stroke: stroke(c),
              top-edge: "cap-height", bottom-edge: "baseline", body)
            if pl.at("grade", default: "") == "" { t(gs * 0.8, pl.color, pl.text) } else {
              stack(dir: ttb, spacing: gs * 0.12, align(center, t(gs * 0.7, pl.color, pl.text)),
                align(center, grade-ink((c, body) => t(gs, c, body), pl.grade, pl.color, pl.at("color_to", default: none))))
            }
          }
          let halo = g(halo-of, c => (paint: halo-of(c), thickness: gs * 0.2, join: "round"))
          let sz = measure(halo)
          let at(body) = place(top + left, dx: pl.x * w - sz.width / 2, dy: pl.y * h - sz.height / 2, body)
          at(halo)
          at(g(c => rgb(c), c => none))
        }
      }
      // relais : symbole du type, à l'échelle des pastilles (text_scale.badge)
      let rd = 4.4mm * k * tsc.at("badge", default: 1.0) * (if data.at("look", default: (:)).at("schema", default: false) { 0.62 } else { 1.0 })
      for ln in ph.lines {
        for p in ln.relays {
          place(top + left, dx: p.x * w - rd / 2, dy: p.y * h - rd / 2, relay-symbol(p.at("type", default: "relais"), rd))
        }
      }
    }
    let bsc = ph.at("text_scale", default: (:)).at("badge", default: 1.0)
    let bw = 5.4mm * k * bsc
    // traits de rappel des pastilles écartées de leur pied : tous sous les pastilles
    if ov == "full" or ov == "badges" { for ln in ph.lines {
      if ln.at("leader_from", default: none) != none {
        let (fx, fy) = (ln.leader_from.at(0) * w, ln.leader_from.at(1) * h)
        let (lx, ly) = (ln.label.at(0) * w, ln.label.at(1) * h)
        place(top + left, line(start: (fx, fy), end: (lx, ly), stroke: (paint: white, thickness: 2.4pt * k, cap: "round")))
        place(top + left, line(start: (fx, fy), end: (lx, ly), stroke: (paint: rgb(ln.color), thickness: 1pt * k, cap: "round")))
      }
    } }
    if ov == "full" or ov == "badges" { for ln in ph.lines {
      let closed = ln.at("closed", default: false)
      let num-of(fill) = text(font: f-title, weight: "bold", size: 9.5pt * k * bsc, fill: fill, top-edge: "cap-height", bottom-edge: "baseline", ln.num)
      let num = num-of(if ln.at("border", default: false) or closed { rgb(ln.color) } else { black })
      // carrée, élargie pour un numéro long (« 12bis »)
      let lw = calc.max(bw, if ln.num.clusters().len() > 2 { measure(num).width + 1.6mm * k * bsc } else { 0pt })
      // pastille du pied, puis étiquettes de rappel posées sur le tracé (recalls)
      for c in (ln.label,) + ln.at("recalls", default: ()) {
        place(top + left, dx: c.at(0) * w - lw / 2, dy: c.at(1) * h - bw / 2, photo-badge(ln, lw, bw, bsc, num, num-of))
        // voie fermée : pastille barrée d'une croix rouge, liseré blanc
        if closed {
          let (x0, y0) = (c.at(0) * w - lw / 2 - 0.6mm * k * bsc, c.at(1) * h - bw / 2 - 0.6mm * k * bsc)
          let (x1, y1) = (c.at(0) * w + lw / 2 + 0.6mm * k * bsc, c.at(1) * h + bw / 2 + 0.6mm * k * bsc)
          for (paint, th) in ((white, 2.6pt), (c-warn, 1.3pt)) {
            let st = (paint: paint, thickness: th * k * bsc, cap: "round")
            place(top + left, line(start: (x0, y0), end: (x1, y1), stroke: st))
            place(top + left, line(start: (x0, y1), end: (x1, y0), stroke: st))
          }
        }
      }
      // petit sens interdit accolé à la pastille, du côté choisi par le Go (warn_side)
      if ln.at("warn", default: false) {
        let wd = bw * 0.84
        let g = 0.5mm * k
        let (bx, by) = (ln.label.at(0) * w, ln.label.at(1) * h)
        let side = ln.at("warn_side", default: "r")
        let (dx, dy) = if side == "l" { (bx - lw / 2 - g - wd, by - wd / 2) } else if side == "t" { (bx - wd / 2, by - bw / 2 - g - wd) } else if side == "b" { (bx - wd / 2, by + bw / 2 + g) } else { (bx + lw / 2 + g, by - wd / 2) }
        place(top + left, dx: dx, dy: dy, no-entry(wd, ring: true))
      }
    } }
    // tracés seuls : le numéro de chaque voie écrit seul, à la couleur de la voie, liseré blanc,
    // posé par le Go (num_pos) sans chevaucher un autre numéro ni déborder de la photo
    if ov == "lines" {
      let ns = ph.at("num_size", default: 0.012) * w
      for ln in ph.lines {
        let at = ln.at("num_pos", default: none)
        if at == none { continue }
        let g(fill, stroke) = text(font: f-title, weight: "bold", size: ns, fill: fill, stroke: stroke,
          top-edge: "cap-height", bottom-edge: "baseline", ln.num)
        let halo = g(halo-of(ln.color), (paint: halo-of(ln.color), thickness: ns * 0.24, join: "round"))
        let sz = measure(halo)
        let put(body) = place(top + left, dx: at.at(0) * w - sz.width / 2, dy: at.at(1) * h - sz.height / 2, body)
        put(halo)
        put(g(rgb(ln.color), none))
      }
    }
    draw-annots(ph.at("annots", default: ()), w, h, "marks")
    // nom de chaque sous-secteur, en haut de son cadre, par-dessus les tracés
    for z in zones {
      let (x, y, zw, zh) = z.rect
      let fs = calc.max(6.5pt, calc.min(11pt, 9pt * k * (w / cw)))
      let lab = box(fill: black.transparentize(32%), radius: fs * 0.8, inset: (x: fs * 0.6, y: fs * 0.25),
        text(font: f-title, weight: "bold", size: fs, fill: white, z.name))
      place(top + left, dx: x * w, dy: y * h + 2mm * k, box(width: zw * w, align(center, lab)))
    }
  })
}

// Échantillon du halo des grandes voies pour la légende : trois bouts de trait aux
// couleurs de cotations, bout à bout, sur la bande du halo.
#let halo-sample(d) = {
  let hl = data.at("pitch_halo", default: none)
  let lwd = d * 0.2
  let hc = if hl == none { white } else { rgb(hl.color).transparentize((1 - hl.opacity) * 100%) }
  box(width: d * 1.6, height: d, {
    // fond de photo neutre pour que la bande translucide se voie
    place(top + left, rect(width: d * 1.6, height: d, fill: luma(150), radius: 0.6mm * k))
    let ln(c, stroke) = place(top + left, curve(stroke: stroke, curve.move((d * 0.2, d * 0.5)), curve.line((d * 1.4, d * 0.5))))
    ln(none, (paint: hc, thickness: if hl == none { lwd } else { lwd * hl.width }, cap: "round"))
    ln(none, (paint: white, thickness: lwd * 1.5, cap: "round"))
    for (i, c) in ("#008000", "#0055d4", "#f1d750").enumerate() {
      place(top + left, curve(stroke: (paint: rgb(c), thickness: lwd, cap: "round"), curve.move((d * (0.2 + 0.4 * i), d * 0.5)), curve.line((d * (0.6 + 0.4 * i), d * 0.5))))
    }
  })
}

// Entrées de la légende (data.legend) : symbole, centré dans une case de même largeur, et libellé.
#let annot-legend-items(lg, d) = lg.map(e => box(baseline: 25%, width: d * 1.6, align(center, if e.kind == "zone" {
    let col = annot-col(e, annot-red)
    box(width: d, height: d, rect(width: d, height: d, fill: annot-fill(col, e.at("fill", default: "hachures")), stroke: (paint: col, thickness: 0.6pt, dash: (array: (1.6pt, 1pt), phase: 0pt))))
  } else if e.kind == "belay" { relay-symbol(e.belay, d) } else if e.kind == "halo" { halo-sample(d) } else if e.kind == "project" or e.kind == "closed" {
    // bout de tracé : pointillés d'un projet, tirets gris d'une voie fermée (ClosedColor)
    let t = d * 0.2
    let (col, dash) = if e.kind == "project" { (c-accent, (array: (0pt, t * 2.4), phase: 0pt)) } else { (rgb("#8c8c8c"), (array: (t * 2.6, t * 2.8), phase: 0pt)) }
    box(width: d * 1.6, height: d, place(top + left, curve(stroke: (paint: col, thickness: t, cap: "round", dash: dash), curve.move((d * 0.15, d * 0.5)), curve.line((d * 1.45, d * 0.5)))))
  } else if e.kind == "path" {
    // trait du chemin, à son style
    let st = e.at("style", default: "sentier")
    let col = annot-col(e, rgb("#7a4a12"))
    let t = 0.9pt
    let dash = if st == "sentier" { (array: (t * 2.4, t * 1.8), phase: 0pt) } else if st == "limite" { (array: (t * 3.4, t * 1.8), phase: 0pt) } else if st == "rappel" { (array: (t * 3.6, t * 1.4, t * 0.6, t * 1.4), phase: 0pt) } else if st == "linkup" { (array: (0pt, t * 2.2), phase: 0pt) } else { none }
    let t = if st == "linkup" { t * 1.4 } else { t }
    box(width: d, height: d, place(top + left, curve(stroke: (paint: col, thickness: t, cap: "round", dash: dash),
      curve.move((0pt, d * 0.7)), curve.cubic((d * 0.35, d * 0.7), (d * 0.45, d * 0.3), (d, d * 0.3)))))
  } else { picto-img(e.picto, d) })) + h(1.2mm) + text(weight: "bold", e.label) + if e.at("detail", default: "") != "" { [#L.colon ] + e.detail })
// Légende unique du document (data.legend), sous la table des secteurs : titre, puis les
// entrées en colonnes, w de large.
#let doc-legend(w) = {
  let lg = data.at("legend", default: ())
  if lg.len() > 0 {
    v(8mm * k)
    title-rule(L.legend, size: 14pt)
    v(3mm * k)
    block(width: w, text(size: 7.8pt * k, grid(columns: (1fr,) * (if w > 160mm { 4 } else { 3 }), column-gutter: 4mm * k, row-gutter: 2.6mm * k,
      ..annot-legend-items(lg, 4mm * k))))
  }
}

#let photo-caption(p) = {
  if p.caption != "" or p.credit != "" {
    v(1.2mm)
    align(right, text(size: 7pt * k, style: "italic", fill: c-muted)[#md(p.caption)#if p.caption != "" and p.credit != "" [ — ]#if p.credit != "" [#L.photo#L.colon #p.credit]])
  }
}

// Répartition de hauteurs en deux colonnes : indice de coupure minimisant la plus haute.
#let best-split(hs) = {
  let total = hs.sum(default: 0pt)
  let best = 0
  let best-h = total
  let acc = 0pt
  for (i, h) in hs.enumerate() {
    acc += h
    let m = if acc > total - acc { acc } else { total - acc }
    if m < best-h { best-h = m; best = i + 1 }
  }
  (best, best-h)
}

// ---- couverture ----------------------------------------------------------
#set page(width: pw, height: ph, margin: 0pt, footer: none, bleed: bleed)
// Face de couverture fw × fh. ext : débord des fonds de chaque côté (fond perdu de l'imprimé ; le texte
// reste placé d'après la page coupée).
#let no-ext = (left: 0pt, right: 0pt, top: 0pt, bottom: 0pt)
// Un texte de couverture composée (data.cover_design.texts) : position, largeur et taille relatives à la
// page fw × fh ; x est le bord gauche, le milieu ou le bord droit du bloc selon l'alignement, y son haut.
#let cover-text(t, fw, fh) = {
  let w = t.w * fw
  let ax = if t.align == "left" { 0 } else if t.align == "right" { 1 } else { 0.5 }
  let al = if t.align == "left" { left } else if t.align == "right" { right } else { center }
  let sz = t.size / 100 * fh
  let fnt = if t.font != "" { (t.font, f-title) } else { f-title }
  // lignes de la hauteur de la police (ascendantes et descendantes), comme le texte de l'éditeur
  let body(fill, stroke) = block(width: w, align(al, {
    set par(leading: 0.12em, spacing: 0.12em)
    set text(font: fnt, size: sz, weight: if t.bold { "bold" } else { "regular" }, style: if t.italic { "italic" } else { "normal" },
      top-edge: "ascender", bottom-edge: "descender", fill: fill, stroke: stroke, hyphenate: false)
    t.text
  }))
  let x = t.x * fw - ax * w
  let y = t.y * fh
  if t.shadow { place(top + left, dx: x + sz * 0.05, dy: y + sz * 0.05, body(black.transparentize(40%), none)) }
  place(top + left, dx: x, dy: y, body(rgb(t.color), if t.outline != "" { (paint: rgb(t.outline), thickness: sz * 0.045) } else { none }))
}
// Formes et tracés d'une couverture composée (cv.shapes), celles de devant (front) ou de derrière les textes.
// Coordonnées relatives à la page fw × fh, épaisseurs et rayons en pour cent de sa hauteur ; un tracé à main
// levée est une courbe de Catmull-Rom par ses points (même calcul que l'éditeur, cover-editor.js).
#let cover-shapes(list, fw, fh, front) = for sh in list.filter(s => s.at("front", default: false) == front) {
  let op = sh.at("opacity", default: 0)
  let op = if op == 0 { 1 } else { op }
  let col(c) = if c == "" { none } else { rgb(c).transparentize((1 - op) * 100%) }
  let w = sh.at("width", default: 0) / 100 * fh
  let sc = sh.at("stroke", default: "")
  let stroke = if sc != "" and w > 0pt { (paint: col(sc), thickness: w, cap: "round", join: "round") } else { none }
  let fill = col(sh.at("fill", default: ""))
  if sh.kind == "image" {
    place(top + left, dx: sh.at("x", default: 0) * fw, dy: sh.at("y", default: 0) * fh, image(sh.file, width: sh.w * fw, height: sh.h * fh, fit: "stretch"))
  } else if sh.kind == "rect" or sh.kind == "ellipse" {
    let (bw, bh) = (sh.w * fw, sh.h * fh)
    place(top + left, dx: sh.at("x", default: 0) * fw, dy: sh.at("y", default: 0) * fh,
      if sh.kind == "rect" { rect(width: bw, height: bh, fill: fill, stroke: stroke, radius: sh.at("radius", default: 0) / 100 * fh) }
      else { ellipse(width: bw, height: bh, fill: fill, stroke: stroke) })
  } else {
    let pts = sh.points.map(p => (p.at(0) * fw, p.at(1) * fh))
    if sh.kind == "line" {
      let (a, b) = (pts.at(0), pts.at(1))
      if sh.at("arrow", default: false) {
        // pointe : triangle plein au bout, le trait s'arrête à sa base
        let (dx, dy) = (b.at(0) - a.at(0), b.at(1) - a.at(1))
        let len = calc.sqrt(calc.pow(dx / 1pt, 2) + calc.pow(dy / 1pt, 2)) * 1pt
        let l = calc.min(calc.max(w * 4, 0.012 * fh), len)
        let (ux, uy) = if len > 0pt { (dx / len, dy / len) } else { (1, 0) }
        let base = (b.at(0) - ux * l, b.at(1) - uy * l)
        place(top + left, line(start: a, end: base, stroke: stroke))
        place(top + left, polygon(fill: col(sc), b, (base.at(0) - uy * l * 0.6, base.at(1) + ux * l * 0.6), (base.at(0) + uy * l * 0.6, base.at(1) - ux * l * 0.6)))
      } else {
        place(top + left, line(start: a, end: b, stroke: stroke))
      }
    } else {
      let n = pts.len()
      let at(i) = pts.at(calc.clamp(i, 0, n - 1))
      let segs = range(n - 1).map(i => {
        let (p0, p1, p2, p3) = (at(i - 1), at(i), at(i + 1), at(i + 2))
        curve.cubic((p1.at(0) + (p2.at(0) - p0.at(0)) / 6, p1.at(1) + (p2.at(1) - p0.at(1)) / 6),
          (p2.at(0) - (p3.at(0) - p1.at(0)) / 6, p2.at(1) - (p3.at(1) - p1.at(1)) / 6), p2)
      })
      place(top + left, curve(stroke: stroke, curve.move(pts.at(0)), ..segs))
    }
  }
}
// Couverture composée cv (data.cover_design, ou la couverture d'un site) : image cadrée sur cv.focus, sans
// rien écrit dessus, sinon aplat ; puis les textes posés dans l'éditeur.
#let designed-face(fw, fh, cv, ext: no-ext) = block(width: fw, height: fh, {
  let bw = fw + ext.left + ext.right
  let bh = fh + ext.top + ext.bottom
  if cv.image != "" {
    let iw = cv.w * 1pt
    let ih = cv.h * 1pt
    let s = calc.max(bw / iw, bh / ih)
    let dw = iw * s
    let dh = ih * s
    place(top + left, dx: -ext.left, dy: -ext.top, block(width: bw, height: bh, clip: true,
      place(top + left, dx: -(dw - bw) * cv.focus.at(0), dy: -(dh - bh) * cv.focus.at(1), image(cv.image, width: dw, height: dh))))
  } else {
    place(top + left, dx: -ext.left, dy: -ext.top, rect(width: bw, height: bh, fill: if cv.color != "" { rgb(cv.color) } else { c-accent }))
  }
  let shapes = cv.at("shapes", default: ())
  cover-shapes(shapes, fw, fh, false)
  for t in cv.texts { cover-text(t, fw, fh) }
  cover-shapes(shapes, fw, fh, true)
})
#let cover-face(fw, fh, ext: no-ext) = block(width: fw, height: fh, {
  let bw = fw + ext.left + ext.right
  let bh = fh + ext.top + ext.bottom
  let bg(body) = place(top + left, dx: -ext.left, dy: -ext.top, block(width: bw, height: bh, clip: true, body))
  let cv = data.at("cover_design", default: none)
  if cv != none {
    designed-face(fw, fh, cv, ext: ext)
  } else {
    // Couverture générée (aucune image de couverture) : fond = panorama ou mosaïque de photos du topo,
    // sinon aplat de la couleur d'accent ; titre, sous-titre, auteurs et date sur un cartouche lisible.
    let art = data.at("cover_art", default: ())
    let tile(a) = image(a.file, width: 100%, height: 100%, fit: "cover")
    let g = 1.2mm
    let half = bh / 2 - g / 2
    bg(if art.len() == 0 {
      block(width: bw, height: bh, fill: c-accent)
    } else if art.len() == 1 {
      tile(art.at(0))
    } else if art.len() == 2 {
      grid(columns: if fw > fh { (1fr, 1fr) } else { (1fr,) }, rows: if fw > fh { (bh,) } else { (half, half) },
        gutter: g, ..art.map(tile))
    } else if art.len() == 3 {
      grid(columns: (1.4fr, 1fr), rows: (half, half), gutter: g,
        grid.cell(rowspan: 2, tile(art.at(0))), tile(art.at(1)), tile(art.at(2)))
    } else {
      grid(columns: (1fr, 1fr), rows: (half, half), gutter: g, ..art.map(tile))
    })
    if art.len() > 0 { bg(rect(width: bw, height: bh, fill: black.transparentize(62%))) }
    let by = data.authors.filter(a => a.role in ("Auteur", "Author")).map(a => a.names.join(", ")).join(", ")
    place(center + horizon, block(width: calc.min(fw * 0.78, 190mm), fill: rgb(data.colors.background),
      radius: 5mm * k, inset: (x: 14mm * k, y: 12mm * k), {
        set align(center)
        line(length: 100%, stroke: 1.2pt + c-accent)
        v(7mm * k)
        text(font: f-title, weight: "bold", size: 42pt * k, data.title)
        if data.subtitle != "" { v(3mm * k); text(font: f-title, size: 17pt * k, fill: c-muted, style: "italic", data.subtitle) }
        if by != "" { v(7mm * k); text(size: 12pt * k, by) }
        if data.date != "" { v(6mm * k); box(fill: c-badge, radius: 10mm, inset: (x: 5mm * k, y: 1.8mm * k), text(font: f-title, size: 12pt * k, fill: white, data.date)) }
        v(7mm * k)
        line(length: 100%, stroke: 1.2pt + c-accent)
      }))
  }
})
// Couverture : pleine page ; page portrait si « cover » est dans pdf.portrait.
#let cover-p = want-portrait("cover")
#if show-cover {
  if cover-p { page(width: short, height: long, cover-face(short, long)) } else { cover-face(pw, ph) }
}

// Couverture imprimée à plat (scope « cover ») : 4e de couverture, dos, 1re, côte à côte sur une seule page,
// fond perdu tout autour. Le dos (print.spine, en mm) dépend du nombre de pages et du papier.
#let back-face(fw, fh, ext: no-ext) = block(width: fw, height: fh, {
  place(top + left, dx: -ext.left, dy: -ext.top, rect(width: fw + ext.left + ext.right, height: fh + ext.top + ext.bottom, fill: c-accent))
  let nroutes = data.sectors.map(s => s.num_routes).sum(default: 0)
  let counts = (
    if multi { counted(sites.len(), L.at("site_one", default: "site"), L.at("sites_word", default: "sites")) },
    counted(data.sectors.len(), L.at("sector_one", default: "secteur"), L.at("sectors_word", default: "secteurs")),
    n-routes(nroutes),
  ).filter(x => x != none).join(" · ")
  let intro = data.intro.split("\n\n").map(p => p.trim()).find(p => p != "" and not p.starts-with("#") and not p.starts-with("!"))
  let by = data.authors.filter(a => a.role in ("Auteur", "Author")).map(a => a.names.join(", ")).join(", ")
  place(center + horizon, block(width: calc.min(fw * 0.74, 160mm), fill: rgb(data.colors.background),
    radius: 4mm * k, inset: (x: 11mm * k, y: 10mm * k), {
      set align(center)
      text(font: f-title, weight: "bold", size: 22pt * k, data.title)
      if data.subtitle != "" { v(2mm * k); text(font: f-title, size: 12pt * k, fill: c-muted, style: "italic", data.subtitle) }
      v(4mm * k)
      line(length: 40%, stroke: 1pt + c-accent)
      v(4mm * k)
      text(size: 10pt * k, weight: "bold", counts)
      if intro != none {
        v(4mm * k)
        set align(left)
        set par(justify: true)
        text(size: 8.5pt * k, md(intro))
      }
      v(5mm * k)
      set align(center)
      if by != "" { text(size: 9pt * k, by); linebreak() }
      text(size: 7.5pt * k, fill: c-muted, (data.date, data.license).filter(x => x != "").join(" · "))
    }))
})
#let spine-face(sw, fh, ext: no-ext) = block(width: sw, height: fh, {
  place(top + left, dy: -ext.top, rect(width: sw, height: fh + ext.top + ext.bottom, fill: c-accent))
  // titre lisible de bas en haut (usage français), seulement si le dos le permet
  if sw >= 6mm {
    let sz = calc.min(sw * 0.5, 16pt)
    place(center + horizon, rotate(-90deg, reflow: true,
      box(width: fh - 30mm, align(center + horizon, text(font: f-title, weight: "bold", size: sz, fill: white,
        data.title + if data.date != "" { h(sz) + text(weight: "regular", data.date) })))))
  }
})
#if scope == "cover" {
  let sw = print.spine * 1mm
  page(width: 2 * pw + sw, height: ph, margin: 0pt, footer: none, bleed: bleed, {
    place(top + left, back-face(pw, ph, ext: (left: bleed, right: 0pt, top: bleed, bottom: bleed)))
    place(top + left, dx: pw, spine-face(sw, ph, ext: (left: 0pt, right: 0pt, top: bleed, bottom: bleed)))
    place(top + left, dx: pw + sw, cover-face(pw, ph, ext: (left: 0pt, right: bleed, top: bleed, bottom: bleed)))
  })
}

// ---- pages courantes -------------------------------------------------------
// motif de fond (look.pattern) : contours, courbes de niveau fines de la couleur des pastilles ; une courbe
// sur cinq plus marquée, comme sur une carte
#let page-pattern = if data.at("look", default: (:)).at("pattern", default: "") == "contours" {
  let n = calc.ceil(ph / 9mm) + 4
  for i in range(n) {
    let y = -14mm + i * 9mm
    place(top + left, curve(stroke: (paint: c-badge.transparentize(if calc.rem(i, 5) == 0 { 74% } else { 87% }), thickness: if calc.rem(i, 5) == 0 { 0.9pt } else { 0.45pt }),
      curve.move((-8mm, y)), curve.cubic((pw * 0.28, y + 22mm + calc.rem(i, 4) * 2mm), (pw * 0.55, y - 9mm), (pw * 0.78, y + 8mm)),
      curve.cubic((pw * 0.9, y + 14mm), (pw * 0.97, y + 2mm), (pw + 8mm, y + 10mm))))
  }
} else { none }
// imprimé : la marge de reliure côté dos (à gauche des pages impaires), le numéro côté extérieur
#let outer = if print == none { (..) => right } else { p => if calc.odd(p) { right } else { left } }
#set page(margin: if print == none { (x: mg, top: mg, bottom: mg-bottom) } else { (inside: mg + bind, outside: mg, top: mg, bottom: mg-bottom) },
  binding: left, footer-descent: 3mm, background: page-pattern,
  footer: if scope in ("", "front", "choices") {
    if st-footer == "none" { none } else {
      context if print-part != "interior" or here().page() <= locate(<end-of-body>).page() {
        // une seule ligne : les fiches de la page (si elle en porte), puis le numéro de page
        let sheets = query(<choice-sheet>).filter(m => m.location().page() == here().page()).map(m => m.value)
        let sh = if sheets.len() == 0 { "" } else {
          let (a, b) = (sheets.first().n, sheets.last().n)
          (if a == b { L.choice_sheet.replace("{0}", str(a)) } else { L.choice_sheets.replace("{0}", str(a) + "-" + str(b)) }).replace("{1}", str(sheets.first().m)) + " · "
        }
        let num = if st-footer == "number" { counter(page).display() } else { [#counter(page).display() / #counter(page).final().first()] }
        align(outer(here().page()), text(size: 8pt * k, fill: c-muted, [#sh#num]))
      }
    }
  } else {
    align(right, text(size: 8pt * k, fill: c-muted, L.at("preview", default: "aperçu")))
  })

// Mention de l'outil (« Réalisé avec croquis »), dans les crédits et dans le fascicule des voies choisies.
// Obligatoire : un gabarit qui l'omet la reçoit en fin de document (internal/render/pdf, madeWithTypst).
#let made-with-line = align(center, text(size: 7pt * k, fill: c-muted)[#L.at("made_with", default: "Réalisé avec") #link(data.at("made_with_url", default: "https://puppetmaster.github.io/topos/"), data.at("made_with", default: "croquis"))])
// Crédits : rôles et noms à gauche, parution et licence à droite (bloc bas, en largeur).
#let credits-block = {
  title-rule(L.credits, size: 15pt)
  v(3mm * k)
  grid(columns: (1fr, 1fr), column-gutter: 14mm * k, align: (left + top, center + top),
    grid(columns: (auto, 1fr), column-gutter: 5mm, row-gutter: 2.5mm, align: (right + top, left + top),
      ..data.authors.map(a => (strong(a.role + (if a.role in ("Auteur", "Author") and a.names.len() > 1 { "s" }) + L.colon), a.names.join(", "))).flatten(),
      ..if data.date != "" { (strong(L.published + L.colon), data.date) } else { () }),
    if data.license != "" [
      #L.license \
      #strong(data.license) \
      #if data.license_url != "" { link(data.license_url, text(fill: c-accent, size: 8pt * k, data.license_url)) }
    ])
  // Mention discrète de l'outil, sous les crédits.
  v(3mm * k)
  made-with-line
}
// Les crédits rejoignent la présentation quand il reste la place (sinon : en tête de la table des sites).
#let credits-on-intro = state("credits-on-intro", false)


// Sites : secteurs d'un site, dans data.sectors (seuls ceux présents : un aperçu partiel n'en a pas tous).
#let site-sectors(st) = data.sectors.filter(sec => sec.at("site", default: "") == st.slug)
// ---- table des sites et des secteurs ----
// Un tableau par site (un seul pour un topo d'un site) : une ligne par secteur, une colonne par niveau, le nombre de voies
// dans une case de la couleur du niveau, la page à droite.
#let table-on-intro = state("table-on-intro", false)
// Zone utile de la table des secteurs : celle d'une page portrait si « stats » est dans pdf.portrait.
#let stats-p = want-portrait("stats")
#let tbl-w = if stats-p { cw-p } else { cw }
#let tbl-h = if stats-p { ch-p } else { ch }
#let table-title = title-rule(if multi { L.sites } else { L.sectors }, size: 17pt)
// niveaux du tableau : du premier au dernier que le topo contient, puis « ? » s'il a des voies sans niveau connu
#let table-bands = if data.sectors.len() == 0 { () } else {
  let hs = data.sectors.at(0).histogram
  let used = hs.enumerate().map(((i, b)) => data.sectors.any(sec => sec.histogram.at(i).count > 0))
  let known = range(hs.len()).filter(i => hs.at(i).band != "?")
  let on = known.filter(i => used.at(i))
  range(hs.len()).filter(i => if hs.at(i).band == "?" { used.at(i) } else { on.len() > 0 and i >= on.first() and i <= on.last() })
}
// format des tableaux dans une largeur w : une colonne de tableaux en portrait, deux en paysage ; cw, largeur d'un niveau
#let table-fmt(w) = {
  let n = calc.max(1, calc.floor((w + gut) / (112mm * k + gut)))
  let colw = (w - (n - 1) * gut) / n
  (w: w, cols: n, colw: colw, cw: calc.min(8.6mm * k, (colw * 0.52 - 21mm * k) / calc.max(1, table-bands.len())))
}
#let table-line(f, cells) = grid(columns: (1fr, 9mm * k) + (f.cw,) * table-bands.len() + (12mm * k,),
  align: (left + horizon,) + (center + horizon,) * (table-bands.len() + 1) + (right + horizon,), ..cells)
// ligne d'un secteur ; s : échelle des hauteurs
#let table-row(f, sec, s) = block(width: 100%, breakable: false, above: 0pt, below: 0pt, inset: (x: 1.5mm * k), stroke: (bottom: 0.3pt + c-muted.transparentize(70%)), {
  let rh = 4.9mm * k * s
  table-line(f, (
    block(inset: (y: 0.5mm * k * s), {
      set par(leading: 0.35em)
      let name = text(size: 8.4pt * k, weight: "semibold", sec.name)
      if scope == "" { link(label("sec-" + sec-key(sec)), name) } else { name }
      if sec.orientation != "" { text(size: 7pt * k, fill: c-muted)[ #sec.orientation] }
      if sec.at("warn", default: false) { [ ]; inline-no-entry(2.6mm * k) }
    }),
    box(height: rh, align(horizon, text(size: 7.8pt * k, fill: c-muted, str(sec.num_routes)))),
    ..table-bands.map(i => {
      let b = sec.histogram.at(i)
      if b.count == 0 { text(size: 7pt * k, fill: c-muted.transparentize(50%))[·] } else {
        box(width: f.cw * 0.88, height: rh * 0.82, radius: calc.min(st-corners, 0.8mm * k), fill: rgb(b.color),
          align(center + horizon, text(size: 7.4pt * k, weight: "bold", fill: rgb(b.at("text", default: "#000000")), str(b.count))))
      }
    }),
    if scope == "" { context text(size: 8.4pt * k, str(counter(page).at(label("sec-" + sec-key(sec))).first())) },
  ))
})
// en-tête d'un tableau : nom du site (lien vers sa page ; none : nombre de secteurs), nombre de voies, niveaux, page ; cont : suite sur une autre colonne
#let table-head(f, st, secs, cont: false) = block(width: 100%, breakable: false, above: 0pt, below: 0pt, fill: c-muted.transparentize(88%),
  radius: calc.min(st-corners, 1mm), inset: (x: 1.5mm * k, y: 0.9mm * k), table-line(f, (
    if st == none { if not cont { text(size: 8pt * k, weight: "bold", fill: c-muted, counted(secs.len(), L.at("sector_one", default: "secteur"), L.at("sectors_word", default: "secteurs"))) } } else {
      if st.at("warn", default: false) { inline-no-entry(3.2mm * k); h(1.2mm * k) }
      let name = text(font: f-title, weight: "bold", size: 12pt * k, st.name)
      if scope == "" { link(label("site-" + st.slug), name) } else { name }
      if cont { text(size: 8pt * k, fill: c-muted)[ …] }
    },
    if st != none or not cont { text(size: 8pt * k, weight: "bold", str(secs.map(sec => sec.num_routes).sum(default: 0))) },
    ..table-bands.map(i => text(size: 8pt * k, weight: "bold", fill: c-muted, data.sectors.at(0).histogram.at(i).band)),
    if st != none and scope == "" { context text(size: 8.4pt * k, weight: "bold")[#L.page #counter(page).at(label("site-" + st.slug)).first()] },
  )))
// tableaux à l'échelle s, avec leurs hauteurs (à lire dans un contexte)
#let table-group(f, st, secs, s) = {
  let hof(it) = measure(block(width: f.colw, it)).height
  let rows = secs.map(sec => table-row(f, sec, s))
  (head: table-head(f, st, secs), cont: table-head(f, st, secs, cont: true), hh: hof(table-head(f, st, secs)), rows: rows, hs: rows.map(hof))
}
#let table-groups(f, s) = if multi {
  sites.map(st => table-group(f, st, site-sectors(st), s)) + data.at("draft_sites", default: ()).map(name => {
    // site en construction : nommé, grisé, sans secteurs ni page
    let head = block(width: 100%, inset: (x: 1.5mm * k), text(fill: c-muted)[#text(font: f-title, weight: "bold", size: 12pt * k, name) #h(2mm) #box(stroke: (paint: c-muted, thickness: 0.6pt, dash: "dashed"), radius: 2mm, inset: (x: 1.6mm, y: 0.8mm), text(size: 7.5pt * k, L.at("draft", default: "En construction")))])
    (head: head, cont: head, hh: measure(block(width: f.colw, head)).height, rows: (), hs: ())
  })
} else if data.sectors.len() > 0 { (table-group(f, none, data.sectors, s),) } else { () }
// Range les tableaux dans des colonnes de hauteur first (première page) puis rest. Un site reste entier quand le vide laissé
// au bas de la colonne est petit ; sinon il continue sur la suivante, en-tête répété, jamais avec une ligne seule.
#let table-pack(f, groups, first, rest) = {
  let cap(i) = if i < f.cols { first } else { rest }
  let gap = 2.4mm * k
  let (cols, hs) = ((), ())
  let (cur, used) = ((), 0pt)
  for g in groups {
    let n = g.rows.len()
    let room = cap(cols.len()) - used - gap
    let whole = g.hh + g.hs.sum(default: 0pt)
    if cur.len() > 0 and whole > room and (g.hh + g.hs.slice(0, calc.min(3, n)).sum(default: 0pt) > room or (whole <= cap(cols.len() + 1) and room < 0.3 * cap(cols.len()))) {
      cols.push(cur); hs.push(used); cur = (); used = 0pt
    }
    if cur.len() > 0 { cur.push(v(gap)); used += gap }
    cur.push(g.head); used += g.hh
    for (i, r) in g.rows.enumerate() {
      let need = g.hs.at(i) + if i == n - 2 and i > 1 { g.hs.at(n - 1) } else { 0pt }
      if used + need > cap(cols.len()) and used > g.hh {
        cols.push(cur); hs.push(used); cur = (g.cont,); used = g.hh
      }
      cur.push(r); used += g.hs.at(i)
    }
  }
  if cur.len() > 0 { cols.push(cur); hs.push(used) }
  (cols: cols, hs: hs)
}
// sous les tableaux : sens de la marque rouge, puis accès d'un topo à un seul site
#let table-foot = {
  if data.sectors.any(sec => sec.at("warn", default: false)) { block(above: 1.8mm * k, below: 0pt, text(size: 7.5pt * k, fill: c-warn, weight: "bold")[#inline-no-entry(2.6mm * k) #warn-word]) }
  if not multi and data.at("access", default: none) != none { block(breakable: false, above: 5mm, align(center, access-block(data.access))) }
}
// Tableaux rangés : colonnes, pages, et hauteur prise sur la dernière page. Sur une seule page, les colonnes sont
// équilibrées (la plus haute aussi basse que possible).
#let table-layout(f, groups, first, rest) = {
  let p = table-pack(f, groups, first, rest)
  if f.cols > 1 and p.cols.len() <= f.cols {
    for i in range(2, 40) {
      let q = table-pack(f, groups, first * i / 40, rest)
      if q.cols.len() <= f.cols and calc.max(0pt, ..q.hs) <= first { p = q; break }
    }
  }
  let pages = calc.max(1, calc.ceil(p.cols.len() / f.cols))
  (f: f, cols: p.cols, pages: pages, h: calc.max(0pt, ..p.hs.slice(calc.min(p.hs.len(), (pages - 1) * f.cols))))
}
#let table-render(l) = for n in range(l.pages) {
  if n > 0 { pagebreak() }
  block(width: 100%, above: 0pt, below: 0pt, grid(columns: (l.f.colw,) * l.f.cols, column-gutter: gut, align: top,
    ..range(l.f.cols).map(c => { let i = n * l.f.cols + c; if i < l.cols.len() { stack(..l.cols.at(i)) } else { [] } })))
}
// table sur une page partagée (à lire dans un contexte), et sa hauteur, pied compris ; hors de portée si elle en demande plusieurs
#let table-shared() = { let f = table-fmt(tbl-w); table-layout(f, table-groups(f, 1.0), tbl-h, tbl-h) }
#let table-h() = {
  let l = table-shared()
  if l.pages > 1 { 2 * tbl-h } else { measure(block(width: tbl-w, { table-render(l); table-foot })).height }
}

// Présentation : titre, introduction, panorama, ouvreurs, crédits si la place le permet.
// Page portrait si « intro » est dans pdf.portrait (document paysage) : zone utile iw × ih.
#let intro-p = want-portrait("intro")
#let iw = if intro-p { cw-p } else { cw }
#let ih = if intro-p { ch-p } else { ch }
#if show-front { context {
  let intro-body = {
  let head = {
    // pas de préfixe quand le titre commence ou finit déjà par « Topo » ou « Topos » (« Topos du pays Beaunois »,
    // « Burgundy topo »)
    title-rule(if data.title.contains(regex("(?i)^\\s*(les?\\s+|the\\s+)?topos?\\b|\\btopos?\\s*$")) { data.title } else { L.topo_of + " " + data.title }, size: 18pt)
    if data.subtitle != "" { align(center, text(size: 9pt * k, fill: c-muted, style: "italic", data.subtitle)) }
    v(4mm * k)
    warn-top(data.at("warnings", default: ()), iw)
    align(center, block(width: 88%, text(size: 9pt * k, style: "italic", md(data.intro))))
    v(4mm * k)
  }
  let openers = if data.opener_stats.len() > 0 {
    // une petite fiche par ouvreur : nom dans l'écriture des titres, voies, secteurs, cotations extrêmes et répartition par
    // niveau. Les fiches gardent la place du reste de la page (panorama, crédits) : au-delà, les ouvreurs suivants, qui ont le
    // moins de voies, sont nommés dessous.
    let stats = data.opener_stats
    let cols = calc.max(1, calc.min(3, calc.floor(iw / (52mm * k))))
    let gap = 2.4mm * k
    let cellw = (iw - gap * (cols - 1)) / cols
    let pad = 2.4mm * k
    let bars-w = 21mm * k
    // niveaux du premier au dernier que les ouvreurs du topo ont ouverts : les fiches se comparent
    let lv = range(stats.first().histogram.len()).filter(i => stats.first().histogram.at(i).band != "?")
    let on = lv.filter(i => stats.any(o => o.histogram.at(i).count > 0))
    let lv = if on.len() == 0 { () } else { lv.filter(i => i >= on.first() and i <= on.last()) }
    let bars(o) = {
      let top = calc.max(1, ..lv.map(i => o.histogram.at(i).count))
      let bw = bars-w / calc.max(1, lv.len())
      grid(columns: lv.map(_ => bw), align: center + bottom, row-gutter: 0.5mm * k,
        ..lv.map(i => {
          let b = o.histogram.at(i)
          box(width: bw * 0.8, height: 6.6mm * k, align(bottom, if b.count == 0 { rect(width: 100%, height: 0.25mm * k, fill: c-muted.transparentize(60%)) } else {
            rect(width: 100%, height: calc.max(0.6mm * k, 6.6mm * k * b.count / top), fill: rgb(b.color), radius: (top: 0.4mm * k)) }))
        }),
        ..lv.map(i => text(size: 5pt * k, fill: c-muted, o.histogram.at(i).band)))
    }
    let card(o) = block(width: cellw, inset: pad, radius: calc.min(st-corners, 2mm), fill: c-muted.transparentize(91%), breakable: false, above: 0pt, below: 0pt, {
      // nom long : réduit pour tenir sur sa ligne
      let nm(sz) = text(font: f-title, weight: "bold", size: sz, top-edge: "ascender", bottom-edge: "baseline", o.name)
      let full = 11.5pt * k
      nm(calc.max(7pt * k, calc.min(full, full * ((cellw - 2 * pad) / measure(nm(full)).width))))
      v(1.6mm * k, weak: true)
      grid(columns: (1fr, bars-w), column-gutter: 1mm, align: (left + horizon, right + bottom), {
        set text(size: 7.4pt * k)
        stack(spacing: 1.3mm * k, strong(n-routes(o.routes)),
          text(fill: c-muted, counted(o.sectors, L.at("sector_one", default: "secteur"), L.at("sectors_word", default: "secteurs"))),
          ..if o.range != "" { (text(fill: c-muted, o.range),) })
      }, bars(o))
    })
    let rh = measure(card(stats.first())).height + gap
    let rows = calc.max(1, calc.floor(ih * (if data.panorama != none { 0.42 } else { 0.5 }) / rh))
    let shown = stats.slice(0, calc.min(stats.len(), rows * cols))
    let rest = stats.slice(shown.len())
    v(5mm * k)
    align(center, text(size: 9.5pt * k, fill: c-muted, style: "italic", L.openers))
    v(1mm * k)
    // dernière rangée incomplète : centrée
    align(center, stack(spacing: gap, ..shown.chunks(cols).map(r => grid(columns: r.map(_ => cellw), column-gutter: gap, align: left, ..r.map(card)))))
    if rest.len() > 0 {
      v(2mm * k)
      align(center, block(width: 92%, text(font: f-title, size: 9pt * k, rest.map(o => box(o.name)).join([, ]))))
    }
  }
  head
  if data.panorama != none {
    // tout ce qui entoure le panorama, légende comprise (sans elle, la dernière ligne des ouvreurs passait seule sur une page)
    let cap = if data.panorama.caption != "" { measure(block(width: iw, align(center, text(size: 7.5pt * k, fill: c-muted, style: "italic", md(data.panorama.caption))))).height } else { 0pt }
    let used = measure(block(width: iw, head)).height + measure(block(width: iw, openers)).height + 12mm + cap
    let w = calc.min(iw, (ih - used) * data.panorama.w / data.panorama.h)
    align(center, pano-box(data.panorama, w))
    if data.panorama.caption != "" { align(center, text(size: 7.5pt * k, fill: c-muted, style: "italic", md(data.panorama.caption))) }
  }
  openers
  if data.panorama == none {
    let used = measure(block(width: iw, { head; openers })).height
    let cr = measure(block(width: iw, credits-block)).height
    let th = measure(block(width: iw, table-title)).height + 4mm * k + table-h()
    // table sur la page de présentation seulement si les deux ont le même format (portrait ou paysage)
    let lgh = measure(block(width: iw, doc-legend(iw))).height
    if stats-p == intro-p and used + 8mm + th + lgh + 10mm + cr <= ih {
      // petit topo : présentation, table, légende et crédits sur une seule page
      v(8mm)
      table-title
      v(4mm * k)
      table-render(table-shared())
      table-foot
      doc-legend(iw)
      v(1fr)
      credits-block
      credits-on-intro.update(true)
      table-on-intro.update(true)
    } else if used + 10mm + cr <= ih {
      v(1fr)
      credits-block
      credits-on-intro.update(true)
    }
  }
  }
  if intro-p { portrait-pages(intro-body) } else { intro-body }
} }
#if show-front { context { if not table-on-intro.get() {
  // faible : après une présentation en page portrait, la page suivante est déjà neuve
  if not stats-p { pagebreak(weak: true) }
  // Corps de la table des secteurs (crédits éventuels + table) ; en pages portrait si « stats » est dans pdf.portrait.
  let stats-body = {
    if not credits-on-intro.get() { credits-block; v(8mm * k) }
    table-title
    v(4mm * k)
    let top = { if not credits-on-intro.get() { credits-block; v(8mm * k) }; table-title; v(4mm * k) }
    let bottom = { table-foot; doc-legend(tbl-w) }
    let hof(it) = measure(block(width: tbl-w, it)).height
    let first = tbl-h - hof(top) - 1mm
    let f = table-fmt(tbl-w)
    // lignes resserrées tant que ça économise une page, légende comprise
    let best = none
    for s in (1.0, 0.93, 0.86, 0.8) {
      let l = table-layout(f, table-groups(f, s), first, tbl-h)
      let fits = if l.pages == 1 { hof({ top; table-render(l); bottom }) <= tbl-h } else { l.h + hof(bottom) + 2mm <= tbl-h }
      let n = l.pages + if fits { 0 } else { 1 }
      if best == none or n < best.n { best = (n: n, l: l) }
      if best.n == 1 { break }
    }
    table-render(best.l)
    table-foot
    doc-legend(tbl-w)
  }
  if stats-p { portrait-pages(stats-body) } else { stats-body }
} } }

// ---- repères de position (aperçu de l'éditeur) -------------------------------
// Chaque bloc d'une page de secteur (titre, description, photo, liste des voies,
// illustration) pose, à son origine, une métadonnée <topo-el> : nature, site, secteur,
// identifiant, page, position (x, y) et taille (w, h), en points. Elle n'a aucune
// taille : la mise en page est celle d'un document sans repères. `typst query` les
// lit ; la position est celle de l'origine du bloc, jamais celle d'un repère posé
// entre deux frères d'une ligne centrée (Typst y place les repères avant l'alignement).
#let el-mark(sec, kind, id, w, h, x: none) = context {
  let p = here().position()
  let px = if x == none { p.x } else { x }
  [#metadata((kind: kind, site: sec.at("site", default: ""), sector: sec.slug, id: id,
    page: p.page, x: px.pt(), y: p.y.pt(), w: w.pt(), h: h.pt()))<topo-el>]
}
// ---- secteurs ------------------------------------------------------------
// Liste de voies mise en forme à l'échelle s dans des colonnes de largeur w :
// renvoie les entrées, l'indice de coupure entre les deux colonnes et la hauteur.
#let list-layout(sec, s, w) = {
  let plain = route-entries(sec.routes, s, profile: sec-profile(sec))
  let gap = route-gap * s
  let hs = plain.map(it => measure(block(width: w, it)).height + gap)
  // repère de chaque voie (kind route, id = numéro) à l'origine de son entrée : sans taille, il ne change pas la mise en page
  let items = sec.routes.zip(plain, hs).map(((r, it, hh)) => { el-mark(sec, "route", r.num, w, hh - gap); it })
  let (cut, h) = best-split(hs)
  (items: items, heights: hs, cut: cut, h: h, gap: gap)
}
// Liste en une colonne de largeur w (hauteur totale, sans coupure).
#let one-col-h(sec, s, w) = {
  let gap = route-gap * s
  route-entries(sec.routes, s, profile: sec-profile(sec)).map(it => measure(block(width: w, it)).height + gap).sum(default: 0pt)
}
// La liste tient-elle en une colonne de largeur w, à l'échelle s, dans la hauteur room ? Même réponse que
// one-col-h(sec, s, w) <= room, mais la mesure s'arrête à la première voie qui déborde : chaque mesure reste en
// mémoire jusqu'à la fin de la compilation, et mesurer toutes les voies de chaque essai menait un gros topo
// au-delà de 10 Go.
#let one-col-fits(sec, s, w, room) = {
  let gap = route-gap * s
  let h = 0pt
  for it in route-entries(sec.routes, s, profile: sec-profile(sec)) {
    h += measure(block(width: w, it)).height + gap
    if h > room { return false }
  }
  true
}
// Évalue les variantes dans l'ordre et s'arrête à la première qui convient.
#let first-fit(values, make) = {
  for value in values {
    let result = make(value)
    if result != none { return result }
  }
  none
}
// Répartit des hauteurs hs en au plus n colonnes de hauteur ≤ room, aussi égales que
// possible (remplissage glouton vers une cible croissante) ; none si impossible.
#let pack-cols(hs, n, room) = {
  let total = hs.sum(default: 0pt)
  let cuts-at(t) = {
    let cuts = (0,)
    let acc = 0pt
    for (i, h) in hs.enumerate() {
      if acc + h > t and acc > 0pt { cuts.push(i); acc = 0pt }
      acc += h
    }
    cuts.push(hs.len())
    cuts
  }
  let min-h = calc.max(total / n, ..hs, 0pt)
  let max-h = calc.max(..hs, 0pt)
  if n < 1 or max-h > room or cuts-at(room).len() - 1 > n { none } else {
    let low = min-h
    let high = room
    for _ in range(0, 32) {
      if high - low <= 0.1pt { break }
      let mid = (low + high) / 2
      if cuts-at(mid).len() - 1 <= n { high = mid } else { low = mid }
    }
    cuts-at(high)
  }
}
// Choisit le nombre minimal de pages (deux colonnes par page), puis équilibre les colonnes.
#let pack-pages(hs, min-pages, max-pages, room) = {
  let cols = 1
  let acc = 0pt
  for h in hs {
    if h > room { return none }
    if acc + h > room and acc > 0pt { cols += 1; acc = 0pt }
    acc += h
  }
  let pages = calc.max(min-pages, calc.ceil(cols / 2))
  if pages > max-pages { none } else { pack-cols(hs, pages * 2, room) }
}
// extra : (largeur, contenu) d'une troisième colonne (illustrations à côté de la liste), centrée en hauteur
// (à gauche de la liste avec left)
#let two-cols(ll, w: colw, extra: none, left: false) = {
  let a = stack(spacing: ll.gap, ..ll.items.slice(0, ll.cut))
  let b = stack(spacing: ll.gap, ..ll.items.slice(ll.cut))
  if extra == none {
    grid(columns: (w, w), column-gutter: gut, align: top, a, b)
  } else if left {
    grid(columns: (extra.at(0), w, w), column-gutter: gut, align: (horizon, top, top), extra.at(1), a, b)
  } else {
    grid(columns: (w, w, extra.at(0)), column-gutter: gut, align: (top, top, horizon), a, b, extra.at(1))
  }
}

// bloc en ligne (photo, image) : le repère est dans la boîte, à son origine
#let tag-box(sec, kind, id, body) = context {
  let m = measure(body)
  box({ el-mark(sec, kind, id, m.width, m.height); body })
}
// bloc de largeur w (titre, liste) : le repère est au début du bloc
#let tag-block(sec, kind, id, body, w: cw) = context {
  let m = measure(block(width: w, body))
  block(width: w, { el-mark(sec, kind, id, w, m.height); body })
}

// Page d'illustrations : jusqu'à 3 images côte à côte, centrées, aussi grandes
// que possible, chacune avec sa légende et son crédit.
#let illus-caption(il, w) = if il.caption != "" or il.credit != "" {
  block(width: w, above: 2mm, align(center, text(size: 7.5pt * k, style: "italic", fill: c-muted)[#md(il.caption)#if il.credit != "" [ (#il.credit)]]))
}
// largeur voulue d'une illustration dans le fil de la liste : « width », fraction de la largeur utile ;
// 0 (défaut) : la largeur d'une colonne de la liste. Aimant : une largeur proche d'une colonne (85 à 112 %)
// devient exactement la colonne, pour remplir la colonne sans la déborder.
#let il-want(il) = {
  let f = il.at("width", default: 0)
  if f == 0 { colw } else {
    let w = calc.clamp(f, 0.1, 1.0) * cw
    if w > colw * 0.85 and w < colw * 1.12 { colw } else { w }
  }
}
#let il-place(il) = il.at("place", default: "auto")
// image d'une illustration à la largeur w, coins arrondis selon le thème (illustration_corners ; 0 : carrés)
#let ill-img(il, w) = if st-ill-corners > 0pt { box(width: w, radius: st-ill-corners * k0, clip: true, image(il.file, width: w, alt: il.at("caption", default: ""))) } else { image(il.file, width: w, alt: il.at("caption", default: "")) }
// Repère d'une disposition voulue (want : above | left | right) que la mise en page n'a pas pu suivre (got : above |
// split) : la photo y serait trop petite. Même étiquette que les blocs (<topo-el>), sans cadre ni taille.
#let layout-mark(sec, want, got) = context {
  let p = here().position()
  [#metadata((kind: "layout", site: sec.at("site", default: ""), sector: sec.slug, id: want,
    page: p.page, x: 0, y: 0, w: 0, h: 0, want: want, got: got))<topo-el>]
}
// Repère d'une illustration déplacée (rang i dans le secteur) : voulue avec la liste (want : list, ou
// route après sa voie), posée en page d'illustrations faute de place (got : page). Même étiquette que
// les blocs (<topo-el>), sans cadre ni taille.
#let displaced-mark(sec, i, want, got) = context {
  let p = here().position()
  [#metadata((kind: "displaced", site: sec.at("site", default: ""), sector: sec.slug, id: str(i),
    page: p.page, x: 0, y: 0, w: 0, h: 0, want: want, got: got))<topo-el>]
}
// Page d'illustrations (« page », ou celles qui n'ont pas trouvé place à côté de la liste) : jusqu'à 3 côte à
// côte, même hauteur, aussi grandes que la page le permet.
#let illustration-page(ils, sec: none) = {
  let n = ils.len()
  let cap = 12mm
  let slot = (cw - (n - 1) * gut) / n
  let hgt = calc.min(ch - cap, ..ils.map(il => slot * il.h / il.w))
  block(width: cw, height: ch, align(center + horizon, stack(dir: ltr, spacing: gut,
    ..ils.map(il => {
      let w = hgt * il.w / il.h
      box(width: w, {
        let img = ill-img(il, w)
        if sec == none { img } else { tag-box(sec, "illustration", str(sec.illustrations.position(x => x == il)), img) }
        illus-caption(il, w)
      })
    }))))
}

// Un secteur, ou la tranche de ses voies entre deux sauts de page forcés (voir sector-pages) :
// une tranche « cont » reprend la liste sur sa propre page, sans photo ni description.
#let sector-segment(sec) = context {
  pagebreak(weak: true)
  let cont = sec.at("cont", default: false)
  // part : nom du sous-secteur (voir sector-pages) ; head : la partie qui ouvre le secteur (sans vue d'ensemble)
  let part = sec.at("part", default: none)
  if not cont and (part == none or sec.at("head", default: false)) { [#metadata(none)#label("sec-" + sec-key(sec))] }
  let base-name = if part == none { sec.name } else { sec.name + " – " + part }
  let sec-name = if cont { base-name + " " + L.at("continued", default: "(suite)") } else { base-name }
  let cont-name = base-name + " " + L.at("continued", default: "(suite)")
  // titre : le repère est dans la cellule du texte (la grille garde sa mise en page) ; x est la marge
  // sign : petit sens interdit après le nom, sur une page de liste dont la photo, déjà vue, porte le texte de l'interdiction
  let sec-title(t, sign: false) = {
    let t = if sign { [#t#h(2.4mm * k)#box(baseline: 8%, no-entry(4mm * k))] } else { t }
    let h = measure(block(width: cw, title-rule(t, size: 17pt))).height
    title-rule(t, size: 17pt, mark: el-mark(sec, "title", sec.slug, cw, h, x: mg))
  }
  let desc-in = if sec.description != "" or sec.approach != "" {
    {
      if sec.description != "" { text(size: 8.5pt * k, md(sec.description)) }
      if sec.approach != "" { text(size: 8pt * k, fill: c-muted)[ #strong(L.approach + L.colon) #md(sec.approach)] }
    }
  }
  let desc = if desc-in == none { none } else {
    let dh = measure(block(width: cw, desc-in)).height
    block(width: cw, below: 3mm * k, { el-mark(sec, "desc", sec.slug, cw, dh); desc-in })
  }
  let desc-h = if desc == none { 0pt } else { measure(desc).height + 3mm }
  // titre et ses 3 mm : mesurés quand le style en dessine un plus haut (bandeau d'Affiche), sinon la liste, calculée
  // au plus juste, débordait sur une page de plus
  // cadre (frame) : plus haut que les 14 mm des autres, il n'y reste rien pour l'espace qui suit le titre
  let head-h = calc.max(14mm * k, measure(block(width: cw, { title-rule(sec-name, size: 17pt); v(3mm) })).height) + if st-titles == "frame" { 4.5mm * k } else { 0mm }
  let cap-h = 9mm
  // titre d'une page de photo seule : le nom, sans filet ni bandeau, la photo reste la vedette ; à gauche pour les styles
  // qui alignent leurs titres à gauche. Le signet reste celui de la page de la liste.
  let photo-title(t) = {
    set heading(bookmarked: false, outlined: false)
    block(width: cw, below: 4mm * k, align(title-side, title-text(t, 20pt)))
  }
  let photo-title-h = measure(photo-title(base-name)).height + 4mm * k
  // interdiction : sous la photo, à sa largeur ; sous le titre d'une page sans photo. Hauteur réservée pour une photo de
  // la moitié de la page (plus large, le texte tient sur moins de lignes).
  let wi = sec.at("warnings", default: ())
  let wb-h = warn-h(wi, cw / 2)
  let told = wi.len() > 0 and (cont or sec.photos.len() > 0) // texte déjà donné sous une photo du secteur
  let list-warn = if told { none } else { warn-top(wi, cw) } // en tête d'une page de liste, sous son titre
  let list-wb-h = if told { 0pt } else { warn-h(wi, cw) }
  // Photo principale. « together » (photo_layout) : toutes les photos en une rangée, à la même hauteur, chacune
  // avec sa légende ; la rangée est mise en page comme une seule photo (rapport largeur / hauteur de l'ensemble).
  let group = sec.at("together", default: false) and sec.photos.len() >= 2
  let gap = 2mm
  let mainp = if sec.photos.len() == 0 { none } else if group {
    (id: "", w: sec.photos.map(p => p.w / p.h).sum() * 1000, h: 1000, no_title: true, caption: "", credit: "", side: sec.photos.first().at("side", default: ""), group: sec.photos)
  } else { sec.photos.first() }
  // la photo p (ou la rangée) à la largeur w, avec sa légende
  let photo-block(p, w) = { if p.at("group", default: none) == none {
    tag-box(sec, "photo", p.id, draw-photo(p, w, w * p.h / p.w, alt: photo-alt(sec, p)))
    photo-caption(p)
  } else {
    let hh = (w - gap * (p.group.len() - 1)) / p.group.map(q => q.w / q.h).sum()
    stack(dir: ltr, spacing: gap, ..p.group.map(q => box(width: hh * q.w / q.h, {
      tag-box(sec, "photo", q.id, draw-photo(q, hh * q.w / q.h, hh, alt: photo-alt(sec, q)))
      photo-caption(q)
    })))
  }; warn-under(wi, w) }
  // page de photo seule, centrée : photo réduite pour laisser la place à son titre et à l'interdiction
  // title : nom du secteur, dans le style des titres, au-dessus de la photo (jamais dessus : il couvrait relais et tracés)
  let photo-page(p, title: none) = {
    let w = calc.min(cw, (ch - cap-h - wb-h - if title == none { 0pt } else { photo-title-h }) * p.w / p.h)
    block(width: cw, height: ch, {
      set align(center + horizon)
      if title != none { photo-title(title) }
      photo-block(p, w)
    })
  }
  // côté voulu de la photo à côté de la liste (pdf_side) : left | right ; vide : au choix de la mise en page
  let want-side = if mainp == none { "" } else { mainp.at("side", default: "") }
  let l1 = list-layout(sec, 1.0, colw)
  // Illustrations : elles illustrent la liste des voies et ne touchent jamais aux photos. Celles du fil
  // (« auto ») gardent leur largeur voulue (« width ») et suivent une seule règle : de la disposition la plus
  // liée à la liste à la plus détachée, la première qui tient sur la page gagne.
  //   1. dans les colonnes de la liste : après leur voie (« route »), sinon en tête de la deuxième colonne ;
  //   2. à côté de la liste, dans une colonne à droite (la liste passe sur deux colonnes plus étroites) ;
  //   3. sous la liste, en une rangée.
  // Une illustration n'est réduite qu'à 80 % de sa largeur voulue (à côté de la liste, elle rapetisse
  // au besoin pour tenir dans la hauteur), le texte qu'à 80 % ; ce qui ne tient pas passe en page
  // d'illustrations après le secteur. Réduire une illustration la ramène donc vers la liste.
  let ils = sec.illustrations
  let il-id(il) = str(ils.position(x => x == il))
  let anchor(il) = { let r = il.at("route", default: ""); if r != "" and sec.routes.any(x => x.num == r) { r } else { none } }
  let flow = range(ils.len()).filter(i => il-place(ils.at(i)) == "auto")
  // illustration sans cadre (ni coins arrondis ni ombre) : le dessin se pose sur la page
  let il-block(il, iw) = { tag-box(sec, "illustration", il-id(il), ill-img(il, iw)); illus-caption(il, iw) }
  let shrink = (1.0, 0.9, 0.8)
  let texts = (1.0, 0.95, 0.9, 0.85, 0.8)
  // liste courte à côté d'une illustration : texte agrandi d'abord (jusqu'à +30 %) tant que tout tient
  let texts-up = (1.3, 1.2, 1.1) + texts
  // 1. dans les colonnes
  let in-cols(sel, f, room) = {
    if sel.any(i => il-want(ils.at(i)) * f > colw + 0.5mm) { return none }
    let res = none
    for sc in texts-up {
      if res == none {
        let ll = list-layout(sec, sc, colw)
        let items = ()
        let hs = ()
        let isil = () // l'entrée est une illustration
        for (j, it) in ll.items.enumerate() {
          items.push(it)
          hs.push(ll.heights.at(j))
          isil.push(false)
          for i in sel.filter(i => anchor(ils.at(i)) == sec.routes.at(j).num) {
            let il = ils.at(i)
            let b = block(width: colw, breakable: false, above: 1mm, below: 1mm, align(center, il-block(il, il-want(il) * f)))
            items.push(b)
            hs.push(measure(b).height + ll.gap)
            isil.push(true)
          }
        }
        let free = sel.filter(i => anchor(ils.at(i)) == none)
        let head = if free.len() == 0 { none } else {
          block(width: colw, breakable: false, below: 2mm,
            align(center, stack(spacing: 3mm, ..free.map(i => il-block(ils.at(i), il-want(ils.at(i)) * f)))))
        }
        let hh = if head == none { 0pt } else { measure(head).height + 2mm }
        // coupure qui équilibre les deux colonnes (la seconde s'ouvre sur les illustrations non ancrées)
        // côté (« side ») de la première illustration non ancrée : à gauche, elles ouvrent la première colonne
        let hl = free.len() > 0 and ils.at(free.first()).at("side", default: "right") == "left"
        let total = hs.sum(default: 0pt)
        let (cut, hm, acc) = (0, none, 0pt)
        for c in range(hs.len() + 1) {
          let m = if hl { calc.max(acc + hh, total - acc) } else { calc.max(acc, total - acc + hh) }
          if hm == none or m < hm { cut = c; hm = m }
          if c < hs.len() { acc += hs.at(c) }
        }
        // une colonne (entrées a à b, sous top de hauteur prise) : les illustrations qui la terminent sont centrées
        // en hauteur dans la place qui reste jusqu'au bas de la zone de la liste (room) ; une colonne de voies plus
        // courte que l'autre (hm) écarte ses entrées pour finir à la même hauteur (écart au plus triplé)
        let col(a, b, top) = {
          let k = b
          while k > a and isil.at(k - 1) { k -= 1 }
          let free = room - top - hs.slice(a, b).sum(default: 0pt)
          if k == b and b - a > 1 {
            let extra = calc.min((hm - top - hs.slice(a, b).sum(default: 0pt)) / (b - a - 1), ll.gap * 2)
            stack(spacing: ll.gap + calc.max(0pt, extra), ..items.slice(a, b))
          } else if k == b or free <= 1mm { stack(spacing: ll.gap, ..items.slice(a, b)) } else {
            stack(spacing: ll.gap, ..items.slice(a, k), pad(top: free / 2, stack(spacing: ll.gap, ..items.slice(k, b))))
          }
        }
        if hm <= room {
          res = grid(columns: (colw, colw), column-gutter: gut, align: top,
            ..if hl { ({ head; col(0, cut, hh) }, col(cut, items.len(), 0pt)) } else { (col(0, cut, 0pt), { head; col(cut, items.len(), hh) }) })
        }
      }
    }
    res
  }
  // 2. à côté de la liste : colonne de la plus large des illustrations (la moitié de la page au plus),
  // réduite au besoin pour tenir dans la hauteur (28 mm de large au moins) : mieux qu'une page de plus.
  let beside(sel, f, room) = {
    let w0 = calc.min(cw * 0.5, calc.max(..sel.map(i => il-want(ils.at(i)) * f)))
    let col(g) = stack(spacing: 4mm, ..sel.map(i => {
      let il = ils.at(i)
      align(center, il-block(il, calc.min(w0, il-want(il) * f) * g))
    }))
    let colh(g) = measure(block(width: w0 * g, col(g))).height
    let g = 1.0
    // réduit jusqu'à tenir (les légendes ne rapetissent pas : quelques passes)
    for _ in range(4) { let hh = colh(g); if hh > room { g = g * room / hh * 0.98 } }
    if colh(g) > room or w0 * g < 28mm { return none }
    let iw = w0 * g
    let lw = (cw - iw - 2 * gut) / 2
    let ll = first-fit(texts-up, sc => {
      let l = list-layout(sec, sc, lw)
      if l.h <= room { l } else { none }
    })
    let left = ils.at(sel.first()).at("side", default: "right") == "left"
    if ll == none { none } else { two-cols(ll, w: lw, extra: (iw, col(g)), left: left) }
  }
  // 2 bis. habillage, comme dans un journal : les illustrations en haut à droite (ou à gauche : « side ») de la zone de la liste, à leur
  // largeur voulue ; les voies coulent à côté (une colonne, ou deux si la place le permet), puis reprennent
  // toute la largeur dessous, sur deux colonnes. Une fiche de voie ne se coupe jamais : elle passe dessous
  // si elle ne tient plus à côté. Ne sert que si la liste déborde sous l'image (sinon : « à côté »).
  let wrap(sel, f, room) = {
    // côté (« side ») : celui de la première illustration, à droite par défaut
    let left = ils.at(sel.first()).at("side", default: "right") == "left"
    let iw = calc.min(cw * 0.6, calc.max(..sel.map(i => il-want(ils.at(i)) * f)))
    let icol = stack(spacing: 4mm, ..sel.map(i => {
      let il = ils.at(i)
      align(center, il-block(il, calc.min(iw, il-want(il) * f)))
    }))
    let ih = measure(block(width: iw, icol)).height
    if ih > room * 0.9 { return none }
    let wa = cw - iw - gut
    // deux colonnes à côté de l'image si chacune garde 60 mm (fiches lisibles), sinon une
    let na = if wa >= 2 * 60mm * k + gut { 2 } else { 1 }
    let wca = (wa - (na - 1) * gut) / na
    if wca < 45mm * k { return none }
    first-fit(texts, sc => {
      let la = list-layout(sec, sc, wca)
      let lb = list-layout(sec, sc, colw)
      let ha = la.items.map(it => measure(block(width: wca, it)).height + la.gap)
      let hb = lb.items.map(it => measure(block(width: colw, it)).height + lb.gap)
      // colonnes à côté de l'image : remplies dans l'ordre jusqu'au bas de l'image (légende comprise)
      let cuts = (0,)
      for c in range(na) {
        let (acc, j) = (0pt, cuts.last())
        while j < ha.len() and acc + ha.at(j) - la.gap <= ih + 1mm { acc += ha.at(j); j += 1 }
        cuts.push(j)
      }
      let n = cuts.last()
      // rien à côté, ou rien dessous : une autre disposition fait mieux
      // au moins quatre voies dessous (deux par colonne) : moins, deux fiches perdues sous l'image
      if n > 0 and ha.len() - n >= 4 {
        let (cut, hB) = best-split(hb.slice(n))
        let vgap = 4mm * k
        if ih + vgap + hB <= room {
          let cols = range(na).map(c => stack(spacing: la.gap, ..la.items.slice(cuts.at(c), cuts.at(c + 1))))
          let txt = grid(columns: range(na).map(_ => wca), column-gutter: gut, align: top, ..cols)
          return {
            if left {
              grid(columns: (iw, wa), column-gutter: gut, align: top, icol, txt)
            } else {
              grid(columns: (wa, iw), column-gutter: gut, align: top, txt, icol)
            }
            v(vgap)
            grid(columns: (colw, colw), column-gutter: gut, align: top,
              stack(spacing: lb.gap, ..lb.items.slice(n, n + cut)),
              stack(spacing: lb.gap, ..lb.items.slice(n + cut)))
          }
        }
      }
      none
    })
  }
  // 3. sous la liste, en une rangée centrée (resserrée en largeur s'il le faut, jusqu'à 80 %)
  let below(sel, f, room) = {
    let ws = sel.map(i => il-want(ils.at(i)) * f)
    let kw = calc.min(1.0, (cw - (sel.len() - 1) * gut) / ws.sum())
    if kw < 0.8 { return none }
    let row = stack(dir: ltr, spacing: gut, ..sel.zip(ws).map(((i, w)) => box(width: w * kw, il-block(ils.at(i), w * kw))))
    let rh = measure(row).height
    let ll = first-fit(texts-up, sc => {
      let l = list-layout(sec, sc, colw)
      if l.h + 5mm + rh <= room { l } else { none }
    })
    if ll == none { return none }
    { two-cols(ll); v(5mm); align(center, row) }
  }
  // Zone de la liste dans une hauteur room : la liste et le plus d'illustrations du fil possible (dans
  // l'ordre) ; renvoie (body, used : rangs des illustrations placées), body none si la liste ne tient pas.
  let list-area(room) = {
    let found = none
    for n in range(flow.len(), 0, step: -1) {
      let sel = flow.slice(0, n)
      for f in shrink {
        // l'habillage passe avant « à côté » même avec une image réduite (à côté, elle rapetisse aussi)
        let wrap-any(sel, f, room) = if f == shrink.first() { first-fit(shrink, g => wrap(sel, g, room)) }
        for lay in (in-cols, wrap-any, beside, below) {
          if found == none {
            let b = lay(sel, f, room)
            if b != none { found = (body: b, used: sel) }
          }
        }
      }
    }
    if found == none {
      // liste seule : texte agrandi tant qu'il reste de la place (jusqu'à +30 %)
      // en deux colonnes, la liste fait au moins la moitié de sa hauteur en une : une échelle où elle dépasse le
      // double de la place est écartée sans la mettre en page (mesures partagées avec list-layout, même largeur)
      let ll = first-fit((1.3, 1.2, 1.1, 1.0, 0.95, 0.9, 0.85), s => {
        if not one-col-fits(sec, s, colw, 2 * room) { return none }
        let l = list-layout(sec, s, colw)
        if l.h <= room { l } else { none }
      })
      found = (body: if ll == none { none } else { two-cols(ll) }, used: ())
    }
    if found.body == none { return (body: none, used: ()) }
    (body: tag-block(sec, "list", sec.slug, found.body), used: found.used)
  }
  let lay = sec.at("layout", default: "auto")
  let fit-scale = if mainp == none or lay == "split" { none } else {
    let ratio = mainp.w / mainp.h
    (1.0, 0.95, 0.9, 0.85, 0.8, 0.75, 0.7, 0.65, 0.6, 0.55, 0.5).find(s => cw * s / ratio + head-h + cap-h + desc-h + l1.h + wb-h + 4mm <= ch)
  }
  // sinon, photo et liste côte à côte : liste en une colonne à droite, photo aussi grande que possible
  // « above » : photo au-dessus de la liste seulement (jamais côte à côte)
  let side = if mainp == none or lay == "split" or lay == "above" { none } else {
    let ratio = mainp.w / mainp.h
    let ph-room = ch - head-h - desc-h - wb-h - cap-h - 2mm
    let room = ch - head-h - desc-h - wb-h - 2mm
    // photo la plus large : celle de la colonne la plus étroite qui contient la liste (la largeur de la photo ne
    // croît pas avec celle de la colonne), donc la première qui convient ; les suivantes ne sont pas essayées.
    // Gardée si elle bat la photo au-dessus de la liste.
    // La liste est plus haute à plus grande échelle et dans une colonne plus étroite : si elle ne tient pas à la
    // plus petite échelle dans une largeur, aucune échelle n'y tient ; si elle ne tient pas dans la plus large,
    // aucune largeur ne convient.
    let widths = (0.30, 0.34, 0.38, 0.42, 0.46, 0.5)
    let best = none
    for f in if one-col-fits(sec, 0.85, cw * widths.last(), room) { widths } else { () } {
      let lw = cw * f
      let sc = if not one-col-fits(sec, 0.85, lw, room) { none } else {
        let big = (1.0, 0.95, 0.9).find(sc => one-col-fits(sec, sc, lw, room))
        if big == none { 0.85 } else { big }
      }
      if sc != none {
        best = (lw: lw, s: sc, pw: calc.min(cw - lw - gut, ph-room * ratio))
        break
      }
    }
    // place laissée libre par une photo étroite (haute) : la colonne de la liste s'élargit (jusqu'à 42 % de la page),
    // le reste est réparti de part et d'autre du bloc photo + liste, centré
    if best != none {
      let spare = cw - best.lw - gut - best.pw
      if spare > 0pt { best.lw = calc.max(best.lw, calc.min(best.lw + spare, cw * 0.42)) }
    }
    // liste courte : texte agrandi (jusqu'à +30 %) tant qu'elle tient dans la colonne
    if best != none {
      let up = (1.3, 1.2, 1.1).find(sc => sc > best.s and one-col-fits(sec, sc, best.lw, room))
      if up != none { best.s = up }
    }
    if best != none and (want-side != "" or fit-scale == none or best.pw > cw * fit-scale) { best } else { none }
  }
  // une page commune n'est retenue que si la photo y garde au moins 65 % de sa largeur sur une page seule
  // (50 % avec « compact »)
  let alone-w = if mainp == none { 0pt } else { calc.min(cw, (ch - cap-h - wb-h) * mainp.w / mainp.h) }
  let shared-w = if side != none { side.pw } else if fit-scale != none { cw * fit-scale } else { 0pt }
  // (50 % avec « compact » ou un côté voulu)
  if shared-w < alone-w * (if lay in ("compact", "above") or want-side != "" { 0.5 } else { 0.65 }) { side = none; fit-scale = none }
  // Choix explicite (photo dessus, à gauche, à droite) qu'une liste trop longue rend impossible sur une seule page :
  // respecté quand même, la liste continuant sur les pages suivantes (over), tant que la photo y garde la moitié de
  // sa largeur sur une page seule. Sinon la mise en page en prend une autre et un repère « layout » le dit à l'éditeur.
  let want-k = if mainp == none { "" } else if lay == "above" { "above" } else if lay != "split" and want-side != "" { want-side } else { "" }
  let over = none
  if (want-k == "above" and fit-scale == none) or (want-k in ("left", "right") and side == none) {
    let ratio = mainp.w / mainp.h
    if want-k == "above" {
      let w = calc.min(cw, (ch * 0.65 - head-h - cap-h) * ratio)
      if w >= alone-w * 0.5 { over = (kind: "above", pw: w) }
    } else {
      let lw = cw * 0.38
      let pw = calc.min(cw - lw - gut, (ch - head-h - desc-h - wb-h - cap-h - 2mm) * ratio)
      if pw >= alone-w * 0.5 { over = (kind: "side", pw: pw, lw: lw) }
    }
    if over != none { fit-scale = none } else { layout-mark(sec, want-k, if fit-scale != none { "above" } else { "split" }) }
  }
  // remplit une colonne de hauteur limit : nombre d'entrées (au moins une)
  let fill(hs, limit) = {
    let (acc, k) = (0pt, 0)
    for hh in hs {
      if k > 0 and acc + hh > limit { break }
      acc += hh
      k += 1
    }
    k
  }
  // suite de la liste sur des pages à deux colonnes (titre « (suite) »)
  let more-pages(items, hs, gap) = if items.len() > 0 {
    let room = ch - head-h - list-wb-h - 4mm
    let cuts = pack-pages(hs, 1, 11, room)
    let cols = if cuts == none { (items,) } else { range(cuts.len() - 1).map(c => items.slice(cuts.at(c), cuts.at(c + 1))) }
    for pair in cols.chunks(2) {
      pagebreak(); sec-title(cont-name, sign: told); v(3mm); list-warn
      tag-block(sec, "list", sec.slug, grid(columns: (colw, colw), column-gutter: gut, align: top, ..pair.map(c => stack(spacing: gap, ..c))))
    }
  }
  let used = ()
  // contenu d'une page de secteur centré en hauteur quand il ne la remplit pas (plus joli qu'un blanc en bas)
  let centered(body) = {
    let h = measure(block(width: cw, body)).height
    // blanc réparti au-dessus (moitié) : align(horizon) ne centre pas une liste en grille
    if h < ch - 4mm { v((ch - h) / 2 - 1mm); body } else { body }
  }
  if over != none and over.kind == "above" {
    // photo dessus, liste dessous sur deux colonnes, puis la suite
    let top-blk = { align(center, photo-block(mainp, over.pw)); v(3mm); desc }
    let room-below = ch - head-h - measure(block(width: cw, top-blk)).height - 4mm
    let hs = l1.items.map(it => measure(block(width: colw, it)).height + l1.gap)
    let c1 = fill(hs, room-below)
    let c2 = c1 + fill(hs.slice(c1), room-below)
    sec-title(sec-name); v(3mm); top-blk
    tag-block(sec, "list", sec.slug, grid(columns: (colw, colw), column-gutter: gut, align: top,
      stack(spacing: l1.gap, ..l1.items.slice(0, c1)), stack(spacing: l1.gap, ..l1.items.slice(c1, c2))))
    more-pages(l1.items.slice(c2), hs.slice(c2), l1.gap)
  } else if over != none {
    // photo à gauche ou à droite d'une colonne de la liste, puis la suite
    let ll = list-layout(sec, 1.0, over.lw)
    let k = fill(ll.items.map(it => measure(block(width: over.lw, it)).height + ll.gap), ch - head-h - desc-h - wb-h - 2mm)
    let ph-cell = photo-block(mainp, over.pw)
    let list-cell = tag-block(sec, "list", sec.slug, stack(spacing: ll.gap, ..ll.items.slice(0, k)), w: over.lw)
    let left-w = cw - over.lw - gut
    sec-title(sec-name); v(3mm); desc
    if want-side == "right" {
      grid(columns: (over.lw, left-w), column-gutter: gut, align: (left + top, center + top), list-cell, ph-cell)
    } else {
      grid(columns: (left-w, over.lw), column-gutter: gut, align: (center + top, left + top), ph-cell, list-cell)
    }
    let hs = l1.items.map(it => measure(block(width: colw, it)).height + l1.gap)
    more-pages(l1.items.slice(k), hs.slice(k), l1.gap)
  } else if side != none {
    let ll = list-layout(sec, side.s, side.lw)
    let left-w = cw - side.lw - gut
    // illustrations du fil au bas de la colonne de la liste, s'il y reste de la place (la photo ne bouge pas) :
    // la première qui y tient à 80 % au moins de sa largeur voulue (une seule tient en général)
    let col-left = ch - head-h - desc-h - wb-h - one-col-h(sec, side.s, side.lw) - 8mm
    let below = none
    for i in flow {
      if below == none {
        let il = ils.at(i)
        let want = calc.min(side.lw, il-want(il))
        let iw = calc.min(want, (col-left - measure(illus-caption(il, want)).height - 3mm) * il.w / il.h)
        if iw >= want * 0.8 { below = (i: i, iw: iw) }
      }
    }
    if below != none { used.push(below.i) }
    centered({
      sec-title(sec-name)
      v(3mm)
      desc
      let ph-cell = photo-block(mainp, side.pw)
      let list-cell = { tag-block(sec, "list", sec.slug, stack(spacing: ll.gap, ..ll.items), w: side.lw); if below != none { v(4mm); align(center, il-block(ils.at(below.i), below.iw)) } }
      // photo à gauche (défaut) ou à droite de la liste (pdf_side: right) ; le bloc est centré sur la page et la
      // liste, plus courte que la photo, centrée en hauteur en face d'elle
      let pw = calc.min(side.pw, left-w)
      align(center, if want-side == "right" {
        grid(columns: (side.lw, pw), column-gutter: gut, align: (left + horizon, center + top), list-cell, ph-cell)
      } else {
        grid(columns: (pw, side.lw), column-gutter: gut, align: (center + top, left + horizon), ph-cell, list-cell)
      })
    })
  } else if mainp != none and fit-scale != none {
    // photo et liste sur la même page
    let w = cw * fit-scale
    let top-blk = { align(center, photo-block(mainp, w)); v(3mm); desc }
    let room-below = ch - head-h - measure(block(width: cw, top-blk)).height - 4mm
    let la = list-area(room-below)
    if la.body != none { used = la.used }
    let lst = if la.body != none { la.body } else if l1.h <= ch { tag-block(sec, "list", sec.slug, two-cols(l1)) } else { none }
    if lst != none {
      centered({ sec-title(sec-name); v(3mm); top-blk; lst })
    } else {
      sec-title(sec-name); v(3mm); top-blk
      columns(2, gutter: gut, stack(spacing: l1.gap, ..l1.items))
    }
  } else {
    if mainp != none {
      photo-page(mainp, title: if mainp.no_title { none } else { base-name })
      pagebreak()
    }
    let room = ch - head-h - desc-h - list-wb-h - 4mm
    let la = list-area(room)
    if la.body != none {
      used = la.used
      centered({ sec-title(sec-name, sign: told); v(3mm); list-warn; desc; la.body })
    } else {
      sec-title(sec-name, sign: told)
      v(3mm)
      list-warn
      desc
      // trop longue même resserrée : colonnes équilibrées sur le nombre de pages minimal
      let l = list-layout(sec, 1.0, colw)
      let hs = l.items.map(it => measure(block(width: colw, it)).height + l.gap)
      let cuts = pack-pages(hs, 2, 8, room)
      if cuts == none { columns(2, gutter: gut, stack(spacing: l.gap, ..l.items)) } else {
        let cols = range(cuts.len() - 1).map(c => stack(spacing: l.gap, ..l.items.slice(cuts.at(c), cuts.at(c + 1))))
        for (p, pair) in cols.chunks(2).enumerate() {
          if p > 0 { pagebreak(); sec-title(cont-name, sign: told); v(3mm); list-warn }
          tag-block(sec, "list", sec.slug, grid(columns: (colw, colw), column-gutter: gut, align: top, ..pair))
        }
      }
    }
  }
  for p in (if group { () } else { sec.photos.slice(calc.min(1, sec.photos.len())) }) {
    pagebreak()
    photo-page(p)
  }
  // Illustrations du fil (« auto ») qui n'ont pas trouvé place avec la liste : un repère « displaced »
  // le dit à l'éditeur (« page » et « none » ne demandent pas la page de la liste).
  for i in flow.filter(i => i not in used) { displaced-mark(sec, i, if anchor(ils.at(i)) != none { "route" } else { "list" }, "page") }
  // Aucune illustration n'est perdue : celles qui n'ont pas trouvé place sur la page de la liste
  // (ou voulues en page à part) remplissent des pages dédiées, dans l'ordre, jusqu'à 3 par page.
  let rest = range(ils.len()).filter(i => i not in used and il-place(ils.at(i)) != "none").map(i => ils.at(i))
  let pages = rest.chunks(3)
  for pg in pages {
    pagebreak()
    illustration-page(pg, sec: sec)
  }
}
// Pages d'un secteur. « page_breaks » : numéros de voies avant lesquelles la liste passe à une
// nouvelle page. Chaque tranche de voies est mise en page comme un secteur à part (la première avec
// photos et description, les suivantes en « suite ») ; une illustration ancrée à une voie suit sa
// tranche, les autres restent avec la première. Un saut avant la première voie, ou avant un numéro
// inconnu, est sans effet.
#let break-pages(sec) = {
  let brks = sec.at("page_breaks", default: ())
  let cuts = range(1, sec.routes.len()).filter(i => sec.routes.at(i).num in brks)
  if cuts.len() == 0 { sector-segment(sec) } else {
    let bounds = (0,) + cuts + (sec.routes.len(),)
    let owner(il) = {
      let r = il.at("route", default: "")
      let i = if r == "" { none } else { sec.routes.position(x => x.num == r) }
      if i == none { 0 } else { range(bounds.len() - 1).position(g => i >= bounds.at(g) and i < bounds.at(g + 1)) }
    }
    for g in range(bounds.len() - 1) {
      let part = (routes: sec.routes.slice(bounds.at(g), bounds.at(g + 1)), page_breaks: (),
        illustrations: sec.illustrations.map(il => if owner(il) == g { il } else { il + (place: "none") }))
      let part = if g == 0 { part } else { part + (cont: true, photos: (), description: "", approach: "") }
      sector-segment(sec + part)
    }
  }
}
// Vue d'ensemble d'un secteur découpé en sous-secteurs : bandeau, titre, description, photos sans nom
// (chacune à la plus grande largeur qui tient, la page partagée entre elles) et liste des sous-secteurs
// avec leurs premières et dernières voies.
#let overview-page(sec, photos) = context {
  pagebreak(weak: true)
  [#metadata(none)#label("sec-" + sec-key(sec))]
  let wi = sec.at("warnings", default: ())
  let head = {
    let h = measure(block(width: cw, title-rule(sec.name, size: 17pt))).height
    title-rule(sec.name, size: 17pt, mark: el-mark(sec, "title", sec.slug, cw, h, x: mg))
    v(3mm)
    if photos.len() == 0 { warn-top(wi, cw) }
    if sec.description != "" { block(width: cw, text(size: 8.5pt * k, md(sec.description))) }
    if sec.approach != "" { block(width: cw, text(size: 8pt * k, fill: c-muted)[#strong(L.approach + L.colon) #md(sec.approach)]) }
  }
  let parts = sec.parts
  let nums(pt) = pt.routes.map(i => sec.routes.at(i).num)
  let table = block(width: cw, above: 3mm, align(center, text(size: 9pt * k)[
    #strong(L.at("parts", default: "Sous-secteurs") + L.colon)
    #parts.map(pt => {
      let n = nums(pt)
      if n.len() == 0 { pt.name } else if n.len() == 1 { [#pt.name (#n.first())] } else { [#pt.name (#n.first()–#n.last())] }
    }).join([ · ])]))
  let room = ch - measure(block(width: cw, head)).height - measure(table).height - 6mm - if photos.len() > 0 { warn-h(wi, cw / 2) } else { 0pt }
  let each-h = room / calc.max(1, photos.len()) - 9mm
  head
  for (i, p) in photos.enumerate() {
    let w = calc.min(cw, (each-h) * p.w / p.h)
    align(center, { tag-box(sec, "photo", p.id, draw-photo(p, w, w * p.h / p.w, alt: photo-alt(sec, p))); photo-caption(p); if i == photos.len() - 1 { warn-under(wi, w) } })
    v(2mm)
  }
  table
}
// Secteur découpé en sous-secteurs (photos nommées, voir model.Sector.Parts) : la vue d'ensemble, puis
// une partie par sous-secteur (titre « secteur – sous-secteur », ses photos, ses voies), chacune passée par
// break-pages. Les avertissements du site et du secteur restent sur la vue d'ensemble ; chaque partie
// porte ceux de ses voies. Sans photo d'ensemble, la première partie ouvre le secteur (description,
// approche, tous les avertissements). Une illustration ancrée à une voie suit la première partie qui
// la porte, les autres restent avec la première.
#let part-pages(sec) = {
  let byid(id) = sec.photos.find(p => p.id == id)
  let ov = sec.at("overview", default: ()).map(byid).filter(p => p != none)
  let parts = sec.parts
  if ov.len() > 0 { overview-page(sec, ov) }
  let owner(il) = {
    let r = il.at("route", default: "")
    let i = if r == "" { none } else { sec.routes.position(x => x.num == r) }
    if i == none { 0 } else { let n = parts.position(pt => i in pt.routes); if n == none { 0 } else { n } }
  }
  for (n, pt) in parts.enumerate() {
    let head = n == 0 and ov.len() == 0
    let part = (part: pt.name, head: head,
      routes: pt.routes.map(i => sec.routes.at(i)),
      photos: pt.photos.map(byid).filter(p => p != none),
      illustrations: sec.illustrations.map(il => if owner(il) == n { il } else { il + (place: "none") }))
    let extra = if head { (:) } else { (description: "", approach: "", warnings: pt.warnings) }
    break-pages(sec + part + extra)
  }
}
// Pages d'un secteur selon la mise en page de ses photos (photo_layout, si elles sont plusieurs) :
//   - together : toutes les photos en une rangée au-dessus de toute la liste (voir sector-segment) ;
//   - each : une partie par photo, avec les voies tracées sur elle (une voie tracée sur deux photos est dans les deux
//     listes ; une voie sans tracé suit la voie qui la précède). Une photo sans voie s'ajoute à la partie d'avant (à la
//     première pour les photos de tête) ; une illustration ancrée à une voie suit la première partie qui la porte, les
//     autres restent avec la première ;
//   - auto : la première photo avec toute la liste, les autres seules sur leur page.
// Chaque partie passe ensuite par break-pages (sauts de page de ses voies).
#let sector-pages(sec) = {
  let pl = sec.at("photo_layout", default: "auto")
  let ps = sec.photos
  let parts = sec.at("parts", default: ())
  if parts.len() > 0 { return part-pages(sec) }
  if pl == "together" and ps.len() >= 2 { break-pages(sec + (together: true)) } else if pl != "each" or ps.len() < 2 { break-pages(sec) } else {
    let parts = ps.map(p => ())
    let last = 0
    for (i, r) in sec.routes.enumerate() {
      let on = range(ps.len()).filter(j => ps.at(j).id in r.at("photos", default: ()))
      if on.len() == 0 { on = (last,) } else { last = on.last() }
      for j in on { parts.at(j).push(i) }
    }
    let keep = range(ps.len()).filter(j => parts.at(j).len() > 0)
    if keep.len() == 0 { break-pages(sec) } else {
      let extra = keep.map(j => ())
      for j in range(ps.len()) {
        if j not in keep {
          let before = keep.filter(x => x < j)
          let n = if before.len() == 0 { 0 } else { keep.position(x => x == before.last()) }
          extra.at(n).push(ps.at(j))
        }
      }
      let owner(il) = {
        let r = il.at("route", default: "")
        let i = if r == "" { none } else { sec.routes.position(x => x.num == r) }
        if i == none { 0 } else { keep.position(j => i in parts.at(j)) }
      }
      for (n, j) in keep.enumerate() {
        let part = (routes: parts.at(j).map(i => sec.routes.at(i)), photos: (ps.at(j),) + extra.at(n),
          illustrations: sec.illustrations.map(il => if owner(il) == n { il } else { il + (place: "none") }))
        break-pages(sec + part + (if n == 0 { (:) } else { (cont: true, description: "", approach: "") }))
      }
    }
  }
}
// Page d'ouverture d'un site (topo à plusieurs sites) : nom, description, accès,
// position, panorama et table de ses secteurs.
// Page d'ouverture d'un site ; page portrait si « site » est dans pdf.portrait (document paysage) : zone ow × oh.
#let site-opening(st) = {
  pagebreak(weak: true)
  let sp = want-portrait("site")
  let ow = if sp { cw-p } else { cw }
  let oh = if sp { ch-p } else { ch }
  let body = context {
    [#metadata(none)#label("site-" + st.slug)]
    let head = {
      title-rule(st.name, size: 22pt)
      v(3mm * k)
      warn-top(st.at("warnings", default: ()), ow)
      if st.approach != "" or st.position != "" {
        align(center, text(size: 8.5pt * k, fill: c-muted)[
          #if st.approach != "" [#strong(L.access + L.colon) #md(st.approach)]#if st.approach != "" and st.position != "" [ · ]#if st.position != "" [#L.position#L.colon #st.position]])
        v(2mm * k)
      }
      if st.description != "" { block(width: ow, text(size: 9pt * k, md(st.description))) }
      if st.at("access", default: none) != none { v(3mm * k); align(center, access-block(st.access)) }
    }
    let table = {
      v(2mm * k)
      let f = table-fmt(ow)
      table-render(table-layout(f, (table-group(f, none, site-sectors(st), 1.0),), oh, oh))
    }
    let pano = st.panorama
    let cap = if pano != none and pano.caption != "" {
      if pano.caption != "" { align(center, text(size: 7.5pt * k, fill: c-muted, style: "italic", md(pano.caption))) }
    }
    let fixed = measure(block(width: ow, head)).height + measure(block(width: ow, table)).height
    let caph = if cap == none { 0pt } else { measure(block(width: ow, cap)).height + 1.5mm }
    if pano != none and sp and fixed + 50mm <= oh {
      // page portrait : le panorama (souvent limité par la largeur) puis la table juste dessous, sans vide entre eux
      head
      let w = calc.min(ow, (oh - fixed - caph - 12mm) * pano.w / pano.h)
      if w > 40mm { v(1.5mm); align(center, pano-box(pano, w)); cap }
      v(6mm * k)
      table
    } else if pano != none and fixed + 50mm <= oh {
      // le panorama prend exactement la hauteur laissée par l'en-tête et la table : page pleine
      block(width: ow, height: oh, grid(columns: (ow,), rows: (auto, 1fr, auto), head,
        layout(sz => {
          let room = sz.height - 3mm - (if cap == none { 0pt } else { measure(block(width: ow, cap)).height + 1.5mm })
          let w = calc.min(ow, room * pano.w / pano.h)
          if w > 40mm {
            v(1.5mm)
            align(center, pano-box(pano, w))
            cap
          }
        }),
        table))
    } else {
      head
      table
    }

  }
  if sp { portrait-pages(body) } else { body }
}
// Pages libres d'un site (histoire, anecdotes) : un chapitre chacune, texte sur deux
// une colonne (170 mm au plus, centrée), figures légendées à la largeur du texte.
// En pages portrait si « pages » est dans pdf.portrait (document paysage).
#let site-pages(pages) = for p in pages {
  pagebreak(weak: true)
  let pp = want-portrait("pages")
  let bw = if pp { cw-p } else { cw }
  let bh = if pp { ch-p } else { ch }
  // une seule colonne, comme dans l'éditeur ; lignes de 170 mm au plus (lisibles), centrées sur la page
  let colw = calc.min(bw, 170mm * k)
  let sp-body = {
    title-rule(p.title, size: 18pt)
    v(4mm * k)
    pad(x: (bw - colw) / 2, block(width: colw, context {
      set par(justify: true)
      set text(size: 9.5pt * k)
      // texte à la mesure de la page (les mesures ne voient pas les règles posées ici)
      let styled(body) = { set par(justify: true); set text(size: 9.5pt * k); body }
      let skip = 0 // morceaux du texte suivant déjà posés à côté d'une image
      let bs = p.blocks
      for (i, b) in bs.enumerate() {
        if b.at("file", default: "") != "" {
          // taille ({petite|moyenne|grande}) : 1/3, 1/2 ou toute la colonne ; sans réglage : comme avant
          let size = b.at("size", default: "")
          let pos = b.at("pos", default: "")
          let frac = if size == "small" { 1 / 3 } else if size == "medium" { 0.5 } else { 1 }
          let w = if size == "" { calc.min(colw, bh * 0.45 * b.w / b.h) } else { calc.min(colw * frac, bh * 0.6 * b.w / b.h) }
          let cap-align = if pos == "left" { left } else if pos == "right" { right } else { center } // center, middle : centrée
          let fig = {
            image(b.file, width: w, alt: b.at("caption", default: ""))
            if b.at("caption", default: "") != "" {
              v(1mm)
              block(width: w, align(cap-align, text(size: 7.5pt * k, fill: c-muted, style: "italic", md(b.caption))))
            }
          }
          let next = bs.at(i + 1, default: (:))
          let parts = next.at("parts", default: ())
          if pos in ("left", "right") and frac < 1 and parts.len() > 0 {
            // habillage (meander) : le texte qui suit coule à côté de l'image, puis reprend toute la largeur
            // dessous, comme dans un journal. Le cadre a la hauteur de l'image ; le texte qui n'y tient pas
            // continue dans le flux habituel de la colonne.
            let fh = measure(block(width: w, fig)).height
            skip = parts.len()
            // place pour l'image (et une ligne) avant de commencer : sinon, colonne ou page suivante
            let need = fh + 6mm * k
            block(width: 100%, height: need, breakable: false, above: 3mm * k, below: 0pt)
            v(-need, weak: false)
            block(width: 100%, above: 0pt, below: 0pt, meander.reflow({
              import meander: *
              opt.placement.spacing(below: par.spacing)
              placed(if pos == "left" { top + left } else { top + right },
                boundary: contour.margin(..if pos == "left" { (right: 4mm * k, bottom: 1.5mm * k) } else { (left: 4mm * k, bottom: 1.5mm * k) }),
                fig)
              container(height: fh + 1.5mm * k, margin: 0pt)
              content(styled(md(parts.join("\n\n"))))
            }))
          } else if pos == "middle" and frac < 1 and parts.len() > 0 {
            // image encerclée (meander) : quelques lignes au-dessus sur toute la largeur, puis le texte coule dans
            // la colonne de gauche puis dans celle de droite de l'image, puis reprend toute la largeur dessous.
            let fh = measure(block(width: w, fig)).height
            skip = parts.len()
            let txt = parts.join("\n\n")
            // lignes au-dessus : seulement si le texte commence par un paragraphe ordinaire (un passage aligné,
            // « ::: » devenu #block, ne se coupe pas : la bande resterait vide)
            let lead = if parts.first().trim().starts-with("#block") { 0pt } else {
              // trois lignes, puis l'interligne avant les colonnes qui longent l'image
              let l1 = measure(styled[x]).height
              measure(styled[x \ x \ x]).height + (measure(styled[x \ x]).height - 2 * l1) + 1pt
            }
            // texte trop court pour remplir les deux côtés : l'image passe à droite, habillée comme d'habitude
            let side = (colw - w) / 2 - 4mm * k
            let both = measure(block(width: side, styled(md(txt)))).height > 2 * fh + lead * 3
            let need = lead + fh + 8mm * k
            block(width: 100%, height: need, breakable: false, above: 3mm * k, below: 0pt)
            v(-need, weak: false)
            block(width: 100%, above: 0pt, below: 0pt, meander.reflow({
              import meander: *
              opt.placement.spacing(below: par.spacing)
              if both {
                // l'image commence sous la bande du haut (sa marge n'y empiète pas : la dernière ligne serait coupée)
                placed(top + center, dy: lead + 1.5mm * k, boundary: contour.margin(x: 4mm * k, bottom: 1.5mm * k), fig)
                // deux cadres : les lignes au-dessus (toute la largeur), puis la hauteur de l'image (une colonne de
                // chaque côté) ; un seul cadre serait découpé en bandes verticales sur toute sa hauteur
                if lead > 0pt { container(height: lead - 2pt, margin: 0pt) }
                container(dy: lead, height: fh + 3mm * k, margin: 0pt)
              } else {
                placed(top + right, boundary: contour.margin(left: 4mm * k, bottom: 1.5mm * k), fig)
                container(height: fh + 1.5mm * k, margin: 0pt)
              }
              content(styled(md(txt)))
            }))
          } else {
            block(breakable: false, width: 100%, above: 3mm * k, below: 4mm * k,
              align(if pos == "left" { left } else if pos == "right" { right } else { center }, box(width: w, fig)))
          }
        } else {
          let parts = b.at("parts", default: ())
          if skip > 0 and parts.len() > 0 {
            let rest = parts.slice(calc.min(skip, parts.len()))
            if rest.len() > 0 { md(rest.join("\n\n")) }
          } else { md(b.text) }
          skip = 0
          v(2mm * k)
        }
      }
    }))
  }
  if pp { portrait-pages(sp-body) } else { sp-body }
}
// Couverture d'un site (image ou textes composés) : une page pleine, sans numéro, qui ouvre le site dans le
// document complet ; au format de la couverture du topo. Imprimé : son fond va jusqu'au bord du fond perdu.
#let site-cover(st) = {
  let cv = st.at("cover", default: none)
  if cv != none {
    pagebreak(weak: true)
    let p = want-portrait("cover")
    let (w, h) = if p { (short, long) } else { (pw, ph) }
    page(width: w, height: h, margin: 0pt, footer: none, header: none,
      designed-face(w, h, cv, ext: (left: bleed, right: bleed, top: bleed, bottom: bleed)))
  }
}
// ---- voies choisies ------------------------------------------------------
// Fiches des voies choisies (data.choices) : un chapitre après les secteurs de leur site, ou le
// fascicule seul (scope « choices »). 3 dégaines : une page ; 1 ou 2 : une demi-page.
#let choices = data.at("choices", default: ())
// une dégaine dessinée, hauteur sz (largeur sz / 4) : mousqueton à doigt droit en haut, sangle cousue
// (couleur d'accent), mousqueton à doigt courbe en bas ; on : dégaine comptée (sinon grisée)
#let carabiner(u, metal, bent) = {
  let pt(x, y) = (x * u, y * u)
  let st = (paint: metal, thickness: 1.5 * u, cap: "round", join: "round")
  // corps en D : dos à gauche, bec en bas à droite ; le doigt ferme le côté droit
  place(top + left, curve(stroke: st,
    curve.move(pt(7.0, 1.3)),
    curve.cubic(pt(4.2, -0.4), pt(1.2, 0.6), pt(1.1, 4.4)),
    curve.line(pt(1.1, 9.6)),
    curve.cubic(pt(1.2, 13.2), pt(5.0, 13.9), pt(7.6, 12.5)),
    curve.cubic(pt(8.7, 11.9), pt(8.9, 10.8), pt(8.6, 9.9))))
  // reflet du dos
  place(top + left, line(start: pt(1.1, 5.0), end: pt(1.1, 9.0), stroke: (paint: white.transparentize(45%), thickness: 0.45 * u, cap: "round")))
  let gate = (paint: metal, thickness: 1.0 * u, cap: "round")
  place(top + left, if bent {
    curve(stroke: gate, curve.move(pt(8.3, 9.4)), curve.cubic(pt(6.4, 7.2), pt(6.6, 4.2), pt(7.7, 2.1)))
  } else {
    curve(stroke: gate, curve.move(pt(8.3, 9.4)), curve.line(pt(7.7, 2.1)))
  })
}
#let quickdraw(sz, on) = box(width: sz / 4, height: sz, {
  let u = sz / 40
  let metal = if on { rgb("#7d858f") } else { luma(205) }
  let band = if on { c-accent } else { luma(222) }
  let ends = if on { c-accent.darken(25%) } else { luma(205) }
  // sangle : bande, renforts aux deux bouts, coutures
  place(top + left, dx: 2.9 * u, dy: 11.0 * u, rect(width: 4.4 * u, height: 18 * u, radius: 1.4 * u, fill: band))
  for y in (11.0, 25.6) {
    place(top + left, dx: 2.4 * u, dy: y * u, rect(width: 5.4 * u, height: 3.4 * u, radius: 1.6 * u, fill: ends))
  }
  for y in (15.6, 23.6) {
    place(top + left, dx: 3.6 * u, dy: y * u, line(length: 3 * u, stroke: (paint: white.transparentize(if on { 25% } else { 40% }), thickness: 0.4 * u, dash: (0.7 * u, 0.5 * u))))
  }
  // mousquetons : en haut, doigt droit ; en bas, retourné, doigt courbe
  place(top + left, dx: 0.6 * u, carabiner(u, metal, false))
  place(top + left, dx: 0.6 * u, dy: 26 * u, scale(y: -100%, origin: center, box(width: 10 * u, height: 14 * u, carabiner(u, metal, true))))
})
// n dégaines sur 3 : les autres grisées
#let draws-icons(n, sz) = box(baseline: 30%, for i in range(3) {
  quickdraw(sz, i < n)
  if i < 2 { h(sz * 0.1) }
})
// la note de la fiche, en haut à droite de ses textes : dégaines, nom de la note
#let choice-rating(c, full) = block(breakable: false, align(center, {
  draws-icons(c.draws, (if full { 20mm } else { 15mm }) * k)
  v(1.4mm * k)
  text(font: f-title, weight: "bold", size: (if full { 8.5pt } else { 7.5pt }) * k, fill: c-accent, upper(c.label))
}))
// gros plan à fond perdu : la photo part des bords du papier et se fond dans la page du côté des textes seulement
// (w × h : des bords du papier jusqu'aux textes). Le cadre (fractions de la photo) tient en entier, centré, dans la
// partie nette : hors du fondu et en retrait de inset (l, t, b) le long des bords du papier ; la photo est agrandie
// ou réduite pour cela. Réduite (cadre haut sur une photo portrait, dans une boîte large et basse), elle ne couvre
// plus toute la boîte : le fondu suit alors son bord droit, et les marges haute et basse se fondent aussi. cover-h
// (pleine page) : la photo n'est jamais plus basse que la boîte (fond perdu haut et bas) ; plus large que la boîte,
// elle est décalée pour centrer le cadre dans la partie nette.
#let fade-r = 0.32
#let choice-zoom(z, w, h, inset: (0pt, 0pt, 0pt), cover-h: false) = {
  let ph = z.photo
  let (fx, fy, fw, fh) = z.frame
  let (il, it, ib) = inset
  let ar = ph.w / ph.h
  let (sw, sh) = (w - w * fade-r / 2 - il, h - it - ib)
  let pw = calc.min(sw / fw, sh * ar / fh)
  // la photo va jusqu'aux bords haut et bas du papier (pleine page : toujours ; demi-page : tant que la largeur du cadre le permet)
  pw = calc.max(pw, if cover-h { h * ar } else { calc.min(h * ar, sw / fw) })
  let phh = pw / ar
  let fd = fade-r * calc.min(w, pw)   // largeur du fondu, au bord droit de la photo ou de la boîte
  let dx = if pw <= w { 0pt } else { calc.min(0pt, calc.max(w - pw, il + sw / 2 - (fx + fw / 2) * pw)) }
  let dy = if phh >= h { calc.min(0pt, calc.max(h - phh, it + sh / 2 - (fy + fh / 2) * phh)) } else {
    calc.max(0pt, calc.min(h - phh, it + sh / 2 - (fy + fh / 2) * phh))
  }
  let bg = rgb(data.colors.background)
  let g = gradient.linear((bg.transparentize(100%), 0%), (bg.transparentize(55%), 45%), (bg, 100%))
  let edge = 5mm * k
  let gv = gradient.linear(dir: ttb, (bg, 0%), (bg.transparentize(100%), 100%))
  let gb = gradient.linear(dir: btt, (bg, 0%), (bg.transparentize(100%), 100%))
  box(width: w, height: h, clip: true, {
    place(top + left, dx: dx, dy: dy, draw-photo(ph, pw, phh, meta: false, corners: false))
    // déborde d'un point : pas de filet laissé par l'anticrénelage
    place(top + left, dx: calc.min(w, dx + pw) - fd, dy: -1pt, rect(width: fd + 1pt, height: h + 2pt, stroke: none, fill: g))
    // photo plus basse que la boîte : ses bords haut et bas se fondent dans les marges
    if dy > 0.5pt { place(top + left, dy: dy - 0.5pt, rect(width: w, height: edge, stroke: none, fill: gv)) }
    if dy + phh < h - 0.5pt { place(top + left, dy: dy + phh - edge + 0.5pt, rect(width: w, height: edge, stroke: none, fill: gb)) }
  })
}
// le gros plan d'une fiche placé à fond perdu : du bord gauche du papier jusqu'à zw dans la fiche ; jusqu'au bord
// haut du papier si la fiche ouvre sa page (to-top), jusqu'au bord bas si elle la finit (to-bottom). Le tracé
// garde la marge de la page le long de ces bords.
#let choice-bleed(z, zw, hh, to-top, to-bottom, cover-h: false) = context {
  let p = here().position()
  let x0 = p.x + bleed
  let y0 = if to-top { p.y + bleed } else { 0pt }
  let y1 = if to-bottom { ph - p.y - hh + bleed } else { 0pt }
  place(top + left, dx: -x0, dy: -y0, choice-zoom(z, x0 + zw, y0 + hh + y1, inset: (x0, y0, y1), cover-h: cover-h))
}

// vignette de la photo entière, le cadre du gros plan dessiné dessus
#let choice-thumb(z, tw) = {
  let ph = z.photo
  let th = tw * ph.h / ph.w
  let (fx, fy, fw, fh) = z.frame
  box(width: tw, height: th, radius: 1mm, clip: true, {
    image(ph.file, width: tw, height: th)
    place(top + left, dx: fx * tw, dy: fy * th, rect(width: fw * tw, height: fh * th, stroke: 2pt + black.transparentize(40%)))
    place(top + left, dx: fx * tw, dy: fy * th, rect(width: fw * tw, height: fh * th, stroke: 1pt + white))
  })
}
#let choice-page(i) = context counter(page).at(label("choice-" + str(i))).first()
#let choice-num(c, sz) = box(fill: level-paint(c.route, from: 50%, to: 100%), radius: 50%, inset: sz * 0.32, baseline: 18%,
  text(font: f-title, weight: "bold", size: sz, fill: rgb(c.route.text), c.route.num))
// tableau des longueurs d'une grande voie : n°, cotation, hauteur, nom et commentaire (comme les voies du secteur)
#let choice-pitches(c, s) = {
  let ps = c.route.at("pitches", default: ())
  if ps.len() > 0 {
    block(above: 0.9em, below: 0.35em, sticky: true, text(font: f-title, weight: "bold", size: s * 1.2, fill: c-accent, L.choice_pitches_head))
    set par(justify: false)
    grid(columns: (auto, auto, auto, 1fr), column-gutter: 2.5mm * k, row-gutter: 0.6em,
      align: (left + horizon, center + horizon, right + horizon, left + horizon),
      ..ps.map(p => (
        text(weight: "bold", p.n),
        if p.grade != "" { grade-badge(p, size: s * 0.95) } else [],
        if p.at("length", default: 0) > 0 [#p.length#sym.space.nobreak m] else [],
        {
          if p.at("name", default: "") != "" { strong(p.name); if p.at("desc", default: "") != "" [ — ] }
          text(style: "italic", md(p.at("desc", default: "")))
        },
      )).flatten())
  }
}
// textes de la fiche (description, pourquoi, pas clé, conseils) au corps s
#let choice-texts(c, s) = {
  set text(size: s)
  set par(justify: true, leading: 0.55em)
  let head(t) = block(above: 0.9em, below: 0.35em, sticky: true, text(font: f-title, weight: "bold", size: s * 1.2, fill: c-accent, t))
  if c.route.at("warn_text", default: "") != "" { warn-banner(((scope: "route", text: c.route.warn_text),), 100%); v(0.4em) }
  if c.route.desc != "" { block(above: 0em, below: 0.6em, emph(md(c.route.desc))) }
  for (k, t) in (("choice_why", c.why), ("choice_crux", c.crux), ("choice_tips", c.tips)) {
    if t != "" { head(L.at(k)); md(t) }
  }
  choice-pitches(c, s)
}
// le plus grand corps (de 9,5 à 6,5 pt) auquel les textes tiennent dans w × h ; au-delà, coupés
#let choice-fit(c, w, h) = {
  for s in (9.5, 9, 8.5, 8, 7.5, 7, 6.5) {
    let b = choice-texts(c, s * 1pt * k)
    if measure(block(width: w, b)).height <= h { return b }
  }
  block(width: w, height: h, clip: true, choice-texts(c, 6.5pt * k))
}
// faits : longueur, longueurs, dégaines, orientation, ouvreurs
#let choice-facts(c) = {
  let items = ()
  if c.at("length", default: 0) > 0 { items.push([#strong(L.choice_length) #str(c.length) m]) }
  if c.at("pitches", default: 0) > 0 { items.push([#str(c.pitches) #L.choice_pitches]) }
  if c.at("bolts", default: 0) > 0 { items.push([#str(c.bolts) #L.bolts]) }
  if c.orientation != "" { items.push([#strong(L.choice_orientation) #c.orientation]) }
  text(size: 8.5pt * k, fill: c-muted, items.join([ #h(1mm)·#h(1mm) ]))
}
// les ouvreurs en signature sous le nom, comme dans les fiches de voie classiques : « ouverte par A, B et C »
#let choice-byline(c, full) = {
  let o = c.at("openers", default: ())
  if o.len() > 0 {
    text(size: (if full { 10.5pt } else { 9.5pt }) * k, style: "italic", fill: c-muted,
      [#L.choice_by #o.join(", ", last: " " + L.choice_and + " ")])
  }
}
#let choice-head(c, full) = {
  let big = if full { 20pt } else { 15pt }
  grid(columns: (auto, 1fr, auto), column-gutter: 3.5mm * k, align: (horizon, horizon, right + horizon),
    choice-num(c, big * k * 0.62),
    {
      text(font: f-title, weight: "bold", size: big * k, c.route.name)
      if not full { h(2mm); box(text(size: 9pt * k, fill: c-muted, c.sector)) } // insécable : à la ligne en entier, jamais coupé
      if c.at("openers", default: ()).len() > 0 { linebreak(); choice-byline(c, full) }
    },
    grade-badge(c.route, size: if full { 14pt } else { 11pt }))
  v(2.2mm * k, weak: true)
  line(length: 100%, stroke: 0.8pt + c-accent)
  v(1.8mm * k, weak: true)
  choice-facts(c)
  v(1.5mm * k, weak: true)
}
// encadré du secteur (fiche pleine page) : vignette et cadre du gros plan, renvoi à la page du secteur
#let choice-sector(c, w) = block(width: w, fill: c-accent.transparentize(92%), radius: 1.5mm, inset: 2.5mm * k, {
  set text(size: 8pt * k)
  grid(columns: if c.at("zoom", default: none) != none { (w * 0.36, 1fr) } else { (1fr,) }, column-gutter: 3mm,
    ..if c.at("zoom", default: none) != none { (choice-thumb(c.zoom, w * 0.36),) },
    [#strong(L.choice_sector) \ #c.sector · #n-routes(c.sector_routes)#if scope == "" [ \ #L.choice_see #L.page #context counter(page).at(label("sec-" + c.sector_key)).first()]])
})
// une fiche : le gros plan à gauche, à fond perdu ; à droite, l'en-tête (numéro, nom, cotation), les textes, la note
// (dégaines) en haut à droite des textes et, en pleine page, l'encadré du secteur. opens, closes : la fiche ouvre ou
// finit sa page (la photo va alors jusqu'au bord du papier). Sans tracé, la fiche n'a que ses textes.
#let choice-sheet(c, i, n, m, opens: true, closes: true) = {
  let full = c.full
  let hh = if full { ch } else { (ch - 7mm) / 2 }
  let zoom = c.at("zoom", default: none)
  let zw = if zoom == none { 0pt } else if full { cw * 0.55 } else { cw * 0.42 }
  // pleine page : la photo couvre toute la hauteur du papier ; si elle est trop étroite pour la place du gros plan,
  // celle-ci se rétrécit à sa largeur (le fondu au bord de la photo) et les textes remontent contre elle
  if zoom != none and full {
    let x0 = mg + bleed
    zw = calc.max(calc.min(zw, (ph + 2 * bleed) * zoom.photo.w / zoom.photo.h - x0), cw * 0.25)
  }
  let gap = if zoom == none { 0pt } else { 2mm * k }
  let tw = cw - zw - gap
  block(width: cw, height: hh, breakable: false, above: 0pt, below: if full { 0pt } else { 7mm }, {
    [#metadata(none)#label("choice-" + str(i))#metadata((n: n, m: m))<choice-sheet>]
    if zoom != none { choice-bleed(zoom, zw, hh, opens or full, closes or full, cover-h: full) }
    pad(left: zw + gap, block(width: tw, height: hh, grid(columns: (tw,), rows: (auto, 1fr), row-gutter: 3mm * k,
      choice-head(c, full),
      layout(sz => {
        let rating = choice-rating(c, full)
        let rw = measure(rating).width
        let xw = sz.width - rw - 5mm * k
        let texts(h) = grid(columns: (xw, rw), column-gutter: 5mm * k, choice-fit(c, xw, h), rating)
        if full {
          let box-h = measure(choice-sector(c, sz.width)).height
          block(width: sz.width, height: sz.height, grid(rows: (1fr, auto), row-gutter: 3mm,
            texts(sz.height - box-h - 3mm), choice-sector(c, sz.width)))
        } else { texts(sz.height) }
      }))))
  })
}
// le chapitre : titre, légende des dégaines, table (n°, voie, secteur, cotation, dégaines, page),
// puis les fiches. list : paires (indice dans data.choices, fiche).
#let choices-chapter(list, site: none) = if list.len() > 0 {
  pagebreak(weak: true)
  title-rule(if site == none { L.choices } else { L.choices + " – " + site.name }, size: 22pt)
  v(2mm * k)
  align(center, text(size: 9.5pt * k, fill: c-muted, style: "italic", L.choices_intro))
  // fascicule seul : pas de crédits, la mention de l'outil sous l'introduction
  if booklet { v(1.5mm * k); made-with-line }
  v(3mm * k)
  align(center, for d in (3, 2, 1) {
    box(baseline: 30%)[#draws-icons(d, 9mm * k) #h(1.5mm) #text(size: 9pt * k, L.at("draws_" + str(d)))]
    if d > 1 { h(8mm * k) }
  })
  v(5mm * k)
  let th(t) = text(size: 8pt * k, weight: "bold", fill: c-muted, upper(t))
  set text(size: 9.5pt * k)
  table(columns: (auto, 1fr, auto, auto, auto, auto), stroke: (x, y) => if y > 0 { (top: 0.4pt + c-muted.transparentize(60%)) },
    inset: (x: 2mm * k, y: 1.8mm * k), align: (center + horizon, left + horizon, left + horizon, center + horizon, center + horizon, right + horizon),
    table.header(th("N°"), th(L.choice_route), th(L.choice_sector_col), th(L.choice_grade), th(L.choice_draws), th(L.page)),
    ..list.map(((i, c)) => (choice-num(c, 8pt * k), link(label("choice-" + str(i)), strong(c.route.name)), c.sector,
      grade-badge(c.route), draws-icons(c.draws, 7mm * k), link(label("choice-" + str(i)), choice-page(i)))).flatten())
  let m = list.len()
  let run = 0 // rang de la demi-page dans sa suite : paire en haut de page, impaire en bas
  for (n, (i, c)) in list.enumerate() {
    // une fiche pleine page sur sa page ; les demi-pages commencent en haut d'une page, puis se suivent deux par deux
    if c.full or n == 0 or list.at(n - 1).at(1).full { pagebreak(weak: true); run = 0 }
    choice-sheet(c, i, n + 1, m, opens: calc.even(run), closes: calc.odd(run))
    if not c.full { run += 1 }
  }
}
#let site-choices(slug) = choices.enumerate().filter(((i, c)) => c.at("site", default: "") == slug)
#if show-sectors {
  if multi {
    for st in sites {
      if scope == "" { site-cover(st); site-opening(st); site-pages(st.at("pages", default: ())) }
      for sec in site-sectors(st) { sector-pages(sec) }
      if scope == "" { choices-chapter(site-choices(st.slug), site: st) }
    }
  } else {
    if scope == "" { site-pages(data.at("pages", default: ())) }
    for sec in data.sectors { sector-pages(sec) }
    if scope == "" { choices-chapter(choices.enumerate()) }
  }
}
// le fascicule des voies choisies (après sa couverture)
#if booklet { choices-chapter(choices.enumerate()) }

// une page libre seule (aperçu de l'éditeur de pages)
#if scope == "page" { site-pages(data.at("pages", default: ())) }

// ---- index alphabétique -------------------------------------------------
#if show-index { pagebreak(weak: true) }
#let index-entry(e) = block(breakable: false, below: 1.8mm * k, width: 100%, grid(columns: (1fr, auto), column-gutter: 2mm, align: (left + horizon, right + horizon),
  [#if e.at("warn", default: false) { inline-no-entry(3mm * k); h(0.8mm) }#strong(e.name) \ #text(size: 6.8pt * k, fill: c-muted)[#e.sector · #e.num · #context { L.page + " " + str(counter(page).at(label("sec-" + sec-key(e))).first()) }]],
  grade-badge(e, size: 7pt)))
// Index en pages portrait si « index » est dans pdf.portrait (document paysage).
#if show-index {
  let toc-body = {
    title-rule(L.index, size: 17pt)
    v(3mm)
    if multi {
      // un index par site : un nom de voie reste proche de son site
      for st in sites {
        block(sticky: true, breakable: false, below: 2mm, text(font: f-title, weight: "bold", size: 12pt * k, st.name))
        columns(3, gutter: 7mm, for e in data.index.filter(e => e.at("site", default: "") == st.slug) { index-entry(e) })
        v(3mm)
      }
    } else {
      columns(3, gutter: 7mm, for e in data.index { index-entry(e) })
    }
  }
  if want-portrait("index") { portrait-pages(toc-body) } else { toc-body }
}

// imprimé : nombre de pages pair (une feuille = deux pages), pages blanches ajoutées sans numéro
// (saut de page natif : une page ajoutée d'après « here().page() » changeait la réponse et ne se stabilisait pas)
#if print-part == "interior" [#metadata(none)<end-of-body>#pagebreak(to: "odd", weak: true)]
