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
// Only this project's landscape replay requests a fixed-size framebuffer.
public final class MainActivity extends NativeActivity {
    static {
        System.loadLibrary("kaiju_android");
        System.loadLibrary("kaijuengine");
    }

    @Override public void onCreate(Bundle state) {
        // Run the side-by-side benchmark while its test device stays locked.
        // Ordinary launcher starts do not opt in. Never dismiss the keyguard.
        if (getPackageName().endsWith(".research")
                && getIntent().getBooleanExtra("bistroReplay", false)) {
            setShowWhenLocked(true);
            setTurnScreenOn(true);
        }
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        super.onCreate(state);
        // NativeActivity normally takes over the entire window surface.
        // Forward the callbacks from a fixed-size child instead. Keep the
        // native content view in place for insets and focus notifications.
        getWindow().takeSurface(null);
        android.view.SurfaceView scene = new android.view.SurfaceView(this);
        scene.getHolder().setFixedSize(1920, 1080);
        scene.getHolder().addCallback(this);
        DisplayMetrics d = new DisplayMetrics();
        getWindowManager().getDefaultDisplay().getRealMetrics(d);
        int w = Math.min(d.widthPixels, d.heightPixels * 16 / 9);
        int h = w * 9 / 16;
        addContentView(scene, new android.widget.FrameLayout.LayoutParams(w, h, android.view.Gravity.CENTER));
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
