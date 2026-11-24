#!/usr/bin/env python3
"""Migration d'un secteur d'un ancien topo (SVG Inkscape + CSV) vers un secteur YAML de `topo`.

Sous-commandes :
  photo   exporte la photo propre (calque « Fond » seul) en JPEG, sur la zone d'export
  sector  extrait tracés / relais / pastilles / cotations, associe aux voies du CSV,
          écrit sectors/NN-xxx.yaml et un tableau de contrôle (stdout)

Exemple (Dernier cri) :
  python3 svg2topo.py photo  --svg dernier-cri-sous-sol-view.svg --keep Fond \
      --area-rect rect2 --width 3423 --out images/dernier-cri.jpg
  python3 svg2topo.py sector --svg dernier-cri-sous-sol-view.svg \
      --layers ' ?Dernier-cri-(gauche|Droite)' --area-rect rect2 --csv dernier-cri.csv \
      --name 'Dernier cri' --photo-file ../images/dernier-cri.jpg --overrides dc-overrides.json \
      --out sectors/03-dernier-cri.yaml

Fichier d'overrides (JSON, tout est optionnel) :
  skip_paths      [ids de <path> à ignorer (ex. ligne blanche décorative)]
  path_num        {id de path: "numéro"}      force l'association tracé -> voie
  prepend         {"10": {"path": "path12"}}  préfixe le tracé de la voie par le début d'un autre tracé
                                              (départ commun, jusqu'au point le plus proche du pied)
  label_pref      {"23": "small"|"big"|"top"} choix de la pastille quand le numéro en a plusieurs
  name_on_line    ["12"]                      voies dont le nom est écrit le long du tracé
  missing         {"9": {"name": "?", "grade": "5c", "description": "..."}}   voies sans ligne CSV
  max_points      16
Les coordonnées sont normalisées sur la zone d'export (0..1, origine haut-gauche).
"""
import argparse, csv, json, math, os, re, subprocess, sys, tempfile
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import svgextract as sx

INK = sx.INK


# ───────────────────────────── zone d'export ─────────────────────────────

def rect_page(svg, rid):
    """Rectangle (x0, y0, w, h) en coordonnées page d'un <rect id=rid> (transform composés)."""
    root = ET.parse(svg).getroot()
    def walk(e, m):
        for c in e:
            cm = sx.mul(m, sx.parse_transform(c.get('transform')))
            if c.get('id') == rid and c.tag.endswith('rect'):
                x, y, w, h = [float(c.get(k)) for k in ('x', 'y', 'width', 'height')]
                p0 = sx.apply(cm, x, y); p1 = sx.apply(cm, x + w, y + h)
                return (min(p0[0], p1[0]), min(p0[1], p1[1]), abs(p1[0]-p0[0]), abs(p1[1]-p0[1]))
            r = walk(c, cm)
            if r:
                return r
    r = walk(root, sx.ID)
    if not r:
        sys.exit('rect %s introuvable' % rid)
    return r


def get_area(a):
    if a.area_rect:
        return rect_page(a.svg, a.area_rect)
    if a.area:
        return tuple(float(v) for v in a.area.split(','))
    sys.exit('--area-rect ou --area x,y,w,h requis')


# ───────────────────────────── photo propre ─────────────────────────────

def cmd_photo(a):
    x, y, w, h = get_area(a)
    for pfx, uri in re.findall(r'xmlns:(\w+)="([^"]+)"', open(a.svg, encoding='utf-8').read(3000)):
        ET.register_namespace(pfx, uri)
    ET.register_namespace('', 'http://www.w3.org/2000/svg')
    tree = ET.parse(a.svg); root = tree.getroot()
    keep = [k.strip() for k in a.keep.split(',')]
    for g in root:
        if g.tag.endswith('}g'):
            lab = (g.get(INK + 'label') or '').strip()
            st = g.get('style') or ''
            st = re.sub(r'display:\w+;?', '', st)
            g.set('style', st + ';display:' + ('inline' if lab in keep else 'none'))
    tmp = tempfile.mkdtemp(prefix='svg2topo-')
    svg2 = os.path.join(tmp, 'in.svg'); png = os.path.join(tmp, 'out.png')
    tree.write(svg2, encoding='utf-8', xml_declaration=True)
    # --export-area est en px (96 dpi) ; les unités utilisateur du SVG peuvent être des mm
    wattr = root.get('width', ''); vb = [float(v) for v in root.get('viewBox').split()]
    m = re.match(r'([\d.]+)(mm|px|)', wattr)
    k = (float(m.group(1)) * (96/25.4 if m.group(2) == 'mm' else 1)) / vb[2]
    subprocess.run(['inkscape', svg2, '--export-type=png', '--export-filename=' + png,
                    '--export-area=%f:%f:%f:%f' % (x*k, y*k, (x + w)*k, (y + h)*k), '--export-width=%d' % a.width,
                    '--export-background=white', '--export-background-opacity=1'], check=True, capture_output=True)
    subprocess.run(['magick', png, '-background', 'white', '-alpha', 'remove', '-quality', str(a.quality), a.out], check=True)
    print('photo écrite :', a.out, subprocess.run(['identify', '-format', '%wx%h', a.out], capture_output=True, text=True).stdout)


