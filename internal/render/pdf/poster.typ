// Affiche d'un site (poster.go) : une page A3 en portrait, qui s'imprime aussi en A4. Deux styles : photo ("") et "1955".
#let d = json("data.json")
#let L = d.labels
#let old = d.style == "1955"
#let W = 297mm
#let H = 420mm
#let ink = if old { rgb("#1e1a17") } else { rgb("#201c18") }
#let paper = if old { rgb("#f1e8d2") } else { white }
#let red = if old { rgb("#b5331e") } else { rgb(d.warning) }
#let soft = if old { ink } else { rgb("#57534a") }
#let md(s) = eval(s, mode: "markup")
// largeur de la photo : la page, ou l'intérieur du cadre
#let PW = if old { W - 24.2mm } else { W }
#let side = if old { 21mm } else { 12.5mm }

#set page(width: W, height: H, margin: 0mm, fill: paper)
#set text(font: d.fonts.body, size: 15pt, fill: ink, lang: d.lang, hyphenate: false)
#set par(leading: 0.5em, spacing: 0.6em)
#set block(spacing: 0mm)
#set document(title: d.title)
#let title(size, body) = text(font: (d.fonts.title, d.fonts.body), weight: 700, size: size, body)
#let bold(size, body, ..a) = text(weight: 700, size: size, ..a, body)

// texte sur une ligne, rétréci s'il dépasse w
#let fit-line(w, size, make) = context {
  let s = size
  while s > size * 0.35 and measure(make(s)).width > w { s = s * 0.95 }
  make(s)
}

#let head = if old {
  block(width: 100%, inset: (x: side, top: 21mm, bottom: 4mm), align(center, {
    fit-line(W - 2 * side, 72pt, s => title(s, d.title))
    v(5mm, weak: true)
    text(size: 19pt, d.lead)
  }))
} else {
  block(width: 100%, fill: ink, inset: (x: side, y: 9mm), align(center, {
    set text(fill: white)
    fit-line(W - 2 * side, 76pt, s => title(s, d.title))
    v(5mm, weak: true)
    text(size: 19pt, d.lead)
  }))
}

#let alerts = if d.alerts.len() > 0 {
  let body = d.alerts.map(md).join(linebreak())
  if old {
    block(width: 100%, inset: (x: side, y: 3mm), block(width: 100%, stroke: 1.6pt + red, inset: 3.4mm, align(center, bold(19pt, fill: red, body))))
  } else {
    block(width: 100%, fill: red, inset: (x: side, y: 4.4mm), bold(20pt, fill: white, body))
  }
}

#let disc(n, warn, r, size) = box(width: 2 * r, height: 2 * r, circle(radius: r, inset: 0pt,
  fill: if warn { red } else if old { paper } else { ink },
  stroke: if old { (1.2pt + if warn { red } else { ink }) } else { none },
  align(center + horizon, text(weight: 700, size: size, fill: if warn or not old { white } else { ink }, str(n)))))

// photo cadrée sur h de haut : en largeur entière, coupée en haut et en bas en gardant les secteurs placés
#let photo(h) = if d.image != none {
  let full = PW * d.image.h / d.image.w
  let r = 5.6mm
  let lift = 17mm
  let ys = d.pins.map(p => p.y)
  let mid = if ys.len() > 0 { (calc.min(..ys) + calc.max(..ys)) / 2 } else { 0.5 }
  let shown = calc.min(h, full)
  let top-cut = calc.max(0mm, calc.min(full - shown, full * mid - shown * 0.45))
  align(center, block(width: PW, height: shown, clip: true, align(left, {
    place(top + left, dy: -top-cut, image(d.image.file, width: PW))
    for p in d.pins {
      let x = PW * p.x
      let y = full * p.y - top-cut
      let up = calc.max(0mm, calc.min(lift, y - 2 * r - 2mm))
      let c = if p.warn { red } else { ink }
      let cx = calc.max(r + 2mm, calc.min(PW - r - 2mm, x))
      place(top + left, line(start: (x, y), end: (cx, y - up), stroke: 3.4pt + if old { paper } else { white }))
      place(top + left, line(start: (x, y), end: (cx, y - up), stroke: 1.7pt + c))
      place(top + left, dx: cx - r, dy: y - up - 2 * r, circle(radius: r, inset: 0pt,
        fill: if p.warn or not old { c } else { paper }, stroke: 1.5pt + if old { c } else { white },
        align(center + horizon, text(weight: 700, size: 15pt, fill: if p.warn or not old { white } else { ink }, str(p.n)))))
    }
  })))
}

