package com.luciferg444.tezroid;

import android.Manifest;
import android.content.Context;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Environment;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.File;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/** Looks through the storage of the phone, and an SD card, for EPUB and PDF files. */
final class Scan {
    private static volatile int turn;
    private static final int MOST = 5000;

    static boolean allowed(Context c) {
        if (Build.VERSION.SDK_INT >= 30) {
            try { return Environment.isExternalStorageManager(); } catch (RuntimeException e) { return false; } // no storage at the moment
        }
        return c.checkSelfPermission(Manifest.permission.READ_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED;
    }

    static void stop() { turn++; }

    static void start(final Context c) {
        final int my = ++turn;
        new Thread("scan") { @Override public void run() {
            JSONArray l = new JSONArray();
            try {
                Set<String> seen = new HashSet<String>();
                for (File root : roots(c)) look(root, root.equals(Environment.getExternalStorageDirectory()) ? "" : "SD card", l, seen, my);
            } catch (Exception e) {
                Log.w("Tezroid", "scan", e);
            }
            if (my == turn) MainActivity.js("phoneScanned(" + l + ")");
        } }.start();
    }

    private static List<File> roots(Context c) {
        List<File> l = new ArrayList<File>();
        l.add(Environment.getExternalStorageDirectory());
        for (File f : c.getExternalFilesDirs(null)) {
            if (f == null) continue;
            int i = f.getPath().indexOf("/Android/data/");
            if (i <= 0) continue;
            File r = new File(f.getPath().substring(0, i));
            if (!l.contains(r)) l.add(r);
        }
        return l;
    }

    private static void look(File root, String place, JSONArray out, Set<String> seen, int my) throws JSONException {
        ArrayDeque<File> dirs = new ArrayDeque<File>();
        dirs.add(root);
        long told = 0;
        while (!dirs.isEmpty() && my == turn && out.length() < MOST) {
            File dir = dirs.poll();
            try { if (!seen.add(dir.getCanonicalPath())) continue; } catch (java.io.IOException e) { continue; } // a link that leads back
            File[] l = dir.listFiles();
            if (l == null) continue;
            String in = dir.getPath().substring(root.getPath().length());
            for (File f : l) {
                String n = f.getName(), low = n.toLowerCase(Locale.ROOT);
                if (n.startsWith(".")) continue; // hidden, or in the bin
                if (f.isDirectory()) {
                    if (!in.equals("/Android") || n.equals("media")) dirs.add(f); // Android closes the others
                } else if ((low.endsWith(".epub") || low.endsWith(".pdf")) && f.length() > 0 && out.length() < MOST) {
                    String at = (place + in).replaceFirst("^/", "");
                    out.put(new JSONObject().put("p", f.getPath()).put("n", f.length()).put("t", f.lastModified()).put("d", at.isEmpty() ? "Main folder" : at));
                }
            }
            if (System.currentTimeMillis() - told > 250) {
                told = System.currentTimeMillis();
                MainActivity.js("phoneScanning(" + out.length() + ")");
            }
        }
    }

    private Scan() { }
}
