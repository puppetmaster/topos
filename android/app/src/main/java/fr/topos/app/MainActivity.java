package fr.topos.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ApplicationInfo;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Bundle;
import android.os.Environment;
import android.provider.DocumentsContract;
import android.provider.Settings;
import android.text.TextUtils;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.CookieManager;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.Toast;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.Map;
import java.util.concurrent.TimeUnit;

/**
 * L'application Topo : l'éditeur de topo serve dans une WebView, sans Termux.
 *
 * Le serveur est le binaire Go de topo, installé avec l'application sous le nom libtopo.so (seuls les
 * fichiers « lib….so » des bibliothèques natives sont exécutables sur Android). Il est lancé avec --app :
 * il écoute sur 127.0.0.1 (port libre), exige un jeton que seule cette activité connaît (les autres
 * applications du téléphone peuvent joindre ce port) et annonce son adresse par une ligne TOPO_READY.
 *
 * Les topos sont dans un dossier choisi par l'utilisateur (Documents/topos…), lu et écrit par chemin grâce à
 * l'accès à tous les fichiers ; un dossier vide devient une bibliothèque. Retour (à la racine de la
 * navigation) : changer de dossier ou quitter. Quitter arrête le serveur proprement (SIGTERM : dernière
 * version automatique de l'historique comprise).
 */
public class MainActivity extends Activity {
    private static final int REQ_DIR = 1;
    private static final int REQ_FILE = 2;
    private static final int LOG_LINES = 40;

    private WebView web;
    private SharedPreferences prefs;
    private volatile Process server;
    private String serverDir;
    private final ArrayDeque<String> log = new ArrayDeque<>();
    private ValueCallback<Uri[]> fileCallback;
    private AlertDialog dialog;
    private final Runnable pauseTimers = () -> web.pauseTimers();

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        prefs = getSharedPreferences("topo", MODE_PRIVATE);

