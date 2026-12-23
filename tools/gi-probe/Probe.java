package org.kaiju.giprobe;

import android.app.Activity;
import android.os.Bundle;
import android.os.PowerManager;
import android.view.WindowManager;
import android.widget.TextView;
import java.io.*;
import java.util.concurrent.atomic.AtomicBoolean;

// Private, disposable benchmark activity. No permissions or device settings.
// Only the activity's own framebuffer is captured. The phone stays locked.
public final class Probe extends Activity {
    private final AtomicBoolean started = new AtomicBoolean();
    private volatile boolean focused, interrupted;
    @Override public void onPause() {
        if (started.get()) interrupted=true;
        super.onPause();
    }
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        setShowWhenLocked(true);
        setTurnScreenOn(true);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        TextView label = new TextView(this);
        label.setText("Kaiju GI research\nMeasuring lighting on this device\nThe test will close automatically.");
        label.setTextSize(22);
        label.setPadding(50,100,50,50);
        setContentView(label);
    }
    @Override public void onWindowFocusChanged(boolean focus) {
        super.onWindowFocusChanged(focus);
        focused = focus;
        if (!focus && started.get()) interrupted=true;
        if (focus && started.compareAndSet(false,true)) new Thread(this::runProbe).start();
    }
    private void runProbe() {
        File root = getFilesDir();
        try (PrintStream out = new PrintStream(new File(root,"log.txt"))) {
            try {
                for (String name : getAssets().list("")) {
                    if (!name.endsWith(".glb") && !name.endsWith(".spv") && !name.equals("regional.bin")) continue;
                    try (InputStream in = getAssets().open(name);
                         OutputStream dest = new FileOutputStream(new File(root,name))) {
                        byte[] buf = new byte[65536];
                        for (int n; (n=in.read(buf))>0;) dest.write(buf,0,n);
                    }
                }
                ProcessBuilder job = new ProcessBuilder(getApplicationInfo().nativeLibraryDir+"/libprobe.so",
                    "-test.v","-test.cpu=4","-test.timeout=45m","-test.run="+getString(R.string.tests));
                job.directory(root);
                job.redirectErrorStream(true);
                job.environment().put("GOMAXPROCS","4");
                job.environment().put("KAIJU_GI_27","1");
                job.environment().put("KAIJU_GI_27_DEEP","1");
                job.environment().put("KAIJU_GI_27_MODES",getString(R.string.modes));
                job.environment().put("KAIJU_GI_BENCH_GLB",new File(root,"gallery.glb").toString());
                job.environment().put("KAIJU_GI_GPU",root.toString());
                job.environment().put("KAIJU_GI_DETAIL","team");
                PowerManager pm = getSystemService(PowerManager.class);
                boolean path = getString(R.string.tests).contains("PathDisplay");
                boolean regional = getString(R.string.tests).contains("RegionalDisplay");
                boolean raster = path || regional || getString(R.string.tests).contains("ResponseRaster");
                if (regional && getString(R.string.modes).equals("pairs")) job.environment().put("KAIJU_GI_PAIRS","1");
                if (raster) job.environment().put("KAIJU_GI_RASTER","1");
                Process child = job.start();
                if (raster) {
                    try { new Raster().measure(root,child,out,path,regional); }
                    catch (Throwable error) { child.destroy(); throw error; }
                }
                boolean foreground = true;
                try (BufferedReader lines = new BufferedReader(new InputStreamReader(child.getInputStream()))) {
                    String line;
                    while ((line=lines.readLine())!=null) {
                        foreground &= focused && pm.isInteractive();
                        out.println(line);
                    }
                }
                if (child.waitFor()!=0) throw new IOException("benchmark failed");
                out.println("FOREGROUND,"+(foreground && !interrupted && focused && pm.isInteractive())+","+pm.getCurrentThermalStatus());
                out.println("COMPLETE");
            } catch (Throwable error) { error.printStackTrace(out); }
        } catch (IOException error) { throw new RuntimeException(error); }
        finally {
            try { new File(root,"done").createNewFile(); } catch (IOException ignored) {}
            runOnUiThread(this::finishAndRemoveTask);
        }
    }
}
