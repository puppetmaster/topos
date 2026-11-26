#!/usr/bin/env python3
"""Extraction des éléments d'un SVG Inkscape de topo (tracés, relais, pastilles, cotations).

Composition des transform imbriqués (matrix/translate/scale/rotate), aplatissement des
Bézier, coordonnées « page » (unités utilisateur du SVG). Utilisé par svg2topo.py.
"""
import json, math, re, sys
import xml.etree.ElementTree as ET

NS = '{http://www.w3.org/2000/svg}'
INK = '{http://www.inkscape.org/namespaces/inkscape}'
ID = [1, 0, 0, 1, 0, 0]


def q(s):
    """Scalaire YAML entre guillemets doubles (échappements JSON, valides en YAML) : toute valeur
    venant d'un CSV, d'un SVG ou d'un réglage passe par là avant d'être écrite dans un YAML."""
    return json.dumps(str(s), ensure_ascii=False)


def mul(m, n):
    """m ∘ n : applique n puis m (ordre SVG : parent × enfant)."""
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return [a*A + c*B, b*A + d*B, a*C + c*D, b*C + d*D, a*E + c*F + e, b*E + d*F + f]


def parse_transform(s):
    m = ID[:]
    if not s:
        return m
    for name, args in re.findall(r'(\w+)\s*\(([^)]*)\)', s):
        v = [float(x) for x in re.split(r'[ ,]+', args.strip()) if x]
        if name == 'matrix':
            t = v
        elif name == 'translate':
            t = [1, 0, 0, 1, v[0], v[1] if len(v) > 1 else 0]
        elif name == 'scale':
            t = [v[0], 0, 0, v[1] if len(v) > 1 else v[0], 0, 0]
        elif name == 'rotate':
            a = math.radians(v[0]); c, s_ = math.cos(a), math.sin(a)
            t = [c, s_, -s_, c, 0, 0]
            if len(v) == 3:
                t = mul(mul([1, 0, 0, 1, v[1], v[2]], t), [1, 0, 0, 1, -v[1], -v[2]])
        else:
            raise ValueError('transform non géré: ' + name)
        m = mul(m, t)
    return m


def apply(m, x, y):
    return (m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5])


def scale_of(m):
    return math.sqrt(abs(m[0]*m[3] - m[1]*m[2]))


def parse_style(e):
    st = {}
    for kv in (e.get('style') or '').split(';'):
        if ':' in kv:
            k, v = kv.split(':', 1)
            st[k.strip()] = v.strip()
    for k in ('fill', 'stroke', 'stroke-dasharray', 'display', 'stroke-width'):
        if e.get(k) is not None and k not in st:
            st[k] = e.get(k)
    return st


def bez(p0, p1, p2, p3, n):
    out = []
    for i in range(1, n + 1):
        t = i / n; u = 1 - t
        out.append((u**3*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t**3*p3[0],
                    u**3*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t**3*p3[1]))
    return out


def flatten_path(d, n=12):
    """d SVG → liste de sous-chemins (listes de points locaux)."""
    toks = re.findall(r'[MmLlHhVvCcSsQqTtZzAa]|-?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?', d)
    i = 0; cmd = None; cur = (0, 0); start = (0, 0); lastc = None
    subs = []; pts = []
    def num():
        nonlocal i
        v = float(toks[i]); i += 1; return v
    while i < len(toks):
        if re.match(r'[A-Za-z]', toks[i]):
            cmd = toks[i]; i += 1
            if cmd in 'Zz':
                if pts:
                    pts.append(start); subs.append(pts); pts = []
                cur = start; lastc = None
                continue
        rel = cmd.islower(); C = cmd.upper()
        ox, oy = cur if rel else (0, 0)
        if C == 'M':
            x, y = num() + ox, num() + oy
            if pts:
                subs.append(pts)
            pts = [(x, y)]; cur = start = (x, y); cmd = 'l' if rel else 'L'; lastc = None
        elif C == 'L':
            x, y = num() + ox, num() + oy; pts.append((x, y)); cur = (x, y); lastc = None
        elif C == 'H':
            x = num() + (cur[0] if rel else 0); cur = (x, cur[1]); pts.append(cur); lastc = None
        elif C == 'V':
            y = num() + (cur[1] if rel else 0); cur = (cur[0], y); pts.append(cur); lastc = None
        elif C == 'C':
            p1 = (num() + ox, num() + oy); p2 = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            pts += bez(cur, p1, p2, p3, n); cur = p3; lastc = p2
        elif C == 'S':
            p1 = (2*cur[0] - lastc[0], 2*cur[1] - lastc[1]) if lastc else cur
            p2 = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            pts += bez(cur, p1, p2, p3, n); cur = p3; lastc = p2
        elif C == 'Q':
            q = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            p1 = (cur[0] + 2/3*(q[0]-cur[0]), cur[1] + 2/3*(q[1]-cur[1]))
            p2 = (p3[0] + 2/3*(q[0]-p3[0]), p3[1] + 2/3*(q[1]-p3[1]))
            pts += bez(cur, p1, p2, p3, n); cur = p3; lastc = None
        else:
            raise ValueError('commande de chemin non gérée: ' + cmd)
    if pts:
        subs.append(pts)
    return subs


