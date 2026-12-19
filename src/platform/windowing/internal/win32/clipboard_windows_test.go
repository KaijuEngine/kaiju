package win32

import (
	"runtime"
	"testing"
	"time"
)

// Copying twice in a row must not stall: EmptyClipboard blocks for
// seconds when the calling window already owns the clipboard, so the
// second copy skips it (see CopyToClipboard).
func TestCopyToClipboardTwiceIsFast(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := New("ClipboardTwice", 320, 240, -1, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()

	for _, text := range []string{"first-copy", "second-copy"} {
		start := time.Now()
		w.CopyToClipboard(text)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("CopyToClipboard(%q) took %v, want under 2s", text, elapsed)
		}
		if got := w.ClipboardContents(); got != text {
			t.Fatalf("ClipboardContents() = %q, want %q", got, text)
		}
	}
	if !clipboardOwnedBy(w.hwnd) {
		t.Fatal("clipboard should be owned by the window after copying")
	}
}
