#!/usr/bin/env bash
# Essai de l'application sur un émulateur (ou un appareil) joint par adb : APK de débogage, construit
# pour l'ABI de l'émulateur (x86_64 en CI : TOPO_ABI=x86_64, voir native-libs.sh et le workflow android).
#   android/test/test-emulator.sh <apk> [dossier des journaux et captures]
# Vérifie :
#   1. démarrage : l'éditeur (libtopo.so serve --app) annonce TOPO_READY et sa page s'affiche dans la WebView ;
#   2. reprise : le moteur de la page plante (Page.crash par DevTools) ; MainActivity.onRenderProcessGone
#      recrée la WebView et rouvre la page, sans redémarrer l'application ni l'éditeur.
# Prérequis : adb, node 22 ; l'appareil n'a pas de données de fr.topos.app à garder (réinstallée).
set -euo pipefail

apk=${1:?usage : test-emulator.sh <apk> [dossier]}
out=${2:-android-test}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
pkg=fr.topos.app
dir=/storage/emulated/0/Documents/croquis-essai-ci # dossier propre aux essais, vidé à chaque lancement
port=9222
mkdir -p "$out"

step() { echo "· $*"; }
fail() {
  echo "ÉCHEC : $*" >&2
  adb exec-out screencap -p > "$out/echec.png" 2>/dev/null || true
  exit 1
}
# attend une ligne du journal de l'application (étiquette croquis) contenant $1
wait_log() {
  local what=$1 seconds=$2
  for _ in $(seq "$seconds"); do
    grep -q -- "$what" "$out/logcat.txt" && return 0
    sleep 1
  done
  return 1
}
server_pid() { adb shell ps -A -o PID,ARGS | awk '/libtopo\.so serve/ {print $1; exit}'; }

step "installation"
adb uninstall "$pkg" >/dev/null 2>&1 || true
adb install -g "$apk" # -g : autorisations d'exécution (notifications) données
# accès à tous les fichiers (sinon : écran des réglages) et dossier des topos déjà choisi (sinon : sélecteur)
adb shell appops set "$pkg" MANAGE_EXTERNAL_STORAGE allow
adb shell rm -rf "$dir"
adb shell mkdir -p "$dir"
printf '%s' "<?xml version='1.0' encoding='utf-8' standalone='yes' ?><map><string name=\"dir\">$dir</string><boolean name=\"askedNotif\" value=\"true\" /></map>" |
  adb shell run-as "$pkg" sh -c "'mkdir -p shared_prefs && cat > shared_prefs/topo.xml'"

adb logcat -c
adb logcat -v time > "$out/logcat.txt" 2>&1 &
logcat=$!
trap 'kill $logcat 2>/dev/null || true; adb forward --remove-all 2>/dev/null || true' EXIT

step "démarrage"
adb shell am start -W -n "$pkg/.MainActivity"
wait_log "croquis.*éditeur prêt" 120 || fail "pas de TOPO_READY en 120 s (voir $out/logcat.txt)"
grep "croquis.*éditeur prêt" "$out/logcat.txt"
app=$(adb shell pidof "$pkg") || fail "processus de l'application introuvable"
srv=$(server_pid)
[ -n "$srv" ] || fail "processus de l'éditeur (libtopo.so) introuvable"
echo "application : $app, éditeur : $srv"

adb forward "tcp:$port" "localabstract:webview_devtools_remote_$app" >/dev/null
first=$(node "$here/cdp.mjs" "$port" page 120) || fail "page de l'éditeur non affichée"
echo "$first"
adb exec-out screencap -p > "$out/demarrage.png"

step "reprise après plantage du moteur de la page"
node "$here/cdp.mjs" "$port" crash
wait_log "croquis.*\(moteur de la page arrêté\|page engine stopped\)" 30 || fail "onRenderProcessGone non appelé"
grep "croquis.*\(moteur de la page arrêté\|page engine stopped\)" "$out/logcat.txt"
second=$(node "$here/cdp.mjs" "$port" page 60) || fail "page non rouverte après le plantage"
echo "$second"
[ "$(grep '^id=' <<<"$first")" != "$(grep '^id=' <<<"$second")" ] || fail "même page qu'avant le plantage"
[ "$(adb shell pidof "$pkg")" = "$app" ] || fail "l'application a redémarré"
[ "$(server_pid)" = "$srv" ] || fail "l'éditeur a redémarré"
if grep -q "FATAL EXCEPTION" "$out/logcat.txt"; then fail "exception fatale dans le journal"; fi
adb exec-out screencap -p > "$out/reprise.png"

echo "OK : démarrage et reprise après plantage du moteur de la page"
