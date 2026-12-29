package com.luciferg444.tezroid;

import android.content.Context;
import android.graphics.Rect;
import android.view.ActionMode;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.webkit.WebView;

/** The web view that shows the interface. */
final class PageView extends WebView {
    /** The page shows its own choices for selected words. */
    volatile boolean ownMenu;
    /** The narrator goes on while the screen is off, so the page must not sleep. */
    volatile boolean awake;

    PageView(Context c) { super(c); }

    @Override protected void onWindowVisibilityChanged(int v) {
        super.onWindowVisibilityChanged(awake ? View.VISIBLE : v);
    }

    @Override public ActionMode startActionMode(ActionMode.Callback cb, int type) {
        return super.startActionMode(ownMenu ? new Quiet(cb) : cb, type);
    }

    /** Keeps the handles of a selection, without Android's bar over the text. */
    private static final class Quiet extends ActionMode.Callback2 {
        private final ActionMode.Callback cb;

        Quiet(ActionMode.Callback cb) { this.cb = cb; }

        @Override public boolean onCreateActionMode(ActionMode m, Menu menu) {
            boolean ok = cb.onCreateActionMode(m, menu);
            menu.clear();
            return ok;
        }

        @Override public boolean onPrepareActionMode(ActionMode m, Menu menu) {
            cb.onPrepareActionMode(m, menu);
            menu.clear();
            return true;
        }

        @Override public boolean onActionItemClicked(ActionMode m, MenuItem i) { return cb.onActionItemClicked(m, i); }

        @Override public void onDestroyActionMode(ActionMode m) { cb.onDestroyActionMode(m); }

        @Override public void onGetContentRect(ActionMode m, View v, Rect r) {
            if (cb instanceof ActionMode.Callback2) ((ActionMode.Callback2) cb).onGetContentRect(m, v, r);
            else super.onGetContentRect(m, v, r);
        }
    }
}
