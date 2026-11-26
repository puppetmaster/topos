#!/usr/bin/env python3
"""Migration d'un secteur d'un ancien topo (SVG Inkscape + CSV) vers un secteur YAML de `topo`.

Sous-commandes :
  photo   exporte la photo propre (calque « Fond » seul) en JPEG, sur la zone d'export
  sector  extrait tracés / relais / pastilles / cotations, associe aux voies du CSV,
          écrit sectors/NN-xxx.yaml et un tableau de contrôle (stdout)

Options de `sector` : --nodes (tracés en nœuds à poignées fidèles aux Béziers du SVG, simplifiés par
tools/shiroa/simplify ; --tol px, --photo-width px), --report rapport.json, --approach, --description-file.
Options de `photo` : --image-id (n'affiche que cette image : photo sans tracé), --also-ids, --area-rect @Calque.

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
  Options ajoutées pour Arcenant (toutes facultatives, sans effet si absentes) :
  pastille_fills  ["#ffffff", "#000000"]      fonds de pastille acceptés (défaut : blanc seulement)
  project         ["18"]                      voies en projet (status: project, tracé en pointillés)
  grade           {"15": "?"}                 remplace la cotation du CSV (cotation illisible pour topo)
  grade_match     {"6": "4a"}                texte de cotation SVG à utiliser pour grade_pos quand plusieurs
  grade_xy        {"7": [321, 349]}              position de la cotation en unités page du SVG
  no_grade_pos    ["3"]                       pas de position de cotation pour ces voies
  route_desc_replace {"11": ["avant", "après"]}  remplace un fragment de la description CSV
  route_desc_prepend {"11": "**…**"}          texte ajouté en tête de la description de la voie
  name_auto       true                        nom en le long du tracé si un texte du SVG porte le nom de la voie
  name_side/name_at {"12": "left"} / {"12": 0.6}  côté et position imposés du nom
  show_hidden_layers true                     lit aussi les calques masqués (display:none) qui correspondent à --layers
  join            {"19": ["path19"]}               tracé prolongé par un autre chemin, relié au relais le plus proche (relais intermédiaire)
  label_xy        {"16bis": [300.0, 124.4]}      position de la pastille d'une voie sans pastille propre (unités page du SVG)
  chain           {"2": ["path1-9", "path17", "path36"]}   grande voie dessinée longueur par longueur : tracés du pied au sommet, reliés par le relais le plus proche ; chaque tracé peut servir à plusieurs voies
  csv_num         {"16#2": "16bis"}           renomme la 2e ligne du CSV qui porte le numéro 16
  foot_dist_max   60                          une pastille doit être à moins de cette distance (unités affichage) du pied du tracé : les tracés de suite des grandes voies ne lui sont plus associés
  pastille_alias  {"b": "11b"}                texte de pastille à lire comme ce numéro
  relay_dist_max  45                          distance maximale tracé -> relais (unités affichage, défaut 45)
Les coordonnées sont normalisées sur la zone d'export (0..1, origine haut-gauche).
"""
import argparse, csv, json, math, os, re, subprocess, sys, tempfile
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import svgextract as sx

INK = sx.INK


# ───────────────────────────── zone d'export ─────────────────────────────

def rect_page(svg, rid):
    """Rectangle (x0, y0, w, h) en coordonnées page d'un <rect id=rid> (transform composés).
    rid = "@Calque" : premier <rect> contenu dans le calque de ce nom."""
    root = ET.parse(svg).getroot()
    inlayer = rid[1:] if rid.startswith('@') else None
    def walk(e, m, lay=None):
        for c in e:
            cm = sx.mul(m, sx.parse_transform(c.get('transform')))
            cl = lay
            if c.get(INK + 'groupmode') == 'layer':
                cl = (c.get(INK + 'label') or '').strip()
            if c.tag.endswith('rect') and ((inlayer is None and c.get('id') == rid) or (inlayer is not None and cl == inlayer)):
                x, y, w, h = [float(c.get(k)) for k in ('x', 'y', 'width', 'height')]
                p0 = sx.apply(cm, x, y); p1 = sx.apply(cm, x + w, y + h)
                return (min(p0[0], p1[0]), min(p0[1], p1[1]), abs(p1[0]-p0[0]), abs(p1[1]-p0[1]))
            r = walk(c, cm, cl)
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

def neutralize_images(root):
    """Inkscape suit les <image href="/chemin/local"> d'un SVG à l'export : un SVG reçu pourrait ainsi lire
    des fichiers locaux. Seules les images intégrées (data:) sont conservées ; les autres sont retirées
    (avec un avertissement sur stderr). Vaut aussi pour <use>/<feImage> à href externe."""
    n = 0
    for parent in root.iter():
        for c in list(parent):
            tag = c.tag.split('}')[-1]
            if tag not in ('image', 'feImage', 'use'):
                continue
            href = (c.get('{http://www.w3.org/1999/xlink}href') or c.get('href') or '').strip()
            if href and not href.lower().startswith(('data:', '#')):
                parent.remove(c); n += 1
    if n:
        print('attention : %d image(s) à lien externe retirée(s) du SVG (seules les images data: sont acceptées)' % n, file=sys.stderr)


