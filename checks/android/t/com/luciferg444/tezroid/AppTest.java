package com.luciferg444.tezroid;
import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;
import android.app.*; import android.content.*; import android.net.Uri; import android.os.*; import android.view.*; import android.webkit.*;
import java.io.*; import java.nio.file.Files; import java.security.*; import java.util.*; import javax.crypto.*; import javax.crypto.spec.*;
import org.junit.*; import org.junit.runner.RunWith; import org.robolectric.*; import org.robolectric.android.controller.*; import org.robolectric.annotation.Config; import org.robolectric.shadows.*;

@RunWith(RobolectricTestRunner.class) @Config(sdk = { 26, 29, 34, 35 })
public class AppTest {
  // Plays Android's key store.
  static final Map<String, SecretKey> KEYS = new HashMap<>();
  public static class KS extends KeyStoreSpi {
    public Key engineGetKey(String a, char[] p) { return KEYS.get(a); } public java.security.cert.Certificate[] engineGetCertificateChain(String a) { return null; } public java.security.cert.Certificate engineGetCertificate(String a) { return null; } public Date engineGetCreationDate(String a) { return null; }
    public void engineSetKeyEntry(String a, Key k, char[] p, java.security.cert.Certificate[] c) { } public void engineSetKeyEntry(String a, byte[] k, java.security.cert.Certificate[] c) { } public void engineSetCertificateEntry(String a, java.security.cert.Certificate c) { } public void engineDeleteEntry(String a) { }
    public Enumeration<String> engineAliases() { return Collections.enumeration(KEYS.keySet()); } public boolean engineContainsAlias(String a) { return KEYS.containsKey(a); } public int engineSize() { return KEYS.size(); } public boolean engineIsKeyEntry(String a) { return true; } public boolean engineIsCertificateEntry(String a) { return false; } public String engineGetCertificateAlias(java.security.cert.Certificate c) { return null; }
    public void engineStore(OutputStream o, char[] p) { } public void engineLoad(InputStream i, char[] p) { } }
  public static class KG extends KeyGeneratorSpi {
    String a; protected void engineInit(SecureRandom r) { } protected void engineInit(java.security.spec.AlgorithmParameterSpec s, SecureRandom r) { a = ((android.security.keystore.KeyGenParameterSpec) s).getKeystoreAlias(); } protected void engineInit(int n, SecureRandom r) { }
    protected SecretKey engineGenerateKey() { byte[] b = new byte[32]; new SecureRandom().nextBytes(b); SecretKey k = new SecretKeySpec(b, "AES"); KEYS.put(a, k); return k; } }

  ActivityController<MainActivity> c; MainActivity a; Application app;
  static void idle() { shadowOf(Looper.getMainLooper()).idle(); }
  interface Ask { boolean ok() throws Exception; }
  static void until(String what, Ask q) throws Exception { long end = System.currentTimeMillis() + 15000; while (!q.ok()) { idle(); if (System.currentTimeMillis() > end) fail("waited for: " + what + "\n" + Engine.get(RuntimeEnvironment.getApplication()).log()); Thread.sleep(20); } }
  Object get(String f) throws Exception { java.lang.reflect.Field x = MainActivity.class.getDeclaredField(f); x.setAccessible(true); return x.get(a); }
  ShadowWebView web() throws Exception { return shadowOf((WebView) get("page")); }
  List<String> said = new ArrayList<>();
  boolean told(String s) throws Exception { String l = web().getLastEvaluatedJavascript(); return l != null && l.contains(s); }

  @Before public void up() throws Exception {
    java.security.Provider p = new java.security.Provider("AndroidKeyStore", 1, "") { }; p.put("KeyStore.AndroidKeyStore", KS.class.getName()); p.put("KeyGenerator.AES", KG.class.getName()); Security.removeProvider("AndroidKeyStore"); Security.addProvider(p);
    app = RuntimeEnvironment.getApplication(); java.lang.reflect.Field o = Engine.class.getDeclaredField("one"); o.setAccessible(true); o.set(null, null);
    File lib = new File(app.getFilesDir(), "lib"); lib.mkdirs(); Files.copy(new File("/tmp/eng-host").toPath(), new File(lib, "libtezroid.so").toPath()); new File(lib, "libtezroid.so").setExecutable(true); app.getApplicationInfo().nativeLibraryDir = lib.getPath();
  }
  void start(Intent i) throws Exception {
    c = Robolectric.buildActivity(MainActivity.class, i).create().start().resume().visible(); a = c.get(); assertNull(ShadowAlertDialog.getLatestDialog() == null ? null : shadowOf((AlertDialog) ShadowAlertDialog.getLatestDialog()).getMessage());
    until("page", () -> web().getLastLoadedUrl() != null); a.pageReady(); idle();
  }
  @After public void down() throws Exception { if (c != null) { c.pause().stop().destroy(); idle(); } Engine.get(app).stop(); Thread.sleep(300); }

