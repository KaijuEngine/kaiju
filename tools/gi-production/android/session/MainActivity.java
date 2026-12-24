// Copyright (c) 2015-present Brent Farris. MIT License.
package org.kaiju.afterlight;

import android.app.NativeActivity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.util.DisplayMetrics;
import android.util.Log;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

public final class MainActivity extends NativeActivity {
    private static boolean launched;
    private boolean measuring;
    private String request;

    static {
        System.loadLibrary("kaiju_android");
        System.loadLibrary("kaijuengine");
    }

    @Override public void onCreate(Bundle state) {
        String config = getIntent().getStringExtra("afterlight");
        if (config == null && !getIntent().hasExtra("afterlight")) {
            config = "play:shared:tour:spatial:6:0000000000000000";
        }
        if (launched || state != null || config == null || config.length() > 80 ||
                !config.matches("[a-z0-9:-]+")) {
            config = "invalid";
        }
        launched = true;
        String size = getIntent().getStringExtra("size");
        if (size == null && !getIntent().hasExtra("size")) size = "native";
        if ("720p".equals(size)) {
            // Size the application window itself. A fixed-size buffer inside a
            // full-screen SurfaceView would stretch to fit an unrelated aspect.
            getWindow().setGravity(Gravity.CENTER);
            getWindow().setLayout(1280, 720);
        } else if (!"native".equals(size)) {
            config = "invalid";
            size = "native";
        }
        request = config;
        measuring = config.startsWith("short:") || config.startsWith("long:") ||
                    config.startsWith("pixels:") || config.startsWith("peak:");
        // NativeActivity passes this files directory as internalDataPath.
        // A process ID prevents stale requests after process recreation.
        try (FileOutputStream output = openFileOutput("afterlight-launch", MODE_PRIVATE)) {
            String line = android.os.Process.myPid() + "\n" + size + "\n" + config;
            output.write(line.getBytes(StandardCharsets.US_ASCII));
        } catch (IOException e) {
            throw new IllegalStateException("Cannot initialize Afterlight launch", e);
        }
        super.onCreate(state);
        if ("720p".equals(size)) getWindow().setLayout(1280, 720);
    }

    @Override protected void onResume() {
        super.onResume();
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    }

    @Override protected void onPause() {
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        if (measuring && !isFinishing()) {
            Log.i("KaijuEngineLog", "AFTERLIGHT_INVALID paused " + request);
        }
        super.onPause();
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        // A running host cannot switch configurations mid-frame.
        Log.i("KaijuEngineLog", "AFTERLIGHT_INVALID reused " + request);
    }

    @Override protected void onDestroy() {
        super.onDestroy();
        // NativeActivity teardown has joined the native main thread. The
        // benchmark's DONE marker alone precedes renderer destruction.
        if (request != null && request.startsWith("peak:") && isFinishing()) {
            Log.i("KaijuEngineLog", "AFTERLIGHT_PEAK_END " + request);
        }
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
        startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
    }
}