def path_nodes(d, m):
    """d SVG → liste de sous-chemins exacts : [(x, y, in, out)] avec in/out = décalages des poignées
    (côté point précédent / suivant), transformés par la matrice m. None si le chemin contient des
    arcs ou des commandes non gérées (retomber sur l'aplatissement)."""
    toks = re.findall(r'[MmLlHhVvCcSsQqTtZzAa]|-?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?', d)
    i = 0; cmd = None; cur = (0.0, 0.0); start = (0.0, 0.0); lastc = None
    subs = []; nodes = []   # nodes : [x, y, in(dx,dy), out(dx,dy)] en coordonnées locales
    def num():
        nonlocal i
        v = float(toks[i]); i += 1; return v
    def seg(p1, p2, p3):
        nodes[-1][3] = (p1[0] - cur[0], p1[1] - cur[1])
        nodes.append([p3[0], p3[1], (p2[0] - p3[0], p2[1] - p3[1]), (0.0, 0.0)])
    while i < len(toks):
        if re.match(r'[A-Za-z]', toks[i]):
            cmd = toks[i]; i += 1
            if cmd in 'Zz':
                if nodes:
                    subs.append(nodes); nodes = []
                cur = start; lastc = None
                continue
        if cmd in 'Aa':
            return None
        rel = cmd.islower(); C = cmd.upper()
        ox, oy = cur if rel else (0.0, 0.0)
        if C == 'M':
            x, y = num() + ox, num() + oy
            if nodes:
                subs.append(nodes)
            nodes = [[x, y, (0.0, 0.0), (0.0, 0.0)]]; cur = start = (x, y); cmd = 'l' if rel else 'L'; lastc = None
        elif C in 'LHV':
            if C == 'L':
                x, y = num() + ox, num() + oy
            elif C == 'H':
                x = num() + (cur[0] if rel else 0); y = cur[1]
            else:
                y = num() + (cur[1] if rel else 0); x = cur[0]
            seg(cur, (x, y), (x, y)); cur = (x, y); lastc = None
        elif C == 'C':
            p1 = (num() + ox, num() + oy); p2 = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            seg(p1, p2, p3); cur = p3; lastc = p2
        elif C == 'S':
            p1 = (2*cur[0] - lastc[0], 2*cur[1] - lastc[1]) if lastc else cur
            p2 = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            seg(p1, p2, p3); cur = p3; lastc = p2
        elif C == 'Q':
            q = (num() + ox, num() + oy); p3 = (num() + ox, num() + oy)
            p1 = (cur[0] + 2/3*(q[0]-cur[0]), cur[1] + 2/3*(q[1]-cur[1]))
            p2 = (p3[0] + 2/3*(q[0]-p3[0]), p3[1] + 2/3*(q[1]-p3[1]))
            seg(p1, p2, p3); cur = p3; lastc = None
        else:
            return None
    if nodes:
        subs.append(nodes)
    out = []
    for sp in subs:
        o = []
        for x, y, hi, ho in sp:
            px, py = apply(m, x, y)
            o.append((px, py, (m[0]*hi[0] + m[2]*hi[1], m[1]*hi[0] + m[3]*hi[1]), (m[0]*ho[0] + m[2]*ho[1], m[1]*ho[0] + m[3]*ho[1])))
        out.append(o)
    return out


def text_of(e):
    return ''.join(e.itertext()).strip()


