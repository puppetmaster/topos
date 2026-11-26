#!/usr/bin/env python3
"""Import du site Arcenant (13 secteurs) depuis l'ancien topo shiroa : photo propre + secteur YAML.

  SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_arcenant.py --topo <dossier du topo> [--only 02,05] [--tol 2]

Les réglages propres à chaque secteur (calques, zone d'export, image de fond, corrections) sont dans SECTORS
et dans overrides/arcenant-NN-*.json. Les textes viennent de `arcenant.typ` (comment) et de `src/arcenant/*.typ`.
Attention : réécrit les secteurs (les retouches faites ensuite dans l'éditeur sont perdues).
"""
import argparse, os, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
SH = os.environ.get('SH') or sys.exit('SH obligatoire : dossier de l\'ancien topo (shiroa), ex. SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_arcenant.py')
CREDIT = 'Jean-Yves Salin'  # data/arcenant/credits.csv : « Photographie ; Jean-Yves Salin »

# slug : name, svg, layers, area (--area-rect), image (id de l'image de fond), description, approach, extra args
SECTORS = {
    '01-debut-histoire': dict(name="Début de l'histoire", svg='01-debut-histoire.svg', layers='Layer 1', area='rect4', image='image1-3'),
    '02-generation-edlinger': dict(name='Génération Edlinger', svg='02-generation-edlinger.svg', layers='Gauche|Droite', area='0,0,598.3111,302.44296', image='image1-2'),
    '03-trou-du-duc': dict(name='Trou du Duc', svg='03-trou-du-duc.svg', layers='Voies|Layer 1|Relais', area='0,11.5,379.94168,223.05', image='image1-6',
                           description='Secteur au rocher compact, escalade plus technique que physique (exception faite des voies 12, 12 bis et 13).'),
    '04-tout-nouveau-tout-beau': dict(name='Tout nouveau tout beau', svg='04-tout-nouveau-tout-beau.svg', layers='Layer 1', area='rect7', image='image1',
                                      description="N'oubliez pas de faire coucou aux randonneurs qui visitent le Trou du duc."),
    '05-les-quatres-piliers': dict(name='Les quatres piliers de la sagesse', svg='05-les-quatres-piliers.svg', layers='Gauche|Droite', area='@Export', image='image1-9',
                                   description='Quatre piliers bien séparés les uns des autres. Escalade technique sur un rocher de bonne qualité.'),
    '06-hors-taxe': dict(name='Hors taxe', svg='06-hors-taxe.svg', layers='Left|Right|Voies|Relais|Cotes|Labels', area='@Export', image='image1-0',
                         description='Un secteur dédié au sixième degré sur un rocher de très bonne qualité.'),
    '07-la-petite-verte': dict(name='La petite verte', svg='07-la-petite-verte.svg', layers='Layer 1', area='rect23', image='image1-2',
                               description='Premier secteur à droite en descendant par le sentier principal. De belles voies, quelle que soit la cotation.'),
    '08-mur-bowie': dict(name='Mur Bowie', svg='08-mur-bowie.svg', layers='Layer 1', area='0,0,601.13336,492.37872', image='image1-8',
                         description='Nouveau secteur parcouru de voies techniques sur un rocher bien sculpté.\nUn hommage à David Bowie disparu en janvier 2016…'),
    '09-coups-de-soleil': dict(name='Coups de soleil', svg='09-coups-de-soleil.svg', layers='Titre', area='0,0,899.99993,534.02905', image='image1-9',
                               description='Un joli secteur avec des voies d’initiation au début qui peuvent servir à l’échauffement, avant d’aborder les voies plus dures qui se trouvent juste après.'),
    '10-coupe-franche': dict(name='Coupe franche', svg='10-coupe-franche.svg', layers='Voies|Cotations|Num.ros|Relais', area='0,0,898.84015,454.8879', image='image1-9',
                             description="« LE » mur de voies dures d’Arcenant. Rocher globalement excellent, compact, avec de petites prises souvent crochetantes.\nIl propose, avec sa vingtaine de mètres de haut, de petits bijoux de résistance, ponctués de pas de bloc parfois ardus…"),
    '11-francofolies': dict(name='Francofolies', svg='11-francofolies.svg', layers='Voies|C.tes|Relais|Labels', area='rect19', image='image1-9',
                            description='**Escalade interdite du 15/02 au 15/06 : voies 11 et 12.**\n\nUne dalle qui m’a fait « fantasmer » la première fois que je suis venu explorer Arcenant en 1986.\nSuivi d’un pilier au rocher parfois fragile, mais avec de beaux passages.'),
    # 12-atome.svg est la version qui a produit 12-ultime-atome-view.jpg (nom sur le tracé, bandeau d'interdiction, voie 0 en pointillés)
    '12-ultime-atome': dict(name='Ultime atome', svg='12-atome.svg', layers='Labels|Voies|Cotes|Relais|Export', area='rect10', image='image1-6',
                            description="**Secteur interdit du 15/02 au 15/06 pour cause de nidification.**\n\nDernier secteur à l’extrémité Est de la falaise.\nEn continuant le sentier au pied de la falaise, on rejoint le sentier Voituret/Marianne qui ramène en haut des roches."),
    # pas de photo dans le SVG : le calque « Fond » est un dessin au trait de la falaise, exporté tel quel
    '13-frigo': dict(name='Frigo', svg='13-frigo.svg', layers='Voies|Relais|Cotes|numeros', area='0,22.86,798.71814,429.77', keep='Fond',
                     description='Secteur à l’ombre l’après-midi.\nVoies courtes plutôt difficiles, mais très intéressantes',
                     approach='Accès depuis le secteur « génération Edlinger » : 5 minutes de descente raide ou par le pré (village d’Arcenant), puis le sentier en fond de combe, jusqu’à un pierrier à droite (peu évident à repérer)'),
}


