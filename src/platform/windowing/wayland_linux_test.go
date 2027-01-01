//go:build !android

package windowing

import (
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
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

func TestWaylandSurfaceAndScale(t *testing.T) {
	wl := &waylandWindow{}
	s := &linuxWindow{wl: wl}
	w := Window{handle: unsafe.Pointer(s), automaticScaling: true}
	t.Setenv("KAIJU_WINDOW_BACKEND", "x11")
	if got := w.GetInstanceExtensions(); !slices.Equal(got, []string{"VK_KHR_surface\x00", "VK_KHR_wayland_surface\x00"}) {
		t.Fatal(got)
	}
	changes := 0
	w.OnDisplayScaleChanged.Add(func() { changes++ })
	wl.configure(&w, 1152, 720, 1440, 900, true)
	wl.configure(&w, 1153, 721, 1441, 901, false)
	if changes != 0 || w.DisplayScale() != 1.25 || w.width != 1441 || w.height != 901 {
		t.Fatal("fractional rounding rebuilt UI or lost the actual pixels")
	}
	wl.configure(&w, 960, 600, 1440, 900, false)
	if changes != 1 || w.DisplayScale() != 1.5 {
		t.Fatal("missing display scale change")
	}
	if x, y := wl.points(960, 600); x != 640 || y != 400 {
		t.Fatal(x, y)
	}
	// Wayland does not promise global output coordinates or physical sizes.
	wl.monitors = []xMonitor{{width: 1280, height: 800}, {width: 2560, height: 1440}}
	if width, height, err := w.ScreenSizeMM(); err != nil || width <= 0 || height <= 0 {
		t.Fatal("missing screen size fallback", width, height, err)
	}
	s.wl = nil
	s.x = &xWindow{}
	t.Setenv("KAIJU_WINDOW_BACKEND", "wayland")
	if got := w.GetInstanceExtensions(); !slices.Equal(got, []string{"VK_KHR_surface\x00", "VK_KHR_xlib_surface\x00"}) {
		t.Fatal(got)
	}
}

func TestWaylandResizeAcknowledgement(t *testing.T) {
	wl := &waylandWindow{}
	w := NewHeadless(800, 600)
	wl.configure(w, 800, 600, 800, 600, true)
	// SetSize updates the client immediately, before the native configure.
	w.updateClientSize(720, 480)
	wl.configure(w, 720, 480, 720, 480, false)
	if !w.resizedFromNativeAPI || w.right != 720 || w.bottom != 480 {
		t.Fatal("matching configure did not notify the renderer")
	}
	w.resizedFromNativeAPI = false
	wl.configure(w, 720, 480, 720, 480, false)
	if w.resizedFromNativeAPI {
		t.Fatal("duplicate configure triggered a second resize")
	}
}

func TestWaylandInput(t *testing.T) {
	if unsafe.Sizeof(sdlEvent{}) != 128 || unsafe.Offsetof(sdlEvent{}.window) != 16 || unsafe.Offsetof(sdlEvent{}.data) != 20 {
		t.Fatal("incompatible SDL_Event layout")
	}
	w := NewHeadless(1440, 900)
	wl := waylandWindow{sx: 1.25, sy: 1.25}
	f := math.Float32bits
	wl.event(w, &sdlEvent{kind: sdlButtonDown, data: [27]uint32{1: 3, 2: f(120), 3: f(200)}})
	if !w.Mouse.Pressed(hid.MouseButtonRight) || w.Mouse.SX != 150 || w.Mouse.SY != 250 {
		t.Fatal("wrong button or position")
	}
	wl.event(w, &sdlEvent{kind: sdlButtonUp, data: [27]uint32{1: 3}})
	wl.event(w, &sdlEvent{kind: sdlWheel, data: [27]uint32{1: f(.5), 2: f(-.25), 3: 1}})
	if !w.Mouse.Released(hid.MouseButtonRight) || w.Mouse.Scroll() != (matrix.Vec2{-.5, .25}) {
		t.Fatal("lost button release or fractional wheel motion")
	}
	w.cursorLocked = true
	w.Mouse.ClearMotion()
	wl.event(w, &sdlEvent{kind: sdlMotion, data: [27]uint32{4: f(4), 5: f(-2)}})
	if got := w.Mouse.Delta(); got != (matrix.Vec2{5, 2.5}) {
		t.Fatal(got)
	}
	for _, key := range []struct {
		scan, symbol uint32
		want         hid.KeyboardKey
	}{
		{40, 13, hid.KeyboardKeyEnter}, {41, 27, hid.KeyboardKeyEscape}, {225, 0, hid.KeyboardKeyLeftShift},
		{5, 'b', hid.KeyboardKeyB}, {4, 'q', hid.KeyboardKeyQ}, {52, '"', hid.KeyboardKeyQuote},
		{82, 0, hid.KeyboardKeyUp}, {88, 0, hid.KeyboardKeyReturn}, {69, 0, hid.KeyboardKeyF12},
	} {
		for _, kind := range []uint32{sdlKeyDown, sdlKeyUp} {
			wl.event(w, &sdlEvent{kind: kind, data: [27]uint32{1: key.scan, 2: key.symbol}})
		}
		presses := w.Keyboard.KeyPresses()
		if len(presses) != 1 || presses[0].Key != key.want || !w.Keyboard.KeyUp(key.want) {
			t.Fatal("lost tap", key, presses)
		}
		w.Keyboard.EndUpdate()
	}
}

func TestWaylandTouchAndPinch(t *testing.T) {
	w := NewHeadless(800, 600)
	wl := &waylandWindow{}
	// These events store the window ID after the contact or scale fields.
	first := sdlEvent{kind: 0x700, data: [27]uint32{1: 7, 3: math.Float32bits(.25), 4: math.Float32bits(.75), 8: 123}}
	if first.windowID() != 123 {
		t.Fatal("touch delivered to the wrong window")
	}
	wl.event(w, &first)
	w.Poll()
	if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0).SX != 200 || w.Touch.Pointer(0).SY != 450 {
		t.Fatal("contact not mapped to client pixels")
	}
	pinch := sdlEvent{kind: 0x711, window: math.Float32bits(1.25), data: [27]uint32{123}}
	if pinch.windowID() != 123 {
		t.Fatal("pinch delivered to the wrong window")
	}
	wl.event(w, &pinch)
	if w.Touchpad.Pinch() != 1.25 || w.Mouse.ScrollY != 0 {
		t.Fatal("incorrect pinch or duplicate wheel input")
	}
}

