#!/bin/sh
# Initialisation de l'environnement de développement (service « init » de compose.yaml) :
# schéma, espace d'essai et comptes d'essai. Relancé à chaque démarrage ; rien n'est cassé.
set -eu
space=${TOPO_DEV_SPACE:-demo}
pw=${TOPO_DEV_PASSWORD:?TOPO_DEV_PASSWORD manquant}

# le stockage S3 accepte les connexions quelques secondes après son démarrage
for i in $(seq 1 60); do
  wget -q -O /dev/null "$TOPO_HOST_S3/" 2>/dev/null && break
  [ "$i" = 60 ] && { echo "S3 injoignable : $TOPO_HOST_S3" >&2; exit 1; }
  sleep 1
done

croquis-host migrate-db
croquis-host import "$space" /demo

# compte d'essai : adresse, nom, rôle, --admin (facultatif)
acct() {
  croquis-host user add "$1" "$2" ${4:-} >/dev/null 2>&1 || true   # déjà créé
  printf '%s\n' "$pw" | croquis-host user password "$1" >/dev/null
  croquis-host member add "$space" "$1" "$3" >/dev/null
}
acct admin@exemple.org "Admin du service" owner --admin
acct editeur@exemple.org "Éditrice" editor
acct lecteur@exemple.org "Lecteur" viewer
echo "prêt : $TOPO_HOST_URL (espace $space) · comptes admin@, editeur@, lecteur@exemple.org · mot de passe $pw"
