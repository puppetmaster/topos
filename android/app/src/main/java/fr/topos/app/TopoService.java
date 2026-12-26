package fr.topos.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.os.Build;
import android.os.IBinder;

/**
 * Service au premier plan tant que l'éditeur tourne (notification « Croquis est ouvert ») : sans lui, Android ferme
 * l'application dès qu'elle passe en arrière-plan sur un appareil à court de mémoire (navigateur ouvert pour se
 * connecter à GitHub ou Codeberg, photo prise avec l'appareil photo), ou arrête l'éditeur qu'elle a lancé
 * (processus enfant). Il tient aussi à jour les serveurs DNS donnés à l'éditeur (TOPO_DNS_FILE).
 * Fermer l'application depuis la liste des applications récentes arrête l'éditeur proprement.
 */
public class TopoService extends Service {
    private static final String CHANNEL = "topo";
    private ConnectivityManager.NetworkCallback dns;

    @Override
    public void onCreate() {
        super.onCreate();
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (nm != null && nm.getNotificationChannel(CHANNEL) == null) {
            NotificationChannel ch = new NotificationChannel(CHANNEL, getString(R.string.notif_channel), NotificationManager.IMPORTANCE_LOW);
            ch.setDescription(getString(R.string.notif_channel_desc));
            ch.setShowBadge(false);
            nm.createNotificationChannel(ch);
        }
        foreground();
        ConnectivityManager cm = getSystemService(ConnectivityManager.class);
        if (cm != null) {
            dns = new ConnectivityManager.NetworkCallback() {
                @Override
                public void onLinkPropertiesChanged(Network network, LinkProperties lp) {
                    MainActivity.writeDns(TopoService.this, lp);
                }
            };
            try {
                cm.registerDefaultNetworkCallback(dns);
            } catch (Exception e) {
                dns = null;
                MainActivity.addLog("DNS : " + e);
            }
        }
    }

    /** Notification du service : à chaque démarrage (Android l'exige après startForegroundService). */
    private void foreground() {
        PendingIntent open = PendingIntent.getActivity(this, 0,
                new Intent(this, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification n = new Notification.Builder(this, CHANNEL)
                .setSmallIcon(R.drawable.ic_notif)
                .setContentTitle(getString(R.string.notif_title))
                .setContentText(getString(R.string.notif_text))
                .setContentIntent(open)
                .setOngoing(true)
                .setShowWhen(false)
                .build();
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        } else {
            startForeground(1, n);
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        foreground();
        return START_NOT_STICKY; // relancé seulement par l'application, avec l'éditeur
    }

    @Override
    public void onTaskRemoved(Intent rootIntent) {
        MainActivity.stopServer(this); // application fermée depuis les récentes
        stopSelf();
    }

    @Override
    public void onDestroy() {
        if (dns != null) {
            ConnectivityManager cm = getSystemService(ConnectivityManager.class);
            if (cm != null) cm.unregisterNetworkCallback(dns);
            dns = null;
        }
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
