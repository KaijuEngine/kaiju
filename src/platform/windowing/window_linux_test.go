//go:build !android

package windowing

import (
	"os"
	"sync"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

func requireX11(t *testing.T) {
	t.Helper()
	if os.Getenv("KAIJU_TEST_WINDOW") != "1" {
		t.Skip("requires isolated X server")
	}
	// xvfb-run can inherit a live Wayland compositor from the desktop.
	t.Setenv("KAIJU_WINDOW_BACKEND", "x11")
}

func TestX11InitialWindowHints(t *testing.T) {
	requireX11(t)
	for _, pos := range [][2]int{{0, -1}, {-2, 30}, {-1, -1}, {40, 0}} {
		w := &Window{width: 400, height: 300}
		w.createWindow("Kaiju Demo\x00\x00", pos[0], pos[1], nil)
		if w.fatalFromNativeAPI {
			t.Fatal("cannot open test display")
		}
		defer destroyWindow(w.handle)
		s := w.x11()
		x, y := pos[0], pos[1]
		if x < 0 {
			x = (s.metric("Width") - w.width) / 2
		}
		if y < 0 {
			y = (s.metric("Height") - w.height) / 2
		}
		if px, py := w.position(); px != x || py != y || w.x != x || w.y != y {
			t.Errorf("position %v: native (%d, %d), cached (%d, %d), want (%d, %d)", pos, px, py, w.x, w.y, x, y)
		}

		// Read the server properties while the window is still unmapped.
		property := func(name, kind string, bits int32, length int) unsafe.Pointer {
			t.Helper()
			var typ, count, after uintptr
			var format int32
			var data unsafe.Pointer
			status := dynlib.Call12(xlib["XGetWindowProperty"], s.d, s.id, s.atom(name), 0, 256, 0, 0,
				uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&count)),
				uintptr(unsafe.Pointer(&after)), uintptr(unsafe.Pointer(&data)))
			if data != nil {
				t.Cleanup(func() { dynlib.Call1(xlib["XFree"], uintptr(data)) })
			}
			if status != 0 || data == nil || typ != s.atom(kind) || format != bits || int(count) != length || after != 0 {
				t.Fatalf("invalid %s: status=%d type=%d format=%d count=%d after=%d", name, status, typ, format, count, after)
			}
			return data
		}
		const class = "kaiju-demo\x00KaijuDemo\x00"
		data := property("WM_CLASS", "STRING", 8, len(class))
		if got := string(unsafe.Slice((*byte)(data), len(class))); got != class {
			t.Errorf("WM_CLASS = %q, want %q", got, class)
		}
		hints := (*[18]uintptr)(property("WM_NORMAL_HINTS", "WM_SIZE_HINTS", 32, 18))
		want := [18]uintptr{24, 0, 0, 400, 300, 320, 200}
		if pos[0] >= 0 || pos[1] >= 0 {
			want[0], want[1], want[2] = 31, uintptr(x), uintptr(y)
		}
		if *hints != want {
			t.Errorf("position %v: WM_NORMAL_HINTS = %v, want %v", pos, *hints, want)
		}
	}
}

func TestJoystickMapping(t *testing.T) {
	j := joystick{buttons: 1, axes: [8]int16{1, -32768, -32768, 12000, 500, 32767, 20000, -20000}}
	e := j.state(2)
	if e.thumbLX != 0 || e.thumbLY != 32767 || e.thumbRX != 12000 || e.thumbRY != 0 || e.leftTrigger != 0 || e.rightTrigger != 255 || e.buttons != 0x9001 {
		t.Fatal(e)
	}
}

