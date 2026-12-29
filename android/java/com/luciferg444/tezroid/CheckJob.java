package com.luciferg444.tezroid;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.content.SharedPreferences;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONObject;

/** Looks for new chapters a few times a day while the app is closed. */
public final class CheckJob extends JobService {
    private static final int ID = 7;
    static CheckJob running;

    static void schedule(Context c) {
        JobScheduler s = (JobScheduler) c.getSystemService(JOB_SCHEDULER_SERVICE);
        if (s.getPendingJob(ID) != null) return;
        s.schedule(new JobInfo.Builder(ID, new ComponentName(c, CheckJob.class)).setPeriodic(6 * 3600 * 1000L)
            .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setRequiresBatteryNotLow(true).setPersisted(true).build());
    }

    private volatile boolean ended;
    private Engine engine;
    private Engine.Listener listener;

    @Override public boolean onStartJob(final JobParameters p) {
        if (MainActivity.visible) return false; // the open app looks by itself
        running = this;
        engine = Engine.get(this);
        listener = new Engine.Listener() {
            private boolean once;
            @Override public void ready() {
                if (once) return;
                once = true;
                new Thread("check") { @Override public void run() { check(p); } }.start();
            }
            @Override public void failed(String why) { finish(p); }
            @Override public void work(String t, int d, int n) { }
        };
        engine.listen(listener);
        engine.start();
        return true;
    }

    private void check(final JobParameters p) {
        try {
            engine.call("/phone/check", "POST");
            long end = System.currentTimeMillis() + 9 * 60 * 1000L; // Android gives a job ten minutes
            JSONObject o;
            do {
                Thread.sleep(3000);
                o = engine.call("/phone/state", "GET");
            } while (!ended && System.currentTimeMillis() < end && o.getJSONObject("work").getString("text").length() > 0);
            if (!ended) tell(this, o.getJSONArray("news"));
        } catch (Exception e) {
            Log.w("Tezroid", "check", e);
        }
        onMain(new Runnable() { @Override public void run() { finish(p); } });
    }

    private void onMain(Runnable r) { new android.os.Handler(getMainLooper()).post(r); }

    private void finish(JobParameters p) {
        if (ended) return;
        ended = true;
        engine.forget(listener);
        running = null;
        jobFinished(p, false);
        MainActivity.stopIfIdle(this);
    }

    @Override public boolean onStopJob(JobParameters p) {
        ended = true;
        running = null;
        if (engine != null) engine.forget(listener);
        MainActivity.stopIfIdle(this);
        return false; // it comes again by itself, and goes on where it stopped
    }

    /** Tells about chapters that were not there the last time. */
    static void tell(Context c, JSONArray news) throws Exception {
        SharedPreferences p = c.getSharedPreferences("news", 0);
        JSONObject was = new JSONObject(p.getString("seen", "{}")), now = new JSONObject();
        int chapters = 0, novels = 0;
        StringBuilder names = new StringBuilder();
        for (int i = 0; i < news.length(); i++) {
            JSONObject n = news.getJSONObject(i);
            String id = n.getString("id");
            now.put(id, n.getInt("n"));
            int more = n.getInt("n") - was.optInt(id);
            if (more <= 0) continue;
            chapters += more;
            novels++;
            if (names.length() > 0) names.append(", ");
            names.append(n.getString("title"));
        }
        p.edit().putString("seen", now.toString()).apply();
        if (chapters == 0 || MainActivity.visible) return;
        WorkService.channels(c);
        Notification b = new Notification.Builder(c, "new").setSmallIcon(R.drawable.ic_book).setColor(c.getColor(R.color.icon))
            .setContentTitle(chapters + (chapters == 1 ? " new chapter" : " new chapters") + (novels > 1 ? " in " + novels + " novels" : ""))
            .setContentText(names).setStyle(new Notification.BigTextStyle().bigText(names)).setContentIntent(WorkService.openApp(c)).setAutoCancel(true).build();
        ((NotificationManager) c.getSystemService(NOTIFICATION_SERVICE)).notify(2, b);
    }
}
