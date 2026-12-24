// Traduction de l'interface (chargé en premier par chaque page). Le serveur (/_edit/i18n.js)
// fait précéder ce fichier du catalogue de la langue de la requête : window.I18N = { lang, cat }.
// Le texte français est la clé (tr avec « Enregistrer » donne « Save » en anglais) ; {0}, {1}…
// sont les arguments suivants. Pluriel : trn avec n, le singulier, le pluriel, puis les arguments.
// Catalogues : internal/i18n/locales/<langue>/web.json.

const I18N = /** @type {{ lang: string, langs: {code: string, name: string}[], cat: Record<string, string|string[]> }} */ (window['I18N'] || { lang: 'fr', langs: [], cat: {} });

// LANG : langue de l'interface ; LOCALE : pour Intl et toLocaleString.
const LANG = I18N.lang;
const LOCALE = LANG === 'fr' ? 'fr-FR' : LANG;

// decimal : un nombre écrit avec la virgule décimale en français, le point ailleurs.
const decimal = x => (LANG === 'fr' ? String(x).replace('.', ',') : String(x));

const i18nFill = (s, a) => (a.length ? s.replace(/\{(\d+)\}/g, (m, i) => (i < a.length ? String(a[i]) : m)) : s);

// i18nPlural : la forme du pluriel de n dans lang (règles CLDR simplifiées, comme internal/i18n).
const i18nPlural = (lang, n) => {
  n = Math.abs(n);
  if (lang === 'fr' || lang === 'pt') return n <= 1 ? 0 : 1;
  return n === 1 ? 0 : 1;
};

function tr(key, ...args) {
  const v = I18N.cat[key];
  return i18nFill(typeof v === 'string' ? v : Array.isArray(v) ? v[0] : key, args);
}

// trh : comme tr, mais les arguments sont des nœuds DOM (ou du texte) ; renvoie un tableau à donner à h().
function trh(key, ...args) {
  return tr(key).split(/(\{\d+\})/).map(p => { const m = /^\{(\d+)\}$/.exec(p); return m && +m[1] < args.length ? args[+m[1]] : p; }).filter(p => p !== '');
}

function trn(n, one, other, ...args) {
  const v = I18N.cat[one];
  const s = Array.isArray(v) ? v[Math.min(i18nPlural(LANG, n), v.length - 1)] : (i18nPlural('fr', n) === 0 ? one : other);
  return i18nFill(s, args);
}

// setLang : change la langue de l'interface (cookie lu par le serveur) et recharge la page.
function setLang(lang) {
  document.cookie = 'croquis-lang=' + encodeURIComponent(lang) + '; path=/; max-age=31536000; samesite=lax';
  location.reload();
}

// langName : le nom d'une langue dans cette langue (« English »), ou son code.
const langName = code => { const l = I18N.langs.find(x => x.code === code); return l ? l.name : code; };

// langSelect : le choix de la langue de l'interface (une liste ; rien s'il n'y a qu'une langue).
function langSelect() {
  if (I18N.langs.length < 2) return null;
  const sel = document.createElement('select');
  sel.className = 'langsel';
  sel.setAttribute('aria-label', tr('Langue de l\'interface'));
  sel.title = tr('Langue de l\'interface');
  for (const l of I18N.langs) {
    const o = document.createElement('option');
    o.value = l.code; o.textContent = l.name; o.selected = l.code === LANG;
    sel.append(o);
  }
  sel.addEventListener('change', () => setLang(sel.value));
  return sel;
}

// pages statiques : [data-langbox] reçoit le choix de la langue
document.addEventListener('DOMContentLoaded', () => {
  for (const box of document.querySelectorAll('[data-langbox]')) { const s = langSelect(); if (s) box.append(s); }
});