def extract(svg, layer_re, show_hidden=False):
    """Renvoie dict(paths, ellipses, rects, texts) pour les calques dont le label matche layer_re."""
    root = ET.parse(svg).getroot()
    res = dict(paths=[], ellipses=[], rects=[], texts=[])
    lre = re.compile(layer_re)

    def walk(e, m, inlayer, layer):
        for c in e:
            tag = c.tag.replace(NS, '')
            if tag in ('defs', 'namedview', 'metadata') or c.tag.startswith('{http://sodipodi'):
                continue
            st = parse_style(c)
            islayer = tag == 'g' and c.get(INK + 'groupmode') == 'layer'
            if st.get('display') == 'none' and not (show_hidden and islayer):
                continue
            cm = mul(m, parse_transform(c.get('transform')))
            il, ly = inlayer, layer
            if tag == 'g' and c.get(INK + 'groupmode') == 'layer':
                lab = (c.get(INK + 'label') or '').strip()
                il = bool(lre.fullmatch(lab)); ly = lab
                if not il:
                    continue
            if tag == 'g':
                walk(c, cm, il, ly); continue
            if not il:
                continue
            if tag == 'path':
                if st.get('fill', '') == 'none' and st.get('stroke', 'none') not in ('none', ''):
                    subs = flatten_path(c.get('d'))
                    try:
                        exact = path_nodes(c.get('d'), cm)
                    except Exception:
                        exact = None
                    if exact is not None and len(exact) != len(subs):
                        exact = None
                    for k, sp in enumerate(subs):
                        pts = [apply(cm, x, y) for x, y in sp]
                        res['paths'].append(dict(id=c.get('id'), stroke=st['stroke'], dash=st.get('stroke-dasharray', 'none'),
                                                 width=st.get('stroke-width'), pts=pts, layer=ly,
                                                 nodes=exact[k] if exact else None))
            elif tag in ('ellipse', 'circle'):
                cx, cy = float(c.get('cx')), float(c.get('cy'))
                rx = float(c.get('rx') or c.get('r')); ry = float(c.get('ry') or c.get('r'))
                x, y = apply(cm, cx, cy); s = scale_of(cm)
                res['ellipses'].append(dict(id=c.get('id'), x=x, y=y, rx=rx*s, ry=ry*s, fill=st.get('fill'), stroke=st.get('stroke'), layer=ly))
            elif tag == 'rect':
                x, y, w, h = [float(c.get(k)) for k in ('x', 'y', 'width', 'height')]
                p = [apply(cm, x, y), apply(cm, x + w, y + h)]
                res['rects'].append(dict(id=c.get('id'), x=(p[0][0]+p[1][0])/2, y=(p[0][1]+p[1][1])/2,
                                         w=abs(p[1][0]-p[0][0]), h=abs(p[1][1]-p[0][1]), fill=st.get('fill'), stroke=st.get('stroke'), layer=ly))
            elif tag == 'text':
                t = text_of(c)
                ts = c.find(NS + 'tspan')
                x = float((ts if ts is not None and ts.get('x') else c).get('x') or 0)
                y = float((ts if ts is not None and ts.get('y') else c).get('y') or 0)
                fs = float(re.search(r'font-size:([\d.]+)', (c.get('style') or '')).group(1)) if re.search(r'font-size:([\d.]+)', c.get('style') or '') else 0
                if ts is not None and ts.get('style') and re.search(r'font-size:([\d.]+)', ts.get('style')):
                    fs = float(re.search(r'font-size:([\d.]+)', ts.get('style')).group(1))
                px, py = apply(cm, x, y)
                tp = c.find('.//' + NS + 'textPath')
                res['texts'].append(dict(id=c.get('id'), text=t, x=px, y=py, size=fs*scale_of(cm), fill=st.get('fill'), layer=ly,
                                         raw=''.join(c.itertext()),
                                         tp=((tp.get('{http://www.w3.org/1999/xlink}href') or tp.get('href') or '').lstrip('#') if tp is not None else None),
                                         startoff=(tp.get('startOffset') if tp is not None else None)))
    walk(root, ID, False, '')
    return res


if __name__ == '__main__':
    import json
    r = extract(sys.argv[1], sys.argv[2])
    for k, v in r.items():
        print(k, len(v))
    json.dump(r, open(sys.argv[3], 'w'))
