package com.luciferg444.tezroid;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import android.util.Log;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.URL;
import java.nio.charset.Charset;
import java.security.KeyStore;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.List;
import java.util.TimeZone;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** Starts the reader's engine, a program of its own, and talks to it. */
final class Engine {
    interface Listener {
        void ready();
        void failed(String why);
        void work(String text, int done, int total);
    }

    static final Charset UTF8 = Charset.forName("UTF-8");
    private static final String TAG = "Tezroid";
    private static Engine one;

    static synchronized Engine get(Context c) {
        if (one == null) one = new Engine(c.getApplicationContext());
        return one;
    }

    private final Context ctx;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final ExecutorService names = Executors.newCachedThreadPool();
    private final List<Listener> listeners = new ArrayList<Listener>();
    private final StringBuilder log = new StringBuilder();
    private Process process, old;
    private OutputStream in;
    private String token = "";
    private int port;
    private boolean ready;

    /** What runs in the engine now; empty when nothing does. */
    String workText = "";
    int workDone, workTotal;

    private Engine(Context c) { ctx = c; }

    // Everything below runs on the main thread, except the two readers.

    void listen(Listener l) {
        if (!listeners.contains(l)) listeners.add(l);
        if (ready) l.ready();
    }

    void forget(Listener l) { listeners.remove(l); }

    boolean isReady() { return ready; }

    String base() { return "http://127.0.0.1:" + port; }

    String token() { return token; }

    File importDir() { return new File(ctx.getFilesDir(), "incoming"); }

    File exportDir() { return new File(ctx.getCacheDir(), "export"); }

    synchronized String log() { return log.toString(); }

    private synchronized void note(String line) {
        log.append(line).append('\n');
        if (log.length() > 12000) log.delete(0, log.length() - 8000);
    }

    void start() {
        if (process != null) return;
        if (old != null && old.isAlive()) { // the last one is still saving; two must never share a library
            main.postDelayed(new Runnable() { @Override public void run() { start(); } }, 150);
            return;
        }
        old = null;
        final SharedPreferences p = ctx.getSharedPreferences("engine", 0);
        try {
            byte[] r = new byte[32];
            new SecureRandom().nextBytes(r);
            token = Base64.encodeToString(r, Base64.NO_WRAP | Base64.URL_SAFE | Base64.NO_PADDING);
            File exe = new File(ctx.getApplicationInfo().nativeLibraryDir, "libtezroid.so");
            if (!exe.exists()) throw new IOException("This phone's processor is not supported. Tezroid needs a 64-bit ARM phone.");
            ProcessBuilder b = new ProcessBuilder(exe.getPath());
            b.directory(ctx.getFilesDir());
            b.environment().put("TMPDIR", ctx.getCacheDir().getPath());
            b.environment().put("HOME", ctx.getFilesDir().getPath());
            JSONObject o = new JSONObject();
            o.put("data", ctx.getFilesDir().getPath());
            o.put("cache", ctx.getCacheDir().getPath());
            o.put("token", token);
            o.put("secret", secret(p));
            o.put("port", p.getInt("port", 0));
            o.put("zone", TimeZone.getDefault().getID());
            o.put("dns", true);
            process = b.start();
            in = process.getOutputStream();
            in.write((o.toString() + "\n").getBytes(UTF8));
            in.flush();
        } catch (final Exception e) {
            Log.e(TAG, "engine", e);
            note(String.valueOf(e));
            process = null;
            final String why = String.valueOf(e.getMessage());
            for (Listener l : new ArrayList<Listener>(listeners)) l.failed(why);
            return;
        }
        final Process mine = process;
        new Thread("engine-out") {
            @Override public void run() { read(mine, p); }
        }.start();
        new Thread("engine-err") {
            @Override public void run() {
                try {
                    BufferedReader r = new BufferedReader(new InputStreamReader(mine.getErrorStream(), UTF8));
                    for (String s = r.readLine(); s != null; s = r.readLine()) { note(s); Log.w(TAG, s); }
                } catch (IOException ignored) { }
            }
        }.start();
    }