func TestWaylandScriptedInputAndClose(t *testing.T) {
	w := NewHeadless(640, 480)
	w.EnableScriptedInput()
	wl := waylandWindow{sx: 1, sy: 1}
	wl.event(w, &sdlEvent{kind: sdlKeyDown, data: [27]uint32{1: 4}})
	wl.event(w, &sdlEvent{kind: sdlButtonDown, data: [27]uint32{1: 1}})
	wl.event(w, &sdlEvent{kind: sdlWheel, data: [27]uint32{2: math.Float32bits(1)}})
	if len(w.Keyboard.KeyPresses()) != 0 || w.Mouse.Pressed(hid.MouseButtonLeft) || w.Mouse.ScrollY != 0 {
		t.Fatal("native input reached a scripted window")
	}
	requests := 0
	w.OnCloseRequest = func() { requests++ }
	wl.event(w, &sdlEvent{kind: sdlCloseRequested})
	if requests != 1 || w.IsClosed() {
		t.Fatal("close veto ignored")
	}
	w.OnCloseRequest = nil
	wl.event(w, &sdlEvent{kind: sdlCloseRequested})
	if !w.IsClosed() {
		t.Fatal("close ignored")
	}
}

func TestWaylandWindow(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WAYLAND") != "1" {
		t.Skip("requires an isolated Wayland compositor and SDL3")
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
	if w.PlatformWindow() == nil || w.PlatformInstance() == nil ||
		!slices.Equal(w.GetInstanceExtensions(), []string{"VK_KHR_surface\x00", "VK_KHR_wayland_surface\x00"}) {
		t.Fatal("missing native Wayland surface, display or instance extensions")
	}
	w.Poll()
	if w.Width() < 1 || w.Height() < 1 || w.monitorCount() < 1 {
		t.Fatalf("invalid Wayland window size %dx%d", w.Width(), w.Height())
	}
	w.CopyToClipboard("Coast • 港")
	if got := w.ClipboardContents(); got != "Coast • 港" {
		t.Fatalf("clipboard %q", got)
	}
	w.cursorHand()
	w.hideCursor()
	w.Poll()
	w.showCursor()
	w.Poll()
	if wl := w.wayland(); wl.hidden || wl.cursor != "hand2" {
		t.Fatal("cursor not restored")
	}

	// Polling the first window must deliver queued events to their owner.
	t.Setenv("KAIJU_WINDOW_BACKEND", "wayland")
	other, err := NewWithOptions("Hidden", 320, 240, -1, -1, db, nil, Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Destroy()
	lib, err := dynlib.Open("libSDL3.so.0")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	push, err := lib.Lookup("SDL_PushEvent")
	if err != nil {
		t.Fatal(err)
	}
	e := sdlEvent{kind: sdlCloseRequested, window: other.wayland().number}
	if uint8(dynlib.Call1(push, uintptr(unsafe.Pointer(&e)))) == 0 {
		t.Fatal(videoError("SDL_PushEvent"))
	}
	w.Poll()
	if !other.IsClosed() || w.IsClosed() {
		t.Fatal("close event delivered to the wrong window")
	}
	other.Destroy()
	w.Poll()
	if w.IsClosed() {
		t.Fatal("closing a second window ended the session")
	}
}
