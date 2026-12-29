package androidx.test.platform.app;
import java.util.*;import android.app.*;import android.content.*;import android.os.*;

public class InstrumentationRegistry { static Instrumentation i; public static Instrumentation getInstrumentation() { return i; } public static void registerInstance(Instrumentation x, Bundle b) { i = x; } }