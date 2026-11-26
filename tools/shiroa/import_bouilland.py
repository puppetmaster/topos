#!/usr/bin/env python3
"""Import du site Bouilland (secteurs restants) depuis l'ancien topo shiroa : photos propres + secteurs YAML.

  SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_bouilland.py --topo <dossier du topo> [--only 01,05] [--tol 2]

Les réglages propres à chaque secteur (calques, zone d'export, image de fond, CSV, corrections) sont dans SECTORS
et dans overrides/bouilland-<slug>[-<id de la partie>].json. Un secteur peut avoir plusieurs « parties » (une photo
chacune : l'envers du décor = vue + zoom, la Cabane = zone Trésor + zone Doxa, le Socle = gauche + droite) : une partie
= un appel à `svg2topo.py photo` + `sector`, puis photos et voies sont fusionnées dans un seul fichier de secteur.
Un secteur sans SVG (Rebelle de nuit) est écrit à partir du seul CSV : voies sans tracé, photo = vue de référence de
l'ancien topo (tracés peints dedans).

Déjà importés auparavant (non touchés ici) : les enfants rois, TD-, Dernier cri, la Dalle à Dédé (gauche, droite).
Les textes viennent de `src/bouilland/*.typ` et des CSV. Attention : réécrit les secteurs listés (les retouches
faites ensuite dans l'éditeur sont perdues) : n'utiliser que --only sur ceux qu'on veut regénérer.
"""
import argparse, csv, os, re, shutil, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import svg2topo as s2t_mod   # noqa: E402  (réutilise les conversions de cotation du script principal)

SH = os.environ.get('SH') or sys.exit('SH obligatoire : dossier de l\'ancien topo (shiroa), ex. SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_bouilland.py')
SALIN = 'Jean-Yves Salin'          # data/bouilland/credits.csv : « Photographie ; Jean-Yves Salin »
CASEIRO = 'Philippe Caseiro'       # « Illustrations » : dessins (petites voies, zoom de l'envers du décor, la cloche)
SVG = 'images/bouilland/svg/'

# Chaque partie : svg, layers (regex), area ('rect'/'@Calque' ou 'x,y,w,h'), image (id) ou keep (calque de fond),
# csv (liste), credit, id (id de la photo dans le secteur, « main » pour la première), ref (vue de référence).
SECTORS = {
    '01-les-petites-voies': dict(
        name='Les petites voies',
        parts=[dict(svg='premier-secteur-view.svg', layers='Calque 1', area='rect80', image='image1-6', width=3000,
                    csv=['les-petites-voies-up.csv', 'les-petites-voies-down.csv'], credit=CASEIRO, ref='premier-secteur-view.jpg')],
        illustrations=[dict(file='phiphi-assure.jpg', caption="Phi-Phi assure, d'après une photo de Sébastien Estivalet", credit='@sebrandoescalade')]),
    '04-cdt': dict(
        name='Caprices du temps',
        parts=[dict(svg='secteurs-td-view.svg', layers='Caprices', area='rect25-2', keep='Fond', width=3400,
                    csv=['cdt.csv'], credit=SALIN, ref='cdt-view.jpg')],
        illustrations=[dict(file='seb-in-utero.jpg', caption="Sébastien dans « In Utero » 7a+, d'après une photo de Caroline Loine")]),
    '05-ledd': dict(
        name="L'envers du décor",
        parts=[dict(svg='secteurs-td-view.svg', layers='Envers', area='rect25-2-0', keep='Fond', width=3000,
                    csv=['ledd-up.csv'], credit=SALIN, ref='ledd-view.jpg'),
               dict(id='zoom', svg='secteurs-td-view.svg', layers='Zoom', area='926.68866,66.675,158.39345,212.01945', image='image1-1', width=2400,
                    csv=['ledd-down.csv'], credit=CASEIRO, ref='ledd-zoom.jpg')],
        illustrations=[dict(file='caro-etique-et-toc.jpg', caption="Caroline dans « Éthique et toc » 5b, d'après une photo de Sébastien Estivalet", credit='@sebrandoescalade')]),
    '07-sous-sol': dict(
        name='Le sous-sol',
        description='Petit secteur sous Dernier cri. Pied de voies agréable (petite pelouse).',
        approach="Accès par une sente à l'aplomb de « Pyromania » (secteur TD-) ou par un sentier en bas du secteur « After eight ».",
        parts=[dict(svg='dernier-cri-sous-sol-view.svg', layers='Sous-sol', area='80,54,237,166', keep='Fond', width=3000,
                    csv=['sous-sol.csv'], credit=SALIN, ref='sous-sol-view.jpg')],
        illustrations=[dict(file='photo-cabane.jpeg', caption='La Cabane, par Sébastien Estivalet', credit='@sebrandoescalade')]),
    '08-after-eight': dict(
        name='After eight',
        parts=[dict(svg='after-eight-view.svg', layers='Calque 1', area='0,1.2981,550.3335,366.889', image='image1-8', width=3400,
                    csv=['after-eight.csv'], credit=SALIN, ref='after-eight-view.jpg')],
        illustrations=[dict(file='drago-on-the-ridge.png', caption="The ridge, d'après une photo de Philippe Caseiro", credit='@philippe.cas')]),
    '09-la-cabane': dict(
        name='La Cabane',
        parts=[dict(svg='la-cabane-view.svg', layers='Zone Trésor', area='rect74', keep='Fond', width=3000,
                    csv=['cabane-tresor.csv'], credit=SALIN, ref='la-cabane-zone-tresor.jpg'),
               dict(id='doxa', svg='la-cabane-view.svg', layers='Zone-Doxa', area='rect74-6', keep='Fond', width=3000,
                    csv=['cabane-doxa.csv'], credit=SALIN, ref='la-cabane-zone-doxa.jpg')]),
    '10-le-socle': dict(
        name='Le socle',
        parts=[dict(svg='la-cabane-view.svg', layers='Zone-Socle-Gauche', area='rect74-1', keep='Fond', width=3000,
                    csv=['le-socle-gauche.csv'], credit=SALIN, ref='la-cabane-zone-socle-gauche.jpg'),
               dict(id='droite', svg='la-cabane-view.svg', layers='Zone-Socle-Droit', area='rect74-1-5', keep='Fond', width=3000,
                    csv=['le-socle-droit.csv'], drop=['21'], credit=SALIN, ref='la-cabane-zone-socle-droit.jpg')]),
    # pas de SVG : tracés peints dans l'image de référence (utilisée comme photo)
    '11-rebelle-de-nuit': dict(
        name='Rebelle de nuit',
        parts=[dict(csv=['rebelle-de-nuit.csv'], credit=SALIN, photo_from='rdn-view.jpg', width=3000)]),
    '12-la-cloche': dict(
        name='La cloche',
        parts=[dict(svg='la-cloche-view.svg', layers='Calque 1', area='0,0.8537,214.89861,143.26575', image='image1-2', width=3000,
                    csv=['cloche.csv'], strip_belays=['18'], credit=CASEIRO, ref='la-cloche-view.jpg')]),
}


