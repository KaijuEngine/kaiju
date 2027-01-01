//go:build !android

package windowing

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestLinuxWindowBackends(t *testing.T) {
	for _, tc := range []struct {
		backend, session, display, wayland, socket string
		native, x11                                bool
	}{
		{"", "x11", ":8", "", "", false, true},
		{"", "", "", "wayland-2", "", true, false},
		{"", "", "", "", "5", true, false},
		{"", "wayland", "", "", "", true, false},
		{"", "wayland", ":0", "wayland-1", "", true, true},
		{"auto", "wayland", ":0", "", "", true, true},
		{"unknown", "wayland", ":0", "wayland-0", "", false, false},
		{"x11", "wayland", ":0", "wayland-1", "", false, true},
		{"wayland", "x11", ":0", "", "", true, false},
	} {
		t.Setenv("KAIJU_WINDOW_BACKEND", tc.backend)
		t.Setenv("XDG_SESSION_TYPE", tc.session)
		t.Setenv("DISPLAY", tc.display)
		t.Setenv("WAYLAND_DISPLAY", tc.wayland)
		t.Setenv("WAYLAND_SOCKET", tc.socket)
		if wl, x := linuxWindowBackends(); wl != tc.native || x != tc.x11 {
			t.Fatalf("%+v chose Wayland %t and X11 %t", tc, wl, x)
		}
	}
}

func TestLinuxInvalidBackend(t *testing.T) {
	t.Setenv("KAIJU_WINDOW_BACKEND", "typo")
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(activeWindows)
	if w, err := New("Kaiju", 400, 300, -1, -1, db, nil); err == nil {
		w.Destroy()
		t.Fatal("invalid backend opened a window")
	}
	if !slices.Equal(activeWindows, before) {
		t.Fatal("failed window is still active")
	}
}

