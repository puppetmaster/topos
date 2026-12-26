// Tire les données de la maquette d'un site construit par « croquis build --site ».
// Usage : node extraire.mjs <dossier du site> <dossier de sortie> <id du topo> <titre> <falaise>
// Provisoire : dans le vrai carnet, croquis publierait ce fichier lui-même, avec un identifiant stable par voie.
import { readFileSync, readdirSync, writeFileSync, copyFileSync, mkdirSync } from 'node:fs';
import { join, basename } from 'node:path';

const [site, sortie, id, titre, falaise] = process.argv.slice(2);
if (!falaise) { console.error('usage : node extraire.mjs <site> <sortie> <id> <titre> <falaise>'); process.exit(1); }

const texte = s => s.replace(/<[^>]+>/g, '').replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(+n))
  .replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&').trim();
const un = (s, re) => { const m = re.exec(s); return m ? m[1] : ''; };
mkdirSync(sortie, { recursive: true });

const secteurs = readdirSync(join(site, 'secteurs')).filter(f => f.endsWith('.html')).sort().map(f => {
  const html = readFileSync(join(site, 'secteurs', f), 'utf8');
  const slug = basename(f, '.html');
  const [, src, l, h] = /<img src="\.\.\/([^"]+)"[^>]*? width="(\d+)" height="(\d+)"[^>]*fetchpriority/.exec(html);
  copyFileSync(join(site, src), join(sortie, basename(src)));
  const voies = html.split('<li class="route').slice(1).map(li => {
    const ancre = un(li, / id="([^"]+)"/), couleur = un(li, /--c:(#\w+)/);
    const g = un(html, new RegExp(`<g class="line[^>]*data-route="${ancre}"[^>]*>(.*?)</g>`));
    const pastille = new RegExp(`class="badge[^>]*data-route="${ancre}"[^>]*left:([\\d.]+)%;top:([\\d.]+)%`).exec(html);
    const cotes = [...li.matchAll(/class="grade" style="--c:(#\w+)[^>]*>([^<]+)</g)];
    return {
      id: `${id}/${slug}/${ancre}`,
      num: texte(un(li, /class="route-num">([^<]*)/)), nom: texte(un(li, /class="route-name">(.*?)<\/h2>/)),
      cotation: texte((cotes.find(c => c[1] === couleur) || cotes[0])[2]),
      longueurs: cotes.length > 1 ? cotes.map(c => texte(c[2])) : undefined,
      metres: parseInt(un(li, /class="route-meta">([^<]*)/)) || undefined,
      texte: texte(un(li, /class="route-desc">(.*?)<\/p>/s)) || undefined,
      couleur, encre: un(li, /--t:(#\w+)/),
      traces: [...g.matchAll(/class="stroke[^"]*"(?: style="--c:(#\w+)[^"]*")? d="([^"]+)"/g)].map(m => ({ c: m[1] || couleur, d: m[2] })),
      pastille: [+pastille[1], +pastille[2]],
    };
  });
  return { slug, nom: texte(un(html, /<h1>(.*?)<\/h1>/)), photo: basename(src), l: +l, h: +h, vue: un(html, /class="overlay" viewBox="([^"]+)"/), voies };
});
writeFileSync(join(sortie, 'topo.json'), JSON.stringify({ id, titre, falaise, secteurs }, null, 1) + '\n');
console.log(secteurs.map(s => `${s.nom} : ${s.voies.length} voies`).join('\n'));
