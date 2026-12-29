package com.luciferg444.tezroid;

import android.content.Context;
import android.os.Bundle;
import android.speech.tts.TextToSpeech;
import android.speech.tts.UtteranceProgressListener;
import android.speech.tts.Voice;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

/** Reads aloud with the voices of the phone. */
final class Speech {
    interface Out { void js(String code); }

    private final TextToSpeech tts;
    private final Out out;
    private final Map<String, Voice> voices = new HashMap<String, Voice>();
    private volatile String list = "[]";

    Speech(Context c, Out o) {
        out = o;
        tts = new TextToSpeech(c.getApplicationContext(), new TextToSpeech.OnInitListener() {
            @Override public void onInit(int status) {
                if (status == TextToSpeech.SUCCESS) load();
                out.js("phoneVoices()");
            }
        });
        tts.setOnUtteranceProgressListener(new UtteranceProgressListener() {
            @Override public void onStart(String id) { }
            @Override public void onDone(String id) { tell(id, "end"); }
            @Override public void onError(String id) { tell(id, "error"); }
            @Override public void onError(String id, int code) { tell(id, "error"); }
            @Override public void onStop(String id, boolean interrupted) { tell(id, "canceled"); }
        });
    }

    private void tell(String id, String what) { out.js("phoneSaid(" + JSONObject.quote(id) + ",'" + what + "')"); }

    private synchronized void load() {
        voices.clear();
        JSONArray a = new JSONArray();
        try {
            Set<Voice> all = tts.getVoices();
            Voice def = null;
            try { def = tts.getDefaultVoice(); } catch (Exception ignored) { }
            if (all != null) for (Voice v : all) {
                if (v == null || v.getLocale() == null || v.isNetworkConnectionRequired()) continue; // it has to work offline
                Set<String> f = v.getFeatures();
                if (f != null && f.contains(TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED)) continue;
                Locale l = v.getLocale();
                JSONObject o = new JSONObject();
                String lang = new Locale(l.getLanguage()).toLanguageTag(); // three-letter codes become two letters
                o.put("name", v.getName());
                o.put("lang", l.getCountry().length() > 0 ? lang + "-" + l.getCountry() : lang);
                o.put("place", l.getDisplayName(Locale.ENGLISH));
                o.put("quality", v.getQuality());
                o.put("main", def != null && def.getName().equals(v.getName()));
                a.put(o);
                voices.put(v.getName(), v);
            }
        } catch (Exception ignored) { } // some engines fail here; then there are no voices
        list = a.toString();
    }

    String list() { return list; }

    void refresh() { load(); }

    synchronized void speak(String id, String text, String voice, float rate) {
        Voice v = voices.get(voice);
        if (v == null || tts.setVoice(v) != TextToSpeech.SUCCESS) { tell(id, "error"); return; }
        tts.setSpeechRate(rate);
        if (tts.speak(text, TextToSpeech.QUEUE_FLUSH, new Bundle(), id) != TextToSpeech.SUCCESS) tell(id, "error");
    }

    void cancel() { tts.stop(); }

    void close() { tts.stop(); tts.shutdown(); }
}
