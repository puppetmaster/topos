package fr.topos.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ContentValues;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ApplicationInfo;
import android.graphics.Insets;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.Uri;
import android.os.Bundle;
import android.os.Environment;
import android.provider.DocumentsContract;
import android.provider.MediaStore;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.Base64;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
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
import java.net.InetAddress;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayDeque;
import java.util.Map;
import java.util.concurrent.TimeUnit;

/**
 * L'application Croquis : l'éditeur de croquis serve dans une WebView, sans Termux.
 *
 * Le serveur est le binaire Go de topo, installé avec l'application sous le nom libtopo.so (seuls les
 * fichiers « lib….so » des bibliothèques natives sont exécutables sur Android). Il est lancé avec --app :
 * il écoute sur 127.0.0.1 (port libre), exige un jeton que seule cette activité connaît (les autres
 * applications du téléphone peuvent joindre ce port) et annonce son adresse par une ligne TOPO_READY.
 *
 * Les topos sont dans un dossier choisi par l'utilisateur (Documents/topos…), lu et écrit par chemin grâce à
 * l'accès à tous les fichiers : c'est le dossier des topos (--root), dont le menu « Mes topos » de l'éditeur
 * liste les topos et où il range les nouveaux ; vide, un premier topo y est créé. Retour (à la racine de la
 * navigation) : changer de dossier ou quitter. Quitter arrête le serveur proprement (SIGTERM : dernière
 * version automatique de l'historique comprise).
 */
public class MainActivity extends Activity {
    private static final int REQ_DIR = 1;
    private static final int REQ_FILE = 2;
    private static final int LOG_LINES = 200;
    static final String TAG = "croquis";

    // L'éditeur (processus libtopo.so) appartient au processus de l'application, pas à la fenêtre : Android peut
    // détruire puis recréer l'activité (mémoire, retour depuis le navigateur après « Se connecter à GitHub ») sans
    // que l'éditeur s'arrête ni perde une connexion en cours. TopoService (service au premier plan) garde le
    // processus en vie tant que l'éditeur tourne.
    private static volatile Process server;
    // arrêt demandé, ancien processus pas encore terminé : on ne relance qu'après (deux éditeurs sur un même
    // dossier se disputeraient ses fichiers) ; le fil d'arrêt relance alors lui-même
    private static volatile boolean stopping;
    private static volatile String serverDir;
    private static volatile String readyURL; // adresse annoncée par TOPO_READY (avec le jeton)
    private static final ArrayDeque<String> log = new ArrayDeque<>();
    // origines locales que la WebView peut charger (éditeur, pages web), annoncées par TOPO_ORIGINS : le cookie
    // du jeton vaut pour tout 127.0.0.1, quel que soit le port ; une page d'une autre application, sur un
    // autre port, ne doit jamais s'ouvrir ici ni recevoir ce cookie
    private static volatile String[] origins = new String[0];
    private static volatile MainActivity current; // fenêtre affichée (null entre deux)

    private WebView web;
    private FrameLayout root;
    private String lastPage; // dernière page de l'éditeur affichée : rouverte si le moteur de la page tombe
    private long goneAt;     // dernière perte du moteur de la page
    private int goneCount;   // pertes rapprochées (moins d'une minute d'écart)
    private SharedPreferences prefs;
    private ValueCallback<Uri[]> fileCallback;
    private Uri shot; // photo demandée à l'appareil photo (mode terrain), null pour le sélecteur de fichiers
    private AlertDialog dialog;
    // retour d'une connexion (GitHub, Codeberg) à transmettre à l'éditeur dès qu'il est prêt : requête « code=…&state=… »
    private static String authReturn;
    private final Runnable pauseTimers = () -> web.pauseTimers();

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        CrashLog.install(this);
        prefs = getSharedPreferences("topo", MODE_PRIVATE);
        current = this;

