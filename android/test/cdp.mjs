// Pilote la WebView de l'application (débogable dans l'APK de débogage) par le protocole DevTools,
// via `adb forward tcp:<port> localabstract:webview_devtools_remote_<pid>` (voir test-emulator.sh).
//   node cdp.mjs <port> page [délai en s]   attend la page de l'éditeur, chargée et affichée ; écrit son id
//   node cdp.mjs <port> image               remet une image JPEG à l'application, comme « Image à partager » (partage.js)
//   node cdp.mjs <port> crash               fait planter le moteur de la page (Page.crash)
// Node 22 : fetch et WebSocket intégrés, aucune dépendance.
const [port, cmd, wait = "120"] = process.argv.slice(2);
const base = `http://127.0.0.1:${port}`;

async function pages() {
  const r = await fetch(`${base}/json`);
  return (await r.json()).filter((t) => t.type === "page" && t.url.startsWith("http://127.0.0.1:"));
}

function call(ws, method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = Math.floor(Math.random() * 1e9);
    const t = setTimeout(() => reject(new Error(`${method} : pas de réponse`)), 10_000);
    ws.addEventListener("message", function on(ev) {
      const m = JSON.parse(ev.data);
      if (m.id !== id) return;
      clearTimeout(t);
      ws.removeEventListener("message", on);
      m.error ? reject(new Error(`${method} : ${m.error.message}`)) : resolve(m.result);
    });
    ws.send(JSON.stringify({ id, method, params }));
  });
}

function open(page) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(page.webSocketDebuggerUrl);
    ws.addEventListener("open", () => resolve(ws));
    ws.addEventListener("error", () => reject(new Error("connexion DevTools impossible")));
  });
}

// La page est l'éditeur, scripts chargés et interface affichée dans #app (edit.html), écran de chargement
// (.boot, boot.css) remplacé.
const probe = `JSON.stringify({
  path: location.pathname,
  ready: document.readyState,
  title: document.title,
  app: (document.getElementById("app") || {childElementCount: 0}).childElementCount,
  back: typeof topoBack === "function",
  boot: !!document.querySelector(".boot"),
})`;

async function waitPage(seconds) {
  const end = Date.now() + seconds * 1000;
  let last = "aucune page de l'éditeur";
  while (Date.now() < end) {
    try {
      for (const p of await pages()) {
        const ws = await open(p);
        try {
          const r = await call(ws, "Runtime.evaluate", { expression: probe, returnByValue: true });
          const s = JSON.parse(r.result.value);
          last = JSON.stringify(s);
          if (s.ready === "complete" && s.path.startsWith("/edit") && s.app > 0 && s.back && !s.boot) {
            console.log(`page de l'éditeur affichée : ${last}`);
            console.log(`id=${p.id}`);
            return;
          }
        } finally {
          ws.close();
        }
      }
    } catch (e) {
      last = e.message; // socket DevTools pas encore là, page en cours de remplacement
    }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`page de l'éditeur non affichée en ${seconds} s (dernier état : ${last})`);
}

async function crash() {
  const [p] = await pages();
  if (!p) throw new Error("aucune page de l'éditeur à faire planter");
  const ws = await open(p);
  // Page.crash ne répond pas : le moteur de la page meurt avec la requête
  ws.send(JSON.stringify({ id: 1, method: "Page.crash" }));
  await new Promise((r) => setTimeout(r, 2000));
  ws.close();
  console.log(`moteur de la page ${p.id} planté`);
}

// La plus petite suite qui commence et finit comme un JPEG : l'application la range dans la galerie.
async function image() {
  const [p] = await pages();
  if (!p) throw new Error("aucune page de l'éditeur");
  const ws = await open(p);
  const r = await call(ws, "Runtime.evaluate", { expression: `croquisApp.image("essai-ci.jpg", "/9j/2Q==", false); "remise"`, returnByValue: true });
  ws.close();
  if (r.exceptionDetails) throw new Error(`croquisApp.image : ${r.exceptionDetails.exception?.description}`);
  console.log("image remise à l'application");
}

try {
  if (cmd === "page") await waitPage(Number(wait));
  else if (cmd === "image") await image();
  else if (cmd === "crash") await crash();
  else throw new Error(`commande inconnue : ${cmd}`);
} catch (e) {
  console.error(`cdp.mjs : ${e.message}`);
  process.exit(1);
}