#let row(o, k) = {
  let range = if o.low != "" {
    // photo : la cotation sur la couleur de son niveau, lisible même quand elle est claire
    let one(g, c, t) = if old { text(weight: 700, g) } else { box(fill: rgb(c), radius: 1mm * k, inset: (x: 1.5mm * k), outset: (y: 1.1mm * k), text(weight: 700, size: 15pt * k, fill: rgb(t), g)) }
    if o.low == o.high { one(o.low, o.low_color, o.low_text) } else [#one(o.low, o.low_color, o.low_text) #L.to #one(o.high, o.high_color, o.high_text)]
  }
  block(width: 100%, breakable: false, spacing: 0mm, inset: (y: 1.75mm * k),
    stroke: (bottom: if old { (paint: ink, thickness: 1.1pt, dash: "dotted") } else { 0.6pt + rgb("#d8d3c8") }),
    grid(columns: (10mm * k, 1fr, auto, 45mm * k), column-gutter: 3.5mm * k, align: (left + horizon, left + horizon, right + horizon, right + horizon),
      disc(o.n, o.warn, 4.6mm * k, 14pt * k),
      { bold(17.5pt * k, o.name)
        if o.warn_text != "" { linebreak(); text(size: 13pt * k, fill: red, md(o.warn_text)) } },
      text(size: 16.5pt * k, fill: soft, o.routes), text(size: 17.5pt * k, range)))
}
#let rows(k, cols) = block(width: 100%, inset: (x: side, y: 3mm), if cols == 1 { for o in d.rows { row(o, k) } } else {
  let half = calc.ceil(d.rows.len() / 2)
  grid(columns: (1fr, 1fr), column-gutter: 10mm, for o in d.rows.slice(0, half) { row(o, k) }, for o in d.rows.slice(half) { row(o, k) })
})

#let bars = {
  let top = calc.max(1, ..d.bars.map(b => b.count))
  let hatch = tiling(size: (2mm, 2mm), { place(line(start: (0%, 100%), end: (100%, 0%), stroke: 0.7pt + ink)) })
  bold(18pt, L.levels)
  v(3mm, weak: true)
  box(grid(columns: d.bars.len(), column-gutter: 3mm, align: center + bottom, row-gutter: 1.4mm,
    ..d.bars.map(b => { text(size: 13pt, str(b.count)); v(1mm, weak: true)
      rect(width: 10.5mm, height: 22mm * b.count / top + 0.6mm, fill: if old { hatch } else { rgb(b.color) }, stroke: if old { 1pt + ink } else { none }) }),
    ..d.bars.map(b => bold(15pt, b.band))))
}
// code QR (les lignes de d.qr : modules, « 1 » sombre), sur fond blanc avec sa marge
#let code(w) = {
  let u = w / (d.qr.len() + 8)
  box(width: w, height: w, fill: white, for (y, line) in d.qr.enumerate() { for (x, ch) in line.clusters().enumerate() { if ch == "1" {
    place(top + left, dx: (x + 4) * u, dy: (y + 4) * u, rect(width: u + 0.08pt, height: u + 0.08pt, fill: black, stroke: none))
  } } })
}
#let infos = {
  let cells = ()
  if d.approach != "" { cells.push((1fr, { bold(18pt, L.access); v(3mm, weak: true); text(size: 15pt, md(d.approach)) })) }
  if d.bars.len() > 0 { cells.push((auto, bars)) }
  if d.qr.len() > 0 { cells.push((44mm, align(center, { code(44mm); v(2mm, weak: true); text(size: 12.5pt, L.scan); linebreak(); text(size: 10pt, fill: soft, d.address) }))) }
  if cells.len() > 0 { block(width: 100%, inset: (x: side, y: 5mm), align(if d.approach != "" { left } else { center }, grid(columns: cells.map(c => c.at(0)), column-gutter: 12mm, ..cells.map(c => align(left, c.at(1)))))) }
}
#let foot = block(width: 100%, fill: if old { none } else { rgb("#f1eee6") }, inset: (x: side, top: 3.6mm, bottom: if old { 16mm } else { 3.6mm }), {
  if old { line(length: 100%, stroke: 1.4pt + ink); v(1mm, weak: true); line(length: 100%, stroke: 0.6pt + ink); v(3mm, weak: true) }
  align(if old { center } else { left }, text(size: 12pt, fill: soft, d.foot.join(". ") + "."))
})

// la plus grande table qui laisse à la photo au moins un cinquième de la page ; deux colonnes quand les secteurs sont nombreux
#context {
  let high(c) = if c == none { 0mm } else { measure(width: W, c).height }
  let fixed = high(head) + high(alerts) + high(infos) + high(foot)
  let least = if d.image != none { calc.min(H * 0.2, PW * d.image.h / d.image.w) } else { 0mm }
  // la photo tient-elle en entier ? la table peut alors grandir
  let whole = if d.image != none { PW * d.image.h / d.image.w } else { H * 0.08 }
  let pick = none
  for k in (1.4, 1.3, 1.2, 1.1) {
    if pick == none and H - fixed - high(rows(k, 1)) >= whole + H * 0.02 { pick = (k, 1) }
  }
  if pick == none { for (k, cols) in ((1.0, 1), (0.92, 1), (0.84, 1), (0.76, 1), (0.8, 2), (0.7, 2), (0.6, 2), (0.5, 2), (0.4, 2)) {
    if H - fixed - high(rows(k, cols)) >= least { pick = (k, cols); break }
  } }
  if pick == none { pick = (0.4, 2) }
  let table = rows(..pick)
  let room = calc.max(0mm, H - fixed - high(table))
  let pic = photo(room)
  let spare = room - high(pic)
  head
  pic
  v(if d.image == none { spare / 2 } else { spare * 0.15 })
  alerts
  v(if d.image == none { 0mm } else { spare * 0.25 })
  table
  v(1fr)
  infos
  v(spare * 0.2)
  foot
  if old {
    place(top + left, dx: 9mm, dy: 9mm, rect(width: W - 18mm, height: H - 18mm, stroke: 2.4pt + ink))
    place(top + left, dx: 11.4mm, dy: 11.4mm, rect(width: W - 22.8mm, height: H - 22.8mm, stroke: 0.7pt + ink))
  }
}