def cmd_photo(a):
    x, y, w, h = get_area(a)
    for pfx, uri in re.findall(r'xmlns:(\w+)="([^"]+)"', open(a.svg, encoding='utf-8').read(3000)):
        ET.register_namespace(pfx, uri)
    ET.register_namespace('', 'http://www.w3.org/2000/svg')
    tree = ET.parse(a.svg); root = tree.getroot()
    neutralize_images(root)
    keep = [k.strip() for k in a.keep.split(',')]
    if a.image_id:
        keep_ids = {a.image_id} | {k.strip() for k in (a.also_ids or '').split(',') if k.strip()}
        def show_only(e):
            """vrai si e est, ou contient, un élément à garder ; masque le reste."""
            found = False
            for c in list(e):
                tag = c.tag.split('}')[-1]
                if tag in ('defs', 'namedview', 'metadata', 'title', 'desc') or 'sodipodi' in c.tag:
                    continue
                if c.get('id') in keep_ids:
                    hit = True
                    for d in c.iter():
                        if d is not c and d.get('style'):
                            d.set('style', re.sub(r'display:\w+;?', '', d.get('style')))
                else:
                    hit = show_only(c)
                st = re.sub(r'display:\w+;?', '', c.get('style') or '')
                c.set('style', st + ';display:' + ('inline' if hit else 'none'))
                found = found or hit
            return found
        show_only(root)
    else:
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


def canon_grade(g):
    """Forme comparable d'une cotation : sans « ? », « 6c/+ » -> « 6c/6c+ », « 6a+/b » -> « 6a+/6b »."""
    g = g.strip().replace(' ', '').rstrip('?')
    m = re.fullmatch(r'(\d)([abc])(\+?)/(\+|[abc]\+?)', g)
    if m:
        d, l, p, alt = m.groups()
        alt = (d + l + '+') if alt == '+' else (d + alt)
        return d + l + p + '/' + alt
    return g


def topo_grade(g):
    """Cotation du CSV écrite pour topo (lisible par le système français) ; '' si inchangée."""
    c = g.strip()
    if c in ('', '?', '??'):
        return '?'
    if re.fullmatch(r'\d\?', c):
        return c[0]               # « 8? » : degré connu, lettre inconnue
    return canon_grade(c)


def split_cote(c):
    """Découpe la cote du CSV en cotations de longueurs : séparateur « , » hors parenthèses
    (« 6c(A0/6a),6b- » -> « 6c(A0/6a) », « 6b- »)."""
    out, cur, depth = [], '', 0
    for ch in c:
        if ch == '(':
            depth += 1
        elif ch == ')':
            depth = max(0, depth - 1)
        if ch == ',' and depth == 0:
            out.append(cur.strip()); cur = ''
        else:
            cur += ch
    out.append(cur.strip())
    return [x for x in out if x] or ['']


def parse_cote1(c):
    """Une cotation du CSV -> (cotation lisible par topo, note). « 6c(A0/6a) » -> (« 6c », « avec A0 : 6a »),
    « 6b- » -> « 6a+/b » (« 6a- » -> « 5c+/6a »), le reste comme topo_grade."""
    note = ''
    m = re.fullmatch(r'(.*?)\s*\(([^)]*)\)\s*(.*)', c.strip())
    if m:
        c = (m.group(1) + m.group(3)).strip(); note = m.group(2).strip()
        m2 = re.fullmatch(r'A0\s*/\s*(.+)', note)
        if m2:
            note = 'avec A0 : ' + m2.group(1).strip()
    g = topo_grade(c)
    m = re.fullmatch(r'(\d)([abc])-', g)
    if m:
        d, l = int(m.group(1)), m.group(2)
        g = '%dc+/%s%s' % (d - 1, d, 'a') if l == 'a' else '%s%s+/%s' % (d, chr(ord(l) - 1), l)
    return g, note


def grade_rank(g):
    """Rang comparable d'une cotation lisible (6a < 6a+ < 6b), -1 si illisible ; la première des alternatives."""
    m = re.match(r'(\d)([abc])?(\+)?', g.strip())
    if not m:
        return -1
    return int(m.group(1)) * 100 + ((ord(m.group(2)) - 97) * 20 if m.group(2) else 0) + (10 if m.group(3) else 0)


def match_pitch_grade(pts, stroke, want, grades, S, dmax=90, alt=None):
    """Cotation écrite dans le SVG pour une longueur (polyligne `pts`, couleur de trait `stroke`) : le texte de même
    valeur que `want` (cotation du CSV) le plus proche, de préférence de la couleur du trait ; « 6c+/7a » peut être
    écrit en deux textes ; à défaut, le texte de cotation le plus proche. Renvoie (texte, position, accord) ou None."""
    cands = []
    for g in grades:
        gp = (g['x'], g['y'] - 0.35 * g['size'])
        d = poly_dist(gp, pts) * S
        if d < dmax:
            cands.append((d, g, gp))
    if not cands:
        return None
    sl = stroke.lower()
    compat = lambda g: sl.startswith('url') or (g['fill'] or '').lower() == sl
    cw = canon_grade(want) if want else None
    alts = {cw, canon_grade(alt)} if alt else {cw}   # « 6b- » est aussi bien lu comme « 6b » dans le SVG
    if cw:
        for pool in ([c for c in cands if compat(c[1])], [c for c in cands if c[0] < 60]):
            ok = [c for c in pool if canon_grade(c[1]['text']) in alts]
            if ok:
                d, g, gp = min(ok, key=lambda c: c[0])
                return (g['text'], gp, True)
        if '/' in cw:
            p1, p2 = cw.split('/', 1)
            f1 = [c for c in cands if canon_grade(c[1]['text']) == p1]
            f2 = [c for c in cands if canon_grade(c[1]['text']) == p2]
            if f1 and f2:
                c1 = min(f1, key=lambda c: c[0]); c2 = min(f2, key=lambda c: c[0])
                return (c1[1]['text'] + '/' + c2[1]['text'], c1[2], True)
    pool = [c for c in cands if compat(c[1])] or cands
    d, g, gp = min(pool, key=lambda c: c[0])
    return (g['text'], gp, False)


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


