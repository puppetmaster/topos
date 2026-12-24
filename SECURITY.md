# Politique de sécurité

## Signaler une faille

Ne publiez pas de faille dans une issue, une discussion ou une PR publique.

Utilisez le signalement privé de GitHub : onglet **Security** du dépôt, puis **Report a vulnerability**. Indiquez la
version (`croquis version` ou le commit), les étapes pour reproduire et l'effet obtenu. Nous accusons réception sous
7 jours et publions un correctif, puis un avis de sécurité, dès que possible.

## Versions suivies

Seule la dernière version publiée (et `main`) reçoit les correctifs de sécurité.

## Modèle de menace

croquis est un outil local mono-utilisateur : les topos et thèmes reçus d'autrui ne sont pas de confiance, l'éditeur
`croquis serve` écoute sur `127.0.0.1` par défaut. Le détail (chemins confinés, CSP, jeton de l'éditeur hors loopback,
limites des images, Typst sans réseau, connexion aux hébergeurs) est dans le guide
[Sécurité](docs/guide/securite.md) ; les audits passés sont dans [docs/](docs/).
