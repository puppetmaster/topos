#!/usr/bin/env python3
"""Import du site Le Châtelet (11 secteurs) depuis l'ancien topo shiroa : photo propre + secteur YAML.

  SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_chatelet.py --topo <dossier du topo> [--only 02,05] [--tol 2]

Réglages par secteur dans SECTORS et dans overrides/chatelet-NN-*.json. Les textes viennent de
`src/chatelet/intro.typ` (situation, accès, avertissement), de `chatelet.typ` (ordre des secteurs) et de
`data/chatelet/credits.csv` (photographie). Attention : réécrit les secteurs et le site.yaml.

Particularités de l'ancien topo :
- le SVG empile la photo et les tracés dans un même calque : photo = `--image-id` (calque « Fond » inexistant) ;
- Renaissance et Pas vu pas pris : trois photos se recouvrent (raccord de panorama) ; on garde la photo centrale
  (celle qui porte les tracés) et on recadre sur elle ;
- Droit d'hauteur : un seul SVG et une seule photo ; l'ancien topo le coupait en trois pages d'impression, ici un
  seul secteur de 29 voies (CSV `09-droit-d-hauteur.csv`, l'union des deux autres) ;
- Pointe à pitre et La Forge : illustrations dessinées (pas de photo).
"""
import argparse, os, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import svgextract as sx   # noqa: E402  (sx.q : quotage YAML)
SH = os.environ.get('SH') or sys.exit('SH obligatoire : dossier de l\'ancien topo (shiroa), ex. SH=/chemin/vers/shiroa python3 -I tools/shiroa/import_chatelet.py')
CREDIT = 'Matthias Paré'  # data/chatelet/credits.csv : « Photographie ; Matthias Paré »
WARN_ANGELUS = 'Secteur interdit du 15/02 au 15/06 (panneaux au pied des voies).'

# slug : name, svg, layers, area (x,y,w,h en unités du SVG), image (id de l'image), csv, description…
SECTORS = {
    '01-angelus': dict(name='Angélus', svg='angelus-view.svg', layers='Calque 1', area='0,0,564.44379,315.383', image='image1',
                       warning=WARN_ANGELUS),
    '02-johnny-clogg': dict(name='Johnny Clogg', svg='jclogg-view.svg', layers='Layer 1', area='0,0,475.54443,317.5', image='image1-4'),
    '03-metropolis': dict(name='Métropolis', svg='metropolis-view.svg', layers='Image', area='0,0,1862.6667,1200', image='image1-2'),
    '04-grain-de-beaute': dict(name='Grain de beauté', svg='grain-de-beaute-view.svg', layers='Calque 1|Calque 2|Calque 3', area='0,0,526.69727,314.67776', image='image1-9'),
    '05-lezards-deco': dict(name='Lézards déco', svg='leszards-deco-view.svg', layers='Image', area='0,0,1717.3333,1165.5295', image='image1',
                       description='**Accès rapide** par câble et échelles, à droite du secteur (côté « Les dentelles de ma muraille »).'),
    '06-les-dentelles-de-ma-muraille': dict(name='Les dentelles de ma muraille', svg='les-dentelles-view.svg', layers='Image', area='0,0,1850.6667,1086.6667', image='image1-3',
                                      description='**Accès rapide** par câble et échelle, à gauche du secteur (côté « Lézards déco »).'),
    '07-renaissance': dict(name='Renaissance', svg='renaissance-view.svg', layers='Calque 1', area='70.61,0.587,333.37,317.5', image='image1-6'),
    '08-pas-vu-pas-pris': dict(name='Pas vu pas pris', svg='pas-vu-pas-pris-view.svg', layers='Calque 1', area='55.1,0,364.46,318.56', image='image1-3-0'),
    '09-droit-d-hauteur': dict(name="Droit d'hauteur", svg='droits-d-hauteur-view.svg', layers='Gauche|Droite|Centre', area='0,0,416.63,291.458',
                               image='image1-5-0-9-0-7-2', csv='09-droit-d-hauteur.csv', width=4200, no_pitches=['22bis']),
    '10-pointe-a-pitre': dict(name='Pointe à pitre', svg='point-a-pitre-view.svg', layers='Calque 1', area='79.95,0,263.525,318.047', image='image1',
                              csv='10-point-a-pitre.csv'),
    '11-la-forge': dict(name='La Forge', svg='la-forge-view.svg', layers='Calque 1', area='0,0,395.51,206.74', image='image1-2', csv='11-forge.csv',
                     description='Les autres secteurs du Châtelet sont sur la gauche ; la remontée sur le plateau se fait par la droite.'),
}

