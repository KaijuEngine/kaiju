package org.kaiju.gi29;

import android.app.Activity;
import android.content.res.Configuration;
import android.graphics.Bitmap;
import android.graphics.Insets;
import android.graphics.drawable.GradientDrawable;
import android.os.Bundle;
import android.util.Log;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.io.BufferedReader;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.IntBuffer;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Locale;
import java.util.concurrent.ArrayBlockingQueue;

// The child owns all lighting and Vulkan work. This activity only supplies
// interaction, pacing and presentation of its completed ARGB frames.
public final class Demo extends Activity {
    private static final String TAG = "KaijuGI";
    private static final int WIDTH = 640, HEIGHT = 400;
    private static final int INK = 0xff0e161b, MINT = 0xff89eed0, PALE = 0xffe0ebee;
    private final Bitmap bitmap = Bitmap.createBitmap(WIDTH, HEIGHT, Bitmap.Config.ARGB_8888);
    private final Button[] modes = new Button[3];
    private Button play, bounce;
    private ImageView frame;
    private TextView fps;
    private Session session;
    private int mode, bounces = 3, count;
    private float yaw, pitch, phase, downX, downY, startYaw, startPitch;
    private boolean playing;
    private long lastTime, startTime;
    private Benchmark benchmark;

    private static final int DEFAULTS = 959;
    private final Button[] tabs = new Button[2], switches = new Button[6];
    private final int[][] bits = {{1, 256, 2, 512, 128, 64}, {2048, 4, 16, 32, 8, 64}};
    private final String[][] names = {
        {"Gem", "Move gem", "Shutter", "Bend", "Move lamp", "Repaint"},
        {"Main lamp", "Second lamp", "Sun", "Sky", "Emission", "Repaint"}
    };
    private int flags = DEFAULTS, tab;
    private LinearLayout root;
    private ScrollView controls;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        if (getIntent().getBooleanExtra("benchmark", false)) {
            benchmark = new Benchmark();
            // Keep the secure keyguard in place during the test.
            setShowWhenLocked(true);
            setTurnScreenOn(true);
        }
        root = new LinearLayout(this);
        root.setBackgroundColor(INK);
        root.setOnApplyWindowInsetsListener((view, insets) -> {
            Insets bars = insets.getSystemWindowInsets();
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom);
            return insets;
        });
        frame = new ImageView(this);
        frame.setScaleType(ImageView.ScaleType.FIT_CENTER);
        frame.setImageBitmap(bitmap);
        frame.setOnTouchListener(this::orbit);
        frame.setContentDescription("GI viewport. Drag to orbit.");
        root.addView(frame);
        controls = new ScrollView(this);
        controls.setFillViewport(true);
        controls.setBackgroundColor(0xff162128);
        root.addView(controls);
        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        panel.setPadding(dp(8), dp(4), dp(8), dp(4));
        controls.addView(panel);
        LinearLayout header = row(panel);
        label(header, "KAIJU  /  GI 29", MINT, 14);
        fps = label(header, "", PALE, 12);
        LinearLayout views = row(panel);
        modes[0] = button(views, "Combined", v -> choose(0));
        modes[1] = button(views, "Direct", v -> choose(1));
        modes[2] = button(views, "Indirect", v -> choose(2));
        LinearLayout actions = row(panel);
        play = button(actions, "", v -> { playing = !playing; lastTime = 0; refresh(); });
        bounce = button(actions, "", v -> { bounces = 4 - bounces; refresh(); });
        button(actions, "Reset", v -> {
            yaw = pitch = phase = 0;
            flags = DEFAULTS;
            bounces = 3;
            playing = false;
            choose(0);
        });
        LinearLayout pages = row(panel);
        tabs[0] = button(pages, "Motion", v -> { tab = 0; refresh(); });
        tabs[1] = button(pages, "Lights", v -> { tab = 1; refresh(); });
        for (int i = 0; i < switches.length; i += 2) {
            LinearLayout pair = row(panel);
            for (int column = 0; column < 2; column++) {
                final int k = i + column;
                switches[k] = button(pair, "", v -> { flags ^= bits[tab][k]; refresh(); });
            }
        }
        arrange(getResources().getConfiguration());
        setContentView(root);
        refresh();
    }

    // Rotating the phone must not restart a benchmark or rebuild the world.
    @Override public void onConfigurationChanged(Configuration next) {
        super.onConfigurationChanged(next);
        arrange(next);
    }

    private void arrange(Configuration config) {
        boolean wide = config.orientation == Configuration.ORIENTATION_LANDSCAPE;
        root.setOrientation(wide ? LinearLayout.HORIZONTAL : LinearLayout.VERTICAL);
        frame.setLayoutParams(new LinearLayout.LayoutParams(wide ? 0 : -1, wide ? -1 : 0, 1));
        controls.setLayoutParams(new LinearLayout.LayoutParams(wide ? dp(268) : -1, wide ? -1 : dp(294)));
    }

    private LinearLayout row(LinearLayout panel) {
        LinearLayout r = new LinearLayout(this);
        r.setGravity(Gravity.CENTER);
        panel.addView(r, -1, -2);
        return r;
    }

    private int dp(float size) {
        return Math.round(size * getResources().getDisplayMetrics().density);
    }

    private TextView label(LinearLayout parent, String title, int color, int size) {
        TextView t = new TextView(this);
        t.setText(title);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setGravity(Gravity.CENTER);
        t.setPadding(0, dp(3), 0, dp(3));
        parent.addView(t, new LinearLayout.LayoutParams(0, dp(28), 1));
        return t;
    }

    private Button button(LinearLayout parent, String title, View.OnClickListener listener) {
        Button b = new Button(this);
        b.setAllCaps(false);
        b.setText(title);
        b.setTextSize(13);
        b.setSingleLine();
        b.setAutoSizeTextTypeUniformWithConfiguration(9, 13, 1, android.util.TypedValue.COMPLEX_UNIT_SP);
        b.setPadding(0, 0, 0, 0);
        b.setOnClickListener(v -> { if (benchmark == null) listener.onClick(v); });
        style(b, false);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(0, dp(39), 1);
        p.setMargins(dp(2), dp(2), dp(2), dp(2));
        parent.addView(b, p);
        return b;
    }

    private void style(Button b, boolean active) {
        GradientDrawable background = new GradientDrawable();
        background.setColor(active ? MINT : 0xff293943);
        background.setCornerRadius(dp(9));
        b.setBackground(background);
        b.setTextColor(active ? INK : PALE);
        b.setSelected(active);
    }

    private void choose(int value) {
        mode = value;
        refresh();
    }

    private void refresh() {
        for (int i = 0; i < modes.length; i++) style(modes[i], i == mode);
        updateAwake(hasWindowFocus());
        play.setText(playing ? "Pause" : "Play");
        style(play, playing);
        for (int i = 0; i < tabs.length; i++) {
            style(tabs[i], i == tab);
            tabs[i].setTextColor(i == tab ? PALE : 0xffa4b4c3);
            tabs[i].setBackgroundColor(i == tab ? 0xff355570 : 0xff162128);
        }
        for (int k = 0; k < switches.length; k++) {
            int mask = bits[tab][k];
            boolean active = ((flags & mask) != 0) != (mask == 2048);
            switches[k].setText(names[tab][k]);
            style(switches[k], active);
            boolean enabled = !(mask == 256 && (flags & 1) == 0
                || mask == 512 && (flags & 2) == 0
                || mask == 128 && (flags & 2048) != 0);
            switches[k].setEnabled(enabled);
            switches[k].setAlpha(enabled ? 1 : .4f);
        }
        if (!playing && benchmark == null) fps.setText("Drag to orbit");

        bounce.setText(bounces == 3 ? "3 bounces" : "1 bounce");
        bounce.setEnabled(mode != 1);
        bounce.setAlpha(mode == 1 ? .4f : 1f);
    }

    private boolean orbit(View v, MotionEvent e) {
        if (benchmark != null) return true;
        if (e.getActionMasked() == MotionEvent.ACTION_DOWN) {
            downX = e.getX();
            downY = e.getY();
            startYaw = yaw;
            startPitch = pitch;
        } else if (e.getActionMasked() == MotionEvent.ACTION_MOVE) {
            yaw = Math.max(-48, Math.min(48, startYaw + 96 * (e.getX() - downX) / v.getWidth()));
            pitch = Math.max(-10, Math.min(24, startPitch + 40 * (downY - e.getY()) / v.getHeight()));
        }
        return true;
    }

    @Override public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        updateAwake(focused);
    }

    private void updateAwake(boolean focused) {
        int flag = android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON;
        if (focused && (playing || benchmark != null)) getWindow().addFlags(flag);
        else getWindow().clearFlags(flag);
    }

    @Override public void onResume() {
        super.onResume();
        fps.setText("Starting renderer…");
        lastTime = startTime = count = 0;
        session = new Session();
        session.start();
        request(session);
    }

    @Override public void onPause() {
        if (benchmark != null) {
            // Launch and keyguard transitions can pause the Activity before
            // the first frame. Restart the entire trial on the next resume.
            Log.i(TAG, "benchmark interrupted");
            benchmark = new Benchmark();
        }
        Session old = session;
        session = null;
        if (old != null) old.stopRenderer();
        super.onPause();
    }

    private void request(Session owner) {
        if (session != owner) return;
        if (benchmark != null) {
            benchmark.request(owner);
            return;
        }
        long now = System.nanoTime();
        if (playing && lastTime != 0) {
            phase = (float)((phase + .8 * (now - lastTime) / 1e9) % (Math.PI * 2));
        }
        lastTime = now;
        owner.commands.add(mode + " " + yaw + " " + pitch + " " + phase + " " + flags + " " + bounces + "\n");
    }

    private void present(Session owner, int[] pixels) {
        if (session != owner) return;
        bitmap.setPixels(pixels, 0, WIDTH, 0, 0, WIDTH, HEIGHT);
        frame.invalidate();
        long now = System.nanoTime();
        if (benchmark != null) {
            benchmark.record(now);
        } else if (!playing) {
            startTime = count = 0;
            fps.setText("Drag to orbit");
        } else if (startTime == 0) {
            startTime = now;
            fps.setText("640 × 400");
        } else {
            count++;
            if (now - startTime >= 1_000_000_000L) {
                fps.setText(Math.round(count * 1e9 / (now - startTime)) + " fps");
                count = 0;
                startTime = now;
            }
        }
        // One request per vsync at most. No second write into pixels
        // until the UI thread has consumed this frame.
        frame.postOnAnimation(() -> request(owner));
    }

    // Opt-in matched workloads. Time through bitmap submission separately
    // from the paced interval between successive bitmap submissions.
    private final class Benchmark {
        final String[] names = {"still", "lights", "rigid", "deform", "mixed", "direct", "rebuild", "broad", "repeat"};
        final int[] masks = {63, 191, 319, 575, DEFAULTS, DEFAULTS, DEFAULTS | 1024, DEFAULTS, DEFAULTS};
        final long[] wall = new long[120], paced = new long[120];
        int block, index;
        long sent, previous;

        void request(Session owner) {
            if (index == 0) fps.setText((block+1) + "/9  ·  " + names[block]);
            int view = block == 5 ? 1 : 0;
            int mask = block == 7 && (index & 1) != 0 ? 124 : masks[block];
            float angle = block == 0 ? 0 : index * .04f;
            sent = System.nanoTime();
            owner.commands.add(view + " 0 0 " + angle + " " + mask + " 3\n");
        }

        String report(String name, long[] a) {
            long total = 0;
            for (long dt : a) total += dt;
            Arrays.sort(a);
            return String.format(Locale.US, "%s_mean_ms=%.3f %s_p95_ms=%.3f",
                name, total / (a.length * 1e6), name, a[113] / 1e6);
        }

        void record(long now) {
            if (index >= 32) {
                wall[index - 32] = now - sent;
                paced[index - 32] = now - previous;
            }
            previous = now;
            if (++index < 32 + wall.length) return;
            Log.i(TAG, "benchmark " + names[block] + " " + report("wall", wall)
                + " " + report("paced", paced) + " activity_pss_kib=" + android.os.Debug.getPss()
                + " presentation_bytes=" + (8 * WIDTH * HEIGHT + bitmap.getAllocationByteCount()));
            index = 0;
            if (++block == names.length) {
                benchmark = null;
                updateAwake(hasWindowFocus());
                Log.i(TAG, "benchmark complete");
            }
        }
    }

    private final class Session extends Thread {
        final ArrayBlockingQueue<String> commands = new ArrayBlockingQueue<>(1);
        private final boolean timing = benchmark != null;
        private volatile boolean stopped;
        private volatile Process child;

        void stopRenderer() {
            stopped = true;
            interrupt();
            Process p = child;
            if (p != null) new Thread(p::destroyForcibly).start();
        }

        @Override public void run() {
            try {
                ProcessBuilder job = new ProcessBuilder(getApplicationInfo().nativeLibraryDir + "/libgi29.so");
                job.environment().put("GOMAXPROCS", "4");
                if (timing) job.environment().put("GI29_TIMING", "1");
                if (stopped) return;
                child = job.start();
                if (stopped) return;
                new Thread(this::logMetrics).start();
                byte[] bytes = new byte[WIDTH * HEIGHT * 4];
                IntBuffer nativeWords = ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN).asIntBuffer();
                int[] pixels = new int[WIDTH * HEIGHT];
                try (DataInputStream in = new DataInputStream(child.getInputStream());
                     OutputStream out = child.getOutputStream()) {
                    while (!stopped) {
                        out.write(commands.take().getBytes(StandardCharsets.US_ASCII));
                        out.flush();
                        in.readFully(bytes);
                        nativeWords.rewind();
                        nativeWords.get(pixels);
                        runOnUiThread(() -> present(this, pixels));
                    }
                }
            } catch (IOException | InterruptedException e) {
                if (!stopped) {
                    Log.e(TAG, "Renderer stopped", e);
                    runOnUiThread(() -> {
                        if (session == this) fps.setText("Renderer stopped. Reopen to retry.");
                    });
                }
            } finally {
                if (child != null) child.destroyForcibly();
            }
        }

        private void logMetrics() {
            try (BufferedReader log = new BufferedReader(new InputStreamReader(child.getErrorStream()))) {
                for (String s; (s = log.readLine()) != null;) Log.i(TAG, s);
            } catch (IOException e) {
                if (!stopped) Log.e(TAG, "Renderer log closed", e);
            }
        }
    }
}
