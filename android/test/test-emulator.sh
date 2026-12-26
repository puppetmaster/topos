#!/usr/bin/env bash
# Essai de l'application sur un émulateur (ou un appareil) joint par adb : APK de débogage, construit
# pour l'ABI de l'émulateur (x86_64 en CI : TOPO_ABI=x86_64, voir native-libs.sh et le workflow android).
#   android/test/test-emulator.sh <apk> [dossier des journaux et captures]
# Vérifie :
#   1. démarrage : l'éditeur (libtopo.so serve --app) annonce TOPO_READY et sa page s'affiche dans la WebView ;
#   2. reprise : le moteur de la page plante (Page.crash par DevTools) ; MainActivity.onRenderProcessGone
#      recrée la WebView et rouvre la page, sans redémarrer l'application ni l'éditeur ;
#   3. arrière-plan (navigateur devant) : l'application, l'éditeur et leur service au premier plan restent en vie, sans
#      dépendre des services Google Play (polices) ;
#   4. retour d'une connexion (fr.topos.app://oauth) : transmis à l'éditeur, application ouverte ou fermée (ici un
#      retour inconnu, que l'éditeur refuse : réponse 400).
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
  # la cause, lisible sans télécharger l'artefact : processus présents, raisons d'arrêt gardées par Android, journal
  {
    echo "processus : attendu ${app:-?}, présent $(adb shell pidof "$pkg" 2>&1 || true) ; éditeur : attendu ${srv:-?}, présent $(server_pid || true)"
    adb shell dumpsys activity exit-info "$pkg" 2>&1 | head -60 || true
    grep -E "croquis|FATAL|Fatal signal|DEBUG  |AndroidRuntime|chromium|lowmemorykiller|Zygote|ActivityManager.*($pkg|Killing|died)" "$out/logcat.txt" | tail -120 || true
  } >&2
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

# TEMPORAIRE : quelle page fait dépendre une WebView des polices de Google Play ?
essai_polices() {
  local sh=org.chromium.webview_shell html
  adb shell pm path "$sh" || { echo "essai : pas de $sh"; adb shell pm list packages | grep -i -E "webview|browser|chrome"; return 0; }
  adb shell cmd package query-activities --brief -p "$sh" 2>/dev/null | head || true
  while IFS='|' read -r nom html; do
    adb shell am force-stop "$sh"; sleep 1
    adb shell am start -W -n "$sh/.WebViewBrowserActivity" -a android.intent.action.VIEW -d "'data:text/html;charset=utf-8;base64,$(printf '<meta charset=utf-8><body>%s' "$html" | base64 -w0)'" </dev/null | grep -iE "error|status" || true
    sleep 5
    echo "essai $nom : $(adb shell dumpsys activity processes "$sh" </dev/null | grep -cE 'FontsProvider->[0-9]+:'"$sh" || true) lien(s) ; pid $(adb shell pidof "$sh" </dev/null || true)"
    adb exec-out screencap -p > "$out/essai-$nom.png" </dev/null || true
  done <<'FIN'
vide|
texte|bonjour
coche|bonjour ✓
fleche|bonjour ↗
attention|bonjour ⚠
crayon|bonjour ✎
drapeau|bonjour 🧗
local|<style>@font-face{font-family:A;src:local("Open Sans")}</style><p style="font-family:A">bonjour
vide2|
FIN
}
step "essai polices"
essai_polices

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

step "arrière-plan"
adb shell input keyevent KEYCODE_HOME
sleep 15
[ "$(adb shell pidof "$pkg")" = "$app" ] || fail "l'application ne survit pas à l'arrière-plan"
[ "$(server_pid)" = "$srv" ] || fail "l'éditeur ne survit pas à l'arrière-plan"
adb shell dumpsys activity services "$pkg" > "$out/services.txt"
grep -q "isForeground=true" "$out/services.txt" || fail "pas de service au premier plan (voir $out/services.txt)"

# Android arrête aussi l'application quand s'arrête un autre processus dont elle utilise un fournisseur de contenu
# (« depends on provider … in dying proc »). Une police cherchée par local() dans une feuille de style suffit : la WebView
# la demande aux services Google Play, qui s'arrêtent à chacune de leurs mises à jour.
adb shell dumpsys activity processes "$pkg" > "$out/processus.txt"
grep -n "ProcessRecord{\|Provider" "$out/processus.txt" | head -40 || true # quel processus, quels fournisseurs
if grep -q "FontsProvider" "$out/processus.txt"; then fail "l'application dépend des polices des services Google Play"; fi

step "retour d'une connexion"
back="am start -W -a android.intent.action.VIEW -c android.intent.category.BROWSABLE -d 'fr.topos.app://oauth?code=x&state=y'"
returns() { grep -c "croquis.*\(retour de connexion : réponse\|sign-in return: response\) 400" "$out/logcat.txt" || true; }
wait_returns() {
  for _ in $(seq "$2"); do
    [ "$(returns)" -ge "$1" ] && return 0
    sleep 1
  done
  return 1
}
adb shell "$back"
wait_returns 1 30 || fail "retour non transmis à l'éditeur ouvert"
[ "$(adb shell pidof "$pkg")" = "$app" ] || fail "l'application a redémarré au retour"
adb shell am force-stop "$pkg"
sleep 2
adb shell "$back"
wait_returns 2 120 || fail "retour non transmis après la fermeture de l'application"
grep -q "croquis.*\(arrêt précédent\|previous stop\)" "$out/logcat.txt" || fail "raison de l'arrêt précédent absente du journal"
grep "croquis.*\(arrêt précédent\|previous stop\)" "$out/logcat.txt"
# raison 10 (REASON_USER_REQUESTED) : le « force-stop » ci-dessus, pas la fin du moteur de la page
grep -q 'croquis.*\(arrêt précédent.*raison\|previous stop.*reason\) 10,' "$out/logcat.txt" || fail "raison de l'arrêt précédent inattendue"
if grep -q "FATAL EXCEPTION" "$out/logcat.txt"; then fail "exception fatale dans le journal"; fi
adb exec-out screencap -p > "$out/reprise.png"

echo "OK : démarrage, reprise après plantage du moteur de la page, arrière-plan, retour de connexion"
