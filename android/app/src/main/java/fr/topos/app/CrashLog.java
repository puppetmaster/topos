package fr.topos.app;

import android.content.Context;

import java.io.File;
import java.io.FileOutputStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

/**
 * Plantage de l'application : la pile est écrite dans files/crash.txt avant l'arrêt, puis montrée au lancement
 * suivant (MainActivity), au lieu d'une fermeture sans explication. Les dernières lignes de l'éditeur y sont
 * jointes.
 */
final class CrashLog {
    private CrashLog() {
    }

    private static File file(Context c) {
        return new File(c.getFilesDir(), "crash.txt");
    }

    static void install(Context c) {
        final Context app = c.getApplicationContext();
        final Thread.UncaughtExceptionHandler prev = Thread.getDefaultUncaughtExceptionHandler();
        if (prev instanceof Handler) return;
        Thread.setDefaultUncaughtExceptionHandler(new Handler(app, prev));
    }

    /** Le plantage précédent (supprimé une fois lu), null s'il n'y en a pas. */
    static String take(Context c) {
        File f = file(c);
        if (!f.isFile()) return null;
        try {
            return new String(Files.readAllBytes(f.toPath()), StandardCharsets.UTF_8);
        } catch (Exception e) {
            return null;
        } finally {
            //noinspection ResultOfMethodCallIgnored
            f.delete();
        }
    }

    private static final class Handler implements Thread.UncaughtExceptionHandler {
        private final Context app;
        private final Thread.UncaughtExceptionHandler prev;

        Handler(Context app, Thread.UncaughtExceptionHandler prev) {
            this.app = app;
            this.prev = prev;
        }

        @Override
        public void uncaughtException(Thread t, Throwable e) {
            try (FileOutputStream o = new FileOutputStream(file(app))) {
                StringWriter w = new StringWriter();
                w.append("Croquis ").append(android.os.Build.MODEL).append(", Android ")
                        .append(android.os.Build.VERSION.RELEASE).append(", fil « ").append(t.getName()).append(" »\n\n");
                e.printStackTrace(new PrintWriter(w));
                String lines = MainActivity.logText();
                if (!lines.isEmpty()) w.append("\nÉditeur :\n").append(lines);
                o.write(w.toString().getBytes(StandardCharsets.UTF_8));
            } catch (Exception ignored) {
                // rien de plus à faire : l'application s'arrête
            }
            if (prev != null) prev.uncaughtException(t, e);
        }
    }
}
