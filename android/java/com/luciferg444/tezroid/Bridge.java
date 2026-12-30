package com.luciferg444.tezroid;

import android.webkit.JavascriptInterface;

/** What the page can ask Android for. These calls arrive on a thread of the web view. */
final class Bridge {
    private final MainActivity a;

    Bridge(MainActivity a) { this.a = a; }

    private void ui(Runnable r) { a.runOnUiThread(r); }

    @JavascriptInterface public void ready() { ui(new Runnable() { @Override public void run() { a.pageReady(); } }); }

    @JavascriptInterface public String insets() { return a.insets; }

    @JavascriptInterface public String version() { return a.version(); }

    @JavascriptInterface public void pick() { ui(new Runnable() { @Override public void run() { a.pickBook(); } }); }

    /** One file that brings a novel up to date. The page gets its path. */
    @JavascriptInterface public void pickNewer() { ui(new Runnable() { @Override public void run() { a.pickNewer(); } }); }

    @JavascriptInterface public void save(final String name) { ui(new Runnable() { @Override public void run() { a.saveExport(name); } }); }

    @JavascriptInterface public void share(final String name) { ui(new Runnable() { @Override public void run() { a.shareExport(name); } }); }

    @JavascriptInterface public void shareText(final String t) { ui(new Runnable() { @Override public void run() { a.shareText(t); } }); }

    @JavascriptInterface public void copy(final String t, final String html) { ui(new Runnable() { @Override public void run() { a.copy(t, html); } }); }

    /** What was copied, for a button, because holding a finger on an empty box is hard to find. */
    @JavascriptInterface public String paste() { return a.paste(); }

    @JavascriptInterface public void browse(final String u) { ui(new Runnable() { @Override public void run() { a.browse(u); } }); }

    @JavascriptInterface public void backup() { ui(new Runnable() { @Override public void run() { a.backup(); } }); }

    @JavascriptInterface public void restore() { ui(new Runnable() { @Override public void run() { a.restore(); } }); }

    @JavascriptInterface public boolean canScan() { return Scan.allowed(a); }

    @JavascriptInterface public void askScan() { ui(new Runnable() { @Override public void run() { a.askScan(); } }); }

    @JavascriptInterface public void scan() { Scan.start(a.getApplicationContext()); }

    @JavascriptInterface public void stopScan() { Scan.stop(); }

    @JavascriptInterface public void bring(final String paths) { ui(new Runnable() { @Override public void run() { a.bringPaths(paths); } }); }

    /** How the edges of the screen look now. */
    @JavascriptInterface public void look(final boolean dark, final boolean hide, final String color) { ui(new Runnable() { @Override public void run() { a.look(dark, hide, color); } }); }

    /** What the page wants while a novel is open. */
    @JavascriptInterface public void reader(final boolean ownMenu, final boolean keepOn, final boolean volume) {
        ui(new Runnable() { @Override public void run() { a.reader(ownMenu, keepOn, volume); } });
    }

    @JavascriptInterface public void narrator(final boolean on, final boolean playing, final String title, final String sub) {
        ui(new Runnable() { @Override public void run() { a.narrator(on, playing, title, sub); } });
    }

    @JavascriptInterface public String voices() { return a.speech.list(); }

    @JavascriptInterface public void refreshVoices() { a.speech.refresh(); }

    @JavascriptInterface public void voiceSettings() { ui(new Runnable() { @Override public void run() { a.voiceSettings(); } }); }

    @JavascriptInterface public void speak(final String id, final String text, final String voice, final float rate) { a.speech.speak(id, text, voice, rate); }

    @JavascriptInterface public void hush() { a.speech.cancel(); }
}
