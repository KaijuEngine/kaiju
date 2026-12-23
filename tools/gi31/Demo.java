package org.kaiju.gi31;

import android.app.Activity;
import android.content.Intent;
import android.content.IntentFilter;
import android.os.BatteryManager;
import android.os.PowerManager;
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
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.IntBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;
import java.util.Arrays;
import java.util.Locale;
import java.util.concurrent.ArrayBlockingQueue;

// The child owns all lighting and Vulkan work. This activity only supplies
// interaction, pacing and presentation of its completed ARGB frames.
public final class Demo extends Activity {
    private static final String TAG = "KaijuGI";
    // The 32 by 32 city has 16 lanes and 15 three-pitch turns.
    private static final int CITY_END = 16 * (32 + 3) - 3;
    private static final int WIDTH = 320, HEIGHT = 200;
    private static final int INK = 0xff0e161b, MINT = 0xff89eed0, PALE = 0xffe0ebee;
    private final Bitmap bitmap = Bitmap.createBitmap(WIDTH, HEIGHT, Bitmap.Config.ARGB_8888);
    private final Button[] modes = new Button[3];
    private final Button[] scenes = new Button[4];
    private Button play, travel, back, forward;
    private TextView location;
    private LinearLayout jumps;
    private ImageView frame;
    private TextView fps;
    private Session session;
    private int mode, scene, count, remaining;
    private float yaw, phase, distance, downX, startYaw;
    private boolean playing, traveling, reset, discardPending;
    private long lastTime, startTime;
    private String profile;
    private final Button[] profiles = new Button[3];
    private final String[] choices = {"fast", "full", "base"};
    private int seconds;
    private boolean legacy;
    private PowerManager power;
    private BatteryManager battery;
    private Benchmark benchmark;
    private final PowerManager.OnThermalStatusChangedListener thermal = status -> {
        if (benchmark != null && status >= PowerManager.THERMAL_STATUS_SEVERE) {
            Log.w(TAG, "benchmark stopped thermal=" + status + " " + telemetry());
            benchmark = null;
            remaining = 0;
            stopSession();
            updateAwake(false);
            fps.setText("Thermal stop");
        }
    };
    private LinearLayout root;
    private ScrollView controls;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        profile = getIntent().getStringExtra("profile");
        if (profile == null || !Arrays.asList("fast", "full", "base", "staged", "mapped", "direct").contains(profile))
            profile = "fast";
        legacy = getIntent().getBooleanExtra("legacy", false);
        power = getSystemService(PowerManager.class);
        battery = getSystemService(BatteryManager.class);
        if (getIntent().getBooleanExtra("benchmark", false)) {
            seconds = Math.max(0, Math.min(1800, getIntent().getIntExtra("seconds", 0)));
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
        label(header, "KAIJU  /  GI 31", MINT, 14);
        fps = label(header, "", PALE, 12);
        LinearLayout quality = row(panel);
        profiles[0] = button(quality, "Fast", v -> selectProfile(0));
        profiles[1] = button(quality, "Full", v -> selectProfile(1));
        profiles[2] = button(quality, "E30", v -> selectProfile(2));
        LinearLayout worlds = row(panel);
        scenes[0] = button(worlds, "Gallery", v -> selectScene(0));
        scenes[1] = button(worlds, "Room", v -> selectScene(1));
        LinearLayout cities = row(panel);
        scenes[2] = button(cities, "City / 32 movers", v -> selectScene(2));
        scenes[3] = button(cities, "City / 1 mover", v -> selectScene(3));
        LinearLayout views = row(panel);
        modes[0] = button(views, "Combined", v -> choose(0));
        modes[1] = button(views, "Direct", v -> choose(1));
        modes[2] = button(views, "Indirect", v -> choose(2));
        LinearLayout actions = row(panel);
        play = button(actions, "Play", v -> {
            playing = !playing;
            if (!playing) traveling = false;
            refresh();
        });
        travel = button(actions, "Travel", v -> {
            traveling = !traveling;
            if (traveling) {
                playing = true;
                if (distance >= CITY_END) distance = 0;
            }
            refresh();
        });
        button(actions, "Reset", v -> { mode = 0; selectScene(scene); });
        LinearLayout walk = row(panel);
        back = button(walk, "Back", v -> move(-1));
        location = label(walk, "", PALE, 12);
        forward = button(walk, "Forward", v -> move(1));
        jumps = row(panel);
        button(jumps, "−32 blocks", v -> move(-32));
        button(jumps, "+32 blocks", v -> move(32));
        button(jumps, "End", v -> move(CITY_END));
        label(row(panel), "Drag the view to turn", PALE, 12);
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

    private void selectProfile(int i) {
        if (profile.equals(choices[i]) && session != null) return;
        stopSession();
        profile = choices[i];
        session = new Session();
        session.start();
        refresh();
    }

    private void choose(int value) {
        mode = value;
        refresh();
    }

    private void selectScene(int value) {
        scene = value;
        yaw = distance = phase = 0;
        playing = traveling = false;
        refresh();
    }

    private void move(int direction) {
        traveling = false;
        float step = scene >= 2 && (Math.abs(direction) > 1 || distance > 1
            || distance == 1 && direction > 0) ? 1 : .25f;
        distance = Math.min(scene >= 2 ? CITY_END : 4, Math.max(0, distance + step * direction));
        refresh();
    }

    private void showPosition() {
        location.setText(String.format(Locale.US, "%.2f %s", distance, scene >= 2 ? "blk" : "m"));
        back.setEnabled(distance > 0);
        forward.setEnabled(distance < (scene >= 2 ? CITY_END : 4));
        back.setAlpha(back.isEnabled() ? 1 : .4f);
        forward.setAlpha(forward.isEnabled() ? 1 : .4f);
    }

    private void refresh() {
        for (int i = 0; i < choices.length; i++) style(profiles[i], choices[i].equals(profile));
        for (int i = 0; i < modes.length; i++) style(modes[i], i == mode);
        for (int i = 0; i < scenes.length; i++) style(scenes[i], i == scene);
        updateAwake(hasWindowFocus());
        play.setText(playing ? "Pause" : "Play");
        style(play, playing);
        style(travel, traveling);
        travel.setText(traveling ? "Stop walk" : "Travel");
        jumps.setVisibility(scene >= 2 ? View.VISIBLE : View.GONE);
        travel.setEnabled(scene >= 2);
        travel.setAlpha(scene >= 2 ? 1 : .4f);
        showPosition();
        lastTime = startTime = count = 0;
        discardPending = true;
        restart();
    }

    private void restart() {
        // Reset at dispatch so changing a control while a frame is pending
        // still leaves all 32 accumulation steps for the new pose.
        remaining = 32;
        reset = true;
        if (session != null && !session.pending) request(session);
    }

    private boolean orbit(View v, MotionEvent e) {
        if (benchmark != null) return true;
        if (e.getActionMasked() == MotionEvent.ACTION_DOWN) {
            downX = e.getX();
            startYaw = yaw;
        } else if (e.getActionMasked() == MotionEvent.ACTION_MOVE && v.getWidth() > 0) {
            float angle = startYaw + (scene >= 2 ? 180 : 96) * (e.getX() - downX) / v.getWidth();
            yaw = scene >= 2 ? angle % 360 : Math.max(-48, Math.min(48, angle));
            restart();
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
        power.addThermalStatusListener(thermal);
        fps.setText("Starting renderer…");
        lastTime = startTime = count = 0;
        session = new Session();
        session.start();
        restart();
    }

    @Override public void onPause() {
        if (benchmark != null) {
            // Launch and keyguard transitions can pause the Activity before
            // the first frame. Restart the entire trial on the next resume.
            Log.i(TAG, "benchmark interrupted");
            benchmark = new Benchmark();
        }
        power.removeThermalStatusListener(thermal);
        stopSession();
        super.onPause();
    }

    private void stopSession() {
        Session old = session;
        session = null;
        if (old != null) old.stopRenderer();
    }

    private void request(Session owner) {
        if (session != owner || owner.pending) return;
        owner.pending = true;
        if (benchmark != null) {
            benchmark.request(owner);
            return;
        }
        long now = System.nanoTime();
        if (playing && lastTime != 0) {
            double elapsed = Math.min(.2, (now - lastTime) / 1e9);
            phase = (float)((phase + .8 * elapsed) % (Math.PI * 2));
            if (traveling) {
                distance = Math.min(CITY_END, (float)(distance + elapsed * (distance < 1 ? .3 : 1)));
                showPosition();
                if (distance >= CITY_END) {
                    traveling = false;
                    style(travel, false);
                    travel.setText("Travel");
                }
            }
        }
        lastTime = now;
        if (!playing) remaining--;
        owner.commands.add(scene + " " + mode + " " + distance + " " + phase + " " + yaw + " " + (reset ? 1 : 0) + "\n");
        reset = false;
        discardPending = false;
    }

    private void present(Session owner) {
        if (session != owner) return;
        // A discrete control change invalidates a frame computed while
        // the previous scene or display mode was selected. A continuous
        // drag still presents intermediate poses so the view stays live.
        if (benchmark == null && discardPending) {
            owner.pending = false;
            request(owner);
            return;
        }
        // Accelerated bridge uses the resident byte array as RGBA storage
        // directly. Legacy ARGB setPixels additionally converts through int[].
        if (legacy) bitmap.setPixels(owner.pixels, 0, WIDTH, 0, 0, WIDTH, HEIGHT);
        else bitmap.copyPixelsFromBuffer(owner.buffer.rewind());
        frame.invalidate();
        long now = System.nanoTime();
        if (benchmark != null) {
            benchmark.record(now);
        } else if (!playing) {
            fps.setText((32 - remaining) + " / 32");
        } else if (startTime == 0) {
            startTime = now;
            fps.setText(WIDTH + " × " + HEIGHT);
        } else {
            count++;
            if (now - startTime >= 1_000_000_000L) {
                fps.setText(Math.round(count * 1e9 / (now - startTime)) + " fps");
                count = 0;
                startTime = now;
            }
        }
        // Only the UI thread schedules a new request, after consuming the
        // single shared pixel array. Paused views go idle after refinement.
        frame.postOnAnimation(() -> {
            owner.pending = false;
            if (playing || benchmark != null || remaining > 0) request(owner);
        });
    }

    // Android reports battery current in microamps (positive into the
    // battery), voltage in mV and battery temperature in tenths of a degree.
    // On USB this measures net battery flow, not whole-device power draw.
    private String telemetry() {
        Intent state = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        int ua = battery.getIntProperty(BatteryManager.BATTERY_PROPERTY_CURRENT_NOW);
        int mv = state == null ? -1 : state.getIntExtra(BatteryManager.EXTRA_VOLTAGE, -1);
        int temp = state == null ? -1 : state.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, -1);
        int plug = state == null ? -1 : state.getIntExtra(BatteryManager.EXTRA_PLUGGED, -1);
        int level = state == null ? -1 : state.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
        return "activity_pss_kib=" + android.os.Debug.getPss()
            + " presentation_bytes=" + ((legacy ? 8 : 4) * WIDTH * HEIGHT + bitmap.getAllocationByteCount())
            + " current_ua=" + (ua == Integer.MIN_VALUE ? "na" : Integer.toString(ua))
            + " voltage_mv=" + mv + " temp_deci_c=" + temp + " plugged=" + plug
            + " usb=" + ((plug & BatteryManager.BATTERY_PLUGGED_USB) != 0 && plug >= 0 ? 1 : 0)
            + " level=" + level + " thermal=" + power.getCurrentThermalStatus();
    }

    // Opt-in matched workloads. Time through bitmap submission separately
    // from the paced interval between successive bitmap submissions.
    private final class Benchmark {
        final String[] names = {"still", "mixed", "local", "crowd", "travel", "gallery"};
        final int[] world = {1, 1, 3, 2, 2, 0};
        // postOnAnimation bounds submissions by the display refresh rate.
        // Flush early if an unusual display ever fills the bin.
        final long[] wall = new long[seconds > 0 ? 4096 : 120], paced = new long[wall.length];
        // 100 microsecond buckets, with a final overflow bucket at 1s.
        // This gives whole-run percentiles without retaining every frame.
        final int[] requests = new int[seconds > 0 ? 10001 : 0];
        final int[] intervals = new int[requests.length];
        int block, index, measured, bins, inBin;

        int percentile(int[] bins, int rank) {
            int target = (rank * measured + 99) / 100;
            for (int i = 0; i < bins.length - 1; i++) {
                target -= bins[i];
                if (target <= 0) return (i + 1) * 100;
            }
            return -1;
        }
        long sent, previous, start, binStart;

        void request(Session owner) {
            if (index == 0) {
                int sceneID = seconds > 0 ? 2 : world[block];
                fps.setText(seconds > 0 ? "Warmup" : (block+1) + "/" + names.length + "  ·  " + names[block]);
                for (int i = 0; i < scenes.length; i++) style(scenes[i], i == sceneID);
                location.setText(seconds > 0 || block == 4 ? "Travel" : "0.00");
            }
            int sceneID = world[block];
            float d = block == 4 ? index * .05f : 0;
            float angle = block == 0 || block == 5 ? 0 : index * .04f;
            if (seconds > 0) {
                sceneID = 2;
                double elapsed = (System.nanoTime() - start) * 1e-9;
                // Repeat the 557-unit route back and forth, never teleport.
                double u = (1.6 + elapsed) % (2 * CITY_END);
                d = index < 32 ? index * .05f : (float)Math.min(u, 2 * CITY_END - u);
                angle = index < 32 ? index * .04f : (float)((1.28 + elapsed * .8) % (2 * Math.PI));
            }
            sent = System.nanoTime();
            owner.commands.add(sceneID + " 0 " + d + " " + angle + " 0 " + (index == 0 ? 1 : 0) + "\n");
        }

        String report(String name, long[] a, int n) {
            long total = 0;
            for (int i = 0; i < n; i++) total += a[i];
            Arrays.sort(a, 0, n);
            return String.format(Locale.US, "%s_mean_ms=%.3f %s_p95_ms=%.3f %s_p99_ms=%.3f %s_max_ms=%.3f %s_min_ms=%.3f",
                name, total / (n * 1e6), name, a[(95*n-1)/100] / 1e6, name, a[(99*n-1)/100] / 1e6,
                name, a[n-1] / 1e6, name, a[0] / 1e6);
        }

        void record(long now) {
            if (index == 0) Log.i(TAG, "first " + (seconds > 0 ? "sustain" : names[block])
                + " wall_us=" + ((now - sent) / 1000));
            if (index++ >= 32) {
                wall[inBin] = now - sent;
                paced[inBin] = now - previous;
                if (seconds > 0) {
                    requests[(int)Math.min(10000, wall[inBin] / 100000)]++;
                    intervals[(int)Math.min(10000, paced[inBin] / 100000)]++;
                }
                inBin++;
                measured++;
            }
            previous = now;
            if (seconds > 0) {
                if (index < 32) return;
                if (index == 32) {
                    start = binStart = now;
                    Log.i(TAG, "sustain start seconds=" + seconds + " profile=" + profile
                        + " legacy=" + legacy + " " + telemetry());
                    fps.setText("0 / " + seconds + " s");
                    return;
                }
                boolean done = now - start >= seconds * 1_000_000_000L;
                if (!done && inBin < wall.length && now - binStart < 10_000_000_000L) return;
                Log.i(TAG, "sustain bin=" + (++bins) + " frames=" + inBin + " total=" + measured
                    + " elapsed_ms=" + ((now - start) / 1_000_000) + " bin_ms=" + ((now - binStart) / 1_000_000)
                    + " " + report("wall", wall, inBin) + " " + report("paced", paced, inBin)
                    + " " + telemetry());
                inBin = 0;
                binStart = now;
                fps.setText(((now - start) / 1_000_000_000L) + " / " + seconds + " s");
                if (!done) return;
                Log.i(TAG, "sustain percentiles wall_p95_us=" + percentile(requests, 95)
                    + " wall_p99_us=" + percentile(requests, 99)
                    + " paced_p95_us=" + percentile(intervals, 95)
                    + " paced_p99_us=" + percentile(intervals, 99));
            } else {
                if (inBin < wall.length) return;
                Log.i(TAG, "benchmark " + names[block] + " " + report("wall", wall, inBin)
                    + " " + report("paced", paced, inBin) + " " + telemetry());
                index = inBin = 0;
                if (++block < names.length) return;
            }
            benchmark = null;
            remaining = 0;
            discardPending = false;
            fps.setText("Complete");
            updateAwake(hasWindowFocus());
            Log.i(TAG, "benchmark complete frames=" + measured);
        }
    }

    private final class Session extends Thread {
        final ArrayBlockingQueue<String> commands = new ArrayBlockingQueue<>(1);
        private final boolean timing = benchmark != null;
        private final boolean sustained = timing && seconds > 0;
        private final String quality = profile;
        final byte[] bytes = new byte[WIDTH * HEIGHT * 4];
        final ByteBuffer buffer = ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN);
        final int[] pixels = legacy ? new int[WIDTH * HEIGHT] : null;
        boolean pending; // UI thread only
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
                ProcessBuilder job = new ProcessBuilder(getApplicationInfo().nativeLibraryDir + "/libgi31.so");
                // Extract without exposing a partially written file to a
                // concurrently shutting-down session.
                File gallery = new File(getFilesDir(), "Nocturne.glb");
                File temp = File.createTempFile("gallery", ".glb", getCacheDir());
                try (InputStream src = getAssets().open("Nocturne.glb")) {
                    Files.copy(src, temp.toPath(), StandardCopyOption.REPLACE_EXISTING);
                    Files.move(temp.toPath(), gallery.toPath(), StandardCopyOption.ATOMIC_MOVE,
                        StandardCopyOption.REPLACE_EXISTING);
                } finally {
                    temp.delete();
                }
                job.environment().put("GI31_GALLERY", gallery.getAbsolutePath());
                job.environment().put("GOMAXPROCS", "4");
                job.environment().put("GI31_PROFILE", quality);
                job.environment().put("GI31_TIMING", timing && !sustained ? "1" : "0");
                job.environment().put("GI31_RGBA", legacy ? "0" : "1");
                if (sustained) job.environment().put("GI31_SUSTAIN", "1");
                Log.i(TAG, "GI31 profile=" + quality + " legacy=" + legacy + " seconds=" + seconds);
                if (stopped) return;
                child = job.start();
                if (stopped) return;
                new Thread(this::logMetrics).start();
                IntBuffer nativeWords = legacy ? buffer.asIntBuffer() : null;
                Runnable submit = () -> present(this);
                try (DataInputStream in = new DataInputStream(child.getInputStream());
                     OutputStream out = child.getOutputStream()) {
                    while (!stopped) {
                        out.write(commands.take().getBytes(StandardCharsets.US_ASCII));
                        out.flush();
                        in.readFully(bytes);
                        if (legacy) {
                            nativeWords.rewind();
                            nativeWords.get(pixels);
                        }
                        runOnUiThread(submit);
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
