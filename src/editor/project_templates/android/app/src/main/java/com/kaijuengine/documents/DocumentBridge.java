package com.kaijuengine.documents;

import android.app.Activity;
import android.content.ClipData;
import android.content.ContentResolver;
import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.os.Bundle;
import android.provider.OpenableColumns;

import androidx.core.content.FileProvider;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.UUID;

/** One nonblocking document request per NativeActivity. */
public final class DocumentBridge {
    public static final class Provider extends FileProvider {}

    private static final String NEXT_CODE = "com.kaijuengine.documents.nextCode";
    private static final String AUTHORITY_SUFFIX = ".kaiju.documents";

    private final Activity activity;
    private Request pending;
    private byte[] result;
    private int nextCode = 0x5200;

    public DocumentBridge(Activity activity) {
        this.activity = activity;
    }

    // Preserve the counter, never a pending transfer. A result delivered after
    // recreation must not be applied to a different file in the new session.
    public synchronized void restore(Bundle state) {
        if (state != null) nextCode = state.getInt(NEXT_CODE, nextCode);
    }

    public synchronized void save(Bundle state) {
        state.putInt(NEXT_CODE, nextCode);
    }

    private static final class Request {
        final String op, name, mime;
        final File file;
        final long limit;
        final int code;
        boolean awaitingPicker;

        Request(JSONObject json, int code) throws JSONException {
            this.code = code;
            op = json.getString("op");
            name = json.optString("name");
            mime = json.getString("mime");
            file = new File(json.getString("path"));
            limit = json.optLong("limit");
            if (!file.isAbsolute() || mime.isEmpty()) throw new JSONException("Invalid file");
            if (op.equals("open")) {
                if (limit <= 0) throw new JSONException("Missing import limit");
            } else if ((!op.equals("create") && !op.equals("share")) || name.isEmpty()
                    || name.indexOf('/') >= 0 || name.indexOf('\\') >= 0
                    || name.equals(".") || name.equals("..") || name.indexOf('\0') >= 0) {
                throw new JSONException("Invalid output");
            }
        }
    }

    // A null request polls. A non-null request returns null on acceptance,
    // or a UTF-8 error string if it cannot be started.
    public synchronized byte[] exchange(byte[] input) {
        if (input == null) {
            byte[] reply = result;
            result = null;
            return reply;
        }
        if (pending != null || result != null) {
            return "Another document request is pending".getBytes(StandardCharsets.UTF_8);
        }
        try {
            Request r = new Request(new JSONObject(new String(input, StandardCharsets.UTF_8)), nextCode);
            nextCode = nextCode == 0x7fff ? 0x5200 : nextCode + 1;
            pending = r;
            new Thread(() -> prepare(r), "Kaiju document").start();
            return null;
        } catch (JSONException | RuntimeException e) {
            pending = null;
            return "Cannot start Android document request".getBytes(StandardCharsets.UTF_8);
        }
    }

    private synchronized void finish(Request r, String name, String error, boolean canceled) {
        if (pending != r) return;
        pending = null;
        String json = "{\"name\":" + JSONObject.quote(name) + ",\"error\":"
                + JSONObject.quote(error) + ",\"canceled\":" + canceled + "}";
        result = json.getBytes(StandardCharsets.UTF_8);
    }

    private void fail(Request r, Exception e) {
        String message = e.getMessage();
        finish(r, "", message == null || message.isEmpty() ? e.getClass().getSimpleName() : message, false);
    }

    private void prepare(Request r) {
        try {
            String path = r.file.getCanonicalPath();
            if (!path.startsWith(activity.getFilesDir().getCanonicalPath() + "/")
                    && !path.startsWith(activity.getCacheDir().getCanonicalPath() + "/")) {
                throw new IOException("Document staging must use private app storage");
            }
            if (!r.op.equals("open") && !r.file.isFile()) {
                throw new IOException("Missing document to export");
            }
            if (r.op.equals("share")) {
                Intent send = shareIntent(r);
                Intent chooser = Intent.createChooser(send, null);
                activity.runOnUiThread(() -> launch(r, chooser));
                return;
            }
            boolean open = r.op.equals("open");
            Intent picker = new Intent(open ? Intent.ACTION_OPEN_DOCUMENT : Intent.ACTION_CREATE_DOCUMENT);
            picker.addCategory(Intent.CATEGORY_OPENABLE);
            picker.setType(r.mime);
            if (!open) picker.putExtra(Intent.EXTRA_TITLE, r.name);
            activity.runOnUiThread(() -> launch(r, picker));
        } catch (Exception e) {
            fail(r, e);
        }
    }

