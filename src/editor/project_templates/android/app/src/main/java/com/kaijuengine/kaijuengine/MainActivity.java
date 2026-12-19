package com.kaijuengine.kaijuengine;

import android.app.NativeActivity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.util.DisplayMetrics;

import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.core.view.WindowInsetsControllerCompat;

import com.kaijuengine.documents.DocumentBridge;

public class MainActivity extends NativeActivity {
    static {
        System.loadLibrary("kaijuengine");
        System.loadLibrary("kaiju_android");
    }

    private final DocumentBridge documents = new DocumentBridge(this);

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        documents.restore(savedInstanceState);
        super.onCreate(savedInstanceState);
    }

    @Override
    protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        documents.save(state);
    }

    @Override
    protected void onActivityResult(int code, int result, Intent data) {
        if (!documents.onActivityResult(code, result, data)) {
            super.onActivityResult(code, result, data);
        }
    }

    public byte[] kaijuDocuments(byte[] input) {
        return documents.exchange(input);
    }

    @Override
    public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (focused) {
            // NativeActivity draws to the entire surface. Returning from the
            // picker can otherwise leave the system bars over game controls.
            WindowInsetsControllerCompat bars = WindowCompat.getInsetsController(
                    getWindow(), getWindow().getDecorView());
            bars.setSystemBarsBehavior(WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
            bars.hide(WindowInsetsCompat.Type.systemBars());
        }
    }

    public void open_web_url(String url) {
        Uri webpage = Uri.parse(url);
        Intent intent = new Intent(Intent.ACTION_VIEW, webpage);
        if (intent.resolveActivity(getPackageManager()) != null) {
            startActivity(intent);
        }
    }

    public float width_mm() {
        DisplayMetrics dm = getResources().getDisplayMetrics();
        return (dm.widthPixels / dm.xdpi) * 25.4F;
    }

    public float height_mm() {
        DisplayMetrics dm = getResources().getDisplayMetrics();
        return (dm.heightPixels / dm.ydpi) * 25.4F;
    }
}
