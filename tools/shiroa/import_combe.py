#!/usr/bin/env python3
"""Import du site « Combe à la Vieille » (9 secteurs) depuis l'ancien topo shiroa, SANS photo ni tracé.

  SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_combe.py --topo <dossier du topo>

Les photos de l'ancien topo (`images/combe-a-la-vieille/*-view.jpg`) ne contiennent pas de vue réelle : photos et
tracés seront ajoutés dans l'éditeur. Chaque secteur est donc écrit sans `photos:` ni `line:`. Python 3, bibliothèque
standard seulement. Réécrit le site (les retouches faites ensuite dans l'éditeur sont perdues). Ajoute le site à
`sites:` de topo.yaml (après les autres). Écrit un tableau de contrôle (cotations adaptées, projets, longueurs).
"""
import argparse, csv, json, os, re, sys

SH = os.environ.get('SH') or sys.exit('SH obligatoire : dossier de l\'ancien topo (shiroa), ex. SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_combe.py')
SLUG = 'combe-a-la-vieille'
BAN = 'Secteur interdit du 15/02 au 15/06.'

# slug, nom, description et avertissement : repris de combe-a-la-vieille.typ (champ `comment`)
SECTORS = [
    ('01-fond-de-combe', 'Fond de Combe', 'Secteur historique et dense. Attention aux restrictions de nidification.', ''),
    ('02-close-combat', 'Close Combat', "Secteur bien aéré, idéal les après-midis d'été.", ''),
    ('03-ghost', 'Pilier de Ghost', 'Du beau rocher, voies techniques.', ''),
    ('04-grand-cirque-gauche', 'Grand Cirque (Gauche)', 'Voies longues et exigeantes. Le royaume de la continuité.', ''),
    ('05-grand-cirque-droite', 'Grand Cirque (Droite)', 'Suite logique du cirque, murs raides et crépis.', ''),
    ('06-nouvelle-frontiere', 'Nouvelle Frontière', 'Secteur varié avec des classiques.', ''),
    ('07-trois-en-un', '3 en 1', 'Petit secteur de transition.', ''),
    ('08-petit-cirque', 'Petit Cirque', '', BAN),
    ('09-voleur-de-corde', 'Voleur de Corde',
     'Un mur raide, parfois en léger dévers, parsemé de sections intenses, ce qui génère un cocktail génial de technique et de résistance sur un rocher parfois splendide…', BAN),
]


def q(s):
    return json.dumps(s, ensure_ascii=False)


def canon_grade(g):
    """« 6c/+ » -> « 6c/6c+ », « 6a+/b » -> « 6a+/6b », « 7b(+) » -> « 7b/7b+ », sans « ? »."""
    g = g.strip().replace(' ', '').rstrip('?')
    m = re.fullmatch(r'(\d[abc])\(\+\)', g)
    if m:
        g = m.group(1) + '/+'
    m = re.fullmatch(r'(\d)([abc])(\+?)/(\+|[abc]\+?)', g)
    if m:
        d, l, p, alt = m.groups()
        alt = (d + l + '+') if alt == '+' else (d + alt)
        return d + l + p + '/' + alt
    if re.fullmatch(r'\d\+\+|\d[abc]\+\+', g):
        return g[:-1]
    return g


def grade_of(c, notes):
    c = c.strip()
    if c in ('', '?', '??'):
        return ''
    g = canon_grade(c)
    if g != c:
        notes.append('cote « %s » écrite « %s »' % (c, g))
    if not re.fullmatch(r'\d([abc]\+?(/\d?[abc]\+?)?)?', g):
        notes.append('cote « %s » illisible : ignorée' % c)
        return ''
    return g


