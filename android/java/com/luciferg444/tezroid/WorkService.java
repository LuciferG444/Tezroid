package com.luciferg444.tezroid;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ServiceInfo;
import android.graphics.drawable.Icon;
import android.media.AudioAttributes;
import android.media.AudioFocusRequest;
import android.media.AudioManager;
import android.media.MediaMetadata;
import android.media.session.MediaSession;
import android.media.session.PlaybackState;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.util.Log;

/** Keeps the narrator, AI work and downloads going while the app is not on screen. */
public final class WorkService extends Service {
    private static final int ID = 1;
    private static final Handler main = new Handler(Looper.getMainLooper());
    private static WorkService self;
    private static boolean starting;

    // What the notification shows. Used on the main thread only.
    private static boolean reading, playing;
    private static String title = "", sub = "";
    private static String work = "";
    private static int done, total;
    private static boolean spent; // Android's daily time for downloads is used up
    private static Runnable ending;

    private MediaSession session;
    private AudioFocusRequest focus;
    private PowerManager.WakeLock lock;
    private boolean hasFocus, paused;

    static boolean active() { return self != null || starting; }

    static void narrator(Context c, boolean on, boolean play, String t, String s) {
        reading = on;
        playing = play;
        title = t;
        sub = s;
        sync(c);
    }

    static void work(final Context c, String text, int d, int t) {
        if (ending != null) { main.removeCallbacks(ending); ending = null; }
        if (text.length() == 0 && work.length() > 0) { // the next novel in line starts in a moment
            ending = new Runnable() { @Override public void run() { ending = null; work = ""; spent = false; sync(c); } };
            main.postDelayed(ending, 6000);
            return;
        }
        work = text;
        done = d;
        total = t;
        sync(c);
    }

    private static boolean working() { return work.length() > 0 && !spent; }

    private static void sync(Context c) {
        if (self != null) { self.show(); return; }
        if (starting || !reading && !working()) return;
        if (!MainActivity.visible) return; // Android does not allow a start from the background
        try {
            starting = true;
            c.getApplicationContext().startForegroundService(new Intent(c, WorkService.class));
        } catch (RuntimeException e) {
            starting = false;
            Log.w("Tezroid", "service", e);
        }
    }

    static void channels(Context c) {
        NotificationManager m = (NotificationManager) c.getSystemService(NOTIFICATION_SERVICE);
        NotificationChannel a = new NotificationChannel("work", "Reading aloud and downloads", NotificationManager.IMPORTANCE_LOW);
        a.setShowBadge(false);
        m.createNotificationChannel(a);
        m.createNotificationChannel(new NotificationChannel("new", "New chapters", NotificationManager.IMPORTANCE_DEFAULT));
    }

