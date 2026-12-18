package win32

import (
	"image"
	"image/color"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestSmallRenderSurface(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := NewOffscreen("Studio thumbnail", 64, 64, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	var r rect
	if !getClientRect(w.hwnd, &r) || r.right-r.left != 64 || r.bottom-r.top != 64 {
		t.Fatalf("expected 64x64 client, got %+v", r)
	}
}

func TestNativeWindowDPI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := New("DPI", 320, 240, -1, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	getContext := user32.NewProc("GetWindowDpiAwarenessContext")
	if getContext.Find() != nil {
		t.Skip("no per-window DPI awareness")
	}
	ctx, _, _ := getContext.Call(w.hwnd)
	aware, _, _ := user32.NewProc("GetAwarenessFromDpiAwarenessContext").Call(ctx)
	if aware != 2 || w.DPI() <= 0 {
		t.Errorf("expected a per-monitor aware window, got awareness %d, DPI %d", aware, w.DPI())
	}
	w.PlaceScaledClient(480, 360, -1, -1)
	var r rect
	if !getClientRect(w.hwnd, &r) || r.right != 480 || r.bottom != 360 {
		t.Errorf("scaled client size: %+v", r)
	}
}

func TestInitialWindowPosition(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	screenWidth, _, _ := procGetSystemMetrics.Call(smCxScreen)
	screenHeight, _, _ := procGetSystemMetrics.Call(smCyScreen)
	for _, pos := range [][2]int{{0, -1}, {-2, 30}, {-1, -1}, {40, 0}} {
		w, err := New("Placement", 320, 240, pos[0], pos[1])
		if err != nil {
			t.Fatal(err)
		}
		defer w.Destroy()
		var bounds rect
		if !getWindowRect(w.hwnd, &bounds) {
			t.Fatal("cannot query window bounds")
		}
		x, y := pos[0], pos[1]
		if x < 0 {
			x = (int(screenWidth) - int(bounds.right-bounds.left)) / 2
		}
		if y < 0 {
			y = (int(screenHeight) - int(bounds.bottom-bounds.top)) / 2
		}
		if int(bounds.left) != x || int(bounds.top) != y {
			t.Errorf("position %v: got (%d, %d), want (%d, %d)", pos, bounds.left, bounds.top, x, y)
		}
	}
}

func TestNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	first, err := New("Kaiju", 320, 240, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Destroy()
	if first.Handle() == nil || first.Instance() == nil || FromHandle(first.hwnd) != first {
		t.Fatal("missing window or instance")
	}
	if len(first.MonitorResolutions()) == 0 || first.DotsPerMillimeter() <= 0 {
		t.Fatal("missing display information")
	}
	second, err := New("Second", 320, 240, 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Destroy()
	second.Destroy()
	if FromHandle(second.hwnd) != nil || FromHandle(first.hwnd) != first {
		t.Fatal("window cleanup affected another window")
	}

	const title = "Kaiju 窓 🐉"
	done := make(chan struct{})
	go func() {
		first.SetTitle("pending")
		first.SetTitle(title)
		close(done)
	}()
	<-done
	runtime.GC()
	first.Poll()
	var buf [64]uint16
	user32.NewProc("GetWindowTextW").Call(first.hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if got := windows.UTF16ToString(buf[:]); got != title {
		t.Fatalf("title = %q", got)
	}

	var focus, blur, rightCtrl bool
	first.dispatch = func(e Event) {
		switch e.Kind {
		case Focus:
			focus = true
		case Blur:
			blur = true
		case Key:
			rightCtrl = e.Button == vkRControl && e.Down
		}
	}
	procSendMessageW.Call(first.hwnd, wmActivate, waActive, 0)
	procSendMessageW.Call(first.hwnd, wmKeyDown, vkControl, 1<<24)
	procSendMessageW.Call(first.hwnd, wmActivate, waInactive, 0)
	if !focus || !blur || !rightCtrl {
		t.Fatalf("focus=%v blur=%v right ctrl=%v", focus, blur, rightCtrl)
	}

	first.SetSize(400, 280)
	var client rect
	if !getClientRect(first.hwnd, &client) || client.right != 400 || client.bottom != 280 {
		t.Fatalf("client area: %+v", client)
	}
	first.SetFullscreen()
	first.SetWindowed(400, 280)
	if !getClientRect(first.hwnd, &client) || client.right != 400 || client.bottom != 280 {
		t.Fatalf("restored client area: %+v", client)
	}
	img := image.NewRGBA(image.Rect(1, 2, 33, 34))
	img.Set(1, 2, color.White)
	first.SetIcon(img)
	previous := first.icon
	first.SetIcon(img)
	if previous == 0 || first.icon == 0 || previous == first.icon {
		t.Fatal("failed to replace icon")
	}
	const wmGetIcon = 0x007f
	for _, size := range []uintptr{0, 1} {
		if icon, _, _ := procSendMessageW.Call(first.hwnd, wmGetIcon, size, 0); icon != first.icon {
			t.Fatalf("icon slot %d = %x, want %x", size, icon, first.icon)
		}
	}
	var closed bool
	first.dispatch = func(e Event) {
		if e.Kind == Close {
			closed = true
		}
	}
	postMessage(first.hwnd, wmClose, 0, 0)
	first.Poll()
	if !closed || FromHandle(first.hwnd) == nil {
		t.Fatal("close must notify the host before native destruction")
	}
}

func TestWindowMessageAllocations(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := New("Message allocations", 320, 240, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	w.Poll()
	var moved, scrolled int
	w.dispatch = func(e Event) {
		switch e.Kind {
		case Move:
			moved++
		case MouseScroll:
			scrolled++
		}
	}
	current, _, _ := user32.NewProc("GetCursor").Call()
	defer procSetCursor.Call(current)
	const runs = 100
	allocs := testing.AllocsPerRun(runs, func() {
		windowProc(w.hwnd, uwmSetCursor, idcArrow, 0)
		windowProc(w.hwnd, wmSetCursor, w.hwnd, 1)
		windowProc(w.hwnd, wmMouseMove, 0, 5|7<<16)
		windowProc(w.hwnd, wmMouseWheel, 120<<16, 10|20<<16)
		windowProc(w.hwnd, wmMove, 0, 0)
	})
	// AllocsPerRun performs one warmup invocation before measurement.
	if moved < runs+1 || scrolled < runs+1 || w.activeCursor == 0 {
		t.Fatalf("missing input: %d moves, %d scrolls, cursor %x", moved, scrolled, w.activeCursor)
	}
	if allocs != 0 {
		t.Fatalf("%g allocations per window message sequence", allocs)
	}
}

func TestWin32WheelMessages(t *testing.T) {
	var native Window
	var x, y float32
	for _, step := range []struct {
		message  uintptr
		distance int16
		x, y     float32
	}{
		{wmMouseWheel, 120, 0, 1},
		{wmMouseWheel, -60, 0, 0.5},
		{wmMouseHWheel, -30, -0.25, 0.5},
		{wmMouseWheel, -60, -0.25, 0},
	} {
		wParam := uintptr(uint16(step.distance))<<16 | 0xC
		native.pushWheelMessage(step.message, wParam, point{73, 91})
		e := native.events[len(native.events)-1]
		x += e.DeltaX
		y += e.DeltaY
		if e.Kind != MouseScroll || x != step.x || y != step.y || e.X != 73 || e.Y != 91 {
			t.Fatalf("wheel distance %d: got (%g,%g) at (%d,%d)", step.distance, x, y, e.X, e.Y)
		}
	}
}

func TestNESCursorLifecycle(t *testing.T) {
	handle := CreateCursor(image.NewNRGBA(image.Rect(0, 0, 32, 32)), 14, 0)
	if handle == 0 {
		t.Fatal("user32 rejected the cursor resource")
	}
	if ok, _, err := procDestroyCursor.Call(handle); ok == 0 {
		t.Fatal(err)
	}
}

func TestUnicodeClipboardText(t *testing.T) {
	// Exercise the clipboard's native buffer without replacing user data.
	const value = "Kaiju 窓 🐉"
	h := newClipboardText(value)
	if h == 0 {
		t.Fatal("clipboard allocation failed")
	}
	defer procGlobalFree.Call(h)
	if got := clipboardText(h); got != value {
		t.Fatalf("decoded clipboard: %q", got)
	}
}

func TestLockedInput(t *testing.T) {
	var s Window
	s.lockCursor.active = true
	for range 2 {
		s.lockCursor.dx, s.lockCursor.dy = 3, -2
		s.flushMotion()
		s.flushMotion()
	}
	if len(s.events) != 2 {
		t.Fatalf("input events: %+v", s.events)
	}
	for _, e := range s.events {
		if e.Kind != MouseDelta || e.X != 3 || e.Y != -2 {
			t.Fatalf("locked move: %+v", e)
		}
	}
	if unsafe.Sizeof(rawMouseInput{}) != unsafe.Sizeof(rawInputHeader{})+24 || unsafe.Offsetof(rawMouseInput{}.last) != unsafe.Sizeof(rawInputHeader{})+12 {
		t.Fatal("invalid RAWMOUSE layout")
	}
}

func TestWin32CursorVisibilityDuringDrag(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := NewOffscreen("Cursor drag", 320, 240, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	w.LockCursor(31, 82)
	w.HideCursor()
	w.CursorHand() // A hover update must not reveal a hidden pointer.
	w.Poll()
	if !w.cursorHidden || !w.lockCursor.active || w.lockCursor.x != 31 || w.lockCursor.y != 82 {
		t.Fatal("expected hidden cursor at the drag anchor")
	}
	w.UnlockCursor()
	w.ShowCursor()
	w.Poll()
	if w.cursorHidden || w.lockCursor.active {
		t.Fatal("cursor remained hidden or locked after release")
	}
}

func TestWin32LockedRawMouseModes(t *testing.T) {
	var a rawAbsolutePointer
	p := point{30000, 20000}
	if got := a.motion(5, mouseMoveAbsolute, p); got != (point{}) {
		t.Fatalf("first absolute packet rotated by %v", got)
	}
	if got := a.motion(5, mouseMoveAbsolute, p); got != (point{}) {
		t.Fatalf("stationary absolute pointer rotated by %v", got)
	}
	if got := a.motion(5, mouseMoveAbsolute, point{p.x + 2048, p.y}); got.x < 1 || got.x >= (a.width/32)+2 || got.y != 0 {
		t.Fatalf("absolute movement converted to %v on %dpx display", got, a.width)
	}
	if got := a.motion(7, mouseMoveAbsolute|mouseVirtualDesktop, p); got != (point{}) {
		t.Fatalf("switching device rotated by %v", got)
	}
	if got := a.motion(7, 0, point{8, -11}); got != (point{8, -11}) {
		t.Fatalf("relative motion changed: %v", got)
	}
	if got := a.motion(7, mouseMoveAbsolute, p); got != (point{}) {
		t.Fatalf("changing coordinate mode rotated by %v", got)
	}
}