def area_args(sp):
    return ['--area', sp['area']] if ',' in sp['area'] else ['--area-rect', sp['area']]


def run(argv):
    print('+', ' '.join(argv)); sys.stdout.flush()
    subprocess.run(argv, check=True)


def merged_csv(names, dst):
    with open(dst, 'w', encoding='utf-8', newline='') as out:
        for k, n in enumerate(names):
            lines = open(os.path.join(SH, 'data/bouilland', n), encoding='utf-8-sig').read().splitlines()
            out.write('\n'.join(lines if k == 0 else lines[1:]) + '\n')


def split_yaml(path):
    """-> (en-tête avant « photos: », bloc photos, bloc routes)."""
    L = open(path, encoding='utf-8').read().rstrip('\n').split('\n')
    i = L.index('photos:'); j = L.index('routes:')
    return L[:i], L[i + 1:j], L[j + 1:]


def filter_routes(rt, drop=(), strip_belays=()):
    """Retire les voies `drop` (pastille d'une voie voisine visible dans la zone) et les relais écrits des voies `strip_belays`."""
    blocks = []
    for l in rt:
        m = re.match(r'  - num: "(.*)"', l)
        if m:
            blocks.append([m.group(1), []])
        blocks[-1][1].append(l)
    out = []
    for num, ls in blocks:
        if num in drop:
            continue
        if num in strip_belays:
            ls = [l for l in ls if not l.startswith('      belays:')]
        out += ls
    return out


q = s2t_mod.sx.q   # quotage YAML de toute valeur issue d'un CSV ou d'un réglage