    static PendingIntent openApp(Context c) {
        Intent i = new Intent(c, MainActivity.class).setAction(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER);
        return PendingIntent.getActivity(c, 0, i, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public void onCreate() {
        super.onCreate();
        self = this;
        starting = false;
        channels(this);
        lock = ((PowerManager) getSystemService(POWER_SERVICE)).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "tezroid:work");
        lock.setReferenceCounted(false);
        session = new MediaSession(this, "Tezroid");
        session.setCallback(new MediaSession.Callback() {
            @Override public void onPlay() { if (!playing) MainActivity.js("narToggle()"); }
            @Override public void onPause() { if (playing) MainActivity.js("narToggle()"); }
            @Override public void onSkipToNext() { MainActivity.js("narSkip(1)"); }
            @Override public void onSkipToPrevious() { MainActivity.js("narSkip(-1)"); }
            @Override public void onStop() { MainActivity.js("narStop()"); }
        });
        AudioAttributes a = new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build();
        focus = new AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN).setAudioAttributes(a).setWillPauseWhenDucked(true)
            .setOnAudioFocusChangeListener(new AudioManager.OnAudioFocusChangeListener() {
                @Override public void onAudioFocusChange(int f) {
                    if (f == AudioManager.AUDIOFOCUS_GAIN) {
                        if (paused && reading && !playing) MainActivity.js("narToggle()"); // a call has ended
                        paused = false;
                    } else {
                        if (playing) { paused = f != AudioManager.AUDIOFOCUS_LOSS; MainActivity.js("narToggle()"); }
                        if (f == AudioManager.AUDIOFOCUS_LOSS) hasFocus = false;
                    }
                }
            }, main).build();
        registerReceiver(unplugged, new IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY));
    }

    private final BroadcastReceiver unplugged = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) { if (playing) MainActivity.js("narToggle()"); }
    };

    @Override public int onStartCommand(Intent i, int flags, int id) {
        String a = i == null ? null : i.getAction();
        if ("toggle".equals(a)) MainActivity.js("narToggle()");
        else if ("next".equals(a)) MainActivity.js("narSkip(1)");
        else if ("back".equals(a)) MainActivity.js("narSkip(-1)");
        else if ("stop".equals(a)) MainActivity.js("narStop()");
        put(); // always, because Android waits for it after a start
        show();
        return START_NOT_STICKY;
    }

    private void show() {
        if (!reading && !working()) {
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return;
        }
        AudioManager m = (AudioManager) getSystemService(AUDIO_SERVICE);
        if (reading && playing && !hasFocus) hasFocus = m.requestAudioFocus(focus) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED;
        if (!reading && hasFocus) { m.abandonAudioFocusRequest(focus); hasFocus = false; }
        put();
        if (playing || working()) lock.acquire(6 * 3600 * 1000L); else lock.release();
    }

    private void put() {
        boolean media = reading;
        if (media) {
            session.setMetadata(new MediaMetadata.Builder().putString(MediaMetadata.METADATA_KEY_TITLE, title).putString(MediaMetadata.METADATA_KEY_ARTIST, sub).build());
            session.setPlaybackState(new PlaybackState.Builder().setActions(PlaybackState.ACTION_PLAY | PlaybackState.ACTION_PAUSE | PlaybackState.ACTION_PLAY_PAUSE | PlaybackState.ACTION_SKIP_TO_NEXT | PlaybackState.ACTION_SKIP_TO_PREVIOUS | PlaybackState.ACTION_STOP)
                .setState(playing ? PlaybackState.STATE_PLAYING : PlaybackState.STATE_PAUSED, PlaybackState.PLAYBACK_POSITION_UNKNOWN, 1).build());
        }
        session.setActive(media);
        Notification.Builder b = new Notification.Builder(this, "work").setSmallIcon(R.drawable.ic_book).setColor(getColor(R.color.icon))
            .setContentIntent(openApp(this)).setOnlyAlertOnce(true).setOngoing(true).setVisibility(Notification.VISIBILITY_PUBLIC).setShowWhen(false);
        if (media) {
            b.setContentTitle(title).setContentText(sub).setCategory(Notification.CATEGORY_TRANSPORT)
                .addAction(button(R.drawable.ic_back, "Back", "back", 1))
                .addAction(playing ? button(R.drawable.ic_pause, "Pause", "toggle", 2) : button(R.drawable.ic_play, "Play", "toggle", 2))
                .addAction(button(R.drawable.ic_next, "Skip", "next", 3))
                .addAction(button(R.drawable.ic_stop, "Stop", "stop", 4))
                .setStyle(new Notification.MediaStyle().setMediaSession(session.getSessionToken()).setShowActionsInCompactView(0, 1, 2));
        } else {
            b.setContentTitle(work.length() > 0 ? work : "Tezroid").setCategory(Notification.CATEGORY_PROGRESS);
            if (total > 0) b.setContentText(done + " of " + total).setProgress(total, Math.min(done, total), false);
        }
        int type = (media ? ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK : 0) | (working() || !media ? ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC : 0);
        try {
            if (Build.VERSION.SDK_INT >= 29) startForeground(ID, b.build(), type); else startForeground(ID, b.build());
        } catch (RuntimeException e) { // the daily time is used up, or the app is in the background
            Log.w("Tezroid", "foreground", e);
            spent = true;
            if (media && Build.VERSION.SDK_INT >= 29) try { startForeground(ID, b.build(), ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK); } catch (RuntimeException ignored) { }
        }
    }

    private Notification.Action button(int icon, String text, String act, int code) {
        PendingIntent p = PendingIntent.getService(this, code, new Intent(this, WorkService.class).setAction(act), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        return new Notification.Action.Builder(Icon.createWithResource(this, icon), text, p).build();
    }

    // Android 15 gives downloads six hours a day.
    public void onTimeout(int id, int type) { spent = true; show(); }

    @Override public void onTaskRemoved(Intent i) { reading = playing = false; show(); }

    @Override public void onDestroy() {
        self = null;
        unregisterReceiver(unplugged);
        if (hasFocus) ((AudioManager) getSystemService(AUDIO_SERVICE)).abandonAudioFocusRequest(focus);
        session.release();
        if (lock.isHeld()) lock.release();
        super.onDestroy();
        MainActivity.stopIfIdle(this);
    }
}
