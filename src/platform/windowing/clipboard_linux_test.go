//go:build !android

package windowing

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Use independent connections and omit the process-local shortcut so the
// selection negotiation and the INCR handshake are both exercised.
func TestX11ClipboardTransfer(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WINDOW") != "1" {
		t.Skip("requires isolated X server")
	}
	open := func() *Window {
		w := &Window{width: 100, height: 100}
		w.createWindow("clipboard", 0, 0, nil)
		if w.fatalFromNativeAPI {
			t.Fatal("cannot open test display")
		}
		t.Cleanup(func() { destroyWindow(w.handle) })
		return w
	}
	owner, reader := open(), open()
	for _, text := range []string{"Kaiju 🐉", strings.Repeat("世界", xChunk/2)} {
		owner.CopyToClipboard(text)
		if owner.ClipboardContents() != text {
			t.Fatal("could not take ownership")
		}
		result := make(chan string, 1)
		go func() { result <- reader.ClipboardContents() }()
	wait:
		for {
			select {
			case got := <-result:
				if got != text {
					t.Fatalf("received %d bytes, expected %d", len(got), len(text))
				}
				break wait
			default:
				owner.poll()
				time.Sleep(time.Millisecond)
			}
		}
	}
}