def csv_only_routes(csvs):
    """Voies d'un CSV sans tracé (secteur sans SVG) : mêmes conventions que `svg2topo.py sector --nodes`."""
    L = []
    gr = lambda g_: g_ if re.fullmatch(r'[0-9][abc][+]?(/[abc+]+)?', g_) else q(g_)
    for n in csvs:
        for r in csv.DictReader(open(os.path.join(SH, 'data/bouilland', n), encoding='utf-8-sig', newline=''), delimiter=';'):
            num = re.sub(r"\s+", '', r['id']).replace('’', "'")
            cote = r['cote'].strip(); desc = r['desc'].strip()
            L.append('  - num: ' + q(num))
            L.append('    name: ' + q(r['name'].strip()))
            parts = s2t_mod.split_cote(cote)
            pit = [s2t_mod.parse_cote1(c) for c in parts] if len(parts) > 1 else []
            if cote.lower() == 'projet':
                L.append('    grade: "?"'); L.append('    status: project')
            elif not pit:
                g, note = s2t_mod.parse_cote1(cote)
                if note:
                    desc = (desc + ' ' + note[:1].upper() + note[1:] + '.').strip()
                L.append('    grade: ' + gr(g))
            if desc:
                L.append('    description: ' + q(desc))
            ouv = [o.strip() for o in re.split(r'\s+et\s+|/', r['ouv']) if o.strip() and o.strip().lower() != 'inconnu']
            if ouv:
                L.append('    openers: [' + ', '.join(q(o) for o in ouv) + ']')
            if pit:
                L.append('    pitches:')
                for g, note in pit:
                    L.append('      - {grade: %s%s}' % (gr(g), (', description: ' + q(note[:1].upper() + note[1:])) if note else ''))
    return L


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--topo', required=True); ap.add_argument('--only', default='')
    ap.add_argument('--tol', default='2'); ap.add_argument('--no-photo', action='store_true')
    ap.add_argument('--report-dir', default='')
    a = ap.parse_args()
    site = os.path.join(a.topo, 'sites', 'bouilland')
    for d in ('images', 'images/refs', 'sectors'):
        os.makedirs(os.path.join(site, d), exist_ok=True)
    only = [x for x in a.only.split(',') if x]
    s2t = os.path.join(HERE, 'svg2topo.py')
    tmp = tempfile.mkdtemp(prefix='bouilland-')
    for slug, sp in SECTORS.items():
        if only and slug[:2] not in only:
            continue
        head = None; photos = []; routes = []
        for k, pt in enumerate(sp['parts']):
            pid = pt.get('id', 'main')
            suffix = '' if k == 0 else '-' + pid
            photo = slug + suffix + '.jpg'
            ref = pt.get('ref')
            if ref:
                shutil.copy(os.path.join(SH, 'images/bouilland', ref), os.path.join(site, 'images/refs', ref))
            if pt.get('photo_from'):
                run(['magick', os.path.join(SH, 'images/bouilland', pt['photo_from']), '-resize', '%dx' % pt['width'], '-quality', '88',
                     os.path.join(site, 'images', photo)])
                head = head or ['name: ' + q(sp['name'])]
                photos.append(['  - id: %s' % pid, '    file: ' + q('../images/' + photo), '    credit: ' + q(pt['credit']),
                               '    no_title: true # le titre est déjà peint dans la photo'])
                routes += csv_only_routes(pt['csv'])
                continue
            svg = os.path.join(SH, SVG, pt['svg'])
            if not a.no_photo:
                cmd = [sys.executable, '-I', s2t, 'photo', '--svg', svg, *area_args(pt), '--width', str(pt.get('width', 3000)),
                       '--quality', '88', '--out', os.path.join(site, 'images', photo)]
                cmd += ['--image-id', pt['image']] if pt.get('image') else ['--keep', pt['keep']]
                run(cmd)
            csvp = os.path.join(tmp, '%s%s.csv' % (slug, suffix)); merged_csv(pt['csv'], csvp)
            desc = os.path.join(tmp, 'desc.md'); open(desc, 'w', encoding='utf-8').write(sp.get('description', '') if k == 0 else '')
            out = os.path.join(tmp, '%s%s.yaml' % (slug, suffix))
            ov = os.path.join(HERE, 'overrides', 'bouilland-%s%s.json' % (slug, suffix))
            cmd = [sys.executable, '-I', s2t, 'sector', '--svg', svg, '--layers', pt['layers'], *area_args(pt), '--csv', csvp,
                   '--name', sp['name'], '--photo-file', '../images/' + photo, '--credit', pt['credit'], '--nodes', '--tol', a.tol,
                   '--photo-width', str(pt.get('width', 3000)), '--description-file', desc, '--out', out]
            if os.path.exists(ov):
                cmd += ['--overrides', ov]
            if k == 0 and sp.get('approach'):
                cmd += ['--approach', sp['approach']]
            if a.report_dir:
                cmd += ['--report', os.path.join(a.report_dir, slug + suffix + '.json')]
            run(cmd)
            h, ph, rt = split_yaml(out)
            rt = filter_routes(rt, pt.get('drop', ()), pt.get('strip_belays', ()))
            head = head or h
            ph = [l.replace('id: main', 'id: ' + pid) for l in ph]
            ph += ['    references:', '      - file: ../images/refs/%s' % ref, '        label: %s' % os.path.splitext(ref)[0]]
            photos.append(ph); routes += [l.replace('photo: main', 'photo: ' + pid) for l in rt]
        L = head + ['photos:']
        for ph in photos:
            L += ph
        if sp.get('illustrations'):
            L.append('illustrations:')
            for il in sp['illustrations']:
                dst = os.path.splitext(il['file'])[0] + '.jpg'
                run(['magick', os.path.join(SH, 'images/bouilland', il['file']), '-resize', '1600x1600>', '-background', 'white',
                     '-alpha', 'remove', '-quality', '85', os.path.join(site, 'images', dst)])
                L.append('  - file: ' + q('../images/' + dst))
                L.append('    caption: ' + q(il['caption']))
                if il.get('credit'):
                    L.append('    credit: ' + q(il['credit']))
        L.append('routes:'); L += routes
        open(os.path.join(site, 'sectors', slug + '.yaml'), 'w', encoding='utf-8').write('\n'.join(L) + '\n')
        print('écrit :', slug)
    shutil.rmtree(tmp, ignore_errors=True)


if __name__ == '__main__':
    main()
