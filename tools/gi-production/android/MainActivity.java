// Copyright (c) 2015-present Brent Farris. MIT License.
package org.kaiju.afterlight;

import android.app.NativeActivity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.util.DisplayMetrics;
import android.view.View;
import android.view.WindowManager;

// The game and renderer run through Kaiju's NativeActivity bridge.
// Afterlight uses no document picker or AndroidX UI.
public final class MainActivity extends NativeActivity {
    static {
        System.loadLibrary("kaiju_android");
        System.loadLibrary("kaijuengine");
    }

    @Override public void onCreate(Bundle state) {
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        super.onCreate(state);
    }

    @Override public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (focused) {
            getWindow().getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_FULLSCREEN |
                View.SYSTEM_UI_FLAG_HIDE_NAVIGATION);
        }
    }

    public float width_mm() {
        DisplayMetrics d = getResources().getDisplayMetrics();
        return d.widthPixels * 25.4f / d.xdpi;
    }

    public float height_mm() {
        DisplayMetrics d = getResources().getDisplayMetrics();
        return d.heightPixels * 25.4f / d.ydpi;
    }

    public void open_web_url(String url) {
        Intent intent = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
        if (intent.resolveActivity(getPackageManager()) != null) startActivity(intent);
    }
}
