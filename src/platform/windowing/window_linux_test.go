//go:build !android

package windowing

import (
	"os"
	"sync"
	"testing"
	"time"

	"kaijuengine.com/engine/assets"
)

func TestJoystickMapping(t *testing.T) {
	j := joystick{buttons: 1, axes: [8]int16{1, -32768, -32768, 12000, 500, 32767, 20000, -20000}}
	e := j.state(2)
	if e.thumbLX != 0 || e.thumbLY != 32767 || e.thumbRX != 12000 || e.thumbRY != 0 || e.leftTrigger != 0 || e.rightTrigger != 255 || e.buttons != 0x9001 {
		t.Fatal(e)
	}
}

func TestX11ConcurrentCursors(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WINDOW") != "1" {
		t.Skip("requires isolated X server")
	}
	w := &Window{width: 100, height: 100}
	w.createWindow("cursors", 0, 0, nil)
	if w.fatalFromNativeAPI {
		t.Fatal("cannot open test display")
	}
	defer destroyWindow(w.handle)

	// Hover handlers on different UI workers can request uncached cursors
	// on the same window during a single frame.
	cursors := []*CSSCursor{nil, {Fallback: "pointer"}, {Fallback: "text"}, {Fallback: "move"}}
	start := make(chan struct{})
	var workers, firstUse sync.WaitGroup
	firstUse.Add(len(cursors))
	for i := range 16 {
		workers.Go(func() {
			<-start
			if i < len(cursors) {
				w.ApplyCSSCursor(cursors[i])
				firstUse.Done()
			}
			for j := range 32 {
				w.ApplyCSSCursor(cursors[(i+j)%len(cursors)])
			}
		})
	}
	workers.Go(func() {
		firstUse.Wait()
		for range 16 {
			w.hideCursor()
			w.showCursor()
		}
	})
	close(start)
	workers.Wait()

	for _, name := range []string{"arrow", "hand2", "xterm", "sizing", ""} {
		if _, ok := w.x11().cursors[name]; !ok {
			t.Errorf("missing cached cursor %q", name)
		}
	}
	w.hideCursor()
	w.ApplyCSSCursor(&CSSCursor{Fallback: "pointer"})
	w.showCursor()
	if s := w.x11(); s.hidden || s.cursor != "hand2" {
		t.Errorf("cursor after show = %q, hidden = %t", s.cursor, s.hidden)
	}
}

func TestX11Window(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WINDOW") != "1" {
		t.Skip("requires isolated X server")
	}
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := New("Kaiju", 400, 300, -1, -1, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if w.PlatformWindow() == nil || w.PlatformInstance() == nil || w.monitorCount() < 1 || w.dotsPerMillimeter() <= 0 {
		t.Fatal("invalid native surface")
	}
	w.CopyToClipboard("日本語 🦖")
	if got := w.ClipboardContents(); got != "日本語 🦖" {
		t.Fatal(got)
	}
	w.hideCursor()
	w.showCursor()
	w.cursorHand()
	w.setPosition(20, 30)
	resized := false
	w.OnResize.Add(func() { resized = true })
	w.SetSize(320, 240)
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		w.Poll()
		if resized && w.Width() == 320 && w.Height() == 240 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !resized || w.Width() != 320 || w.Height() != 240 {
		t.Fatal("resize not delivered")
	}
	w.SetFullscreen()
	w.Poll()
	w.SetWindowed(320, 240)
	w.Poll()
	w.Destroy()
}
