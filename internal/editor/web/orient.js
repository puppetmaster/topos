'use strict';
/* Orientation d'un secteur — fonctions pures, sans DOM (testées avec node, voir orient_node_test.go).

   Même lecture que le site (internal/render/site/compass.go, parseOrientation) : un texte libre (« Ouest »,
   « S/SE », « sud-est », « NNE ») donne des directions parmi les huit de la rose (n, ne, e, se, s, sw, w, nw).
   Les deux lectures partagent leurs cas de test (internal/render/site/testdata/orient_cases.json). */
const Orient = (() => {
  const DIRS = ['n', 'ne', 'e', 'se', 's', 'sw', 'w', 'nw'];
  // écriture courte en français (celle des suggestions du champ) et nom en clair
  const SHORT = { n: 'N', ne: 'NE', e: 'E', se: 'SE', s: 'S', sw: 'SO', w: 'O', nw: 'NO' };
  const NAME = { n: 'Nord', ne: 'Nord-Est', e: 'Est', se: 'Sud-Est', s: 'Sud', sw: 'Sud-Ouest', w: 'Ouest', nw: 'Nord-Ouest' };

  // remplacement façon strings.NewReplacer : à chaque position, le premier motif de la liste qui correspond
  const replacer = pairs => {
    const map = new Map();
    for (let i = 0; i < pairs.length; i += 2) if (!map.has(pairs[i])) map.set(pairs[i], pairs[i + 1]);
    const re = new RegExp([...map.keys()].map(k => k.replace(/[.*+?^${}()|[\]\\-]/g, '\\$&')).join('|'), 'g');
    return s => s.replace(re, m => map.get(m));
  };
  const accents = replacer(['é', 'e', 'è', 'e', 'ê', 'e', 'ë', 'e', 'à', 'a', 'â', 'a', 'ô', 'o', 'ö', 'o', 'ù', 'u', 'û', 'u', 'ü', 'u', 'î', 'i', 'ï', 'i']);
  const compound = replacer([
    'nord-est', ' ne ', 'nord est', ' ne ', 'nordest', ' ne ', 'nord-ouest', ' nw ', 'nord ouest', ' nw ', 'nordouest', ' nw ',
    'sud-est', ' se ', 'sud est', ' se ', 'sudest', ' se ', 'sud-ouest', ' sw ', 'sud ouest', ' sw ', 'sudouest', ' sw ',
    'north-east', ' ne ', 'north east', ' ne ', 'northeast', ' ne ', 'north-west', ' nw ', 'north west', ' nw ', 'northwest', ' nw ',
    'south-east', ' se ', 'south east', ' se ', 'southeast', ' se ', 'south-west', ' sw ', 'south west', ' sw ', 'southwest', ' sw ']);
  // « ouest » avant « est », qu'il contient
  const words = replacer(['ouest', ' w ', 'nord', ' n ', 'sud', ' s ', 'est', ' e ', 'north', ' n ', 'south', ' s ', 'east', ' e ', 'west', ' w ']);
  const ONE = { n: 'n', e: 'e', s: 's', o: 'w', w: 'w' };
  const TWO = { ne: 'ne', se: 'se', so: 'sw', sw: 'sw', no: 'nw', nw: 'nw' };

  // Directions d'une orientation écrite librement, dans l'ordre du texte, sans doublon ; [] si rien n'est reconnu.
  function parse(s) {
    const t = words(compound(accents(String(s == null ? '' : s).toLowerCase())));
    const out = [];
    const add = d => { if (!out.includes(d)) out.push(d); };
    for (const tok of t.split(/[^a-z]+/)) {
      if (ONE[tok]) add(ONE[tok]);
      else if (TWO[tok]) add(TWO[tok]);
      else if (tok.length === 3 && ONE[tok[0]] && TWO[tok.slice(1)]) { add(ONE[tok[0]]); add(TWO[tok.slice(1)]); }
    }
    return out;
  }
  // Texte d'un ensemble de directions, dans l'ordre de la rose : « S, SE ».
  const format = dirs => DIRS.filter(d => dirs.includes(d)).map(d => SHORT[d]).join(', ');
  // Clic sur une direction : ajoutée ou retirée. Un texte non reconnu (« variable ») est remplacé.
  function toggle(text, dir) {
    const cur = parse(text);
    return format(cur.includes(dir) ? cur.filter(d => d !== dir) : [...cur, dir]);
  }
  // Texte non vide dont aucune direction n'est reconnue (affiché tel quel sur le site, sans rose).
  const unknown = text => String(text || '').trim() !== '' && parse(text).length === 0;

  return { DIRS, SHORT, NAME, parse, format, toggle, unknown };
})();
if (typeof module !== 'undefined') module.exports = Orient;