# ───────────────────────────── géométrie ─────────────────────────────

def seg_dist(p, a, b):
    ax, ay = a; bx, by = b; px, py = p
    dx, dy = bx - ax, by - ay
    l2 = dx*dx + dy*dy
    t = 0 if l2 == 0 else max(0, min(1, ((px-ax)*dx + (py-ay)*dy) / l2))
    return math.hypot(px - ax - t*dx, py - ay - t*dy)


def poly_dist(p, pts):
    return min(seg_dist(p, pts[i], pts[i+1]) for i in range(len(pts) - 1))


def rdp(pts, eps):
    if len(pts) < 3:
        return pts
    dmax, idx = 0, 0
    for i in range(1, len(pts) - 1):
        d = seg_dist(pts[i], pts[0], pts[-1])
        if d > dmax:
            dmax, idx = d, i
    if dmax > eps:
        return rdp(pts[:idx+1], eps)[:-1] + rdp(pts[idx:], eps)
    return [pts[0], pts[-1]]


def simplify(pts, aspect, maxpts, gapmax=0.22):
    """pts normalisés ; RDP en repère isotrope (hauteur = 1) puis ajout de points sur les longs tronçons."""
    iso = [(x*aspect, y) for x, y in pts]
    eps = 0.0015
    while True:
        s = rdp(iso, eps)
        if len(s) <= maxpts:
            break
        eps *= 1.2
    idxs = [min(range(len(iso)), key=lambda i: math.hypot(iso[i][0]-q[0], iso[i][1]-q[1])) for q in s]
    idxs[0] = 0; idxs[-1] = len(iso) - 1
    out = []
    for a_, b_ in zip(idxs, idxs[1:]):
        out.append(a_)
        seg = iso[a_:b_+1]
        L = sum(math.hypot(seg[i+1][0]-seg[i][0], seg[i+1][1]-seg[i][1]) for i in range(len(seg)-1))
        n = int(L // gapmax)
        if n and len(seg) > n + 1:
            acc = 0; target = L / (n + 1); k = 1
            for i in range(len(seg) - 1):
                acc += math.hypot(seg[i+1][0]-seg[i][0], seg[i+1][1]-seg[i][1])
                if acc >= target * k and k <= n:
                    out.append(a_ + i + 1); k += 1
    out.append(idxs[-1])
    seen = []; [seen.append(i) for i in out if i not in seen]
    return [pts[i] for i in sorted(seen)]


def norm_grade(g):
    return g.strip().replace(' ', '')


# ───────────────────────────── secteur ─────────────────────────────

def cmd_sector(a):
    ov = json.load(open(a.overrides)) if a.overrides else {}
    x0, y0, W, H = get_area(a)
    aspect = W / H
    S = 1400 / W  # seulement pour l'affichage des distances
    ex = sx.extract(a.svg, a.layers)

    def nx(p):
        return ((p[0] - x0) / W, (p[1] - y0) / H)

    # pastilles : texte numérique -> rect le plus proche
    pastilles = []
    for t in ex['texts']:
        if not re.fullmatch(r'\d+', t['text']):
            continue
        cy = t['y'] - 0.35 * t['size']
        r = min((r for r in ex['rects'] if r['fill'] == '#ffffff'), key=lambda r: math.hypot(r['x']-t['x'], r['y']-cy))
        pastilles.append(dict(num=t['text'], x=r['x'], y=r['y'], w=r['w'], stroke=r['stroke']))
    # cotations
    grades = [t for t in ex['texts'] if re.fullmatch(r'\d[abc][+]?(/[abc+]+)?', t['text'])]
    relays = [e for e in ex['ellipses'] if e['fill'] == '#ffffff' and e['stroke'] == '#000000']

    skip = set(ov.get('skip_paths', []))
    paths = []
    for p in ex['paths']:
        if p['id'] in skip or p['stroke'].lower() == '#ffffff':
            continue
        pts = p['pts']
        if pts[0][1] < pts[-1][1]:  # du pied (bas) vers le haut
            pts = pts[::-1]
        paths.append(dict(p, pts=pts))

    # association tracé -> numéro : plus proche pastille du pied, de même couleur ; glouton
    forced = ov.get('path_num', {})
    big = [q for q in pastilles if q['w'] > 0.9 * max(r['w'] for r in pastilles)]
    cand = []
    for i, p in enumerate(paths):
        if p['id'] in forced:
            continue
        for q in big:
            if q['stroke'].lower() == p['stroke'].lower():
                cand.append((math.hypot(q['x']-p['pts'][0][0], q['y']-p['pts'][0][1]), i, q['num']))
    cand.sort()
    num_of = {}; used = set(forced.values())
    for d, i, n in cand:
        if i in num_of or n in used or paths[i]['id'] in forced:
            continue
        num_of[i] = n; used.add(n)
    for i, p in enumerate(paths):
        if p['id'] in forced:
            num_of[i] = forced[p['id']]
    byn = {n: paths[i] for i, n in num_of.items()}

    # cotation SVG par tracé : texte de même couleur le plus proche
    svg_grade = {}
    for g in grades:
        gp = (g['x'], g['y'] - 0.35 * g['size'])
        ps = [(poly_dist(gp, p['pts']), n) for n, p in byn.items() if p['stroke'].lower() == (g['fill'] or '').lower()]
        if ps:
            d, n = min(ps)
            svg_grade.setdefault(n, []).append((g['text'], gp, d))

    # CSV
    rows = []
    with open(a.csv, encoding='utf-8', newline='') as f:
        for r in csv.DictReader(f, delimiter=';'):
            rows.append({k: (v or '').strip() for k, v in r.items()})
    csvn = {r['id']: r for r in rows}
    miss = ov.get('missing', {})
    allnums = sorted(set(csvn) | set(byn), key=lambda s: int(re.match(r'\d+', s).group()))

    # lignes
    routes = []
    table = []
    for n in allnums:
        r = csvn.get(n)
        p = byn.get(n)
        info = dict(num=n)
        if r:
            info.update(name=r['name'], grade=r['cote'], desc=r['desc'], ouv=r['ouv'])
        elif n in miss:
            m = miss[n]
            info.update(name=m.get('name', '?'), grade=m.get('grade', '?'), desc=m.get('description', ''), ouv=m.get('openers', ''))
        else:
            info.update(name='?', grade='?', desc='', ouv='')
        if p:
            pts = list(p['pts'])
            if n in ov.get('prepend', {}):
                base = next(q for q in paths if q['id'] == ov['prepend'][n]['path'])['pts']
                j = min(range(len(base)), key=lambda k: math.hypot(base[k][0]-pts[0][0], base[k][1]-pts[0][1]))
                pts = base[:j+1] + pts
            # relais : le plus proche du sommet
            end = pts[-1]
            rl = min(relays, key=lambda e: math.hypot(e['x']-end[0], e['y']-end[1]))
            dist = math.hypot(rl['x']-end[0], rl['y']-end[1]) * S
            info['relay_dist'] = round(dist)
            npts = [nx(q) for q in pts]
            if dist < 45:
                npts[-1] = nx((rl['x'], rl['y']))
            info['points'] = simplify(npts, aspect, ov.get('max_points', 16))
            # pastille
            qs = [q for q in pastilles if q['num'] == n]
            pref = ov.get('label_pref', {}).get(n)
            if len(qs) > 1 and pref:
                qs = sorted(qs, key=lambda q: q['w'])
                q = qs[0] if pref == 'small' else qs[-1]
            elif qs:
                q = min(qs, key=lambda q: math.hypot(q['x']-pts[0][0], q['y']-pts[0][1]))
            else:
                q = None
            info['label'] = nx((q['x'], q['y'])) if q else None
            # cotation
            sg = svg_grade.get(n, [])
            info['svg_grade'] = '/'.join(g[0] for g in sg) if sg else ''
            if sg:
                info['grade_pos'] = nx(sg[0][1])
        routes.append(info)
        table.append((n, p['id'] if p else '-', info.get('svg_grade', '-'), info['grade'] if (r or n in miss) else '(absent CSV)',
                      info.get('relay_dist', '-'), len(info.get('points', []))))

    print('%-4s %-12s %-8s %-10s %-6s %s' % ('num', 'tracé', 'cote SVG', 'cote CSV', 'relais', 'pts'))
    for t in table:
        flag = ''
        if t[2] not in ('-', '') and norm_grade(t[2]) != norm_grade(str(t[3])):
            flag = '  <== DÉSACCORD'
        if t[2] in ('-', '') and t[1] != '-':
            flag = '  <== pas de cotation SVG'
        print('%-4s %-12s %-8s %-10s %-6s %s%s' % (*t, flag))
    unassigned = [p['id'] for i, p in enumerate(paths) if i not in num_of]
    if unassigned:
        print('tracés non associés :', unassigned)

    # ─── YAML ───
    def q(s):
        return '"' + s.replace('\\', '\\\\').replace('"', '\\"') + '"'
    def pt(p):
        return '[%.4f, %.4f]' % (max(0, min(1, p[0])), max(0, min(1, p[1])))
    L = []
    L.append('name: ' + a.name)
    if a.description:
        L.append('description: |'); L += ['  ' + l for l in a.description.splitlines()]
    if a.orientation:
        L.append('orientation: ' + a.orientation)
    L.append('photos:')
    L.append('  - id: main')
    L.append('    file: ' + a.photo_file)
    if a.credit:
        L.append('    credit: ' + a.credit)
    L.append('    no_title: true # le titre est déjà peint dans la photo' if a.no_title else '')
    if not a.no_title:
        L.pop()
    L.append('routes:')
    for r in routes:
        L.append('  - num: "%s"' % r['num'])
        L.append('    name: ' + q(r['name']))
        L.append('    grade: ' + (r['grade'] if re.fullmatch(r'[0-9][abc][+]?(/[abc+]+)?', r['grade']) else q(r['grade'])))
        if r['desc']:
            L.append('    description: ' + q(r['desc']))
        ouv = [o.strip() for o in re.split(r'\s+et\s+', r['ouv']) if o.strip() and o.strip().lower() != 'inconnu']
        if ouv:
            L.append('    openers: [' + ', '.join(ouv) + ']')
        if 'points' in r:
            L.append('    line:')
            L.append('      photo: main')
            L.append('      points:')
            L += ['        - ' + pt(p) for p in r['points']]
            if r.get('label'):
                L.append('      label: ' + pt(r['label']))
            if r.get('grade_pos') and not a.no_grade_pos:
                L.append('      grade_pos: ' + pt(r['grade_pos']))
            if r['num'] in ov.get('name_on_line', []):
                L.append('      name: true')
    open(a.out, 'w', encoding='utf-8').write('\n'.join(L) + '\n')
    print('écrit :', a.out)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest='cmd', required=True)
    for name in ('photo', 'sector'):
        s = sub.add_parser(name)
        s.add_argument('--svg', required=True)
        s.add_argument('--area-rect'); s.add_argument('--area', help='x,y,w,h en unités page')
        s.add_argument('--out', required=True)
    p = sub.choices['photo']
    p.add_argument('--keep', default='Fond', help='labels de calques visibles (séparés par des virgules)')
    p.add_argument('--width', type=int, default=3400); p.add_argument('--quality', type=int, default=90)
    s = sub.choices['sector']
    s.add_argument('--layers', required=True, help='regex (fullmatch) sur les labels de calques à lire')
    s.add_argument('--csv', required=True); s.add_argument('--name', required=True)
    s.add_argument('--photo-file', required=True); s.add_argument('--credit', default='')
    s.add_argument('--description', default=''); s.add_argument('--orientation', default='')
    s.add_argument('--overrides'); s.add_argument('--no-title', action='store_true', help='ne pas écrire le titre (déjà peint dans la photo)')
    s.add_argument('--no-grade-pos', action='store_true')
    a = ap.parse_args()
    {'photo': cmd_photo, 'sector': cmd_sector}[a.cmd](a)


if __name__ == '__main__':
    main()
