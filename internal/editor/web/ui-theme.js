'use strict';
/* Thème de l'interface : celui du système, clair, sombre ou « Topo 1955 » (ui-topo.css). Propre à l'appareil, sans effet
   sur le PDF ni sur le site du topo. Le serveur pose le choix sur <html data-ui> (uitheme.go) ; ce script, chargé dans
   l'en-tête de l'éditeur et de l'accueil, en déduit data-dark (couleurs sombres) avant le premier affichage. */
const UI_ROOT = document.documentElement, UI_DARK = window.matchMedia('(prefers-color-scheme: dark)');
function applyUI() {
  const t = UI_ROOT.dataset.ui;
  UI_ROOT.toggleAttribute('data-dark', t === 'dark' || (!t && UI_DARK.matches));
}
applyUI();
UI_DARK.addEventListener('change', applyUI);

// uiTheme : le thème choisi ('' : celui du système) ; uiThemes : [valeur, nom] de chacun.
const uiTheme = () => UI_ROOT.dataset.ui || '';
const uiThemes = () => [['', tr('Système')], ['light', tr('Clair')], ['dark', tr('Sombre')], ['topo', tr('Topo 1955')]];

// setUI : applique un thème tout de suite et le garde, sur cette machine ou dans un cookie (autre appareil, service hébergé).
function setUI(t) {
  if (t) UI_ROOT.dataset.ui = t; else delete UI_ROOT.dataset.ui;
  applyUI();
  for (const s of document.querySelectorAll('select.uisel')) /** @type {HTMLSelectElement} */ (s).value = t;
  const url = UI_ROOT.dataset.uiStore;
  if (!url) { document.cookie = 'croquis-ui=' + t + '; path=/; samesite=lax; max-age=' + (t ? 31536000 : 0); return; }
  fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Topo-Home': '1' }, body: JSON.stringify({ theme: t }) })
    .catch(() => { /* éditeur arrêté : le thème vaut pour cette page */ });
}

// uiSelect : le choix du thème (aide de l'éditeur, bas de l'accueil).
function uiSelect() {
  const sel = document.createElement('select');
  sel.className = 'uisel';
  sel.setAttribute('aria-label', tr('Thème de l\'interface'));
  sel.title = tr('Thème de l\'interface');
  for (const [v, name] of uiThemes()) {
    const o = document.createElement('option');
    o.value = v; o.textContent = name; o.selected = v === uiTheme();
    sel.append(o);
  }
  sel.addEventListener('change', () => setUI(sel.value));
  return sel;
}
document.addEventListener('DOMContentLoaded', () => {
  for (const box of document.querySelectorAll('[data-uibox]')) box.append(uiSelect());
});