    private void launch(Request r, Intent intent) {
        try {
            if (activity.isFinishing() || activity.isDestroyed()) {
                finish(r, "", "", true);
            } else if (r.op.equals("share")) {
                activity.startActivity(intent);
                // ACTION_SEND confirms presentation, not recipient delivery.
                finish(r, "", "", false);
            } else {
                r.awaitingPicker = true;
                activity.startActivityForResult(intent, r.code);
            }
        } catch (RuntimeException e) {
            fail(r, e);
        }
    }

    public synchronized boolean onActivityResult(int code, int status, Intent data) {
        Request r = pending;
        if (r == null || code != r.code || !r.awaitingPicker) return false;
        r.awaitingPicker = false;
        try {
            if (status == Activity.RESULT_CANCELED) {
                finish(r, "", "", true);
                return true;
            }
            Uri uri = data == null ? null : data.getData();
            if (status != Activity.RESULT_OK || uri == null
                    || !ContentResolver.SCHEME_CONTENT.equals(uri.getScheme())) {
                throw new IOException("Document picker returned no content URI");
            }
            new Thread(() -> transfer(r, uri), "Kaiju transfer").start();
        } catch (Exception e) {
            fail(r, e);
        }
        return true;
    }

    private void transfer(Request r, Uri uri) {
        ContentResolver resolver = activity.getContentResolver();
        try {
            String name = "";
            if (r.op.equals("open")) {
                name = displayName(resolver, uri);
                if (!r.file.createNewFile() && (!r.file.isFile() || r.file.length() != 0)) {
                    throw new IOException("Document staging file is occupied");
                }
                try {
                    copy(resolver.openInputStream(uri), () -> new FileOutputStream(r.file), r.limit);
                } catch (Exception e) {
                    r.file.delete();
                    throw e;
                }
            } else {
                copy(new FileInputStream(r.file), () -> resolver.openOutputStream(uri, "wt"), Long.MAX_VALUE);
            }
            finish(r, name, "", false);
        } catch (Exception e) {
            fail(r, e);
        }
    }

    private String displayName(ContentResolver resolver, Uri uri) {
        String[] fields = { OpenableColumns.DISPLAY_NAME };
        try (Cursor cursor = resolver.query(uri, fields, null, null, null)) {
            if (cursor != null && cursor.moveToFirst() && !cursor.isNull(0)) return cursor.getString(0);
        } catch (RuntimeException ignored) {
            // Some providers can supply the bytes but no display metadata.
        }
        return "";
    }

    private Intent shareIntent(Request r) throws IOException {
        // Recipients may open the file after the chooser returns and Go has
        // released the original. Only the copy receives a temporary read grant.
        File cache = new File(activity.getCacheDir(), "kaiju-share");
        File folder = new File(cache, UUID.randomUUID().toString());
        if (!folder.mkdirs()) throw new IOException("Cannot stage shared document");
        File copy = new File(folder, r.name);
        try {
            Files.copy(r.file.toPath(), copy.toPath());
            pruneExpiredShares(cache);
            Uri uri = FileProvider.getUriForFile(activity, activity.getPackageName() + AUTHORITY_SUFFIX, copy);
            Intent send = new Intent(Intent.ACTION_SEND);
            send.setType(r.mime);
            send.putExtra(Intent.EXTRA_STREAM, uri);
            send.setClipData(ClipData.newRawUri(r.name, uri));
            send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            return send;
        } catch (IOException | RuntimeException e) {
            copy.delete();
            folder.delete();
            throw e;
        }
    }

    private static void pruneExpiredShares(File cache) {
        File[] folders = cache.listFiles();
        if (folders == null) return;
        long cutoff = System.currentTimeMillis() - 24L * 60 * 60 * 1000;
        for (File directory : folders) {
            if (directory.lastModified() >= cutoff || Files.isSymbolicLink(directory.toPath())) continue;
            File[] copies = directory.listFiles();
            if (copies != null) for (File copy : copies) copy.delete();
            directory.delete();
        }
    }

    interface Destination {
        OutputStream open() throws IOException;
    }

    // Check the actual byte count rather than trusting provider metadata.
    // A provider can fail on open, write or close. Report success only after
    // both streams close.
    static void copy(InputStream input, Destination destination, long remaining) throws IOException {
        if (input == null) throw new IOException("Cannot read document");
        try (InputStream in = input; OutputStream out = destination.open()) {
            if (out == null) throw new IOException("Cannot write document");
            byte[] buffer = new byte[65536];
            int n;
            while ((n = in.read(buffer)) != -1) {
                if (n > remaining) throw new IOException("Document exceeds size limit");
                out.write(buffer, 0, n);
                remaining -= n;
            }
        }
    }
}
