package androidx.test.espresso;
import java.util.*;import android.app.*;import android.content.*;import android.os.*;

public class IdlingRegistry { static IdlingRegistry i = new IdlingRegistry(); public static IdlingRegistry getInstance() { return i; } public Collection<IdlingResource> getResources() { return new ArrayList<>(); } public Collection<Looper> getLoopers() { return new ArrayList<>(); } }