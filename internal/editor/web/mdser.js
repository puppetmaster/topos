'use strict';
/* Éditeur visuel des textes longs — fonctions pures, sans DOM (testées avec node, voir mdser_node_test.go).

   Le texte vit sous forme d'arbre au format de /api/markdown (internal/render/site/mdjson.go : MDNode) :
   { t: 'p' | 'h' (l : niveau) | 'ul' | 'ol' (s : début) | 'li' | 'bq' | 'pre' (x) | 'hr' | 'br' | 't' (x) | 'em' |
   'strong' | 'code' (x) | 'a' (href ou to) | 'al' (x : sens d'alignement), c : enfants }, plus { t: 'img', src, cap }
   pour une image seule sur sa ligne (pages des sites). Un bloc relu de la zone éditée porte son alignement en
   a ('center' | 'right' | 'justify' | 'left') : les blocs voisins de même alignement s'écrivent dans un seul
   passage « ::: sens » … « ::: » (voir internal/render/site/mdalign.go). L'éditeur visuel affiche cet arbre ; MdSer.toMarkdown le réécrit en Markdown, dans
   le sous-ensemble que le site et le PDF savent afficher. MdSer.fromElement (avec un DOM) relit la zone éditée. */
const MdSer = (() => {
  const BLOCK = new Set(['p', 'h', 'ul', 'ol', 'bq', 'pre', 'hr', 'img', 'al']);
  const ALIGNS = new Set(['center', 'right', 'justify', 'left']);

  // ----- texte en ligne -----
  // échappe ce qui serait pris pour de la mise en forme
  const escText = s => s.replace(/\\/g, '\\\\').replace(/([*_`[\]<])/g, '\\$1');
  function inline(nodes) {
    let out = '';
    for (const n of nodes || []) {
      switch (n.t) {
        case 't': out += escText((n.x || '').replace(/\s*\n\s*/g, ' ')); break;
        case 'br': out += '\\\n'; break;
        case 'code': { const x = n.x || ''; const f = x.includes('`') ? '``' : '`'; out += f + (x.startsWith('`') ? ' ' : '') + x + (x.endsWith('`') ? ' ' : '') + f; break; }
        case 'strong': case 'em': {
          const mark = n.t === 'strong' ? '**' : '*';
          const body = inline(n.c);
          if (!body.trim()) { out += body; break; }
          // les espaces restent hors des marques (« ** gras** » ne serait pas du gras)
          const lead = body.match(/^\s*/)[0], trail = body.match(/\s*$/)[0];
          out += lead + mark + body.trim() + mark + trail;
          break;
        }
        case 'a': {
          const href = n.href || n.to || '';
          const body = inline(n.c);
          out += href ? '[' + body + '](' + href.replace(/[()\s]/g, c => encodeURIComponent(c)) + ')' : body;
          break;
        }
        default: out += inline(n.c); // type inconnu en ligne : son contenu
      }
    }
    return out;
  }
  // un début de ligne qui serait pris pour un bloc (titre, liste, citation, séparateur) est échappé
  const escLineStart = s => s.replace(/^(\s*)(?:([#>+-])|(\d+)([.)]))(?=\s|$)/, (m, sp, sym, num, dot) => sp + (sym ? '\\' + sym : num + '\\' + dot));

  // ----- blocs -----
  function blocks(nodes, depth) {
    const parts = [];
    let pend = []; // texte en ligne au niveau des blocs : regroupé en paragraphe
    const flush = () => { if (pend.length) { const s = inline(pend).trim(); if (s) parts.push(escLineStart(s)); pend = []; } };
    const list = nodes || [];
    for (let i = 0; i < list.length; i++) {
      const n = list[i];
      if (!BLOCK.has(n.t) && n.t !== 'li') { pend.push(n); continue; }
      flush();
      if (depth === 0 && n.a && ALIGNS.has(n.a)) {
        // blocs voisins de même alignement : un seul passage « ::: sens »
        const run = [];
        while (i < list.length && list[i].a === n.a && BLOCK.has(list[i].t)) { run.push({ ...list[i], a: undefined }); i++; }
        i--;
        const s = blocks(run, depth);
        if (s) parts.push('::: ' + n.a + '\n' + s + '\n:::');
        continue;
      }
      const s = block(n, depth);
      if (s !== '') parts.push(s);
    }
    flush();
    return parts.join('\n\n');
  }
  function block(n, depth) {
    switch (n.t) {
      case 'p': { const s = inline(n.c).trim(); return s ? escLineStart(s) : ''; }
      case 'h': { const s = inline(n.c).trim(); return s ? '#'.repeat(Math.min(6, Math.max(1, n.l || 2))) + ' ' + s : ''; }
      case 'hr': return '---';
      case 'pre': return '```\n' + (n.x || '').replace(/\n$/, '') + '\n```';
      case 'img': return '![' + (n.cap || '').replace(/[[\]]/g, '') + '](' + n.src + ')' + optsText(n.size, n.pos);
      case 'al': { const s = blocks(n.c, depth + 1); return s && ALIGNS.has(n.x) ? '::: ' + n.x + '\n' + s + '\n:::' : s; }
      case 'bq': { const s = blocks(n.c, depth); return s ? s.split('\n').map(l => (l ? '> ' + l : '>')).join('\n') : ''; }
      case 'ul': case 'ol': {
        const items = (n.c || []).filter(li => li.t === 'li');
        let k = n.s || 1;
        const lines = items.map(li => {
          const mark = n.t === 'ul' ? '- ' : (k++) + '. ';
          const body = blocks(li.c, depth + 1).replace(/\n\n+/g, '\n') || '';
          const pad = ' '.repeat(mark.length);
          return mark + body.split('\n').map((l, i) => (i === 0 || !l ? l : pad + l)).join('\n');
        });
        return lines.join('\n');
      }
      case 'li': return blocks(n.c, depth);
      default: return inline(n.c);
    }
  }
  // Markdown du document (texte final terminé par un saut de ligne, vide si rien)
  function toMarkdown(tree) {
    const s = blocks(tree, 0).replace(/\n{3,}/g, '\n\n').trim();
    return s ? s + '\n' : '';
  }

  // ----- relecture de la zone éditée (DOM du navigateur) -----
  // Toute balise est ramenée au sous-ensemble : B -> strong, I -> em, DIV -> p, SPAN / FONT… -> leur contenu.
  const HEAD = { H1: 1, H2: 2, H3: 3, H4: 4, H5: 5, H6: 6 };
  function fromElement(root) {
    // alignement d'un bloc de premier niveau (data-align posé par l'éditeur)
    const aligned = (node, out) => {
      const a = node.parentNode === root && node.dataset && ALIGNS.has(node.dataset.align) ? node.dataset.align : '';
      if (a) for (const b of out) if (BLOCK.has(b.t)) b.a = a;
      return out;
    };
    const kids = el => [...el.childNodes].flatMap(n => (n.nodeType === 1 ? aligned(n, conv(n)) : conv(n))).filter(Boolean);
    function conv(node) {
      if (node.nodeType === 3) return node.nodeValue ? [{ t: 't', x: node.nodeValue.replace(/\u00a0/g, ' ') }] : [];
      if (node.nodeType !== 1) return [];
      const tag = node.tagName;
      if (node.dataset && node.dataset.src) return [{ t: 'img', src: node.dataset.src, cap: node.dataset.cap || '', size: node.dataset.size || '', pos: node.dataset.pos || '' }];
      if (HEAD[tag]) return [{ t: 'h', l: HEAD[tag], c: kids(node) }];
      switch (tag) {
        case 'P': case 'DIV': {
          // le navigateur peut mettre une liste ou une citation DANS un paragraphe (<p><ul>…</ul></p>) : découpé
          const ks = kids(node);
          if (!ks.some(k => BLOCK.has(k.t))) return [{ t: 'p', c: ks }];
          const out = [];
          let run = [];
          const flush = () => { if (run.length) { out.push({ t: 'p', c: run }); run = []; } };
          for (const k of ks) { if (BLOCK.has(k.t)) { flush(); out.push(k); } else run.push(k); }
          flush();
          return out;
        }
        case 'UL': return [{ t: 'ul', c: kids(node).filter(k => k.t === 'li') }];
        case 'OL': return [{ t: 'ol', s: +node.getAttribute('start') || 1, c: kids(node).filter(k => k.t === 'li') }];
        case 'LI': return [{ t: 'li', c: kids(node) }];
        case 'BLOCKQUOTE': return [{ t: 'bq', c: kids(node) }];
        case 'PRE': return [{ t: 'pre', x: node.textContent }];
        case 'HR': return [{ t: 'hr' }];
        case 'BR': return node.parentNode && node.parentNode.lastChild === node ? [] : [{ t: 'br' }]; // <br> final d'un bloc : rien
        case 'STRONG': case 'B': return [{ t: 'strong', c: kids(node) }];
        case 'EM': case 'I': return [{ t: 'em', c: kids(node) }];
        case 'CODE': return [{ t: 'code', x: node.textContent }];
        case 'A': return [{ t: 'a', href: node.dataset.href || node.getAttribute('href') || '', c: kids(node) }];
        case 'SCRIPT': case 'STYLE': case 'TEMPLATE': return [];
        default: return kids(node);
      }
    }
    return kids(root);
  }
  // Réglage d'une image de page ({moyenne droite}) : même lecture que le modèle (internal/model/pages.go, ImageOpts)
  const SIZE_W = { petite: 'small', petit: 'small', small: 'small', moyenne: 'medium', moyen: 'medium', medium: 'medium', grande: 'large', grand: 'large', large: 'large' };
  const POS_W = { gauche: 'left', left: 'left', centre: 'center', 'centrée': 'center', centree: 'center', center: 'center', milieu: 'middle', middle: 'middle', droite: 'right', right: 'right' };
  function imageOpts(s) {
    let size = '', pos = '';
    for (const w of String(s || '').toLowerCase().split(/[\s,.]+/)) { if (SIZE_W[w]) size = SIZE_W[w]; if (POS_W[w]) pos = POS_W[w]; }
    return { size, pos };
  }
  const SIZE_FR = { small: 'petite', medium: 'moyenne', large: 'grande' }, POS_FR = { left: 'gauche', center: 'centre', middle: 'milieu', right: 'droite' };
  function optsText(size, pos) {
    const w = [SIZE_FR[size], POS_FR[pos]].filter(Boolean);
    return w.length ? '{' + w.join(' ') + '}' : '';
  }
  return { toMarkdown, fromElement, inline, imageOpts, optsText, BLOCK };
})();
if (typeof module !== 'undefined') module.exports = MdSer;