func TestWaylandWindow(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WAYLAND") != "1" {
		t.Skip("requires Wayland")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("DISPLAY", "")
	t.Setenv("KAIJU_WINDOW_BACKEND", "")
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := New("Kaiju", 400, 300, -1, -1, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if w.PlatformWindow() == nil || w.PlatformInstance() == nil || !slices.Equal(w.GetInstanceExtensions(), []string{"VK_KHR_surface\x00", "VK_KHR_wayland_surface\x00"}) {
		t.Fatal("missing native Wayland surface")
	}
	w.Poll()
	if w.IsCrashed() || w.monitorCount() < 1 {
		t.Fatal("invalid Wayland window")
	}
	t.Log("scale", w.DisplayScale(), "size", w.Width(), w.Height(), "outputs", w.MonitorResolutions())
	for range 5 {
		w.SetSize(744, 490)
		w.Poll()
		if w.Width() != 744 || w.Height() != 490 {
			t.Fatal(w.Width(), w.Height())
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.SetTitle("Kaiju worker")
		w.CopyToClipboard("Coast • 港")
	}()
	<-done
	w.Poll()
	if got := w.ClipboardContents(); got != "Coast • 港" {
		t.Fatal(got)
	}
	other, err := NewWithOptions("Hidden", 320, 128, -1, -1, db, nil, Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Destroy()
	other.Poll()
	if other.Width() != 320 || other.Height() != 128 {
		t.Fatal("hidden drawable changed size")
	}
	// A hidden surface has no global coordinates. A release must not
	// wait for another window on this same thread to pump events.
	SetDragData(testWaylandDrag{})
	defer SetDragData(nil)
	released := make(chan struct{})
	go func() {
		w.processMouseButtonEvent(&MouseButtonWindowEvent{nativeMouseButtonLeft, windowEventButtonTypeUp, 5, 5})
		close(released)
	}()
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("drag waited for another window")
	}
	if other.syncRequest {
		t.Fatal("drag hit hidden window")
	}
	other.Destroy()
	w.Poll()
	if w.IsClosed() || w.IsCrashed() {
		t.Fatal("second window interfered with first")
	}
}

type testWaylandDrag struct{}

func (testWaylandDrag) DragUpdate() {}

func TestWaylandText(t *testing.T) {
	if err := loadWayland(); err != nil {
		if os.Getenv("KAIJU_TEST_WAYLAND") == "1" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	// wl_keyboard sends the keymap as an fd, then evdev codes (XKB minus 8).
	const keys = `xkb_keymap {
		xkb_keycodes {
			minimum = 8; maximum = 255;
			<A> = 38; <E> = 26; <D> = 49; <C> = 37; <U> = 30;
		};
		xkb_types { type "TWO_LEVEL" { modifiers = Shift; map[Shift] = Level2; }; };
		xkb_compatibility {};
		xkb_symbols {
			key <A> { [ a, A ] };
			key <E> { [ eacute ] };
			key <D> { [ dead_tilde ] };
			key <C> { [ Control_L ] };
			key <U> { [ EuroSign ] };
		};
	};` + "\x00"
	fd, err := unix.MemfdCreate("test-keymap", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := unix.Write(fd, []byte(keys)); err != nil || n != len(keys) {
		unix.Close(fd)
		t.Fatalf("wrote %d of %d keymap bytes: %v", n, len(keys), err)
	}
	w := NewHeadless(400, 300)
	wl := &waylandWindow{keyboard: 1, keyDown: make(map[uintptr]hid.KeyboardKey)}
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	defer wl.freeInput()
	wl.setKeymap(1, uintptr(fd), uintptr(len(keys)))
	if wl.state == 0 {
		t.Fatal("no XKB state")
	}
	var text string
	var native bool
	w.Keyboard.AddTextKeyCallback(func(key int, state hid.KeyState) {
		if key == hid.KeyboardKeyA && state == hid.KeyStateDown {
			native = w.Keyboard.NativeText()
		}
	}, func(s string) { text += s })
	key := func(code, down uintptr) {
		wl.input(w, wlEvent{target: 1, name: "key", args: [8]uintptr{2: code, 3: down}})
	}
	wl.input(w, wlEvent{target: 1, name: "enter", states: []uint32{30}})
	if !w.Keyboard.KeyHeld(hid.KeyboardKeyA) || text != "" {
		t.Fatalf("focus entry should restore the key without typing, got %q", text)
	}
	key(30, 0)
	wl.input(w, wlEvent{target: 1, name: "modifiers", args: [8]uintptr{1: 1}})
	key(30, 1)
	if !native || !w.Keyboard.KeyDown(hid.KeyboardKeyA) || text != "A" {
		t.Fatalf("shifted A: native=%v, text=%q", native, text)
	}
	wl.input(w, wlEvent{target: 1, name: "modifiers"})
	key(30, 0)
	for _, code := range []uintptr{18, 41, 30, 22} {
		key(code, 1)
		key(code, 0)
	}
	key(29, 1) // Ctrl+A is a shortcut.
	key(30, 1)
	key(30, 0)
	key(29, 0)
	// Virtual keyboards may send the Control mask without Control_L.
	wl.input(w, wlEvent{target: 1, name: "modifiers", args: [8]uintptr{1: 4}})
	key(30, 1)
	key(30, 0)
	wl.input(w, wlEvent{target: 1, name: "modifiers"})
	w.EnableScriptedInput()
	key(18, 1)
	if text != "Aéã€" {
		t.Fatalf("committed text %q", text)
	}
}

func TestWaylandInput(t *testing.T) {
	w := NewHeadless(1440, 900)
	wl := waylandWindow{sx: 1.25, sy: 1.25, pointer: 1, relative: 2, pinch: 3, touch: 4, contacts: make(map[int32][2]float32)}
	wl.input(w, wlEvent{target: 1, name: "motion", args: [8]uintptr{1: 120 * 256, 2: 200 * 256}})
	wl.input(w, wlEvent{target: 1, name: "button", args: [8]uintptr{2: 0x111, 3: 1}})
	if !w.Mouse.Pressed(hid.MouseButtonRight) || w.Mouse.SX != 150 || w.Mouse.SY != 250 {
		t.Fatal("wrong button or position")
	}
	wl.input(w, wlEvent{target: 1, name: "axis", args: [8]uintptr{2: 640}})
	if w.Mouse.Scroll() != (matrix.Vec2{0, -.25}) {
		t.Fatal(w.Mouse.Scroll())
	}
	w.cursorLocked = true
	w.Mouse.ClearMotion()
	wl.input(w, wlEvent{target: 2, name: "relative_motion", args: [8]uintptr{4: 1024, 5: 512}})
	if got := w.Mouse.Delta(); got != (matrix.Vec2{5, -2.5}) {
		t.Fatal(got)
	}
	wl.input(w, wlEvent{target: 3, name: "begin"})
	for _, scale := range []uintptr{288, 320} {
		wl.input(w, wlEvent{target: 3, name: "update", args: [8]uintptr{3: scale}})
	}
	if w.Touchpad.Pinch() != 1.25 {
		t.Fatal(w.Touchpad.Pinch())
	}
	wl.input(w, wlEvent{target: 4, name: "down", args: [8]uintptr{3: 7, 4: 256 * 160, 5: 256 * 360}})
	w.Poll()
	if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0).SX != 200 || w.Touch.Pointer(0).SY != 450 {
		t.Fatal("touch coordinates")
	}
	w.EndUpdate()
	wl.input(w, wlEvent{target: 4, name: "up", args: [8]uintptr{2: 7}})
	w.Poll()
	if !w.Touch.Released() || w.Touch.Pointer(0).SX != 200 || w.Touch.Pointer(0).SY != 450 {
		t.Fatal("Wayland touch release lost its last coordinates")
	}
}

func TestWaylandSurfaceAndScale(t *testing.T) {
	wl := &waylandWindow{preferred: 1.5, ready: true}
	s := &linuxWindow{wl: wl}
	w := Window{handle: unsafe.Pointer(s), width: 960, height: 600}
	w.game.Config.Restricted = true
	wl.initialSize(&w)
	if wl.logicalW != 640 || wl.logicalH != 400 {
		t.Fatal("logical size")
	}
	for range 6 {
		w.SetSize(744, 490)
		if w.width != 744 || w.height != 490 || wl.logicalW != 496 || wl.logicalH != 327 {
			t.Fatalf("unstable resize %dx%d in %dx%d", w.width, w.height, wl.logicalW, wl.logicalH)
		}
	}
	w.SetSize(960, 600)
	wl.preferred = 2
	wl.refreshScale(&w)
	if w.width != 960 || w.height != 600 || wl.logicalW != 480 || wl.logicalH != 300 {
		t.Fatal("restricted size changed")
	}
	s.wl = nil
	s.x = &xWindow{}
	t.Setenv("KAIJU_WINDOW_BACKEND", "wayland")
	if !slices.Equal(w.GetInstanceExtensions(), []string{"VK_KHR_surface\x00", "VK_KHR_xlib_surface\x00"}) {
		t.Fatal("wrong fallback")
	}
}

func TestWaylandOutputScale(t *testing.T) {
	a := &wlOutput{width: 2560, height: 1440, rotated: true, scale: 2}
	b := &wlOutput{width: 2880, height: 1920, scale: 2}
	wl := &waylandWindow{outputs: map[uintptr]*wlOutput{1: a, 2: b}}
	a.estimateScale(960, 1706)
	b.estimateScale(1920, 1280)
	if wl.outputScale() != 1.5 {
		t.Fatal("rounded, rotated outputs should agree at 150%")
	}
	b.estimateScale(2304, 1536)
	if wl.outputScale() != 1 {
		t.Fatal("guessed a monitor before enter")
	}
	b.entered = true
	if wl.outputScale() != 1.25 {
		t.Fatal("ignored the entered output")
	}
	wl.preferred = 1.75
	if wl.outputScale() != 1.75 {
		t.Fatal("output estimate overrode the surface scale")
	}
}

func TestWaylandOutputScaleFallback(t *testing.T) {
	o := &wlOutput{scale: 2, width: 2880, height: 1920}
	for _, size := range [][2]int32{{0, 0}, {1920, 1000}, {2880, 1920}} {
		o.estimateScale(size[0], size[1])
		if o.scale != 2 {
			t.Fatalf("inconsistent logical size %v changed the output scale to %g", size, o.scale)
		}
	}
}

func TestWaylandFirstBufferScale(t *testing.T) {
	o := &wlOutput{xdg: 2, scale: 2, width: 2880, height: 1920}
	wl := &waylandWindow{outputs: map[uintptr]*wlOutput{1: o}}
	w := NewHeadless(900, 600)
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	wl.event(w, wlEvent{target: 2, name: "logical_size", args: [8]uintptr{1920, 1280}})
	wl.initialSize(w)
	wl.ready = true
	if wl.logicalW != 600 || wl.logicalH != 400 {
		t.Fatalf("first buffer committed as %dx%d at %g", wl.logicalW, wl.logicalH, wl.scale)
	}

	// Hyprland marks even a floating window maximized when mapping it.
	wl.event(w, wlEvent{name: "preferred_scale", args: [8]uintptr{180}})
	wl.pendingMax, wl.pendingW, wl.pendingH = true, 600, 400
	wl.applyConfigure(w)
	if !wl.maximized || w.width != 900 || w.height != 600 {
		t.Fatalf("activation changed the drawable to %dx%d", w.width, w.height)
	}
	wl.pendingW, wl.pendingH = 800, 480
	wl.applyConfigure(w)
	if w.width != 1200 || w.height != 720 {
		t.Fatal("ignored the compositor's maximized size")
	}
}

func TestWaylandFractionalStartup(t *testing.T) {
	wl := &waylandWindow{outputs: map[uintptr]*wlOutput{1: {scale: 2}}, ready: true}
	w := NewHeadless(900, 600)
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	wl.initialSize(w)

	// Without xdg-output, the first buffer used the 200% output scale.
	// The compositor sends 150% just before activating that buffer.
	wl.event(w, wlEvent{name: "preferred_scale", args: [8]uintptr{180}})
	wl.pendingW, wl.pendingH = 450, 300
	wl.applyConfigure(w)
	if w.width != 900 || w.height != 600 || wl.logicalW != 600 || wl.logicalH != 400 {
		t.Fatalf("activation changed the drawable to %dx%d in %dx%d", w.width, w.height, wl.logicalW, wl.logicalH)
	}
	// A later resize to the same logical size must still take effect.
	wl.pendingW, wl.pendingH = 450, 300
	wl.applyConfigure(w)
	if w.width != 675 || w.height != 450 {
		t.Fatalf("later resize left the drawable at %dx%d", w.width, w.height)
	}
}

func TestWaylandResizeBeforeFirstScale(t *testing.T) {
	// Mixed scales leave the destination unknown until the first buffer.
	for _, tc := range []struct {
		width, height         int
		maximized, fullscreen bool
	}{
		{1280, 720, false, false},
		{1200, 750, false, false},
		{1200, 750, true, false},
		{1200, 750, false, true},
	} {
		wl := &waylandWindow{outputs: map[uintptr]*wlOutput{1: {scale: 1}, 2: {scale: 1.5}}}
		w := NewHeadless(1280, 720)
		w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
		wl.initialSize(w)
		wl.ready = true
		w.SetSize(1200, 750)
		wl.event(w, wlEvent{name: "preferred_scale", args: [8]uintptr{180}})
		// Activation can echo either the original or the resized surface.
		wl.pendingW, wl.pendingH = tc.width, tc.height
		wl.pendingMax, wl.pendingFull = tc.maximized, tc.fullscreen
		wl.applyConfigure(w)
		if tc.maximized || tc.fullscreen {
			if w.width != 1800 || w.height != 1125 {
				t.Errorf("ignored managed size %+v", tc)
			}
			continue
		}
		if w.width != 1200 || w.height != 750 || wl.logicalW != 800 || wl.logicalH != 500 {
			t.Errorf("activation at %+v changed the drawable to %dx%d in %dx%d", tc, w.width, w.height, wl.logicalW, wl.logicalH)
		}
		wl.pendingW, wl.pendingH = 1200, 750
		wl.applyConfigure(w)
		if w.width != 1800 || w.height != 1125 {
			t.Error("ignored later compositor resize")
		}
	}
}

func TestWaylandResizeAcknowledgement(t *testing.T) {
	wl := &waylandWindow{preferred: 2, ready: true}
	w := NewHeadless(1280, 720)
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	wl.initialSize(w)
	w.SetSize(800, 600)
	// Activation of the first buffer can arrive after a programmatic resize.
	wl.pendingW, wl.pendingH = 640, 360
	wl.applyConfigure(w)
	if w.width != 800 || w.height != 600 || !w.resizedFromNativeAPI {
		t.Fatal("stale configure overwrote resize")
	}
	w.resizedFromNativeAPI = false
	wl.pendingW, wl.pendingH = 400, 300
	wl.applyConfigure(w)
	if w.resizedFromNativeAPI {
		t.Fatal("duplicate resize")
	}
	wl.preferred = 1.5
	wl.refreshScale(w)
	if w.width != 800 || w.height != 600 {
		t.Fatal("scale changed requested game size")
	}
}

func TestWaylandScriptedInputAndClose(t *testing.T) {
	w := NewHeadless(800, 600)
	w.EnableScriptedInput()
	wl := waylandWindow{pointer: 1, top: 2, sx: 1, sy: 1}
	wl.event(w, wlEvent{target: 1, name: "button", args: [8]uintptr{2: 0x110, 3: 1}})
	wl.event(w, wlEvent{target: 1, name: "axis", args: [8]uintptr{2: 2560}})
	if w.Mouse.Pressed(hid.MouseButtonLeft) || w.Mouse.ScrollY != 0 {
		t.Fatal("native input reached scripted window")
	}
	requests := 0
	w.OnCloseRequest = func() { requests++ }
	wl.event(w, wlEvent{target: 2, name: "close"})
	if requests != 1 || w.IsClosed() {
		t.Fatal("close veto ignored")
	}
	w.OnCloseRequest = nil
	wl.event(w, wlEvent{target: 2, name: "close"})
	if !w.IsClosed() {
		t.Fatal("close ignored")
	}
}

func TestX11WaylandFallback(t *testing.T) {
	requireX11(t)
	t.Setenv("WAYLAND_DISPLAY", t.TempDir()+"/missing")
	t.Setenv("WAYLAND_SOCKET", "")
	if err := os.Unsetenv("WAYLAND_SOCKET"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KAIJU_WINDOW_BACKEND", "auto")
	db, err := assets.NewFileDatabase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := New("Fallback", 400, 300, -1, -1, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if w.x11() == nil || !slices.Contains(w.GetInstanceExtensions(), "VK_KHR_xlib_surface\x00") {
		t.Fatal("fallback did not choose Xlib")
	}
	t.Setenv("KAIJU_WINDOW_BACKEND", "wayland")
	if other, err := New("Forced", 400, 300, -1, -1, db, nil); err == nil {
		other.Destroy()
		t.Fatal("forced backend fell back")
	}
}