SITE_DESCRIPTION = """La falaise du Châtelet se situe dans le prolongement sud de la falaise de Bouilland, elle surplombe le hameau de **La Forge**.

**Attention :** le secteur « Angélus » est interdit du 15 février au 15 juin (panneaux au pied des voies).

### Accès

La falaise dispose de 3 possibilités d'accès :

1. Longer le pied des voies de la falaise de Bouilland et atteindre les premières voies du Châtelet par l’extrémité nord du secteur : 13 min depuis le parking jusqu’au secteur « Angélus ».
2. Du plateau, suivre le sentier qui part dans la forêt en direction de la Combe à la Vieille. Lorsque l’on sort de cette forêt, descendre par un sentier raide (peu évident à trouver) à l’extrémité sud du secteur : pratique pour grimper dans les secteurs « Pointe à pitre » et « Droit d’hauteur ».
3. De la Forge, remonter le sentier en diagonale qui atteint le plateau. Avant celui-ci (après avoir marché pendant environ 8 min et enjambé un gros tronc d’arbre), suivre une sente oblique sur la gauche qui rejoint le pied de la falaise à l’extrémité sud du Châtelet (on rejoint l’arrivée du sentier précédent) : pratique car retour très rapide en descente…
"""
SITE_APPROACH = "3 accès : par le pied de la falaise de Bouilland (13 min jusqu'à « Angélus »), par le plateau (sentier raide au sud) ou depuis La Forge."


def area(sp):
    return ['--area', sp['area']]


def run(argv):
    print('+', ' '.join(argv)); sys.stdout.flush()
    subprocess.run(argv, check=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--topo', required=True); ap.add_argument('--only', default='')
    ap.add_argument('--tol', default='2'); ap.add_argument('--no-photo', action='store_true')
    ap.add_argument('--report-dir', default='')
    a = ap.parse_args()
    site = os.path.join(a.topo, 'sites', 'chatelet')
    os.makedirs(os.path.join(site, 'images'), exist_ok=True); os.makedirs(os.path.join(site, 'sectors'), exist_ok=True)
    only = [x for x in a.only.split(',') if x]
    s2t = os.path.join(HERE, 'svg2topo.py')
    for slug, sp in SECTORS.items():
        if only and slug[:2] not in only:
            continue
        svg = os.path.join(SH, 'images/chatelet/svg', sp['svg'])
        if not a.no_photo:
            run([sys.executable, '-I', s2t, 'photo', '--svg', svg, *area(sp), '--width', str(sp.get('width', 3000)),
                 '--quality', '88', '--image-id', sp['image'], '--out', os.path.join(site, 'images', slug + '.jpg')])
        desc = os.path.join(site, 'images', '.desc-%s.md' % slug)
        open(desc, 'w', encoding='utf-8').write(sp.get('description', ''))
        out = os.path.join(site, 'sectors', slug + '.yaml')
        cmd = [sys.executable, '-I', s2t, 'sector', '--svg', svg, '--layers', sp['layers'], *area(sp),
               '--csv', os.path.join(SH, 'data/chatelet', sp.get('csv') or [f for f in os.listdir(os.path.join(SH, 'data/chatelet')) if f[:2] == slug[:2]][0]),
               '--name', sp['name'], '--photo-file', '../images/%s.jpg' % slug, '--credit', CREDIT,
               '--overrides', os.path.join(HERE, 'overrides', 'chatelet-%s.json' % slug), '--nodes', '--tol', a.tol,
               '--photo-width', str(sp.get('width', 3000)), '--description-file', desc, '--out', out]
        if a.report_dir:
            cmd += ['--report', os.path.join(a.report_dir, slug + '.json')]
        run(cmd)
        os.remove(desc)
        if sp.get('no_pitches'):   # « 8?,9a? » = deux issues d'un projet, pas deux longueurs
            import re
            t = open(out, encoding='utf-8').read()
            for n in sp['no_pitches']:
                t = re.sub(r'(  - num: "%s"\n(?:    .*\n)*?)    pitches:\n(?:      - .*\n)+' % re.escape(n), r'\1', t, count=1)
            open(out, 'w', encoding='utf-8').write(t)
        if sp.get('warning'):   # avertissement de secteur : inséré après le nom
            t = open(out, encoding='utf-8').read().split('\n', 1)
            open(out, 'w', encoding='utf-8').write(t[0] + '\nwarning: ' + sx.q(sp['warning']) + '\n' + t[1])
    if not only:
        run(['magick', os.path.join(SH, 'images/chatelet/main-view.jpg'), '-resize', '3000x>', '-quality', '88', os.path.join(site, 'images', 'panorama.jpg')])
    names = sorted(f for f in os.listdir(os.path.join(site, 'sectors')) if f.endswith('.yaml'))
    with open(os.path.join(site, 'site.yaml'), 'w', encoding='utf-8') as f:
        f.write('name: Le Châtelet\n')
        f.write('description: |\n' + ''.join(('  ' + l if l else '') + '\n' for l in SITE_DESCRIPTION.rstrip('\n').split('\n')))
        f.write('approach: ' + sx.q(SITE_APPROACH) + '\n')
        if os.path.exists(os.path.join(site, 'images', 'panorama.jpg')):
            f.write('panorama:\n  image: images/panorama.jpg\n  caption: Vue d\'ensemble du Châtelet et accès\n')
        f.write('sectors:\n' + ''.join('  - %s\n' % n for n in names))


if __name__ == '__main__':
    main()