def bez_pt(p0, p1, p2, p3, t):
    u = 1 - t
    return (u**3*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t**3*p3[0],
            u**3*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t**3*p3[1])


def seg_ctrl(a, b):
    """Points de contrôle de la Bézier entre deux nœuds [x, y, in, out, ...]."""
    return (a[0], a[1]), (a[0] + a[3][0], a[1] + a[3][1]), (b[0] + b[2][0], b[1] + b[2][1]), (b[0], b[1])


def nearest_on_nodes(nodes, c):
    """(distance, indice de segment, t) du point le plus proche de c sur la courbe de Bézier des nœuds."""
    best = (1e18, 0, 0.0)
    for i in range(len(nodes) - 1):
        P = seg_ctrl(nodes[i], nodes[i + 1])
        for k in range(25):
            q = bez_pt(*P, k / 24)
            d = math.hypot(q[0] - c[0], q[1] - c[1])
            if d < best[0]:
                best = (d, i, k / 24)
    d, i, t = best
    P = seg_ctrl(nodes[i], nodes[i + 1])
    lo, hi = max(0.0, t - 1 / 24), min(1.0, t + 1 / 24)
    for k in range(101):
        tt = lo + (hi - lo) * k / 100
        q = bez_pt(*P, tt)
        dd = math.hypot(q[0] - c[0], q[1] - c[1])
        if dd < d:
            d, t = dd, tt
    return d, i, t


def interior_relays(nodes, relays, S, on_dist=6.0, end_margin=25.0):
    """Relais posés sur la courbe (à moins de on_dist, unités d'affichage), hors des extrémités
    (à plus de end_margin du pied et du sommet) : liste de relais."""
    a, b = nodes[0], nodes[-1]
    out = []
    for rl in relays:
        c = (rl['x'], rl['y'])
        if math.hypot(c[0] - a[0], c[1] - a[1]) * S < end_margin or math.hypot(c[0] - b[0], c[1] - b[1]) * S < end_margin:
            continue
        if nearest_on_nodes(nodes, c)[0] * S <= on_dist:
            out.append(rl)
    return out


def split_node(nodes, i, t):
    """Insère un nœud à l'abscisse t du segment i (de Casteljau) sans changer la courbe ; renvoie son indice."""
    a, b = nodes[i], nodes[i + 1]
    P0, P1, P2, P3 = seg_ctrl(a, b)
    A, B, C = lerp(P0, P1, t), lerp(P1, P2, t), lerp(P2, P3, t)
    D, E = lerp(A, B, t), lerp(B, C, t)
    Q = lerp(D, E, t)
    a[3] = (A[0] - P0[0], A[1] - P0[1])
    b[2] = (C[0] - P3[0], C[1] - P3[1])
    nodes.insert(i + 1, [Q[0], Q[1], (D[0] - Q[0], D[1] - Q[1]), (E[0] - Q[0], E[1] - Q[1])])
    return i + 1


def chain_nodes(segs, relays, S, interior):
    """Met bout à bout des tracés (nœuds du pied au sommet), chacun relié au suivant par le relais le plus proche
    de sa fin (le nœud de raccord est recentré sur ce relais). Avec `interior`, les relais posés sur un tracé
    reçoivent aussi un nœud. Renvoie (nœuds, indices des nœuds-relais, longueurs) ; une longueur est un
    (polyligne en coordonnées page, couleur de trait) du pied d'un relais au suivant."""
    cur = None
    pieces = []
    for sg in segs:
        nd = [list(x) for x in sg['nodes']]
        pt = list(sg['pts'])
        parts = [pt]
        if interior:
            cuts = []
            for rl in interior_relays(nd, relays, S):
                c = (rl['x'], rl['y'])
                _, i, t = nearest_on_nodes(nd, c)
                if t <= 0.0 or t >= 1.0:
                    continue
                j = split_node(nd, i, t)
                nd[j].append(True)
                cuts.append(min(range(len(pt)), key=lambda k: math.hypot(pt[k][0] - c[0], pt[k][1] - c[1])))
            if cuts:
                cuts = sorted(set(cuts))
                parts = [pt[a:b + 1] for a, b in zip([0] + cuts, cuts + [len(pt) - 1])]
        pieces += [(pp, sg['stroke']) for pp in parts]
        if cur is None:
            cur = nd
            continue
        rj = min(relays, key=lambda e: math.hypot(e['x'] - cur[-1][0], e['y'] - cur[-1][1]))
        cur[-1][0], cur[-1][1] = rj['x'], rj['y']
        cur[-1][3] = nd[0][3]
        if len(cur[-1]) < 5:
            cur[-1].append(True)
        cur += nd[1:]
    idx = [i for i, n in enumerate(cur) if len(n) > 4]
    return [tuple(n[:4]) for n in cur], idx, pieces


# ───────────────────────────── secteur ─────────────────────────────

def norm_num(n):
    """« 12 bis » -> « 12bis » ; « 11 b » -> « 11b »."""
    return re.sub(r'\s+', '', n.strip()).lower()


def num_key(n):
    m = re.match(r'(\d+)(.*)', n)
    return (int(m.group(1)), m.group(2)) if m else (10**6, n)


