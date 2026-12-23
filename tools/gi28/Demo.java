package org.kaiju.gi28;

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

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        boolean wide = getResources().getConfiguration().orientation == Configuration.ORIENTATION_LANDSCAPE;
        LinearLayout root = new LinearLayout(this);
        root.setBackgroundColor(INK);
        root.setOrientation(wide ? LinearLayout.HORIZONTAL : LinearLayout.VERTICAL);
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
        root.addView(frame, new LinearLayout.LayoutParams(wide ? 0 : -1, wide ? -1 : 0, 1));
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        scroll.setBackgroundColor(0xff162128);
        root.addView(scroll, wide ? dp(207) : -1, wide ? -1 : dp(300));
        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        panel.setPadding(dp(10), dp(5), dp(10), dp(5));
        scroll.addView(panel);
        label(panel, "KAIJU    /    GI  28", MINT, 16);
        fps = label(panel, "", PALE, 13);
        modes[0] = button(panel, "Combined", v -> choose(0));
        LinearLayout row = new LinearLayout(this);
        panel.addView(row, -1, -2);
        modes[1] = button(row, "Direct", v -> choose(1));
        modes[2] = button(row, "Indirect", v -> choose(2));
        play = button(panel, "", v -> { playing = !playing; refresh(); });
        bounce = button(panel, "", v -> { bounces = 4 - bounces; refresh(); });
        button(panel, "Reset", v -> {
            yaw = pitch = phase = 0;
            bounces = 3;
            playing = false;
            choose(0);
        });
        label(panel, "Drag scene to orbit", 0xffa9bfc9, 12);
        setContentView(root);
        refresh();
        if (getIntent().getBooleanExtra("benchmark", false)) {
            benchmark = new Benchmark();
            // Only display this demo over the secure lock screen for a test.
            // No keyguard dismissal or device settings changes.
            setShowWhenLocked(true);
            setTurnScreenOn(true);
        }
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
        parent.addView(t, -1, -2);
        return t;
    }

    private Button button(LinearLayout parent, String title, View.OnClickListener listener) {
        Button b = new Button(this);
        b.setAllCaps(false);
        b.setText(title);
        b.setTextSize(14);
        b.setPadding(0, 0, 0, 0);
        b.setOnClickListener(listener);
        style(b, false);
        boolean row = parent.getOrientation() == LinearLayout.HORIZONTAL;
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(row ? 0 : -1, dp(43), row ? 1 : 0);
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
        play.setText(playing ? "Pause light" : "Play light");
        bounce.setText(bounces == 3 ? "3 bounces" : "1 bounce");
        bounce.setEnabled(mode != 1);
        bounce.setAlpha(mode == 1 ? .4f : 1f);
    }

    private boolean orbit(View v, MotionEvent e) {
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
            Log.i(TAG, "benchmark interrupted");
            benchmark = null;
            refresh();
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
        owner.commands.add(mode + " " + yaw + " " + pitch + " " + phase + " " + bounces + "\n");
    }

    private void present(Session owner, int[] pixels) {
        if (session != owner) return;
        bitmap.setPixels(pixels, 0, WIDTH, 0, 0, WIDTH, HEIGHT);
        frame.invalidate();
        long now = System.nanoTime();
        if (benchmark != null) {
            benchmark.record(now);
        } else if (startTime == 0) {
            startTime = now;
            fps.setText("640 × 400");
        } else {
            count++;
            if (now - startTime >= 1_000_000_000L) {
                fps.setText("640 × 400   ·   " + Math.round(count * 1e9 / (now - startTime)) + " fps");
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
        final String[] names = {"moving3", "direct", "moving1", "repeat3", "static3"};
        final long[] wall = new long[120], paced = new long[120];
        int block, index;
        long sent, previous;

        void request(Session owner) {
            if (index == 0) fps.setText("Measuring " + names[block]);
            int view = block == 1 ? 1 : 0;
            int depth = block == 2 ? 1 : 3;
            float angle = block == 4 ? 0 : index * .04f;
            sent = System.nanoTime();
            owner.commands.add(view + " 0 0 " + angle + " " + depth + "\n");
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
                ProcessBuilder job = new ProcessBuilder(getApplicationInfo().nativeLibraryDir + "/libgi28.so");
                job.environment().put("GOMAXPROCS", "4");
                if (timing) job.environment().put("GI28_TIMING", "1");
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
