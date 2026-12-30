'use strict';
/* Thème de l'interface, propre à cet appareil (localStorage) : posé sur <html> avant le premier affichage. */
try {
  const t = localStorage.getItem('croquis:theme');
  if (t === 'topo') document.documentElement.dataset.ui = t;
} catch (e) { /* stockage refusé : apparence du système */ }