        root = new FrameLayout(this);
        setContentView(root);
        // clavier : la page se resserre au-dessus de lui (les barres système sont masquées)
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            Insets ime = insets.getInsets(WindowInsets.Type.ime());
            v.setPadding(0, 0, 0, ime.bottom);
            return insets;
        });

        if (state == null) takeAuth(getIntent());
        newWeb();
        hideBars();
        String crash = CrashLog.take(this);
        if (crash != null) {
            showCrash(crash);
        } else if (server != null && readyURL != null) {
            web.loadUrl(readyURL); // fenêtre recréée : l'éditeur tourne toujours
        } else {
            showMessage("Croquis", getString(R.string.starting));
        }
    }

    @Override
    protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        takeAuth(i);
        deliverAuth();
    }

    /** La page de retour (vitrine/connexion) rouvre l'application par fr.topos.app://oauth?code=…&state=… */
    private static void takeAuth(Intent i) {
        Uri u = i == null ? null : i.getData();
        if (u == null || !"fr.topos.app".equals(u.getScheme()) || !"oauth".equals(u.getHost())) return;
        synchronized (log) {
            authReturn = u.getEncodedQuery();
        }
    }

    /** Transmet le retour à l'éditeur, qui vérifie qu'il répond à sa demande (state) et termine la connexion. */
    private void deliverAuth() {
        final String ready = readyURL, query;
        synchronized (log) {
            if (ready == null || authReturn == null) return; // pas encore prêt : rappelé à TOPO_READY
            query = authReturn;
            authReturn = null;
        }
        new Thread(() -> {
            try {
                Uri r = Uri.parse(ready);
                HttpURLConnection c = (HttpURLConnection) new URL("http://" + r.getEncodedAuthority() + "/oauth/callback?" + query).openConnection();
                c.setRequestProperty("Accept", "text/plain");
                c.setConnectTimeout(10_000);
                c.setReadTimeout(60_000);
                int code = c.getResponseCode();
                c.disconnect();
                addLog(getString(R.string.log_sign_in, code));
                // 202 : réseau pas encore revenu, l'éditeur termine seul ; autres échecs : l'éditeur les dit
                if (code == 200) toast(getString(R.string.signed_in));
                else if (code == 400) toast(getString(R.string.sign_in_failed));
            } catch (Exception e) {
                addLog(getString(R.string.log_sign_in, -1) + " " + e.getClass().getSimpleName());
                toast(getString(R.string.sign_in_failed));
            }
        }, "topo-auth").start();
    }

    /** Crée la WebView et la met dans la fenêtre (au démarrage, et quand son moteur est tombé). */
    private void newWeb() {
        web = new WebView(this);
        root.addView(web);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(true);
        s.setAllowFileAccessFromFileURLs(false);
        s.setAllowUniversalAccessFromFileURLs(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        if ((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true); // chrome://inspect depuis un ordinateur
        }
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                if (isOwnOrigin(u)) return false;
                if (isLocal(u)) return true; // autre service de la machine : jamais
                // liens extérieurs (aide, cartes, licence…) : dans le navigateur ; les autres schémas (intent:,
                // file:, content:…) ne partent pas d'un lien de topo
                String sc = u.getScheme() == null ? "" : u.getScheme().toLowerCase(java.util.Locale.ROOT);
                if (!sc.equals("http") && !sc.equals("https") && !sc.equals("mailto") && !sc.equals("geo") && !sc.equals("tel")) {
                    return true;
                }
                keepAlive(MainActivity.this); // le navigateur passe devant
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, u).addCategory(Intent.CATEGORY_BROWSABLE));
                } catch (Exception ignored) {
                    // aucune application pour ce lien
                }
                return true;
            }

            @Override
            public void doUpdateVisitedHistory(WebView v, String url, boolean reload) {
                if (url != null && isOwnOrigin(Uri.parse(url))) lastPage = url;
            }

            // Le moteur de la page (processus à part) a planté ou Android l'a arrêté pour reprendre de la mémoire
            // (grosses photos, tablette chargée). Sans cette méthode, Android arrête toute l'application, éditeur
            // compris. On recrée la WebView et on rouvre la page : l'éditeur, lui, tourne toujours, et le travail
            // est déjà enregistré (enregistrement au fil de l'eau).
            @Override
            public boolean onRenderProcessGone(WebView v, android.webkit.RenderProcessGoneDetail d) {
                addLog(getString(R.string.log_page_engine_gone, getString(d.didCrash() ? R.string.log_crash : R.string.log_low_memory)));
                if (v != web) {
                    v.destroy();
                    return true;
                }
                root.removeView(web);
                web.destroy();
                long now = System.currentTimeMillis();
                goneCount = now - goneAt < 60_000 ? goneCount + 1 : 1;
                goneAt = now;
                newWeb();
                if (goneCount > 3) { // la page retombe aussitôt : pas de boucle de rechargements
                    showMessage(getString(R.string.page_crash_title), getString(R.string.page_crash_text));
                    return true;
                }
                String u = lastPage != null ? lastPage : readyURL;
                if (server != null && u != null) {
                    web.loadUrl(u);
                    toast(getString(R.string.page_reloaded));
                } else {
                    showMessage("Croquis", getString(R.string.starting));
                }
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            // ajout de photos : le sélecteur de fichiers d'Android, ou l'appareil photo (champ « capture »)
            @Override
            public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (fileCallback != null) fileCallback.onReceiveValue(null);
                fileCallback = cb;
                dropShot();
                if (p.isCaptureEnabled()) {
                    try {
                        startActivityForResult(cameraIntent(), REQ_FILE);
                        return true;
                    } catch (Exception e) { // pas d'appareil photo : le sélecteur de fichiers
                        dropShot();
                    }
                }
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
        web.addJavascriptInterface(new ImageBridge(), "croquisApp");
    }

    /**
     * « Image à partager » (partage.js) : l'image est dessinée dans la page, et la WebView ne sait ni l'enregistrer ni la
     * partager. Elle va dans la galerie (Pictures/Croquis), puis, sur demande, vers l'application choisie. La WebView
     * n'affiche que l'éditeur et ses pages ; une page n'obtient rien d'autre ici qu'ajouter une image JPEG.
     */
    private final class ImageBridge {
        private static final int MAX = 30 * 1024 * 1024;

        @JavascriptInterface
        public void image(String name, String data, boolean share) {
            String file = (name == null ? "" : name).replaceAll("[^A-Za-z0-9._-]", "-").replaceAll("^[.-]+", "");
            if (!file.endsWith(".jpg")) file += ".jpg";
            Uri u = null;
            try {
                if (data == null || data.length() > MAX) throw new Exception("taille");
                byte[] b = Base64.decode(data, Base64.DEFAULT);
                if (b.length < 3 || (b[0] & 0xff) != 0xff || (b[1] & 0xff) != 0xd8) throw new Exception("JPEG");
                ContentValues v = new ContentValues();
                v.put(MediaStore.Images.Media.DISPLAY_NAME, file);
                v.put(MediaStore.Images.Media.MIME_TYPE, "image/jpeg");
                v.put(MediaStore.Images.Media.RELATIVE_PATH, Environment.DIRECTORY_PICTURES + "/Croquis");
                u = getContentResolver().insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, v);
                if (u == null) throw new Exception("galerie");
                try (OutputStream o = getContentResolver().openOutputStream(u)) {
                    o.write(b);
                }
            } catch (Exception e) {
                if (u != null) getContentResolver().delete(u, null, null); // pas d'image vide dans la galerie
                toast(getString(R.string.image_failed, e.getMessage()));
                return;
            }
            if (!share) {
                toast(getString(R.string.image_saved));
                return;
            }
            Intent i = new Intent(Intent.ACTION_SEND).setType("image/jpeg").putExtra(Intent.EXTRA_STREAM, u)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            i.setClipData(ClipData.newRawUri(null, u)); // l'autorisation de lecture suit jusqu'à l'application choisie
            runOnUiThread(() -> {
                keepAlive(MainActivity.this); // une autre application passe devant
                startActivity(Intent.createChooser(i, null));
            });
        }
    }

    /** L'appareil photo écrit dans la galerie (DCIM/Croquis) : l'original reste au téléphone, le topo en reçoit une copie. */
    private Intent cameraIntent() {
        ContentValues v = new ContentValues();
        v.put(MediaStore.Images.Media.DISPLAY_NAME, "croquis-" + System.currentTimeMillis() + ".jpg");
        v.put(MediaStore.Images.Media.MIME_TYPE, "image/jpeg");
        v.put(MediaStore.Images.Media.RELATIVE_PATH, Environment.DIRECTORY_DCIM + "/Croquis");
        shot = getContentResolver().insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, v);
        if (shot == null) throw new IllegalStateException("galerie indisponible");
        return new Intent(MediaStore.ACTION_IMAGE_CAPTURE)
                .putExtra(MediaStore.EXTRA_OUTPUT, shot)
                .addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION | Intent.FLAG_GRANT_READ_URI_PERMISSION);
    }

    /** Photo demandée mais pas prise : son entrée, vide, est retirée de la galerie. */
    private void dropShot() {
        if (shot == null) return;
        try {
            getContentResolver().delete(shot, null, null);
        } catch (Exception e) {
            android.util.Log.w(TAG, "photo vide non retirée", e);
        }
        shot = null;
    }

    /** u est l'éditeur ou ses pages web (origines annoncées par TOPO_ORIGINS). */
    private boolean isOwnOrigin(Uri u) {
        if (!"http".equals(u.getScheme()) || !isLocal(u)) return false;
        String o = "http://" + u.getHost() + ":" + u.getPort();
        for (String a : origins) if (a.equals(o)) return true;
        return false;
    }

    private static boolean isLocal(Uri u) {
        String h = u.getHost();
        return "127.0.0.1".equals(h) || "localhost".equals(h) || "[::1]".equals(h) || "::1".equals(h);
    }

    static long memLimitMiB(android.content.Context c) {
        android.app.ActivityManager am = c.getSystemService(android.app.ActivityManager.class);
        android.app.ActivityManager.MemoryInfo mi = new android.app.ActivityManager.MemoryInfo();
        if (am != null) am.getMemoryInfo(mi);
        long mib = mi.totalMem / 4 / (1024 * 1024);
        return Math.max(256, Math.min(1024, mib));
    }

    private void download(String url, String disposition, String mime) {
        String name = URLUtil.guessFileName(url, disposition, mime);
        if (!isOwnOrigin(Uri.parse(url))) { // le cookie du jeton ne part que vers l'éditeur
            toast(getString(R.string.download_refused, name));
            return;
        }
        File part = null;
        try {
            File dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS);
            if (!dir.isDirectory() && !dir.mkdirs()) throw new Exception(getString(R.string.downloads_missing));
            HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
            c.setInstanceFollowRedirects(false);
            c.setConnectTimeout(10_000);
            c.setReadTimeout(10 * 60_000); // PDF complet : le rendu peut être long
            String cookie = CookieManager.getInstance().getCookie(url);
            if (cookie != null) c.setRequestProperty("Cookie", cookie);
            if (c.getResponseCode() != HttpURLConnection.HTTP_OK) throw new Exception("HTTP " + c.getResponseCode());
            // écrit dans « .part » puis renomme : un téléchargement interrompu ne laisse jamais un fichier
            // tronqué sous le vrai nom, ni n'écrase un fichier déjà complet
            File out = new File(dir, name);
            part = new File(dir, name + ".part");
            try (InputStream in = c.getInputStream(); OutputStream o = new FileOutputStream(part)) {
                byte[] buf = new byte[64 * 1024];
                int n;
                while ((n = in.read(buf)) > 0) o.write(buf, 0, n);
            } finally {
                c.disconnect();
            }
            if (!part.renameTo(out)) throw new Exception(getString(R.string.downloads_missing));
            part = null;
            toast(getString(R.string.downloaded, name));
        } catch (Exception e) {
            if (part != null) part.delete();
            toast(getString(R.string.download_failed, name, e.getMessage()));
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
        maybeStart();
    }

    /** Démarre l'éditeur s'il ne tourne pas et que rien n'attend une réponse (autorisation, dossier). */
    private void maybeStart() {
        if (server != null || stopping || (dialog != null && dialog.isShowing())) return;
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
        // Quitter (Retour › Quitter) : l'éditeur s'arrête ; fenêtre détruite par Android : il continue
        if (isFinishing()) stopServer(this);
        if (current == this) current = null;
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
        String title = serverDir != null ? getString(R.string.topos_folder_is, serverDir) : "Croquis";
        dialog = new AlertDialog.Builder(this)
                .setTitle(title)
                .setItems(new String[]{getString(R.string.change_folder), getString(R.string.log_menu), getString(R.string.quit)}, (d, which) -> {
                    if (which == 0) chooseDir();
                    else if (which == 1) showLog();
                    else finish();
                })
                .setNegativeButton(getString(R.string.cancel), null)
                .show();
    }

    @Override
    protected void onActivityResult(int req, int result, Intent data) {
        super.onActivityResult(req, result, data);
        if (req == REQ_FILE) {
            Uri[] picked;
            if (shot == null) {
                picked = WebChromeClient.FileChooserParams.parseResult(result, data);
            } else if (result == RESULT_OK) {
                picked = new Uri[] {shot};
                shot = null; // gardée dans la galerie
            } else {
                picked = null;
                dropShot();
            }
            if (fileCallback != null) {
                fileCallback.onReceiveValue(picked);
                fileCallback = null;
            }
            return;
        }
        if (req != REQ_DIR || result != RESULT_OK || data == null || data.getData() == null) return;
        String path = treeToPath(data.getData());
        if (path == null) {
            showMessage(getString(R.string.folder_unsupported), getString(R.string.folder_unsupported_text));
            return;
        }
        prefs.edit().putString("dir", path).apply();
        stopServer(this); // onResume (qui suit) démarre l'éditeur sur le nouveau dossier
    }

    // ----- dossier et autorisation -----

    private void askAllFiles() {
        dialog = new AlertDialog.Builder(this)
                .setTitle(getString(R.string.files_access))
                .setMessage(getString(R.string.files_access_text))
                .setCancelable(false)
                .setPositiveButton(getString(R.string.allow), (d, w) -> {
                    try {
                        startActivity(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                                Uri.parse("package:" + getPackageName())));
                    } catch (Exception e) {
                        startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION));
                    }
                })
                .setNegativeButton(getString(R.string.quit), (d, w) -> finish())
                .show();
    }

    private void askDir() {
        dialog = new AlertDialog.Builder(this)
                .setTitle(getString(R.string.topos_folder))
                .setMessage(getString(R.string.topos_folder_text))
                .setCancelable(false)
                .setPositiveButton(getString(R.string.choose), (d, w) -> chooseDir())
                .setNegativeButton(getString(R.string.quit), (d, w) -> finish())
                .show();
    }

    private void chooseDir() {
        Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
        i.putExtra(DocumentsContract.EXTRA_INITIAL_URI,
                DocumentsContract.buildDocumentUri("com.android.externalstorage.documents", "primary:Documents"));
        try {
            startActivityForResult(i, REQ_DIR);
        } catch (Exception e) {
            showMessage(getString(R.string.picker_unavailable), e.toString());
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
        readyURL = null;
        lastPage = null;
        synchronized (log) {
            log.clear();
        }
        askNotifications();
        showMessage("Croquis", getString(R.string.opening, dir));
        final String exe = getApplicationInfo().nativeLibraryDir + "/libtopo.so";
        final ProcessBuilder pb = new ProcessBuilder(exe, "serve", "--app", "--addr", "127.0.0.1:0", "--root", dir);
        pb.redirectErrorStream(true);
        Map<String, String> env = pb.environment();
        env.put("HOME", getFilesDir().getPath());
        env.put("TMPDIR", getCacheDir().getPath());
        env.put("TOPO_CACHE_DIR", new File(getCacheDir(), "img").getPath());
        // langue de l'éditeur : celle du téléphone (le français si elle n'est pas traduite)
        env.put("CROQUIS_LANG", java.util.Locale.getDefault().getLanguage());
        // connexion à GitHub ou Codeberg : page qui rouvre l'application (vitrine/connexion, onNewIntent)
        env.put("CROQUIS_APP_RETURN", "https://puppetmaster.github.io/topos/connexion/");
        // mémoire de l'éditeur : limite douce (le ramasse-miettes travaille plus près d'elle) d'un quart de la
        // mémoire de l'appareil, entre 256 Mo et 1 Go ; réduire de grosses photos ne fait plus grossir le processus
        // jusqu'à ce qu'Android le tue
        env.put("GOMEMLIMIT", memLimitMiB(this) + "MiB");
        // Typst (PDF) : binaire statique installé avec l'application, comme topo
        File typst = new File(getApplicationInfo().nativeLibraryDir, "libtypst.so");
        if (typst.canExecute()) env.put("TOPO_TYPST", typst.getPath());
        // DNS : ni topo (Go sans cgo) ni git (statique) n'ont accès au résolveur d'Android
        env.put("TOPO_DNS_FILE", dnsFile(this).getPath());
        writeDns(this);
        setupGit(env, dir);
        final Process p;
        try {
            p = pb.start();
        } catch (Exception e) {
            addLog(e.toString());
            showFailure(-1);
            return;
        }
        server = p;
        keepAlive(this);
        logLastExit();
        final android.content.Context app = getApplicationContext();
        new Thread(() -> {
            boolean ready = false;
            try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8))) {
                String line;
                while ((line = r.readLine()) != null) {
                    if (line.startsWith("TOPO_ORIGINS ")) {
                        origins = line.substring("TOPO_ORIGINS ".length()).trim().split(" ");
                        continue;
                    }
                    if (!ready && line.startsWith("TOPO_READY ")) {
                        ready = true;
                        final String url = line.substring("TOPO_READY ".length()).trim();
                        readyURL = url;
                        // sans le jeton : adresse seule (essais sur émulateur de la CI, adb logcat)
                        android.util.Log.i(TAG, "éditeur prêt : " + Uri.parse(url).getAuthority());
                        final MainActivity a = current;
                        if (a != null) a.runOnUiThread(() -> {
                            a.web.clearHistory();
                            a.web.loadUrl(url);
                            a.deliverAuth();
                        });
                        continue;
                    }
                    addLog(line);
                }
                int code = p.waitFor();
                if (server == p) { // arrêt imprévu (pas demandé par stopServer)
                    server = null;
                    readyURL = null;
                    app.stopService(new Intent(app, TopoService.class));
                    final MainActivity a = current;
                    if (a != null) a.runOnUiThread(() -> a.showFailure(code));
                }
            } catch (Exception e) {
                addLog(e.toString());
            }
        }, "topo-serve").start();
    }

    /** Service au premier plan, démarré (ou redémarré, si le système l'a arrêté) tant que la fenêtre est visible. */
    static void keepAlive(android.content.Context c) {
        if (server == null) return;
        try {
            c.startForegroundService(new Intent(c, TopoService.class));
        } catch (Exception e) {
            addLog("service : " + e);
        }
    }

    /** Pourquoi l'application s'était arrêtée la fois précédente (Android la ferme parfois en arrière-plan) : au journal. */
    private void logLastExit() {
        try {
            android.app.ActivityManager am = getSystemService(android.app.ActivityManager.class);
            java.util.List<android.app.ApplicationExitInfo> l = am.getHistoricalProcessExitReasons(getPackageName(), 0, 0);
            android.app.ApplicationExitInfo x = null;
            for (android.app.ApplicationExitInfo e : l) { // du plus récent au plus ancien
                if (getPackageName().equals(e.getProcessName())) { // pas le moteur de la page, processus à part
                    x = e;
                    break;
                }
            }
            if (x != null) addLog(getString(R.string.log_last_exit, android.text.format.DateFormat.format("yyyy-MM-dd HH:mm:ss", x.getTimestamp()),
                    x.getReason(), x.getStatus(), x.getImportance(), String.valueOf(x.getDescription())));
            if (am.isBackgroundRestricted()) addLog(getString(R.string.log_background_restricted));
        } catch (Exception e) {
            addLog("ApplicationExitInfo : " + e);
        }
    }

    /** Arrête l'éditeur (SIGTERM : arrêt propre) et le service qui garde l'application en vie. */
    static void stopServer(android.content.Context c) {
        final Process p = server;
        server = null;
        readyURL = null;
        c.getApplicationContext().stopService(new Intent(c.getApplicationContext(), TopoService.class));
        if (p == null) return;
        stopping = true;
        p.destroy(); // SIGTERM : arrêt propre
        new Thread(() -> {
            try {
                if (!p.waitFor(10, TimeUnit.SECONDS)) {
                    p.destroyForcibly();
                    p.waitFor();
                }
            } catch (InterruptedException ignored) {
                p.destroyForcibly();
            }
            stopping = false;
            final MainActivity a = current; // fenêtre toujours là (changement de dossier) : démarrer le nouvel éditeur
            if (a != null && !a.isFinishing()) a.runOnUiThread(a::maybeStart);
        }, "topo-stop").start();
    }

    static String logText() {
        synchronized (log) {
            return String.join("\n", log);
        }
    }

    static void addLog(String line) {
        android.util.Log.i(TAG, line); // aussi dans adb logcat (développeurs, essais de la CI)
        synchronized (log) {
            log.addLast(line);
            while (log.size() > LOG_LINES) log.removeFirst();
        }
    }

    // ----- git et réseau -----

    static File dnsFile(android.content.Context c) {
        return new File(c.getFilesDir(), "dns-servers");
    }

    /** Serveurs DNS du réseau actif, écrits pour topo (TOPO_DNS_FILE) ; TopoService les tient à jour. */
    static void writeDns(android.content.Context c) {
        ConnectivityManager cm = c.getSystemService(ConnectivityManager.class);
        Network n = cm == null ? null : cm.getActiveNetwork();
        if (n != null) writeDns(c, cm.getLinkProperties(n));
    }

    static void writeDns(android.content.Context c, LinkProperties lp) {
        if (lp == null) return;
        StringBuilder b = new StringBuilder();
        for (InetAddress a : lp.getDnsServers()) b.append(a.getHostAddress()).append('\n');
        File f = dnsFile(c), tmp = new File(f.getPath() + ".tmp");
        try (OutputStream o = new FileOutputStream(tmp)) {
            o.write(b.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception e) {
            addLog("DNS : " + e);
            return;
        }
        if (!tmp.renameTo(f)) addLog(c.getString(R.string.log_not_written, "DNS", f));
    }

    /**
     * git embarqué (libgit.so, libgit-remote-https.so) : Android n'exécute que les bibliothèques de
     * l'application, sous leur nom ; git cherche ses programmes par leur nom (git, git-remote-https) dans
     * GIT_EXEC_PATH : des liens y mènent. Certificats : ceux du système, réunis en un fichier.
     */
    private void setupGit(Map<String, String> env, String root) {
        File lib = new File(getApplicationInfo().nativeLibraryDir);
        if (!new File(lib, "libgit.so").canExecute()) return;
        File core = new File(getFilesDir(), "git-core");
        File templates = new File(getFilesDir(), "git-templates");
        try {
            if (!core.isDirectory() && !core.mkdirs()) throw new Exception(core + " : création impossible");
            if (!templates.isDirectory() && !templates.mkdirs()) throw new Exception(templates + " : création impossible");
            String[][] links = {{"git", "libgit.so"}, {"git-remote-https", "libgit-remote-https.so"},
                    {"git-remote-http", "libgit-remote-https.so"}};
            for (String[] l : links) {
                File link = new File(core, l[0]);
                Files.deleteIfExists(link.toPath()); // le dossier des bibliothèques change à chaque mise à jour
                Files.createSymbolicLink(link.toPath(), new File(lib, l[1]).toPath());
            }
            // git refuse un dépôt qui ne lui appartient pas, et le stockage partagé n'a pas de propriétaire fiable :
            // on accepte le seul dossier des topos et ce qu'il contient (git ≥ 2.46 : « /* »)
            // dossier choisi avec une version précédente (un topo ou une bibliothèque) : topo prend celui qui le
            // contient comme dossier des topos (appFolders, cmd/croquis)
            File chosen = new File(root);
            if (new File(chosen, "topo.yaml").isFile() || new File(chosen, "library.yaml").isFile()) {
                String parent = chosen.getParent();
                if (parent != null) root = parent;
            }
            File cfg = new File(getFilesDir(), ".gitconfig");
            String conf = "[safe]\n\tdirectory = " + gitQuote(root) + "\n\tdirectory = " + gitQuote(root + "/*")
                    + "\n[core]\n\tfileMode = false\n";
            try (OutputStream o = new FileOutputStream(cfg)) {
                o.write(conf.getBytes(StandardCharsets.UTF_8));
            }
        } catch (Exception e) {
            addLog("git : " + e);
            return;
        }
        String path = System.getenv("PATH");
        env.put("PATH", core.getPath() + (path != null ? ":" + path : ""));
        env.put("GIT_EXEC_PATH", core.getPath());
        env.put("GIT_TEMPLATE_DIR", templates.getPath());
        env.put("GIT_CONFIG_NOSYSTEM", "1");
        File ca = caBundle();
        if (ca != null) env.put("GIT_SSL_CAINFO", ca.getPath());
    }

    /** Valeur de configuration git entre guillemets (chemin avec espaces, # ou ;). */
    static String gitQuote(String v) {
        return "\"" + v.replace("\\", "\\\\").replace("\"", "\\\"") + "\"";
    }

    /**
     * Certificats racines du système (dossier APEX depuis Android 14), réunis pour git (OpenSSL) ; refait
     * seulement si le dossier du système a changé (mise à jour d'Android ou de ses certificats).
     */
    private File caBundle() {
        File out = new File(getFilesDir(), "cacert.pem");
        for (String d : new String[]{"/apex/com.android.conscrypt/cacerts", "/system/etc/security/cacerts"}) {
            File dir = new File(d);
            File[] certs = dir.listFiles();
            if (certs == null || certs.length == 0) continue;
            String stamp = d + " " + certs.length + " " + dir.lastModified();
            if (out.isFile() && stamp.equals(prefs.getString("cacerts", null))) return out;
            File tmp = new File(out.getPath() + ".tmp");
            try (OutputStream o = new FileOutputStream(tmp)) {
                for (File c : certs) {
                    o.write(Files.readAllBytes(c.toPath()));
                    o.write('\n');
                }
            } catch (Exception e) {
                addLog(getString(R.string.log_certificates) + " : " + e);
                continue;
            }
            if (!tmp.renameTo(out)) {
                addLog(getString(R.string.log_not_written, getString(R.string.log_certificates), out));
                return null;
            }
            prefs.edit().putString("cacerts", stamp).apply();
            return out;
        }
        return null;
    }

    // Android 13 et plus : la notification du service (« Croquis est ouvert ») demande l'accord ; sans lui, le
    // service garde quand même l'application en vie
    private void askNotifications() {
        if (android.os.Build.VERSION.SDK_INT < 33 || prefs.getBoolean("askedNotif", false)) return;
        prefs.edit().putBoolean("askedNotif", true).apply();
        if (checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 3);
        }
    }

    /** Plantage de la fois précédente : le texte, à copier pour le signaler ; puis démarrage normal. */
    private void showCrash(String text) {
        showMessage(getString(R.string.crashed_last_time), text);
        dialog = new AlertDialog.Builder(this)
                .setTitle(getString(R.string.crashed_last_time))
                .setMessage(getString(R.string.crash_text))
                .setPositiveButton(getString(R.string.copy_and_continue), (d, w) -> {
                    android.content.ClipboardManager cb = getSystemService(android.content.ClipboardManager.class);
                    if (cb != null) cb.setPrimaryClip(android.content.ClipData.newPlainText("Croquis", text));
                    dialog = null;
                    maybeStart();
                })
                .setNegativeButton(getString(R.string.continue_), (d, w) -> {
                    dialog = null;
                    maybeStart();
                })
                .setCancelable(false)
                .show();
    }

    // ----- affichage -----

    /** Dernières lignes de l'éditeur et pertes du moteur de la page, à copier pour signaler un problème. */
    private void showLog() {
        String lines;
        synchronized (log) {
            lines = String.join("\n", log);
        }
        final String text = "Croquis " + android.os.Build.MANUFACTURER + " " + android.os.Build.MODEL
                + ", Android " + android.os.Build.VERSION.RELEASE + getString(R.string.mem_limit, memLimitMiB(this)) + "\n\n"
                + (lines.isEmpty() ? getString(R.string.log_empty) : lines);
        dialog = new AlertDialog.Builder(this)
                .setTitle(getString(R.string.log_title))
                .setMessage(text)
                .setPositiveButton(getString(R.string.copy), (d, w) -> {
                    android.content.ClipboardManager cb = getSystemService(android.content.ClipboardManager.class);
                    if (cb != null) cb.setPrimaryClip(android.content.ClipData.newPlainText("Croquis", text));
                    toast(getString(R.string.log_copied));
                })
                .setNegativeButton(getString(R.string.close), null)
                .show();
    }

    private void showFailure(int code) {
        String lines;
        synchronized (log) {
            lines = String.join("\n", log);
        }
        showMessage(getString(R.string.editor_stopped) + (code >= 0 ? " (code " + code + ")" : ""),
                getString(R.string.topos_folder_is, serverDir) + "\n\n" + lines + "\n\n" + getString(R.string.back_hint));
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