NUM_RE = re.compile(r'\d+\s?(?:bis|ter|[a-z])?')


def plain(s):
    import unicodedata
    s = unicodedata.normalize('NFD', s.lower())
    return re.sub(r'[^a-z0-9]+', '', ''.join(c for c in s if unicodedata.category(c) != 'Mn'))


def poly_len(pts):
    return sum(math.hypot(pts[i+1][0]-pts[i][0], pts[i+1][1]-pts[i][1]) for i in range(len(pts)-1))


def along(pts, p):
    """Fraction de la longueur du tracé du point le plus proche de p, et côté (+1 gauche, -1 droite du sens de marche, y vers le bas)."""
    tot = poly_len(pts) or 1
    best = (1e18, 0, 0); acc = 0
    for i in range(len(pts) - 1):
        a, b = pts[i], pts[i+1]
        dx, dy = b[0]-a[0], b[1]-a[1]
        l2 = dx*dx + dy*dy
        t = 0 if l2 == 0 else max(0, min(1, ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / l2))
        qx, qy = a[0] + t*dx, a[1] + t*dy
        d = math.hypot(p[0]-qx, p[1]-qy)
        if d < best[0]:
            cross = dx*(p[1]-qy) - dy*(p[0]-qx)
            best = (d, acc + t*math.sqrt(l2), cross)
        acc += math.sqrt(l2)
    return best[1] / tot, best[2], best[0]


def run_simplify(routes, w, h, tol):
    cmd = os.environ.get('TOPO_SIMPLIFY')
    root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    argv = cmd.split() if cmd else ['go', 'run', './tools/shiroa/simplify']
    r = subprocess.run(argv, input=json.dumps(dict(w=w, h=h, tol=tol, routes=routes)), capture_output=True, text=True,
                       cwd=None if cmd else root)
    if r.returncode:
        sys.exit('simplify : ' + r.stderr)
    return {o['id']: o for o in json.loads(r.stdout)}


