//go:build !android

package windowing

import (
	"kaijuengine.com/engine/assets"
	"os"
	"testing"
	"time"
)

func TestJoystickMapping(t *testing.T) {
	j := joystick{buttons: 1, axes: [8]int16{1, -32768, -32768, 12000, 500, 32767, 20000, -20000}}
	e := j.state(2)
	if e.thumbLX != 0 || e.thumbLY != 32767 || e.thumbRX != 12000 || e.thumbRY != 0 || e.leftTrigger != 0 || e.rightTrigger != 255 || e.buttons != 0x9001 {
		t.Fatal(e)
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