    private void read(final Process mine, final SharedPreferences p) {
        try {
            BufferedReader r = new BufferedReader(new InputStreamReader(mine.getInputStream(), UTF8));
            for (String s = r.readLine(); s != null; s = r.readLine()) {
                if (s.startsWith("DNS ")) {
                    final String[] q = s.split(" ", 3);
                    if (q.length == 3) names.execute(new Runnable() { @Override public void run() { find(q[1], q[2]); } });
                } else if (s.startsWith("READY ")) {
                    final int n = Integer.parseInt(s.substring(6).trim());
                    main.post(new Runnable() { @Override public void run() {
                        if (process != mine) return;
                        port = n;
                        ready = true;
                        p.edit().putInt("port", n).apply();
                        for (Listener l : new ArrayList<Listener>(listeners)) l.ready();
                    } });
                } else if (s.startsWith("WORK ")) {
                    final JSONObject o = new JSONObject(s.substring(5));
                    main.post(new Runnable() { @Override public void run() {
                        workText = o.optString("text");
                        workDone = o.optInt("done");
                        workTotal = o.optInt("total");
                        for (Listener l : new ArrayList<Listener>(listeners)) l.work(workText, workDone, workTotal);
                    } });
                }
            }
        } catch (Exception e) {
            note(String.valueOf(e));
        }
        int code = -1;
        try { code = mine.waitFor(); } catch (InterruptedException ignored) { }
        final int exit = code;
        main.post(new Runnable() { @Override public void run() {
            if (process != mine) return; // stopped on purpose
            process = null;
            in = null;
            ready = false;
            workText = "";
            note("The engine ended with code " + exit);
            for (Listener l : new ArrayList<Listener>(listeners)) { l.work("", 0, 0); l.failed("The reading engine stopped."); }
        } });
    }

    private void find(String id, String host) {
        StringBuilder b = new StringBuilder("DNS " + id + " ");
        try {
            String sep = "";
            for (InetAddress a : InetAddress.getAllByName(host)) {
                b.append(sep).append(a.getHostAddress());
                sep = ",";
            }
        } catch (Exception ignored) { }
        send(b.append('\n').toString());
    }

    private void send(String line) {
        OutputStream o = in;
        if (o == null) return;
        synchronized (this) {
            try { o.write(line.getBytes(UTF8)); o.flush(); } catch (IOException ignored) { }
        }
    }

    /** Closing its input lets the engine save and stop by itself. */
    void stop() {
        OutputStream o = in;
        if (process != null) old = process;
        process = null;
        in = null;
        ready = false;
        workText = "";
        if (o != null) try { o.close(); } catch (IOException ignored) { }
    }

    HttpURLConnection open(String path, String method) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(base() + path).openConnection();
        c.setRequestMethod(method);
        c.setRequestProperty("X-Tez", token);
        c.setConnectTimeout(10000);
        return c;
    }

    /** A request from a background thread, with a small JSON answer. */
    JSONObject call(String path, String method) throws Exception {
        HttpURLConnection c = open(path, method);
        c.setReadTimeout(30000);
        if (method.equals("POST")) { c.setDoOutput(true); c.setFixedLengthStreamingMode(0); c.getOutputStream().close(); }
        try { return answer(c); } finally { c.disconnect(); }
    }

    static JSONObject answer(HttpURLConnection c) throws Exception {
        boolean ok = c.getResponseCode() == 200;
        InputStream i = ok ? c.getInputStream() : c.getErrorStream();
        java.io.ByteArrayOutputStream b = new java.io.ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        if (i != null) for (int n = i.read(buf); n >= 0; n = i.read(buf)) b.write(buf, 0, n);
        JSONObject o = new JSONObject(new String(b.toByteArray(), UTF8));
        if (!ok) throw new IOException(o.optString("error", "Something went wrong"));
        return o;
    }

    /**
     * The secret that encrypts API keys. It is stored encrypted with a key that
     * never leaves Android's key store.
     */
    private String secret(SharedPreferences p) throws Exception {
        KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        SecretKey k = (SecretKey) ks.getKey("api-keys", null);
        String saved = p.getString("secret", "");
        if (k != null && saved.length() > 0) {
            try {
                String[] s = saved.split(":");
                Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
                c.init(Cipher.DECRYPT_MODE, k, new GCMParameterSpec(128, Base64.decode(s[0], Base64.NO_WRAP)));
                return Base64.encodeToString(c.doFinal(Base64.decode(s[1], Base64.NO_WRAP)), Base64.NO_WRAP);
            } catch (Exception e) {
                note("The saved secret could not be read: " + e); // API keys must be entered again
            }
        }
        KeyGenerator g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        g.init(new KeyGenParameterSpec.Builder("api-keys", KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        k = g.generateKey();
        byte[] b = new byte[32];
        new SecureRandom().nextBytes(b);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, k);
        byte[] sealed = c.doFinal(b);
        p.edit().putString("secret", Base64.encodeToString(c.getIV(), Base64.NO_WRAP) + ":" + Base64.encodeToString(sealed, Base64.NO_WRAP)).apply();
        return Base64.encodeToString(b, Base64.NO_WRAP);
    }
}