        FrameLayout root = new FrameLayout(this);
        web = new WebView(this);
        root.addView(web);
        setContentView(root);
        // clavier : la page se resserre au-dessus de lui (les barres système sont masquées)
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            Insets ime = insets.getInsets(WindowInsets.Type.ime());
            v.setPadding(0, 0, 0, ime.bottom);
            return insets;
        });

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(true);
        if ((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true); // chrome://inspect depuis un ordinateur
        }
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                String host = u.getHost();
                if ("127.0.0.1".equals(host) || "localhost".equals(host)) return false;
                // liens extérieurs (aide, cartes, licence…) : dans le navigateur
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, u));
                } catch (Exception ignored) {
                    // aucune application pour ce lien
                }
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            // ajout de photos : le sélecteur de fichiers d'Android
            @Override
            public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (fileCallback != null) fileCallback.onReceiveValue(null);
                fileCallback = cb;
                try {
                    startActivityForResult(p.createIntent(), REQ_FILE);
                } catch (Exception e) {
                    fileCallback = null;
                    return false;
                }
                return true;
            }
        });
        // PDF et autres fichiers servis en téléchargement : la WebView ne les affiche pas ; ils sont enregistrés
        // dans Téléchargements (requête faite avec le cookie du jeton d'accès)
        web.setDownloadListener((url, agent, disposition, mime, length) ->
                new Thread(() -> download(url, disposition, mime), "topo-download").start());
        hideBars();
        showMessage("Topo", "Démarrage…");
    }

    private void download(String url, String disposition, String mime) {
        String name = URLUtil.guessFileName(url, disposition, mime);
        try {
            File dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS);
            if (!dir.isDirectory() && !dir.mkdirs()) throw new Exception("dossier Téléchargements introuvable");
            HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
            String cookie = CookieManager.getInstance().getCookie(url);
            if (cookie != null) c.setRequestProperty("Cookie", cookie);
            if (c.getResponseCode() != HttpURLConnection.HTTP_OK) throw new Exception("HTTP " + c.getResponseCode());
            File out = new File(dir, name);
            try (InputStream in = c.getInputStream(); OutputStream o = new FileOutputStream(out)) {
                byte[] buf = new byte[64 * 1024];
                int n;
                while ((n = in.read(buf)) > 0) o.write(buf, 0, n);
            } finally {
                c.disconnect();
            }
            toast("Enregistré dans Téléchargements : " + name);
        } catch (Exception e) {
            toast("Téléchargement de " + name + " impossible : " + e.getMessage());
        }
    }

    private void toast(String msg) {
        runOnUiThread(() -> Toast.makeText(this, msg, Toast.LENGTH_LONG).show());
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
        web.removeCallbacks(pauseTimers);
        web.resumeTimers();
        hideBars();
        if (server != null || (dialog != null && dialog.isShowing())) return;
        if (!Environment.isExternalStorageManager()) {
            askAllFiles();
            return;
        }
        String dir = prefs.getString("dir", null);
        if (dir == null || !new File(dir).isDirectory()) {
            askDir();
            return;
        }
        startServer(dir);
    }

    // Arrière-plan : la page se fige (minuteries JavaScript, sondages de l'éditeur) ; sans requête, le serveur
    // ralentit sa surveillance du dossier (voir watch dans internal/editor). Les modifications en cours sont
    // déjà enregistrées : l'éditeur enregistre au fil de l'eau.
    @Override
    protected void onPause() {
        web.onPause();
        web.postDelayed(pauseTimers, 2000); // après l'enregistrement de sortie (visibilitychange, requête keepalive)
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        stopServer();
        super.onDestroy();
    }

    @Override
    public void onBackPressed() {
        // d'abord la page : fermer un menu, une boîte de dialogue, le panneau Infos, sortir du plein écran,
        // désélectionner… (topoBack, internal/editor/web/common.js) ; seulement s'il n'y a rien à défaire, reculer
        web.evaluateJavascript("typeof topoBack === 'function' && topoBack()", r -> {
            if (!"true".equals(r)) backPage();
        });
    }

    private void backPage() {
        if (web.canGoBack()) {
            web.goBack();
            return;
        }
        String title = serverDir != null ? "Dossier : " + serverDir : "Topo";
        dialog = new AlertDialog.Builder(this)
                .setTitle(title)
                .setItems(new String[]{"Changer de dossier…", "Quitter"}, (d, which) -> {
                    if (which == 0) chooseDir();
                    else finish();
                })
                .setNegativeButton("Annuler", null)
                .show();
    }

    @Override
    protected void onActivityResult(int req, int result, Intent data) {
        super.onActivityResult(req, result, data);
        if (req == REQ_FILE) {
            if (fileCallback != null) {
                fileCallback.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result, data));
                fileCallback = null;
            }
            return;
        }
        if (req != REQ_DIR || result != RESULT_OK || data == null || data.getData() == null) return;
        String path = treeToPath(data.getData());
        if (path == null) {
            showMessage("Dossier non pris en charge", "Choisissez un dossier de la mémoire du téléphone ou d'une carte SD (pas un dossier en ligne).");
            return;
        }
        prefs.edit().putString("dir", path).apply();
        stopServer(); // onResume (qui suit) démarre l'éditeur sur le nouveau dossier
    }

    // ----- dossier et autorisation -----

    private void askAllFiles() {
        dialog = new AlertDialog.Builder(this)
                .setTitle("Accès aux fichiers")
                .setMessage("Topo lit et écrit vos topos (fichiers YAML et photos) dans un dossier du téléphone que vous "
                        + "choisirez, par exemple Documents/topos, où d'autres applications peuvent aussi les lire "
                        + "(sauvegarde, git, partage). Android demande pour cela l'accès à tous les fichiers.")
                .setCancelable(false)
                .setPositiveButton("Autoriser…", (d, w) -> {
                    try {
                        startActivity(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                                Uri.parse("package:" + getPackageName())));
                    } catch (Exception e) {
                        startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION));
                    }
                })
                .setNegativeButton("Quitter", (d, w) -> finish())
                .show();
    }

    private void askDir() {
        dialog = new AlertDialog.Builder(this)
                .setTitle("Dossier des topos")
                .setMessage("Choisissez le dossier de vos topos : un topo, une bibliothèque, ou un dossier vide "
                        + "(il devient une bibliothèque).")
                .setCancelable(false)
                .setPositiveButton("Choisir…", (d, w) -> chooseDir())
                .setNegativeButton("Quitter", (d, w) -> finish())
                .show();
    }

    private void chooseDir() {
        Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
        i.putExtra(DocumentsContract.EXTRA_INITIAL_URI,
                DocumentsContract.buildDocumentUri("com.android.externalstorage.documents", "primary:Documents"));
        try {
            startActivityForResult(i, REQ_DIR);
        } catch (Exception e) {
            showMessage("Sélecteur de dossier indisponible", e.toString());
        }
    }

    /** content://com.android.externalstorage.documents/tree/primary:Documents/topos -> /storage/emulated/0/Documents/topos */
    static String treeToPath(Uri tree) {
        if (!"com.android.externalstorage.documents".equals(tree.getAuthority())) return null;
        String id = DocumentsContract.getTreeDocumentId(tree);
        int c = id.indexOf(':');
        if (c < 0) return null;
        String vol = id.substring(0, c), rel = id.substring(c + 1);
        String base = "primary".equalsIgnoreCase(vol)
                ? Environment.getExternalStorageDirectory().getPath()
                : "/storage/" + vol;
        return rel.isEmpty() ? base : base + "/" + rel;
    }

    // ----- serveur -----

    private void startServer(final String dir) {
        serverDir = dir;
        synchronized (log) {
            log.clear();
        }
        showMessage("Topo", "Ouverture de " + dir + "…");
        final String exe = getApplicationInfo().nativeLibraryDir + "/libtopo.so";
        final ProcessBuilder pb = new ProcessBuilder(exe, "serve", "--app", "--addr", "127.0.0.1:0", dir);
        pb.redirectErrorStream(true);
        Map<String, String> env = pb.environment();
        env.put("HOME", getFilesDir().getPath());
        env.put("TMPDIR", getCacheDir().getPath());
        env.put("TOPO_CACHE_DIR", new File(getCacheDir(), "img").getPath());
        // Typst (PDF) : binaire statique installé avec l'application, comme topo
        File typst = new File(getApplicationInfo().nativeLibraryDir, "libtypst.so");
        if (typst.canExecute()) env.put("TOPO_TYPST", typst.getPath());
        final Process p;
        try {
            String[] kids = new File(dir).list();
            if (kids != null && kids.length == 0) run(exe, "init", "--library", dir); // dossier vide : bibliothèque
            p = pb.start();
        } catch (Exception e) {
            addLog(e.toString());
            showFailure(-1);
            return;
        }
        server = p;
        new Thread(() -> {
            boolean ready = false;
            try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8))) {
                String line;
                while ((line = r.readLine()) != null) {
                    if (!ready && line.startsWith("TOPO_READY ")) {
                        ready = true;
                        final String url = line.substring("TOPO_READY ".length()).trim();
                        runOnUiThread(() -> {
                            web.clearHistory();
                            web.loadUrl(url);
                        });
                        continue;
                    }
                    addLog(line);
                }
                int code = p.waitFor();
                if (server == p) { // arrêt imprévu (pas demandé par stopServer)
                    server = null;
                    runOnUiThread(() -> showFailure(code));
                }
            } catch (Exception e) {
                addLog(e.toString());
            }
        }, "topo-serve").start();
    }

    private void run(String... cmd) throws Exception {
        Process p = new ProcessBuilder(cmd).redirectErrorStream(true).start();
        try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8))) {
            String line;
            while ((line = r.readLine()) != null) addLog(line);
        }
        if (p.waitFor() != 0) throw new Exception(String.join(" ", cmd) + " : échec");
    }

    private void stopServer() {
        final Process p = server;
        server = null;
        if (p == null) return;
        p.destroy(); // SIGTERM : arrêt propre
        new Thread(() -> {
            try {
                if (!p.waitFor(10, TimeUnit.SECONDS)) p.destroyForcibly();
            } catch (InterruptedException ignored) {
                p.destroyForcibly();
            }
        }, "topo-stop").start();
    }

    private void addLog(String line) {
        synchronized (log) {
            log.addLast(line);
            while (log.size() > LOG_LINES) log.removeFirst();
        }
    }

    // ----- affichage -----

    private void showFailure(int code) {
        String lines;
        synchronized (log) {
            lines = String.join("\n", log);
        }
        showMessage("L'éditeur s'est arrêté" + (code >= 0 ? " (code " + code + ")" : ""),
                "Dossier : " + serverDir + "\n\n" + lines + "\n\nRetour : changer de dossier ou quitter.");
    }

    private void showMessage(String title, String text) {
        String html = "<!doctype html><meta name=viewport content='width=device-width,initial-scale=1'>"
                + "<body style='margin:0;padding:24px;background:#1d2127;color:#e8eaed;font:15px/1.5 sans-serif'>"
                + "<h2 style='font-weight:600'>" + TextUtils.htmlEncode(title) + "</h2>"
                + "<pre style='white-space:pre-wrap;font:13px/1.45 monospace;color:#b8bec7'>" + TextUtils.htmlEncode(text) + "</pre>";
        web.loadDataWithBaseURL(null, html, "text/html", "UTF-8", null);
    }

    private void hideBars() {
        WindowInsetsController c = getWindow().getInsetsController();
        if (c == null) return;
        c.hide(WindowInsets.Type.systemBars());
        c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
    }
}
