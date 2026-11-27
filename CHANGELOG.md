# Journal des modifications

Toutes les évolutions notables de topo. Format inspiré de [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/),
versions selon le [versionnage sémantique](https://semver.org/lang/fr/) : tant que la version est en 0.x, le format des
fichiers YAML peut encore évoluer d'une version mineure à l'autre (`topo migrate` convertit alors les topos existants).

Chaque PR qui change le comportement visible (format, PDF, site, éditeur, commandes) ajoute une ligne sous
« Non publié » ; à la publication d'une version, ces lignes passent sous son numéro.

## [Non publié]

### Ajouté
- Site : nouvel en-tête d'accueil (mosaïque des sites ou panorama, chiffres clés, boutons « Explorer » et PDF),
  palette « calcaire et ciel », motif de courbes de niveau, cartes avec titre sur la photo et plage de cotations.

### Corrigé
- Tracés et cotations de couleur claire (jaune, vert pomme, lilas, gris) : liseré foncé au lieu de blanc, sur le
  site, dans le PDF et dans l'éditeur.
- Site hors ligne : les pages, feuilles de style et scripts viennent d'abord du réseau ; une publication est visible
  dès la visite suivante (le cache ne sert plus qu'hors connexion ou si le réseau tarde).

## [0.1.2] - 2026-11-27

### Ajouté
- Test de non-régression de la mise en page du PDF (`TestPDFLayout`) : nombre de pages et pages peu remplies.

### Corrigé
- PDF : quand la table des sites tient sur la page de présentation, ses colonnes sont équilibrées ; les crédits ne
  partent plus seuls sur une page presque vide.

## [0.1.1] - 2026-11-27

### Corrigé
- Sécurité : Go 1.27.4 (faille GO-2026-6859 de `net/http`, qui touche `topo serve`).
- Éditeur : polices de l'interface servies en WOFF2 (elles manquaient sans polices installées sur la machine).
- Éditeur : Ctrl+S enregistre tout de suite (appelait une fonction inexistante).
- Site : les filtres par cotation de l'index n'interfèrent plus avec ceux d'une page de secteur (variables partagées).

### Ajouté
- Éditeur : version de topo et lien vers le code source dans l'aide « ? » (AGPL v3, article 13).
- `task js` : ESLint et contrôle de types TypeScript du JavaScript (éditeur, site, service worker), dans la CI.

## [0.1.0] - 2026-11-27

Première version publiée : tout ce qui a été construit du 23 au 27 novembre 2026.

### Format et modèle
- Topos décrits en données : `topo.yaml`, sites (`sites/<slug>/site.yaml`), secteurs, voies, photos, Markdown.
- Topos à plusieurs sites ; bibliothèque de sites partagés entre topos ; `topo migrate` pour convertir les anciens topos.
- Tracés à nœuds à poignées, relais typés, grandes voies (longueurs, halo, étiquettes), départ commun entre voies.
- Interdictions et avertissements (site, secteur, voie) en bandeau rouge.
- Annotations libres sur les photos et les panoramas : chemins, textes, pictogrammes, zones interdites avec période.

### PDF (Typst)
- Couverture générée, présentation, crédits, table des sites et des secteurs, index des voies, QR code d'accès.
- Pages remplies : photo et liste côte à côte pour les petits secteurs, listes resserrées ou réparties en « (suite) ».
- Pastilles placées sans chevauchement, nom de la voie écrit le long du tracé.

### Site web statique
- Pages d'accueil, de site et de secteur ; infobulle de voie, recherche, lecture hors ligne, accès GPS.
- Site léger : polices WOFF2, images dédoublonnées, précache ; PDF joint au site publié.
- Publication sur GitHub Pages (`task publish:pages`) ou par rsync, workflow de publication automatique modèle.

### Éditeur (`topo serve`)
- Édition complète dans le navigateur : sites, secteurs, voies, tracés, photos, apparence, aperçu PDF en direct.
- Enregistrement automatique, annuler / rétablir, renumérotation des voies, images de référence, tablette et téléphone.

### Outils et qualité
- Import des anciens topos Inkscape (`tools/shiroa`).
- CI : format, vet, tests (dont race, PDF avec Typst et Chromium headless), golangci-lint, govulncheck ; audits de sécurité.

### Licence
- Code sous GNU AGPL v3 ou ultérieure, thème par défaut sous MIT, licences des polices publiées avec le site.

[Non publié]: https://github.com/puppetmaster/topos/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/puppetmaster/topos/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/puppetmaster/topos/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/puppetmaster/topos/releases/tag/v0.1.0