func TestX11ConcurrentCursors(t *testing.T) {
	requireX11(t)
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

func TestX11CursorConfinement(t *testing.T) {
	requireX11(t)
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := New("confinement", 320, 200, 40, 40, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	s := w.x11()
	lib, err := dynlib.Open("libX11.so.6")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	query, err := lib.Lookup("XQueryPointer")
	if err != nil {
		t.Fatal(err)
	}
	// Query the server, since clamping the engine's mouse coordinates alone
	// would still let the hardware cursor escape the window.
	checkPointer := func(wantX, wantY int32) {
		t.Helper()
		var root, child uintptr
		var rx, ry, x, y int32
		var mask uint32
		ok := dynlib.Call9(query, s.d, s.id, uintptr(unsafe.Pointer(&root)), uintptr(unsafe.Pointer(&child)),
			uintptr(unsafe.Pointer(&rx)), uintptr(unsafe.Pointer(&ry)), uintptr(unsafe.Pointer(&x)),
			uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&mask)))
		if ok == 0 || x != wantX || y != wantY {
			t.Fatalf("native pointer at (%d, %d), want (%d, %d)", x, y, wantX, wantY)
		}
	}
	w.ConfineCursor()
	w.setCursorPosition(71, 82)
	checkPointer(71, 82)
	w.Poll()
	if !w.IsFocused() || w.IsCursorLocked() || s.hidden || w.Mouse.SX != 71 || w.Mouse.SY != 82 {
		t.Fatalf("expected visible, freely moving cursor in focused window, got %v", w.Mouse.ScreenPosition())
	}
	w.setCursorPosition(400, 300)
	checkPointer(319, 199)
	w.ReleaseCursor()
	w.setCursorPosition(400, 300)
	checkPointer(400, 300)

	// A keyboard resume while the pointer is outside must not pull it in.
	w.Poll()
	w.ConfineCursorIfInside()
	checkPointer(400, 300)
	w.setCursorPosition(87, 65)
	checkPointer(87, 65)
	w.Poll()
	w.ConfineCursorIfInside()
	w.setCursorPosition(400, 300)
	checkPointer(319, 199)
	w.ReleaseCursor()

	w.ConfineCursor()
	w.LockCursorCenter()
	w.ConfineCursor()
	w.ReleaseCursor()
	w.setCursorPosition(400, 300)
	checkPointer(319, 199)
	w.UnlockCursor()
	w.setCursorPosition(400, 300)
	checkPointer(400, 300)

	w.ConfineCursor()
	w.withMouseSuspended(func() error {
		w.ConfineCursor()
		w.setCursorPosition(400, 300)
		checkPointer(400, 300)
		return nil
	})

	// Losing keyboard focus need not move the pointer out of the window.
	w.ConfineCursor()
	w.setCursorPosition(87, 65)
	checkPointer(87, 65)
	w.Poll()
	dynlib.Call4(xlib["XSetInputFocus"], s.d, s.root, 2, 0)
	w.position() // Round trip to deliver FocusOut before polling.
	w.Poll()
	if w.IsFocused() || s.confined {
		t.Fatal("expected focus loss to release confinement")
	}
	w.ConfineCursorIfInside()
	w.position() // Deliver any FocusIn caused by the conditional grab.
	w.Poll()
	if w.IsFocused() {
		t.Fatal("conditional confinement reclaimed keyboard focus")
	}
	w.setCursorPosition(400, 300)
	checkPointer(400, 300)
}

func TestX11CursorDragMotion(t *testing.T) {
	requireX11(t)
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := New("cursor drag", 640, 480, 40, 40, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	s := w.x11()
	poll := func() {
		w.position() // Round trip so all preceding motion is queued.
		w.Poll()
	}
	dynlib.Call4(xlib["XSetInputFocus"], s.d, s.id, 2, 0)
	w.setCursorPosition(71, 82)
	poll()
	w.Mouse.SetDown(hid.MouseButtonRight)
	w.setCursorPosition(520, 230) // Queued before capture.
	drag := w.BeginCursorDrag(hid.MouseButtonRight)
	if !drag.Active() || !w.cursorLocked || !s.hidden {
		t.Fatal("expected a hidden pointer grab")
	}
	poll()
	if w.Mouse.Moved() || w.Mouse.SX != 71 || w.Mouse.SY != 82 {
		t.Fatalf("capture generated motion at %v: %v", w.Mouse.ScreenPosition(), w.Mouse.Delta())
	}
	for range 2 {
		w.EndUpdate()
		w.setCursorPosition(73, 81)
		w.setCursorPosition(76, 79)
		poll()
		if w.Mouse.DX != 5 || w.Mouse.DY != 3 {
			t.Fatalf("batched motion = %v, want (5,3)", w.Mouse.Delta())
		}
	}
	w.EndUpdate()
	poll()
	if w.Mouse.Moved() {
		t.Fatalf("return warp generated motion: %v", w.Mouse.Delta())
	}
	w.Mouse.SetUp(hid.MouseButtonRight)
	w.EndUpdate()
	poll()
	if drag.Active() || w.IsCursorLocked() || s.hidden || w.Mouse.SX != 71 || w.Mouse.SY != 82 {
		t.Fatal("lost original pointer on release")
	}
	w.Mouse.SetDown(hid.MouseButtonRight)
	drag = w.BeginCursorDrag(hid.MouseButtonRight)
	if !drag.Active() || !s.hidden {
		t.Fatal("could not start another drag")
	}
	dynlib.Call4(xlib["XSetInputFocus"], s.d, s.root, 2, 0)
	poll()
	if drag.Active() || w.IsCursorLocked() || w.cursorLocked || s.hidden {
		t.Fatal("focus loss retained cursor capture")
	}
}

func TestX11Window(t *testing.T) {
	requireX11(t)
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