  @Test public void starts() throws Exception {
    start(new Intent(Intent.ACTION_MAIN)); Engine e = Engine.get(app); assertEquals(e.base() + "/", web().getLastLoadedUrl());
    assertTrue(CookieManager.getInstance().getCookie(e.base()).contains(e.token())); assertEquals("1.0.0", a.version());
    org.json.JSONObject[] o = { null }; Thread t = new Thread(() -> { try { o[0] = e.call("/phone/state", "GET"); } catch (Exception x) { x.printStackTrace(); } }); t.start(); t.join(); assertNotNull(o[0]);
    a.look(true, true, "#101418"); a.look(false, false, "#ffffff"); a.reader(true, true, true); a.copy("words", "<b>words</b>"); idle();
    a.dispatchKeyEvent(new KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_VOLUME_DOWN)); idle(); assertTrue(told("phoneTurn(1)"));
    a.onBackPressed(); assertTrue(told("phoneBack()"));
    // the engine dies: the person is told, and Try again works
    java.lang.reflect.Field f = Engine.class.getDeclaredField("process"); f.setAccessible(true); ((java.lang.Process) f.get(e)).destroyForcibly();
    until("dialog", () -> ShadowAlertDialog.getLatestAlertDialog() != null); String was = e.token(); ShadowAlertDialog.getLatestAlertDialog().getButton(DialogInterface.BUTTON_POSITIVE).performClick();
    until("again", () -> e.isReady() && !e.token().equals(was) && web().getLastLoadedUrl() != null);
  }
  @Config(sdk = { 34, 35 }) @Test public void edges() throws Exception {
    start(new Intent(Intent.ACTION_MAIN)); View r = (View) get("root");
    WindowInsets w = new WindowInsets.Builder().setInsetsIgnoringVisibility(WindowInsets.Type.systemBars(), android.graphics.Insets.of(0, 60, 0, 40)).setInsets(WindowInsets.Type.ime(), android.graphics.Insets.of(0, 0, 0, 700)).setVisible(WindowInsets.Type.ime(), true).build();
    r.dispatchApplyWindowInsets(w); idle(); assertEquals(700, r.getPaddingBottom()); org.json.JSONObject o = new org.json.JSONObject(a.insets); assertTrue(o.getBoolean("keys")); assertEquals(0, o.getDouble("bottom"), 0); assertTrue(o.getDouble("top") > 0);
  }
  Uri file(String path, String name) throws Exception {
    Uri u = Uri.parse("content://files/" + Math.abs(name.hashCode())); shadowOf(app.getContentResolver()).registerInputStreamSupplier(u, () -> { try { return new FileInputStream(path); } catch (IOException e) { throw new RuntimeException(e); } });
    org.robolectric.fakes.RoboCursor k = new org.robolectric.fakes.RoboCursor(); k.setColumnNames(Arrays.asList("_display_name")); k.setResults(new Object[][] { { name } }); shadowOf(app.getContentResolver()).setCursor(u, k); return u;
  }
  @Test public void booksFromOtherApps() throws Exception {
    String n = "एक बहुत लंबी कहानी ".repeat(12) + ".epub"; start(new Intent(Intent.ACTION_VIEW, file("/home/claude/test/books/talk.epub", n)));
    until("book", () -> told("phoneOpen([")); String js = web().getLastEvaluatedJavascript(); assertTrue(js, js.endsWith(",0)")); String p = new org.json.JSONArray(js.substring(js.indexOf("phoneOpen(") + 10, js.lastIndexOf(","))).getString(0); assertTrue(p, new File(p).length() == 1645 && p.endsWith(".epub"));
    c.newIntent(new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, "Look at https://example.org/novel/7 now")); idle(); assertTrue(told("phoneLink(\"https:\\/\\/example.org\\/novel\\/7\")"));
    a.pickBook(); ShadowActivity.IntentForResult r = shadowOf(a).getNextStartedActivityForResult(); assertEquals(Intent.ACTION_OPEN_DOCUMENT, r.intent.getAction());
    Intent d = new Intent(); d.setData(file("/home/claude/test/books/talk.epub", "no ending")); shadowOf(a).receiveResult(r.intent, Activity.RESULT_OK, d); until("second", () -> told("no ending.epub"));
    a.pickNewer(); r = shadowOf(a).getNextStartedActivityForResult(); shadowOf(a).receiveResult(r.intent, Activity.RESULT_OK, new Intent().setData(file("/home/claude/test/books/talk.epub", "newer.epub"))); until("newer", () -> told("phoneNewer([") && told("newer.epub"));
    a.copy("Chapter 4", "<p>Chapter <b>4</b></p>"); org.json.JSONObject pc = new org.json.JSONObject(a.paste()); assertEquals("Chapter 4", pc.getString("text")); assertEquals("<p>Chapter <b>4</b></p>", pc.getString("html")); a.copy("only text", ""); assertEquals("", new org.json.JSONObject(a.paste()).getString("html"));
    final Uri[][] got = new Uri[1][]; android.webkit.WebChromeClient cc = web().getWebChromeClient();
    cc.onShowFileChooser(null, new android.webkit.ValueCallback<Uri[]>() { @Override public void onReceiveValue(Uri[] u) { got[0] = u; } }, params(".ttf,.otf", android.webkit.WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE)); r = shadowOf(a).getNextStartedActivityForResult(); assertEquals("*/*", r.intent.getType()); assertTrue(r.intent.getBooleanExtra(Intent.EXTRA_ALLOW_MULTIPLE, false));
    Intent two = new Intent(); two.setClipData(ClipData.newRawUri("a", Uri.parse("content://f/1"))); two.getClipData().addItem(new ClipData.Item(Uri.parse("content://f/2"))); shadowOf(a).receiveResult(r.intent, Activity.RESULT_OK, two); assertEquals(2, got[0].length);
    cc.onShowFileChooser(null, new android.webkit.ValueCallback<Uri[]>() { @Override public void onReceiveValue(Uri[] u) { got[0] = u; } }, params("image/*", 0)); r = shadowOf(a).getNextStartedActivityForResult(); assertEquals("image/*", r.intent.getType()); shadowOf(a).receiveResult(r.intent, Activity.RESULT_CANCELED, null); assertNull(got[0]);
  }
  static android.webkit.WebChromeClient.FileChooserParams params(final String accept, final int mode) { return new android.webkit.WebChromeClient.FileChooserParams() {
    @Override public int getMode() { return mode; } @Override public String[] getAcceptTypes() { return accept.split(","); } @Override public boolean isCaptureEnabled() { return false; } @Override public CharSequence getTitle() { return null; } @Override public String getFilenameHint() { return null; } @Override public Intent createIntent() { return new Intent(); } }; }
  @Test public void backupAndRestore() throws Exception {
    start(new Intent(Intent.ACTION_MAIN)); a.backup(); ShadowActivity.IntentForResult r = shadowOf(a).getNextStartedActivityForResult(); Uri u = Uri.parse("content://files/bk"); ByteArrayOutputStream out = new ByteArrayOutputStream(); shadowOf(app.getContentResolver()).registerOutputStream(u, out);
    shadowOf(a).receiveResult(r.intent, Activity.RESULT_OK, new Intent().setData(u)); until("backup", () -> told("backup is saved") || told("toast(")); assertTrue(web().getLastEvaluatedJavascript(), told("backup is saved")); assertTrue(out.size() > 20);
    a.restore(); r = shadowOf(a).getNextStartedActivityForResult(); shadowOf(a).receiveResult(r.intent, Activity.RESULT_OK, new Intent().setData(file("/tmp/bk.zip", "bk.zip"))); until("restore", () -> told("phoneRestored(")); assertTrue(web().getLastEvaluatedJavascript().contains("\"added\":"));
    File e = new File(app.getCacheDir(), "export"); e.mkdirs(); Files.write(new File(e, "My novel.epub").toPath(), new byte[] { 1, 2 }); shadowOf(a).clearNextStartedActivities(); a.shareExport("My novel.epub"); Intent s = shadowOf(a).getNextStartedActivity(); assertEquals(Intent.ACTION_CHOOSER, s.getAction());
    ShareProvider sp = Robolectric.setupContentProvider(ShareProvider.class); assertEquals(2, sp.openFile(ShareProvider.uri(new File("My novel.epub")), "r").getStatSize()); try { sp.openFile(Uri.parse("content://com.luciferg444.tezroid.share/..%2F..%2Fx"), "r"); fail(); } catch (FileNotFoundException ok) { }
  }
  @Test public void narratorAndWork() throws Exception {
    start(new Intent(Intent.ACTION_MAIN)); a.narrator(true, true, "Novel", "Chapter 1"); idle(); Intent i = shadowOf(app).getNextStartedService(); assertNotNull(i); assertEquals(WorkService.class.getName(), i.getComponent().getClassName());
    ServiceController<WorkService> s = Robolectric.buildService(WorkService.class, i).create().startCommand(0, 1); Notification n = shadowOf(s.get()).getLastForegroundNotification(); assertEquals("Novel", shadowOf(n).getContentTitle()); assertEquals(4, n.actions.length);
    s.get().onStartCommand(new Intent("toggle"), 0, 2); idle(); assertTrue(told("narToggle()")); a.narrator(true, false, "Novel", "Chapter 2"); a.work("Working on your novel with AI", 3, 9); a.narrator(false, false, "", ""); n = shadowOf(s.get()).getLastForegroundNotification(); assertEquals("Working on your novel with AI", shadowOf(n).getContentTitle()); assertEquals("3 of 9", shadowOf(n).getContentText());
    s.get().onTimeout(1, 1); assertTrue(shadowOf(s.get()).isStoppedBySelf()); a.work("", 0, 0); shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofSeconds(7)); s.destroy();
    a.speech.list(); a.speech.refresh(); a.speech.speak("1", "Hello", "nobody", 1); idle(); assertTrue(told("phoneSaid(\"1\",'error')")); a.speech.cancel(); a.voiceSettings();
  }
  @Test public void newChaptersWhileClosed() throws Exception {
    WorkService.channels(app); org.json.JSONArray l = new org.json.JSONArray("[{\"id\":\"a\",\"title\":\"One\",\"n\":3}]"); MainActivity.visible = false; CheckJob.tell(app, l); NotificationManager m = (NotificationManager) app.getSystemService(Context.NOTIFICATION_SERVICE); assertEquals(1, shadowOf(m).size()); m.cancelAll(); CheckJob.tell(app, l); assertEquals("told once", 0, shadowOf(m).size());
    CheckJob j = Robolectric.buildService(CheckJob.class).create().get(); assertTrue(j.onStartJob(null)); until("engine", () -> Engine.get(app).isReady()); assertNotNull(CheckJob.running); until("job ends", () -> CheckJob.running == null); assertFalse(Engine.get(app).isReady());
  }
  static void put(File root, String n) throws Exception { File f = new File(root, n); f.getParentFile().mkdirs(); Files.write(f.toPath(), new byte[] { 1, 2, 3 }); }
  @org.robolectric.annotation.Implements(Environment.class) public static class Env extends ShadowEnvironment { static boolean yes; @org.robolectric.annotation.Implementation(minSdk = 30) protected static boolean isExternalStorageManager() { return yes; } }
  @Config(shadows = Env.class) @Test public void scan() throws Exception {
    Env.yes = false; start(new Intent(Intent.ACTION_MAIN)); assertFalse(Scan.allowed(app)); shadowOf(a).clearNextStartedActivities(); a.askScan();
    if (Build.VERSION.SDK_INT >= 30) {
      ShadowActivity.IntentForResult r = shadowOf(a).getNextStartedActivityForResult(); assertEquals("android.settings.MANAGE_APP_ALL_FILES_ACCESS_PERMISSION", r.intent.getAction()); assertEquals("package:com.luciferg444.tezroid", r.intent.getDataString());
      shadowOf(a).receiveResult(r.intent, Activity.RESULT_CANCELED, null); idle(); assertTrue(told("phoneScanAllowed(false)")); Env.yes = true; shadowOf(a).receiveResult(r.intent, Activity.RESULT_CANCELED, null);
    } else { assertEquals("android.permission.READ_EXTERNAL_STORAGE", shadowOf(a).getLastRequestedPermission().requestedPermissions[0]); shadowOf(app).grantPermissions("android.permission.READ_EXTERNAL_STORAGE"); a.onRequestPermissionsResult(7, new String[0], new int[0]); }
    idle(); assertTrue(told("phoneScanAllowed(true)"));
    File r = Environment.getExternalStorageDirectory(); for (String n : new String[] { "Download/कहानी.epub", "Books/deep/er/B.PDF", "root.epub", ".hidden/no.epub", "Download/.trashed-1-no.pdf", "Download/no.txt", "Android/data/other/no.epub", "Android/media/chat/Documents/yes.pdf" }) put(r, n);
    try { Files.createSymbolicLink(new File(r, "Books/loop").toPath(), r.toPath()); } catch (IOException e) { }
    Scan.start(app); until("scan", () -> told("phoneScanned(")); String js = web().getLastEvaluatedJavascript(); org.json.JSONArray l = new org.json.JSONArray(js.substring(13, js.length() - 1)); Set<String> got = new TreeSet<>(); for (int i = 0; i < l.length(); i++) got.add(l.getJSONObject(i).getString("d") + "/" + new File(l.getJSONObject(i).getString("p")).getName());
    assertEquals("[Android/media/chat/Documents/yes.pdf, Books/deep/er/B.PDF, Download/कहानी.epub, Main folder/root.epub]", got.toString());
    a.bringPaths(new org.json.JSONArray().put(new File(r, "Download/कहानी.epub").getPath()).toString()); until("copies", () -> told("phoneOpen([")); String p = web().getLastEvaluatedJavascript(); assertTrue(p, p.contains("कहानी.epub") && p.contains("incoming") && p.endsWith(",0)"));
  }
}