def area(sp):
    """'id' ou '@Calque' -> --area-rect ; 'x,y,w,h' (unités page) -> --area."""
    return ['--area', sp['area']] if ',' in sp['area'] else ['--area-rect', sp['area']]


def run(argv):
    print('+', ' '.join(argv)); sys.stdout.flush()
    subprocess.run(argv, check=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--topo', required=True); ap.add_argument('--only', default='')
    ap.add_argument('--tol', default='2'); ap.add_argument('--no-photo', action='store_true')
    ap.add_argument('--report-dir', default='')
    a = ap.parse_args()
    site = os.path.join(a.topo, 'sites', 'arcenant')
    os.makedirs(os.path.join(site, 'images'), exist_ok=True); os.makedirs(os.path.join(site, 'sectors'), exist_ok=True)
    only = [x for x in a.only.split(',') if x]
    s2t = os.path.join(HERE, 'svg2topo.py')
    for slug, sp in SECTORS.items():
        if only and slug[:2] not in only:
            continue
        svg = os.path.join(SH, 'images/arcenant/svg', sp['svg'])
        if not a.no_photo:
            cmd = [sys.executable, '-I', s2t, 'photo', '--svg', svg, *area(sp), '--width', str(sp.get('width', 3000)),
                   '--quality', '88', '--out', os.path.join(site, 'images', slug + '.jpg')]
            cmd += ['--image-id', sp['image']] if sp.get('image') else ['--keep', sp['keep']]
            if sp.get('also'):
                cmd += ['--also-ids', sp['also']]
            run(cmd)
        desc = os.path.join(site, 'images', '.desc-%s.md' % slug)
        open(desc, 'w', encoding='utf-8').write(sp.get('description', ''))
        cmd = [sys.executable, '-I', s2t, 'sector', '--svg', svg, '--layers', sp['layers'], *area(sp),
               '--csv', os.path.join(SH, 'data/arcenant', sp['csv'] if 'csv' in sp else slug + '.csv'), '--name', sp['name'],
               '--photo-file', '../images/%s.jpg' % slug, '--credit', CREDIT,
               '--overrides', os.path.join(HERE, 'overrides', 'arcenant-%s.json' % slug), '--nodes', '--tol', a.tol,
               '--description-file', desc,
               '--out', os.path.join(site, 'sectors', slug + '.yaml')]
        if sp.get('approach'):
            cmd += ['--approach', sp['approach']]
        if sp.get('no_title'):
            cmd += ['--no-title']
        if a.report_dir:
            cmd += ['--report', os.path.join(a.report_dir, slug + '.json')]
        run(cmd)
        os.remove(desc)
    if not only:
        # vue d'ensemble : plan des secteurs et accès (map.jpg), réduit à 3000 px
        run(['magick', os.path.join(SH, 'images/arcenant/map.jpg'), '-resize', '3000x', '-quality', '88', os.path.join(site, 'images', 'panorama.jpg')])
    names = sorted(f for f in os.listdir(os.path.join(site, 'sectors')) if f.endswith('.yaml'))
    with open(os.path.join(site, 'site.yaml'), 'w', encoding='utf-8') as f:
        f.write('name: Arcenant\n')
        if os.path.exists(os.path.join(site, 'images', 'panorama.jpg')):
            f.write('panorama:\n  image: images/panorama.jpg\n  caption: Plan des secteurs et accès\n')
        f.write('sectors:\n' + ''.join('  - %s\n' % n for n in names))


if __name__ == '__main__':
    main()
