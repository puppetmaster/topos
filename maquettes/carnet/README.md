# Carnet de croix (maquette)

Une maquette pour décider si l'idée donne envie : un carnet de croix nourri par les topos croquis, hors ligne et sans
compte. Rien ici ne fait partie de croquis : ni le binaire, ni le format des topos, ni le site publié n'en dépendent.

## Essayer

```sh
python3 -m http.server 8000 --directory maquettes/carnet   # puis http://localhost:8000
```

« Voir un carnet déjà rempli » charge des croix fictives. Le hors ligne et l'installation demandent `localhost` ou HTTPS.

## Ce qu'elle montre

- Toucher une voie, choisir un style : deux gestes, et le tracé s'allume sur la photo.
- Le carnet par journée, avec la paroi et les voies du jour ; les voies à faire en pointillés ; les voies hors topo.
- Chaque croix garde une copie du nom, de la cotation et du lieu : elle reste lisible si le topo change ou disparaît.
- La sauvegarde dans un fichier JSON, et la reprise par fusion (une croix supprimée revient si on reprend une copie
  plus ancienne).

## Ce qu'elle simule

- Un seul topo, copié dans `demo/`. Le vrai carnet téléchargerait un fichier publié avec chaque site.
- L'identifiant des voies est encore leur numéro (`demo/mur-echauffement/voie-3`) : une renumérotation déplacerait les
  croix. Le vrai carnet demande un identifiant stable dans le format.
- Les données sont dans `localStorage` : assez pour des croix et des notes, pas pour des photos personnelles.

`demo/` se refait depuis la racine du dépôt :

```sh
go run ./cmd/croquis build --site -o /tmp/demo examples/demo
node maquettes/carnet/extraire.mjs /tmp/demo/site maquettes/carnet/demo demo "Topo de démonstration" "Falaise de démonstration"
```