def cmd_sector(a):
    ov = json.load(open(a.overrides)) if a.overrides else {}
    x0, y0, W, H = get_area(a)
    aspect = W / H
    S = 1400 / W  # seulement pour l'affichage des distances
    ex = sx.extract(a.svg, a.layers, show_hidden=bool(ov.get('show_hidden_layers')))
    relay_max = ov.get('relay_dist_max', 45)
    foot_max = ov.get('foot_dist_max')
    pfills = [f.lower() for f in ov.get('pastille_fills', ['#ffffff'])]

    def nx(p):
        return ((p[0] - x0) / W, (p[1] - y0) / H)

    # CSV
    rows = []
    with open(a.csv, encoding='utf-8-sig', newline='') as f:
        seen_id = {}
        for r in csv.DictReader(f, delimiter=';'):
            r = {k: (v or '').strip() for k, v in r.items()}
            k_ = norm_num(r['id']); seen_id[k_] = seen_id.get(k_, 0) + 1
            if seen_id[k_] > 1:   # même numéro sur deux lignes (variantes) : csv_num {"16#2": "16bis"}
                new_ = ov.get('csv_num', {}).get('%s#%d' % (k_, seen_id[k_]))
                if new_:
                    r['id'] = new_
                else:
                    print('attention : numéro %s en double dans le CSV (la dernière ligne l\'emporte ; csv_num {"%s#%d": "…"} le renomme)'
                          % (k_, k_, seen_id[k_]), file=sys.stderr)
            rows.append(r)
    csvn = {norm_num(r['id']): r for r in rows}

    extra = {n for n in set(csvn) | {norm_num(v) for v in ov.get('path_num', {}).values()} if not n.isdigit()}
    # pastilles : texte numérique -> rect le plus proche
    pastilles = []
    rects_ok = [r for r in ex['rects'] if (r['fill'] or '').lower() in pfills]
    alias = ov.get('pastille_alias', {})
    for t in ex['texts']:
        if t['text'] in alias:
            t = dict(t, text=alias[t['text']])
        if not (re.fullmatch(r'\d+', t['text']) or norm_num(t['text']) in extra):
            continue
        cy = t['y'] - 0.35 * t['size']
        r = min(rects_ok, key=lambda r: math.hypot(r['x']-t['x'], r['y']-cy))
        if a.nodes and math.hypot(r['x']-t['x'], r['y']-cy) > 1.2 * r['w']:
            # pastille sans rectangle propre (ex. « 12bis » dessinée en chemin) : position du texte, couleur du rectangle le plus proche
            pastilles.append(dict(num=norm_num(t['text']), x=t['x'], y=cy, w=r['w'], stroke=r['stroke'], own=True))
            continue
        pastilles.append(dict(num=norm_num(t['text']), x=r['x'], y=r['y'], w=r['w'], stroke=r['stroke']))
    # cotations
    grades = [t for t in ex['texts'] if re.fullmatch(r'\d[abc][+]?(/[abc+]+)?', t['text'])]
    if a.nodes:  # textes hors de la zone d'export (légendes, palettes) ignorés
        grades = [t for t in grades if x0 <= t['x'] <= x0 + W and y0 <= t['y'] <= y0 + H]
    relays = [e for e in ex['ellipses'] if e['fill'] == '#ffffff' and e['stroke'] == '#000000']

    skip = set(ov.get('skip_paths', []))
    forced = ov.get('path_num', {})
    paths = []
    for p in ex['paths']:
        if p['id'] in skip or (p['stroke'].lower() == '#ffffff' and p['id'] not in forced):
            continue
        pts = p['pts']; nodes = p.get('nodes')
        p = dict(p, stroke=ov.get('color_alias', {}).get(p['stroke'].lower(), p['stroke']))
        if pts[0][1] < pts[-1][1]:  # du pied (bas) vers le haut
            pts = pts[::-1]
            if nodes:
                nodes = [(x, y, o, i) for x, y, i, o in nodes[::-1]]
        paths.append(dict(p, pts=pts, nodes=nodes))

    # association tracé -> numéro : plus proche pastille du pied, de même couleur ; glouton
    forced = {k: norm_num(v) for k, v in forced.items()}
    big = [q for q in pastilles if q['w'] > 0.9 * max(r['w'] for r in pastilles)]
    cand = []
    for i, p in enumerate(paths):
        if p['id'] in forced:
            continue
        for q in big:
            if q['stroke'].lower() == p['stroke'].lower():
                dq = math.hypot(q['x']-p['pts'][0][0], q['y']-p['pts'][0][1])
                if foot_max and dq * S > foot_max:   # tracé de suite (grande voie) : pas de pastille à son pied
                    continue
                cand.append((dq, i, q['num']))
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

    miss = ov.get('missing', {})
    chains = ov.get('chain', {})
    allnums = sorted(set(csvn) | set(byn) | set(chains), key=num_key)
    by_id = {q['id']: q for q in paths}
    first_ids = {q['id'] for q in byn.values()} | {c[0] for c in chains.values()}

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
        info['csv_grade'] = info['grade']
        # une cotation par longueur (« 4a,6a,6a ») : grande voie ; la cotation de la voie se déduit des longueurs
        cotes = split_cote(info['grade'])
        info['npit'] = len(cotes)
        info['pitches'] = None
        if len(cotes) >= 2:
            info['pitches'] = []
            for c_ in cotes:
                g_, note_ = parse_cote1(c_) if a.nodes else (norm_grade(c_), '')
                info['pitches'].append(dict(grade=g_, note=note_[:1].upper() + note_[1:], csv=c_))
            info['grade'] = ''
        elif a.nodes:
            g_, note_ = parse_cote1(info['grade'])
            info['grade'] = g_
            if note_:
                info['desc'] = note_[:1].upper() + note_[1:] + '.' + (' ' + info['desc'] if info['desc'] else '')
        if n in ov.get('grade', {}):
            info['grade'] = ov['grade'][n]
        for old_, new_ in [ov['route_desc_replace'][n]] if n in ov.get('route_desc_replace', {}) else []:
            info['desc'] = info['desc'].replace(old_, new_)
        if n in ov.get('route_desc_prepend', {}):
            info['desc'] = ov['route_desc_prepend'][n] + (' ' + info['desc'] if info['desc'] else '')
        chain = chains.get(n)
        if chain:
            p = by_id[chain[0]]
        info['path_id'] = p['id'] if p else None
        info['notes'] = []
        if p:
            pts = list(p['pts'])
            nodes = list(p['nodes']) if p.get('nodes') else None
            if n in ov.get('prepend', {}):
                base = next(q for q in paths if q['id'] == ov['prepend'][n]['path'])['pts']
                j = min(range(len(base)), key=lambda k: math.hypot(base[k][0]-pts[0][0], base[k][1]-pts[0][1]))
                pts = base[:j+1] + pts
                nodes = None
            # relais : le plus proche du sommet
            end = pts[-1]
            rl = min(relays, key=lambda e: math.hypot(e['x']-end[0], e['y']-end[1])) if relays else None
            dist = math.hypot(rl['x']-end[0], rl['y']-end[1]) * S if rl else 1e9
            info['relay_dist'] = round(dist) if rl else '-'
            snap = rl is not None and dist < relay_max
            # tracé en plusieurs morceaux (une grande voie dessinée longueur par longueur) : `chain` (liste de tracés,
            # du pied au sommet) ou `join` (suites du tracé associé) ; à défaut, avec plusieurs cotations au CSV, la
            # suite unique qui part du relais où finit le tracé. Les morceaux sont reliés par le relais le plus proche.
            extra = list(chain[1:]) if chain else list(ov.get('join', {}).get(n, []))
            npit = info['npit']
            if a.nodes and nodes and not extra and npit > 1:
                last = p
                while len(extra) + 1 < npit:
                    e_ = last['pts'][-1]
                    rl_ = min(relays, key=lambda e: math.hypot(e['x']-e_[0], e['y']-e_[1])) if relays else None
                    if rl_ is None or math.hypot(rl_['x']-e_[0], rl_['y']-e_[1]) * S >= relay_max:
                        break
                    cands = [q for q in paths if q['id'] not in first_ids and q['id'] != p['id'] and q['id'] not in extra
                             and q.get('nodes') and math.hypot(q['pts'][0][0]-rl_['x'], q['pts'][0][1]-rl_['y']) * S < relay_max]
                    if len(cands) != 1:
                        if cands:
                            info['notes'].append('suite ambiguë après la longueur %d : %s (à fixer par chain)' % (len(extra) + 1, ', '.join(q['id'] for q in cands)))
                        break
                    extra.append(cands[0]['id']); last = cands[0]
            if extra:
                info['path_id'] = '+'.join([p['id']] + extra)
            if a.nodes and nodes and (extra or npit > 1):
                segs = [dict(p, nodes=nodes, pts=pts)] + [by_id[j] for j in extra]
                nodes, idx, pieces = chain_nodes(segs, relays, S, interior=npit > 1)
                info['join_idx'] = idx
                info['pieces'] = pieces
                pts = [q_ for sg_ in segs for q_ in sg_['pts']]
                end = pts[-1]
                rl = min(relays, key=lambda e: math.hypot(e['x']-end[0], e['y']-end[1])) if relays else None
                dist = math.hypot(rl['x']-end[0], rl['y']-end[1]) * S if rl else 1e9
                info['relay_dist'] = round(dist) if rl else '-'
                snap = rl is not None and dist < relay_max
            elif a.nodes and nodes:
                # une seule cotation : les relais posés sur le tracé sont seulement comptés (contrôle)
                info['interior_seen'] = len(interior_relays(nodes, relays, S))
            if a.nodes and nodes:
                info['anchors'] = [nx((x, y)) for x, y, _, _ in nodes]
                if snap:
                    info['anchors'][-1] = nx((rl['x'], rl['y']))
                info['handles'] = [((hi[0] / W, hi[1] / H), (ho[0] / W, ho[1] / H)) for _, _, hi, ho in nodes]
                info['raw'] = [nx(q) for q in pts]
            else:
                npts = [nx(q) for q in pts]
                if snap:
                    npts[-1] = nx((rl['x'], rl['y']))
                if a.nodes:
                    info['anchors'] = simplify(npts, aspect, 400, gapmax=1e9) if len(npts) > 400 else npts
                    info['handles'] = None
                    info['raw'] = npts
                else:
                    info['points'] = simplify(npts, aspect, ov.get('max_points', 16))
            info['_pts'] = pts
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
            if n in ov.get('label_xy', {}):   # voie sans pastille propre (variante) : position imposée, unités page
                info['label'] = nx(ov['label_xy'][n])
            # cotation
            sg = svg_grade.get(n, [])
            info['svg_grade'] = '/'.join(g[0] for g in sg) if sg else ''
            if info['pitches'] and info.get('pieces'):
                # une cotation par longueur : texte du SVG proche de chaque morceau, de même valeur que le CSV
                sg = []; svgp = []
                for k_, (pp_, stroke_) in enumerate(info['pieces']):
                    want_ = info['pitches'][k_]['grade'] if k_ < len(info['pitches']) else None
                    svgp.append(match_pitch_grade(pp_, stroke_, want_, grades, S,
                                                  alt=re.sub(r'\(.*\)|-$', '', info['pitches'][k_]['csv']).strip() if want_ else None))
                info['svg_pitches'] = svgp
                info['svg_grade'] = ','.join(t_[0] if t_ else '?' for t_ in svgp)
                best_ = [(grade_rank(info['pitches'][k_]['grade']), k_) for k_ in range(min(len(svgp), len(info['pitches']))) if svgp[k_]]
                if best_:
                    sg = [('', svgp[max(best_)[1]][1], 0)]
            elif a.nodes and r:
                # texte de cotation proche du tracé et de même valeur que le CSV (couleur indifférente)
                want = canon_grade(r['cote']) if not re.search(r'[()]|-$', r['cote']) else canon_grade(parse_cote1(r['cote'])[0])
                cs = [(poly_dist((g['x'], g['y'] - 0.35 * g['size']), pts), g) for g in ex['texts']
                      if re.fullmatch(r"\d[abc]?[+]?(/[abc+0-9]+)?\s?\??", g['text'].strip()) and canon_grade(g['text']) == want
                      and x0 <= g['x'] <= x0 + W and y0 <= g['y'] <= y0 + H]
                cs = [c for c in cs if c[0] * S < 90]
                if not cs and '/' in want:   # « 7c+/8a » écrit en deux textes
                    m_ = match_pitch_grade(pts, p['stroke'], want, grades, S)
                    if m_ and m_[2]:
                        sg = [(m_[0], m_[1], 0)]
                        info['svg_grade'] = m_[0]
                if cs:
                    d_, g_ = min(cs, key=lambda c: c[0])
                    sg = [(g_['text'], (g_['x'], g_['y'] - 0.35 * g_['size']), d_)]
                    info['svg_grade'] = g_['text']
            if sg:
                pick = [g for g in sg if g[0] == ov.get('grade_match', {}).get(n)]
                info['grade_pos'] = nx((pick or sg)[0][1])
            if n in ov.get('grade_xy', {}):
                info['grade_pos'] = nx(ov['grade_xy'][n])
            # nom écrit le long du tracé : texte sur chemin (textPath) du tracé, ou texte portant le nom
            if ov.get('name_auto') and r:
                pn = plain(r['name'])
                done = False
                for t in ex['texts']:
                    if t.get('tp') and t['tp'] == p['id'] and plain(t['text']):
                        # position approchée du centre du texte : espaces de tête + demi-longueur estimée
                        fs = t['size']
                        raw = t['raw']
                        lead = len(raw) - len(raw.lstrip())
                        body = raw.strip()
                        wid = 0.26 * fs * lead + 0.26 * fs * body.count(' ') + 0.52 * fs * len(body.replace(' ', ''))
                        L_ = poly_len(pts)
                        info['name_auto'] = (round(min(0.9, max(0.1, (0.26 * fs * lead + (wid - 0.26 * fs * lead) / 2) / L_)), 2), 'left', 0, t['text'])
                        done = True
                        break
                if not done:
                    for t in ex['texts']:
                        if len(plain(t['text'])) > 3 and plain(t['text']) == pn and not t.get('tp'):
                            fr, cross, d = along(pts, (t['x'], t['y'] - 0.35 * t['size']))
                            if d * S > 80:
                                continue
                            info['name_auto'] = (round(fr, 2), 'left' if cross < 0 else 'right', round(d * S), t['text'])
                            break
        routes.append(info)
        table.append((n, info['path_id'] or '-', info.get('svg_grade', '-'), info['csv_grade'] if (r or n in miss) else '(absent CSV)',
                      info.get('relay_dist', '-'), len(info.get('points', info.get('anchors', [])))))

    # ─── simplification fidèle (nœuds à poignées) ───
    report = {}
    if a.nodes:
        pw = a.photo_width; ph = pw / aspect
        req = []
        for r in routes:
            if 'anchors' not in r:
                continue
            anc = [(max(0, min(1, x)), max(0, min(1, y))) for x, y in r['anchors']]
            nds = []
            if r['handles']:
                for k, (hi, ho) in enumerate(r['handles']):
                    nds.append(dict(at=k, **({'in': list(hi)} if (hi[0] or hi[1]) else {}), **({'out': list(ho)} if (ho[0] or ho[1]) else {})))
            req.append(dict(id=r['num'], points=[list(p) for p in anc], nodes=nds, must=[len(anc) - 1] + r.get('join_idx', [])))
        res = run_simplify(req, pw, ph, a.tol)
        for r in routes:
            if r['num'] in res:
                o = res[r['num']]
                r['points'] = [tuple(p) for p in o['points']]
                r['nodes_out'] = o['nodes']
                r['max_err'] = o['max_err']
                r['belays_out'] = sorted(o['index'][str(j)] for j in r.get('join_idx', []))
                r['n_raw'] = len(r['anchors'])
                report[r['num']] = dict(path=r['path_id'], n_raw=r['n_raw'], n_out=len(r['points']), max_err=round(o['max_err'], 2),
                                        relay_dist=r.get('relay_dist'), svg_grade=r.get('svg_grade'), csv_grade=r['csv_grade'])
        for k, t in enumerate(table):
            table[k] = t[:5] + (len(next(r for r in routes if r['num'] == t[0]).get('points', [])),)

    fw = 5 if a.nodes else 4
    big = any(r['pitches'] or r.get('interior_seen') for r in routes)   # secteur à grandes voies : colonne « long. »
    print(('%-' + str(fw) + 's %-12s %-8s %-10s %-6s %s') % ('num', 'tracé', 'cote SVG', 'cote CSV', 'relais', 'pts')
          if not big else ('%-' + str(fw) + 's %-22s %-14s %-16s %-6s %-4s %s') % ('num', 'tracé', 'cote SVG', 'cote CSV', 'relais', 'pts', 'long.'))
    for t in table:
        flag = ''
        r = next(x for x in routes if x['num'] == t[0])
        if r['pitches']:
            # longueurs : une par morceau de tracé (relais intermédiaires + 1) ; chaque cotation lue dans le SVG contre le CSV
            npc = len(r['join_idx']) + 1 if 'join_idx' in r else 1
            if npc != r['npit']:
                flag += '  <== DÉSACCORD longueurs : %d cotations au CSV, %d longueur(s) sur le tracé (%d relais intermédiaire(s))' % (r['npit'], npc, npc - 1)
            for k_, pc in enumerate(r['pitches']):
                sv = r['svg_pitches'][k_] if k_ < len(r.get('svg_pitches', [])) else None
                if sv is None:
                    if 'svg_pitches' in r and k_ < npc:
                        flag += '  <== L%d : pas de cotation SVG' % (k_ + 1)
                elif not sv[2]:
                    flag += '  <== DÉSACCORD L%d : SVG %s, CSV %s' % (k_ + 1, sv[0], pc['csv'])
        else:
            if t[2] not in ('-', '') and canon_grade(t[2]) != canon_grade(parse_cote1(str(t[3]))[0] if a.nodes and re.search(r'[()]|-$', str(t[3])) else str(t[3])):
                flag = '  <== DÉSACCORD'
            if t[2] in ('-', '') and t[1] != '-':
                flag = '  <== pas de cotation SVG'
            if r.get('interior_seen'):
                flag += '  <== DÉSACCORD longueurs : 1 cotation au CSV, mais %d relais intermédiaire(s) sur le tracé (non écrit(s))' % r['interior_seen']
        for nt in r.get('notes', []):
            flag += '  <== ' + nt
        if r.get('max_err') is not None:
            flag += '  err=%.2fpx (%d -> %d)' % (r['max_err'], r['n_raw'], len(r['points']))
        if r.get('name_auto'):
            flag += '  nom-sur-tracé%s' % (r['name_auto'],)
        if big:
            lg = '%d/%d' % (r['npit'], len(r['join_idx']) + 1) if 'join_idx' in r else ('1/1' if not r['pitches'] else '%d/-' % r['npit'])
            print(('%-' + str(fw) + 's %-22s %-14s %-16s %-6s %-4s %s%s') % (*t, lg, flag))
        else:
            print(('%-' + str(fw) + 's %-12s %-8s %-10s %-6s %s%s') % (*t, flag))
    used_ids = {j for r in routes for j in (r['path_id'] or '').split('+')}
    unassigned = [p['id'] for i, p in enumerate(paths) if i not in num_of and p['id'] not in used_ids]
    if unassigned:
        print('tracés non associés :', unassigned)
    if a.report:
        json.dump(dict(routes=report, unassigned=unassigned, area=[x0, y0, W, H]), open(a.report, 'w'), ensure_ascii=False, indent=1)

    # ─── YAML ───
    q = sx.q
    def pt(p):
        return '[%.4f, %.4f]' % (max(0, min(1, p[0])), max(0, min(1, p[1])))
    def vec(p):
        return '[%.4f, %.4f]' % (p[0], p[1])
    L = []
    L.append('name: ' + q(a.name))
    desc = a.description
    if a.description_file:
        desc = open(a.description_file, encoding='utf-8').read().rstrip('\n')
    if desc and re.match(r'\s', desc):   # un bloc « | » ne peut pas commencer par une espace : scalaire entre guillemets
        L.append('description: ' + q(desc))
    elif desc:
        L.append('description: |'); L += [('  ' + l) if l else '' for l in desc.splitlines()]
    if a.approach:
        L.append('approach: ' + q(a.approach))
    if a.orientation:
        L.append('orientation: ' + q(a.orientation))
    L.append('photos:')
    L.append('  - id: main')
    L.append('    file: ' + q(a.photo_file))
    if a.credit:
        L.append('    credit: ' + q(a.credit))
    L.append('    no_title: true # le titre est déjà peint dans la photo' if a.no_title else '')
    if not a.no_title:
        L.pop()
    L.append('routes:')
    for r in routes:
        L.append('  - num: ' + q(r['num']))
        L.append('    name: ' + q(r['name']))
        def gr(g_):
            return g_ if re.fullmatch(r'[0-9][abc][+]?(/[abc+]+)?', g_) else q(g_)
        if r['grade'] or not r['pitches']:   # grande voie : cotation déduite des longueurs, pas écrite
            L.append('    grade: ' + gr(r['grade']))
        if r['num'] in ov.get('project', []):
            L.append('    status: project')
        if r['desc']:
            L.append('    description: ' + q(r['desc']))
        ouv = [o.strip() for o in re.split(r'\s+et\s+|/', r['ouv']) if o.strip() and o.strip().lower() != 'inconnu'] if a.nodes else \
              [o.strip() for o in re.split(r'\s+et\s+', r['ouv']) if o.strip() and o.strip().lower() != 'inconnu']
        if ouv:
            L.append('    openers: [' + ', '.join(q(o) for o in ouv) + ']')
        if r['pitches']:
            L.append('    pitches:')
            for pc in r['pitches']:
                L.append('      - {grade: %s%s}' % (gr(pc['grade']), (', description: ' + q(pc['note'])) if pc['note'] else ''))
        if 'points' in r:
            L.append('    line:')
            L.append('      photo: main')
            if a.nodes:
                L.append('      points:')
                L += ['        - ' + vec(p) for p in r['points']]
                if r.get('nodes_out'):
                    L.append('      nodes:')
                    for nd in r['nodes_out']:
                        s_ = '{at: %d, type: %s' % (nd['at'], nd['type'])
                        if nd.get('in'):
                            s_ += ', in: ' + vec(nd['in'])
                        if nd.get('out'):
                            s_ += ', out: ' + vec(nd['out'])
                        L.append('        - ' + s_ + '}')
            else:
                L.append('      points:')
                L += ['        - ' + pt(p) for p in r['points']]
            if r.get('belays_out'):
                L.append('      belays: [' + ', '.join(str(b) for b in r['belays_out']) + ']')
            if r.get('label'):
                L.append('      label: ' + pt(r['label']))
            if r.get('grade_pos') and not a.no_grade_pos and r['num'] not in ov.get('no_grade_pos', []):
                L.append('      grade_pos: ' + pt(r['grade_pos']))
            auto = bool(r.get('name_auto') and ov.get('name_auto'))
            if r['num'] in ov.get('name_on_line', []) or auto:
                L.append('      name: true')
                na = r.get('name_auto')
                at = ov.get('name_at', {}).get(r['num'], na[0] if auto else None)
                side = ov.get('name_side', {}).get(r['num'], na[1] if auto else None)
                if at is not None:
                    L.append('      name_at: %s' % (at if isinstance(at, (int, float)) else float(at)))
                if side and side != 'left':
                    L.append('      name_side: ' + q(side))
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
    p.add_argument('--image-id', help="n'afficher que l'image de cet id (photo sans aucun tracé)"); p.add_argument('--also-ids', help='autres ids à garder visibles (séparés par des virgules)')
    s = sub.choices['sector']
    s.add_argument('--layers', required=True, help='regex (fullmatch) sur les labels de calques à lire')
    s.add_argument('--csv', required=True); s.add_argument('--name', required=True)
    s.add_argument('--photo-file', required=True); s.add_argument('--credit', default='')
    s.add_argument('--description', default=''); s.add_argument('--orientation', default='')
    s.add_argument('--overrides'); s.add_argument('--no-title', action='store_true', help='ne pas écrire le titre (déjà peint dans la photo)')
    s.add_argument('--no-grade-pos', action='store_true')
    s.add_argument('--nodes', action='store_true', help='tracés en nœuds à poignées (Béziers du SVG, simplifiés par tools/shiroa/simplify)')
    s.add_argument('--tol', type=float, default=2.0, help='tolérance de simplification, px de la photo (avec --nodes)')
    s.add_argument('--photo-width', type=float, default=3000, help='largeur de la photo exportée, px (avec --nodes)')
    s.add_argument('--report'); s.add_argument('--approach', default=''); s.add_argument('--description-file')
    a = ap.parse_args()
    {'photo': cmd_photo, 'sector': cmd_sector}[a.cmd](a)


if __name__ == '__main__':
    main()
