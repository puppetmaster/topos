'use strict';
// Tests de web/mdser.js : lancé par mdser_node_test.go, qui envoie sur l'entrée standard des arbres produits par
// l'analyseur du site (site.MarkdownTree) et relit le Markdown réécrit pour le ré-analyser (aller-retour).
const S = require('../web/mdser.js');
const assert = require('assert');
const eq = (a, b, m) => assert.strictEqual(a, b, m);

// cas fixes
const t = x => ({ t: 't', x });
eq(S.toMarkdown([{ t: 'p', c: [t('Un '), { t: 'strong', c: [t('mot ')] }, t('fort.')] }]), 'Un **mot** fort.\n', 'espaces hors des marques');
eq(S.toMarkdown([{ t: 'h', l: 2, c: [t('Titre')] }, { t: 'p', c: [t('Texte')] }]), '## Titre\n\nTexte\n');
eq(S.toMarkdown([{ t: 'ul', c: [{ t: 'li', c: [t('a')] }, { t: 'li', c: [t('b')] }] }]), '- a\n- b\n');
eq(S.toMarkdown([{ t: 'ol', s: 3, c: [{ t: 'li', c: [t('a')] }, { t: 'li', c: [t('b')] }] }]), '3. a\n4. b\n');
eq(S.toMarkdown([{ t: 'p', c: [t('1. pas une liste * ni _ça_')] }]), '1\\. pas une liste \\* ni \\_ça\\_\n', 'échappements');
eq(S.toMarkdown([{ t: 'img', src: 'images/p.jpg', cap: 'Le mur' }]), '![Le mur](images/p.jpg)\n');
eq(S.toMarkdown([{ t: 'img', src: 'images/p.jpg', cap: 'Le mur', size: 'medium', pos: 'right' }]), '![Le mur](images/p.jpg){moyenne droite}\n', 'image réglée');
eq(JSON.stringify(S.imageOpts('Droite, PETITE')), JSON.stringify({ size: 'small', pos: 'right' }), 'réglage lu');
eq(JSON.stringify(S.imageOpts('large left')), JSON.stringify({ size: 'large', pos: 'left' }), 'réglage en anglais');
eq(S.toMarkdown([{ t: 'p', c: [{ t: 'a', href: 'https://ex.org/a b', c: [t('lien')] }] }]), '[lien](https://ex.org/a%20b)\n');
eq(S.toMarkdown([{ t: 'p', c: [] }, { t: 'p', c: [t(' ')] }]), '', 'paragraphes vides');
eq(S.toMarkdown([t('texte nu'), { t: 'p', c: [t('suite')] }]), 'texte nu\n\nsuite\n', 'texte hors paragraphe');
// alignement : blocs voisins de même sens regroupés ; un autre sens ouvre un autre passage
eq(S.toMarkdown([{ t: 'h', l: 2, a: 'center', c: [t('T')] }, { t: 'p', a: 'center', c: [t('a')] }, { t: 'p', a: 'right', c: [t('b')] }, { t: 'p', c: [t('c')] }]),
  '::: center\n## T\n\na\n:::\n\n::: right\nb\n:::\n\nc\n', 'alignements');
eq(S.toMarkdown([{ t: 'al', x: 'justify', c: [{ t: 'p', c: [t('j')] }] }]), '::: justify\nj\n:::\n', 'arbre du site (al)');

// aller-retour : arbres reçus sur l'entrée standard -> Markdown (JSON sur la sortie)
let input = '';
process.stdin.on('data', d => { input += d; });
process.stdin.on('end', () => {
  const trees = input.trim() ? JSON.parse(input) : [];
  process.stdout.write(JSON.stringify(trees.map(tr => S.toMarkdown(tr))));
});