def route(r, sector, report):
    rid, name, cote, ouv, desc, haut = [x.strip() for x in r]
    num = rid.replace(' ', '')
    notes = []
    L = ['  - num: ' + q(num), '    name: ' + q(name)]
    project = name.lower() == 'projet' or desc.lower() == 'projet'
    if desc in ('-', 'Projet', 'projet'):
        desc = ''
    m = re.fullmatch(r'L1\s*(\S+)\s*/\s*L2\s*(\S+)', cote)
    pitches = []
    if m:
        pitches = [canon_grade(m.group(1)), canon_grade(m.group(2))]
        notes.append('grande voie : longueurs %s' % ', '.join(pitches))
    else:
        g = grade_of(cote, notes)
        if g:
            L.append('    grade: ' + g)
    if project:
        L.append('    status: project')
        notes.append('projet')
    if desc:
        L.append('    description: ' + q(desc))
    op = [o.strip() for o in re.split(r'\s+et\s+|\s*[/&]\s*', ouv) if o.strip() and o.strip() not in ('-', '.') and o.strip().lower() != 'inconnu']
    if op:
        L.append('    openers: [' + ', '.join(q(o) for o in op) + ']')
    mh = re.fullmatch(r'(\d+)\s*m', haut)
    if mh and not pitches:
        L.append('    length: ' + mh.group(1))
    elif haut.strip() and not mh:
        notes.append('hauteur « %s » ignorée' % haut)
    if pitches:
        L.append('    pitches:')
        L += ['      - {grade: %s}' % (p if re.fullmatch(r'[0-9][abc][+]?(/[abc+]+)?', p) else q(p)) for p in pitches]
    if rid != num:
        notes.append('id « %s » -> « %s »' % (rid, num))
    if notes:
        report.append('| %s | %s | %s | %s |' % (sector, num, name, '; '.join(notes)))
    return '\n'.join(L), num


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--topo', required=True)
    ap.add_argument('--report', default='')
    a = ap.parse_args()
    site = os.path.join(a.topo, 'sites', SLUG)
    os.makedirs(os.path.join(site, 'sectors'), exist_ok=True)
    report, total = [], 0
    for slug, name, desc, warn in SECTORS:
        rows = list(csv.reader(open(os.path.join(SH, 'data', SLUG, slug + '.csv'), encoding='utf-8'), delimiter=';'))[1:]
        out = ['name: ' + q(name)]
        if warn:
            out.append('warning: ' + q(warn))
        if desc:
            out += ['description: |', '  ' + desc]
        out.append('routes:')
        seen = set()
        for r in rows:
            if not any(x.strip() for x in r):
                continue
            y, num = route(r, slug, report)
            if num in seen:
                sys.exit('numéro en double %s dans %s' % (num, slug))
            seen.add(num)
            out.append(y); total += 1
        with open(os.path.join(site, 'sectors', slug + '.yaml'), 'w', encoding='utf-8') as f:
            f.write('\n'.join(out) + '\n')
    with open(os.path.join(site, 'site.yaml'), 'w', encoding='utf-8') as f:
        f.write('name: Combe à la Vieille\nsectors:\n' + ''.join('  - %s.yaml\n' % s[0] for s in SECTORS))
    tp = os.path.join(a.topo, 'topo.yaml')
    t = open(tp, encoding='utf-8').read()
    m = re.search(r'^sites:\s*\[(.*)\]\s*$', t, re.M)
    if m:
        cur = [x.strip() for x in m.group(1).split(',') if x.strip()]
        if SLUG not in cur:
            t = t[:m.start()] + 'sites: [' + ', '.join(cur + [SLUG]) + ']' + t[m.end():]
    elif not re.search(r'^sites:', t, re.M):
        ex = sorted(d for d in os.listdir(os.path.join(a.topo, 'sites')) if d != SLUG and os.path.exists(os.path.join(a.topo, 'sites', d, 'site.yaml')))
        t = t.rstrip('\n') + '\nsites: [' + ', '.join(ex + [SLUG]) + ']\n'
    open(tp, 'w', encoding='utf-8').write(t)
    txt = '%d voies écrites\n\n| secteur | n° | voie | remarque |\n|---|---|---|---|\n' % total + '\n'.join(report) + '\n'
    if a.report:
        open(a.report, 'w', encoding='utf-8').write(txt)
    print(txt)


if __name__ == '__main__':
    main()
