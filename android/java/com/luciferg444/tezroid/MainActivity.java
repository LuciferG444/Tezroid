package com.luciferg444.tezroid;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.database.Cursor;
import android.graphics.Color;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.DocumentsContract;
import android.provider.OpenableColumns;
import android.provider.Settings;
import android.util.Log;
import android.view.KeyEvent;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.CookieManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.net.HttpURLConnection;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class MainActivity extends Activity implements Engine.Listener {
    private static final int PICK = 1, SAVE = 2, BACKUP = 3, RESTORE = 4, PICTURE = 5, ASK = 6, FILES = 7, NEWER = 8;
    static boolean visible;
    private static MainActivity self;
    private static final Handler main = new Handler(Looper.getMainLooper());

    volatile String insets = "{}";
    Speech speech;
    private Engine engine;
    private FrameLayout root;
    private PageView page;
    private String loaded = "";
    private boolean pageIsReady, volume;
    private final List<String> waiting = new ArrayList<String>();
    private ValueCallback<Uri[]> picture;
    private int imports;

    /** Runs a script in the page, from any thread. It waits until the page is ready. */
    static void js(final String code) {
        main.post(new Runnable() { @Override public void run() { if (self != null) self.run(code); } });
    }

    private void run(String code) {
        if (page != null && pageIsReady) page.evaluateJavascript(code, null); else waiting.add(code);
    }

    /** The engine uses memory, so it stops when nobody needs it. */
    static void stopIfIdle(Context c) {
        Engine e = Engine.get(c);
        if (self == null && !WorkService.active() && CheckJob.running == null) e.stop();
    }

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        self = this;
        catchCrashes();
        Window w = getWindow();
        if (Build.VERSION.SDK_INT >= 30) w.setDecorFitsSystemWindows(false);
        if (Build.VERSION.SDK_INT >= 29) { w.setNavigationBarContrastEnforced(false); w.setStatusBarContrastEnforced(false); }
        root = new FrameLayout(this);
        setContentView(root);
        root.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override public WindowInsets onApplyWindowInsets(View v, WindowInsets i) { return edges(i); }
        });
        look((getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES, false, "");
        WorkService.channels(this);
        CheckJob.schedule(this);
        cleanImports();
        speech = new Speech(this, new Speech.Out() { @Override public void js(String code) { MainActivity.js(code); } });
        makePage();
        engine = Engine.get(this);
        engine.listen(this);
        engine.start();
        if (state == null) take(getIntent());
        lastCrash();
    }

    private void makePage() {
        if (page != null) { root.removeView(page); page.destroy(); }
        pageIsReady = false;
        loaded = "";
        try {
            page = new PageView(this);
        } catch (RuntimeException e) { // Android System WebView is missing or being updated
            page = null;
            problem("Tezroid needs Android System WebView. Update or enable it in the Play Store, then open Tezroid again.");
            return;
        }
        WebSettings s = page.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setSupportZoom(false);
        s.setTextZoom(100); // the app has its own text size
        page.setVerticalScrollBarEnabled(false);
        page.setBackgroundColor(Color.TRANSPARENT);
        page.setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, false);
        page.addJavascriptInterface(new Bridge(this), "Android");
        page.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                String u = r.getUrl().toString();
                if (engine.isReady() && u.startsWith(engine.base() + "/")) return false;
                if (r.isForMainFrame()) browse(u);
                return true;
            }

            @Override public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
                if (r.isForMainFrame()) problem("The library could not be shown: " + e.getDescription());
            }

            @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
                WorkService.narrator(MainActivity.this, false, false, "", "");
                makePage(); // the page starts again; what was read or written is saved
                if (engine.isReady()) ready();
                return true;
            }
        });
        page.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (picture != null) picture.onReceiveValue(null);
                picture = cb;
                String[] want = p.getAcceptTypes(); // pictures, or font files, for which Android has no common type
                boolean pictures = want == null || want.length == 0 || want[0].length() == 0 || want[0].startsWith("image");
                Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType(pictures ? "image/*" : "*/*");
                if (p.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE) i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                if (!go(i, PICTURE)) { picture = null; return false; }
                return true;
            }
        });
        root.addView(page, new FrameLayout.LayoutParams(-1, -1));
    }

    /* ---------- the engine ---------- */

    @Override public void ready() {
        if (page == null || loaded.equals(engine.token())) return;
        loaded = engine.token();
        pageIsReady = false;
        CookieManager.getInstance().setCookie(engine.base(), "tez=" + engine.token() + "; Path=/; HttpOnly; SameSite=Strict", new ValueCallback<Boolean>() {
            @Override public void onReceiveValue(Boolean ok) { if (page != null) page.loadUrl(engine.base() + "/"); }
        });
    }

    @Override public void failed(String why) { problem(why); }

    @Override public void work(String text, int done, int total) {
        if (text.length() > 0) askToNotify();
        WorkService.work(this, text, done, total);
    }

    void pageReady() {
        pageIsReady = true;
        for (String c : waiting) page.evaluateJavascript(c, null);
        waiting.clear();
    }

    private void problem(final String why) {
        if (isFinishing()) return;
        final String report = report() + "\n" + why + "\n" + (engine == null ? "" : engine.log());
        new AlertDialog.Builder(this).setTitle("Tezroid could not start").setMessage(why).setCancelable(false)
            .setPositiveButton("Try again", new DialogInterface.OnClickListener() { @Override public void onClick(DialogInterface d, int n) {
                makePage();
                if (engine.isReady()) ready(); else engine.start();
            } })
            .setNegativeButton("Copy report", new DialogInterface.OnClickListener() { @Override public void onClick(DialogInterface d, int n) { copy(report, ""); finish(); } }).show();
    }

    String version() {
        try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; } catch (PackageManager.NameNotFoundException e) { return ""; }
    }

    private String report() {
        String web = "none";
        if (Build.VERSION.SDK_INT >= 26 && WebView.getCurrentWebViewPackage() != null) web = WebView.getCurrentWebViewPackage().versionName;
        return "Tezroid " + version() + ", Android " + Build.VERSION.RELEASE + " (" + Build.VERSION.SDK_INT + "), " + Build.MANUFACTURER + " " + Build.MODEL + ", WebView " + web;
    }

    private void catchCrashes() {
        final Thread.UncaughtExceptionHandler was = Thread.getDefaultUncaughtExceptionHandler();
        final File f = new File(getFilesDir(), "crash.txt");
        final String head = report();
        Thread.setDefaultUncaughtExceptionHandler(new Thread.UncaughtExceptionHandler() {
            @Override public void uncaughtException(Thread t, Throwable e) {
                try {
                    StringWriter s = new StringWriter();
                    e.printStackTrace(new PrintWriter(s, true));
                    FileOutputStream o = new FileOutputStream(f);
                    o.write((head + "\n" + s).getBytes(Engine.UTF8));
                    o.close();
                } catch (IOException ignored) { }
                if (was != null) was.uncaughtException(t, e);
            }
        });
    }

    private void lastCrash() {
        File f = new File(getFilesDir(), "crash.txt");
        if (!f.exists()) return;
        try {
            byte[] b = new byte[(int) Math.min(f.length(), 20000)];
            FileInputStream i = new FileInputStream(f);
            int n = i.read(b);
            i.close();
            final String text = new String(b, 0, Math.max(n, 0), Engine.UTF8);
            new AlertDialog.Builder(this).setTitle("Tezroid closed by itself last time").setMessage("Your novels are safe. To get this fixed, copy the report and paste it in your project chat.")
                .setPositiveButton("Copy report", new DialogInterface.OnClickListener() { @Override public void onClick(DialogInterface d, int k) { copy(text, ""); } })
                .setNegativeButton("Close", null).show();
        } catch (IOException ignored) { }
        f.delete();
    }

    /* ---------- the screen ---------- */

    private WindowInsets edges(WindowInsets i) {
        float d = getResources().getDisplayMetrics().density;
        int top, bottom, left, right, cut = 0, low = 0, keys;
        if (Build.VERSION.SDK_INT >= 30) {
            Insets b = i.getInsetsIgnoringVisibility(WindowInsets.Type.systemBars()), c = i.getInsets(WindowInsets.Type.displayCutout());
            keys = i.isVisible(WindowInsets.Type.ime()) ? i.getInsets(WindowInsets.Type.ime()).bottom : 0;
            top = Math.max(b.top, c.top);
            bottom = Math.max(b.bottom, c.bottom);
            left = Math.max(b.left, c.left);
            right = Math.max(b.right, c.right);
            cut = c.top;
            low = c.bottom;
        } else {
            top = i.getSystemWindowInsetTop();
            bottom = i.getSystemWindowInsetBottom();
            left = i.getSystemWindowInsetLeft();
            right = i.getSystemWindowInsetRight();
            keys = bottom > 150 * d ? bottom : 0;
            if (keys > 0) bottom = 0;
            if (Build.VERSION.SDK_INT >= 28 && i.getDisplayCutout() != null) { cut = i.getDisplayCutout().getSafeInsetTop(); low = i.getDisplayCutout().getSafeInsetBottom(); }
        }
        root.setPadding(0, 0, 0, keys);
        insets = String.format(Locale.US, "{\"top\":%.2f,\"bottom\":%.2f,\"left\":%.2f,\"right\":%.2f,\"cut\":%.2f,\"low\":%.2f,\"keys\":%b}", top / d, keys > 0 ? 0f : bottom / d, left / d, right / d, cut / d, low / d, keys > 0);
        if (pageIsReady) run("phoneInsets(" + insets + ")");
        // The page has them now; the web view must not add them a second time.
        return Build.VERSION.SDK_INT >= 30 ? WindowInsets.CONSUMED : i.consumeSystemWindowInsets();
    }

    /** dark says that the page is dark, so that Android's signs are light. */
    void look(boolean dark, boolean hide, String color) {
        Window w = getWindow();
        if (color.length() > 0) try { root.setBackgroundColor(Color.parseColor(color)); } catch (IllegalArgumentException ignored) { }
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController c = w.getInsetsController();
            if (c == null) return;
            int light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            c.setSystemBarsAppearance(dark ? 0 : light, light);
            c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
            if (hide) c.hide(WindowInsets.Type.systemBars()); else c.show(WindowInsets.Type.systemBars());
        } else {
            int f = View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION;
            if (!dark) f |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            if (hide) f |= View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY;
            w.getDecorView().setSystemUiVisibility(f);
        }
    }

    void reader(boolean ownMenu, boolean keepOn, boolean vol) {
        if (page != null) page.ownMenu = ownMenu;
        volume = vol;
        if (keepOn) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON); else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    }

    @Override public boolean dispatchKeyEvent(KeyEvent e) {
        int k = e.getKeyCode();
        if (volume && (k == KeyEvent.KEYCODE_VOLUME_DOWN || k == KeyEvent.KEYCODE_VOLUME_UP)) {
            if (e.getAction() == KeyEvent.ACTION_DOWN) run("phoneTurn(" + (k == KeyEvent.KEYCODE_VOLUME_DOWN ? 1 : -1) + ")");
            return true;
        }
        return super.dispatchKeyEvent(e);
    }

    @Override public void onBackPressed() {
        if (page == null || !pageIsReady) { moveTaskToBack(true); return; }
        page.evaluateJavascript("phoneBack()", new ValueCallback<String>() {
            @Override public void onReceiveValue(String v) { if (!"true".equals(v)) moveTaskToBack(true); }
        });
    }

    @Override protected void onStart() {
        super.onStart();
        visible = true;
        if (page != null) page.onResume();
        if (engine != null) {
            engine.start(); // if it had stopped
            if (engine.workText.length() > 0) WorkService.work(this, engine.workText, engine.workDone, engine.workTotal);
        }
        run("phoneResume()");
    }

    @Override protected void onStop() {
        visible = false;
        if (pageIsReady) run("phonePause()");
        super.onStop();
    }

    @Override protected void onDestroy() {
        if (self == this) self = null;
        engine.forget(this);
        speech.close();
        WorkService.narrator(this, false, false, "", "");
        if (page != null) { root.removeView(page); page.destroy(); page = null; }
        super.onDestroy();
        stopIfIdle(this);
    }

    /* ---------- the narrator ---------- */

    void narrator(boolean on, boolean playing, String title, String sub) {
        if (page != null) page.awake = on;
        if (on) askToNotify();
        WorkService.narrator(this, on, playing, title, sub);
    }

    void voiceSettings() {
        if (!go(new Intent("com.android.settings.TTS_SETTINGS"), 0)) go(new Intent(Settings.ACTION_SETTINGS), 0);
    }

    private void askToNotify() {
        if (Build.VERSION.SDK_INT < 33 || !visible || checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) return;
        if (getPreferences(0).getBoolean("asked", false)) return;
        getPreferences(0).edit().putBoolean("asked", true).apply();
        requestPermissions(new String[] { Manifest.permission.POST_NOTIFICATIONS }, ASK);
    }

    /* ---------- files ---------- */

    private boolean go(Intent i, int code) {
        try {
            if (code == 0) startActivity(i); else startActivityForResult(i, code);
            return true;
        } catch (ActivityNotFoundException e) {
            if (code != 0) toast("This phone has no app for that.");
            return false;
        }
    }

    void toast(String t) { js("toast(" + JSONObject.quote(t) + ")"); }

    void pickBook() {
        // Many apps give books a wrong type, so every file can be chosen.
        go(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true), PICK);
    }

    void pickNewer() { go(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"), NEWER); }

    void saveExport(String name) {
        go(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/epub+zip").putExtra(Intent.EXTRA_TITLE, new File(name).getName()), SAVE);
    }

    void shareExport(String name) {
        File f = new File(engine.exportDir(), new File(name).getName());
        if (!f.isFile()) { toast("Export the novel again."); return; }
        Uri u = ShareProvider.uri(f);
        Intent i = new Intent(Intent.ACTION_SEND).setType("application/epub+zip").putExtra(Intent.EXTRA_STREAM, u).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        i.setClipData(ClipData.newRawUri(f.getName(), u));
        go(Intent.createChooser(i, "Share the novel"), 0);
    }

    void shareText(String t) { go(Intent.createChooser(new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, t), "Send to a chat app"), 0); }

    void copy(String t, String html) {
        ClipData c = html.length() > 0 ? ClipData.newHtmlText("Tezroid", t, html) : ClipData.newPlainText("Tezroid", t);
        try { ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(c); } catch (RuntimeException e) { toast("The text is too long to copy."); }
    }

    String paste() {
        try {
            ClipData c = ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).getPrimaryClip();
            if (c == null || c.getItemCount() == 0) return "{}";
            ClipData.Item i = c.getItemAt(0);
            CharSequence t = i.getText();
            return new JSONObject().put("text", t == null ? "" : t.toString()).put("html", i.getHtmlText() == null ? "" : i.getHtmlText()).toString();
        } catch (Exception e) { return "{}"; }
    }

    private static Uri[] chosen(Intent d) {
        if (d == null) return null;
        ClipData c = d.getClipData();
        if (c == null || c.getItemCount() == 0) return d.getData() == null ? null : new Uri[] { d.getData() };
        Uri[] l = new Uri[c.getItemCount()];
        for (int i = 0; i < l.length; i++) l[i] = c.getItemAt(i).getUri();
        return l;
    }

    void browse(String u) {
        if (u.startsWith("http://") || u.startsWith("https://")) if (!go(new Intent(Intent.ACTION_VIEW, Uri.parse(u)), 0)) toast("No browser was found.");
    }

    void backup() {
        String day = new SimpleDateFormat("yyyy-MM-dd", Locale.US).format(new Date());
        go(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/zip").putExtra(Intent.EXTRA_TITLE, "Tezroid backup " + day + ".zip"), BACKUP);
    }

    /** Asks Android to let the app look through the storage. */
    void askScan() {
        if (Build.VERSION.SDK_INT < 30) {
            requestPermissions(new String[] { Manifest.permission.READ_EXTERNAL_STORAGE }, FILES);
            return;
        }
        try {
            startActivityForResult(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:" + getPackageName())), FILES);
        } catch (ActivityNotFoundException e) {
            go(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION), FILES);
        }
    }

    @Override public void onRequestPermissionsResult(int code, String[] p, int[] r) {
        super.onRequestPermissionsResult(code, p, r);
        if (code == FILES) js("phoneScanAllowed(" + Scan.allowed(this) + ")");
    }

    void bringPaths(String paths) {
        List<Uri> l = new ArrayList<Uri>();
        try {
            JSONArray a = new JSONArray(paths);
            for (int i = 0; i < a.length(); i++) l.add(Uri.fromFile(new File(a.getString(i))));
        } catch (org.json.JSONException e) { return; }
        bring(l, true, "phoneOpen");
    }

    void restore() { go(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"), RESTORE); }

    @Override protected void onActivityResult(int code, int result, Intent d) {
        if (code == FILES) { js("phoneScanAllowed(" + Scan.allowed(this) + ")"); return; }
        final Uri u = result == RESULT_OK && d != null ? d.getData() : null;
        if (code == PICTURE) {
            if (picture != null) picture.onReceiveValue(chosen(result == RESULT_OK ? d : null));
            picture = null;
        } else if (code == PICK && result == RESULT_OK && d != null) {
            List<Uri> l = new ArrayList<Uri>();
            ClipData c = d.getClipData();
            if (c != null) for (int i = 0; i < c.getItemCount(); i++) l.add(c.getItemAt(i).getUri());
            else if (u != null) l.add(u);
            bring(l, false, "phoneOpen");
        } else if (u != null && code == NEWER) {
            bring(java.util.Collections.singletonList(u), false, "phoneNewer");
        } else if (u != null && code == SAVE) {
            background("Saving…", u, new Job() { @Override public String run() throws Exception {
                File[] f = engine.exportDir().listFiles();
                if (f == null || f.length == 0) throw new IOException("Export the novel again.");
                pour(new FileInputStream(f[0]), getContentResolver().openOutputStream(u, "wt"));
                return "toast('Saved.')";
            } });
        } else if (u != null && code == BACKUP) {
            background("Saving your library…", u, new Job() { @Override public String run() throws Exception {
                HttpURLConnection c = engine.open("/phone/backup", "GET");
                if (c.getResponseCode() != 200) throw new IOException("The backup did not work.");
                pour(c.getInputStream(), getContentResolver().openOutputStream(u, "wt"));
                return "toast('The backup is saved.')";
            } });
        } else if (u != null && code == RESTORE) {
            background("Adding the novels…", null, new Job() { @Override public String run() throws Exception {
                HttpURLConnection c = engine.open("/phone/restore", "POST");
                c.setDoOutput(true);
                c.setChunkedStreamingMode(1 << 18);
                pour(getContentResolver().openInputStream(u), c.getOutputStream());
                return "phoneRestored(" + Engine.answer(c) + ")";
            } });
        }
    }

    private interface Job { String run() throws Exception; }

    /** Runs a long job. A file that could not be finished is deleted. */
    private void background(String start, final Uri half, final Job j) {
        js("phoneBusy(" + JSONObject.quote(start) + ")");
        new Thread("job") { @Override public void run() {
            String done;
            try {
                done = j.run();
            } catch (Exception e) {
                Log.w("Tezroid", "job", e);
                if (half != null) try { DocumentsContract.deleteDocument(getContentResolver(), half); } catch (Exception ignored) { }
                String m = e.getMessage();
                done = "toast(" + JSONObject.quote(m == null ? "That did not work." : Character.toUpperCase(m.charAt(0)) + m.substring(1)) + ")";
            }
            js("phoneBusy('');" + done);
        } }.start();
    }

    static void pour(InputStream in, OutputStream out) throws IOException {
        if (in == null || out == null) throw new IOException("The file could not be opened.");
        try {
            byte[] b = new byte[1 << 17];
            for (int n = in.read(b); n >= 0; n = in.read(b)) out.write(b, 0, n);
            out.flush();
        } finally {
            in.close();
            out.close();
        }
    }

    /* ---------- books from other apps ---------- */

    @Override protected void onNewIntent(Intent i) { super.onNewIntent(i); take(i); }

    private static final Pattern LINK = Pattern.compile("https?://\\S+");

    @SuppressWarnings("deprecation")
    private void take(Intent i) {
        if (i == null || (i.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return;
        List<Uri> l = new ArrayList<Uri>();
        if (Intent.ACTION_VIEW.equals(i.getAction()) && i.getData() != null) l.add(i.getData());
        else if (Intent.ACTION_SEND.equals(i.getAction())) {
            Object s = i.getParcelableExtra(Intent.EXTRA_STREAM);
            if (s instanceof Uri) l.add((Uri) s);
            else if (i.getStringExtra(Intent.EXTRA_TEXT) != null) {
                Matcher m = LINK.matcher(i.getStringExtra(Intent.EXTRA_TEXT));
                if (m.find()) js("phoneLink(" + JSONObject.quote(m.group()) + ")"); else toast("There is no link in this text.");
            }
        }
        setIntent(new Intent());
        if (!l.isEmpty()) bring(l, false, "phoneOpen");
    }

    /** Copies chosen files into the app, where the engine can read them. */
    private void bring(final List<Uri> l, final boolean own, final String then) {
        final long now = System.currentTimeMillis();
        js("phoneBusy(" + JSONObject.quote(l.size() == 1 ? "Opening…" : "Adding " + l.size() + " files…") + ")");
        new Thread("bring") { @Override public void run() {
            JSONArray a = new JSONArray();
            int bad = 0;
            for (Uri u : l) {
                try {
                    if (!own && !"content".equals(u.getScheme())) throw new IOException("not a shared file");
                    File dir = new File(engine.importDir(), now + "-" + (imports++));
                    if (!dir.mkdirs()) throw new IOException("no space");
                    File f = new File(dir, own ? fit(u.getLastPathSegment()) : name(u));
                    pour(getContentResolver().openInputStream(u), new FileOutputStream(f));
                    a.put(typed(f).getPath());
                } catch (Exception e) {
                    Log.w("Tezroid", "file", e);
                    bad++;
                }
            }
            js("phoneBusy('');" + then + "(" + a + "," + bad + ")");
        } }.start();
    }

    private String name(Uri u) {
        String n = null;
        try {
            Cursor c = getContentResolver().query(u, new String[] { OpenableColumns.DISPLAY_NAME }, null, null, null);
            if (c != null) { if (c.moveToFirst()) n = c.getString(0); c.close(); }
        } catch (RuntimeException ignored) { }
        return fit(n == null ? "book" : n);
    }

    private static String fit(String n) {
        n = n.replaceAll("[\\\\/|:*?\"<>\\x00-\\x1f]", " ").trim();
        while (n.getBytes(Engine.UTF8).length > 200) n = n.substring(n.offsetByCodePoints(0, 1)); // Android allows 255 bytes, and a Hindi letter takes three
        return n.length() == 0 || n.startsWith(".") ? "book" + n : n;
    }

    /** A name without a known ending gets the one that fits the file. */
    private static File typed(File f) throws IOException {
        String n = f.getName().toLowerCase(Locale.ROOT);
        if (n.endsWith(".epub") || n.endsWith(".pdf") || n.endsWith(".zip")) return f;
        FileInputStream i = new FileInputStream(f);
        int a = i.read(), b = i.read();
        i.close();
        File to = new File(f.getParentFile(), f.getName() + (a == '%' && b == 'P' ? ".pdf" : ".epub"));
        return f.renameTo(to) ? to : f;
    }

    /** The library keeps its own copy, so old ones can go. */
    private void cleanImports() {
        File[] l = new File(getFilesDir(), "incoming").listFiles();
        if (l == null) return;
        for (File d : l) {
            if (System.currentTimeMillis() - d.lastModified() < 2 * 24 * 3600 * 1000L) continue;
            File[] in = d.listFiles();
            if (in != null) for (File f : in) f.delete();
            d.delete();
        }
    }
}
