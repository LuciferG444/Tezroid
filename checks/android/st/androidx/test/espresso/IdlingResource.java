package androidx.test.espresso;
import java.util.*;import android.app.*;import android.content.*;import android.os.*;

public interface IdlingResource { String getName(); boolean isIdleNow(); interface ResourceCallback { void onTransitionToIdle(); } void registerIdleTransitionCallback(ResourceCallback c); }