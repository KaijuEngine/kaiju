//go:build !android

package windowing

import (
	"errors"
	"image"
	"image/color"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unsafe"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// Xlib uses long-sized slots for XIDs, atoms and 32-bit properties on LP64.
var xlib = map[string]uintptr{}
var loadX11 = sync.OnceValue(func() error {
	for name, symbols := range map[string]string{
		"libX11.so.6": `XInitThreads XGrabServer XUngrabServer XOpenDisplay XCloseDisplay XDefaultScreen XDefaultRootWindow XDisplayWidth
            XDisplayHeight XDisplayWidthMM XDisplayHeightMM XCreateSimpleWindow XDestroyWindow
            XMapRaised XRaiseWindow XSelectInput XInternAtom XSetWMProtocols XStoreName XPending
            XQueryExtension XGetEventData XFreeEventData XNextEvent XNextRequest XCheckTypedEvent XkbGetIndicatorState XkbKeycodeToKeysym XkbLookupKeySym XTranslateCoordinates
            XMoveWindow XMoveResizeWindow XResizeWindow XWarpPointer XGrabPointer XUngrabPointer XFlush XSendEvent XDefineCursor XFreeCursor
            XCreateBitmapFromData XCreatePixmapCursor XFreePixmap XChangeProperty XGetWindowProperty
            XFree XGetSelectionOwner XSetSelectionOwner XConvertSelection XSetInputFocus XDeleteProperty`,
		"libXcursor.so.1": "XcursorLibraryLoadCursor",
		"libXrandr.so.2":  "XRRGetMonitors XRRFreeMonitors",
	} {
		lib, err := dynlib.Open(name)
		if err != nil {
			return err
		}
		for _, sym := range strings.Fields(symbols) {
			fn, err := lib.Lookup(sym)
			if err != nil {
				return err
			}
			xlib[sym] = fn
		}
	}
	if dynlib.Call0(xlib["XInitThreads"]) == 0 {
		return errors.New(`XInitThreads failed`)
	}
	return nil
})

type xWindow struct {
	xi                                         xiState
	width, height                              int32
	d, id, root, screen, wmDelete, wmProtocols uintptr
	// UI workers can change the same window's cursor concurrently.
	cursorMu     sync.Mutex
	cursors      map[string]uintptr
	cursor       string
	hidden       bool
	confined     bool
	lockSerial   uintptr
	warpSerial   uintptr
	lastX, lastY int
	monitors     []xMonitor
	clipboard    xClipboard
	scaling      xScaling
	drop         xDrop
}

func (s *xWindow) atom(name string) uintptr {
	buf := append([]byte(name), 0)
	return dynlib.Call3(xlib["XInternAtom"], s.d, uintptr(unsafe.Pointer(&buf[0])), 0)
}
func (w *Window) checkToggleKeyState() map[hid.KeyboardKey]bool {
	if wl := w.wayland(); wl != nil {
		return wl.toggleKeys()
	}
	// A temporary connection can leave Xvfb with no clients and trigger
	// a server reset just as we try to open the window's display.
	var mask uint32
	dynlib.Call3(xlib["XkbGetIndicatorState"], w.x11().d, 0x100, uintptr(unsafe.Pointer(&mask)))
	return map[hid.KeyboardKey]bool{hid.KeyboardKeyCapsLock: mask&1 != 0, hid.KeyboardKeyNumLock: mask&2 != 0, hid.KeyboardKeyScrollLock: mask&4 != 0}
}
func (w *Window) createX11(name string, x, y int) error {
	if err := loadX11(); err != nil {
		return err
	}
	s := &xWindow{d: dynlib.Call1(xlib["XOpenDisplay"], 0), cursors: make(map[string]uintptr)}
	if s.d == 0 {
		return errors.New("cannot open DISPLAY")
	}
	s.screen = dynlib.Call1(xlib["XDefaultScreen"], s.d)
	s.root = dynlib.Call1(xlib["XDefaultRootWindow"], s.d)
	explicitPosition := x >= 0 || y >= 0
	s.initScaling(w, &x, &y)
	w.game.limits = func() (display.Size, display.Size) {
		m := w.monitor()
		area := s.availableArea(int(m.x), int(m.y))
		if frame := s.words(s.id, "_NET_FRAME_EXTENTS", 6); len(frame) == 4 {
			area.Max.X -= int(frame[0] + frame[1])
			area.Max.Y -= int(frame[2] + frame[3])
		}
		return display.Size{Width: int(m.width), Height: int(m.height)}, display.Size{Width: area.Dx(), Height: area.Dy()}
	}
	if w.game.configured {
		area := s.availableArea(x, y)
		w.fitStartup(display.Size{Width: area.Dx(), Height: area.Dy()})
		if x < area.Min.X || x+w.width > area.Max.X || x < 0 {
			x = area.Min.X + (area.Dx()-w.width)/2
		}
		if y < area.Min.Y || y+w.height > area.Max.Y || y < 0 {
			y = area.Min.Y + (area.Dy()-w.height)/2
		}
	}
	if x < 0 {
		x = (s.metric("Width") - w.width) / 2
	}
	if y < 0 {
		y = (s.metric("Height") - w.height) / 2
	}
	s.id = dynlib.Call9(xlib["XCreateSimpleWindow"], s.d, s.root, uintptr(x), uintptr(y),
		dynlib.Uint32(uint32(w.width)), dynlib.Uint32(uint32(w.height)), 0, 0, 0)
	if s.id == 0 {
		dynlib.Call1(xlib["XCloseDisplay"], s.d)
		return errors.New("XCreateSimpleWindow failed")
	}
	s.width, s.height = int32(w.width), int32(w.height)
	w.x, w.y = x, y
	w.left, w.top, w.right, w.bottom = x, y, x+w.width, y+w.height
	w.handle = unsafe.Pointer(&linuxWindow{x: s})
	s.wmDelete = s.atom("WM_DELETE_WINDOW")
	s.wmProtocols = s.atom("WM_PROTOCOLS")
	dynlib.Call4(xlib["XSetWMProtocols"], s.d, s.id, uintptr(unsafe.Pointer(&s.wmDelete)), 1)
	// Key and button transitions, motion, exposure, structure, focus, property changes.
	// XGrabPointer can warp a pointer from another application. Track
	// crossings so conditional grabs need no XQueryPointer round trip.
	w.waitForMouseEntry = true
	const enterWindowMask, leaveWindowMask = 1 << 4, 1 << 5
	dynlib.Call3(xlib["XSelectInput"], s.d, s.id, 15|enterWindowMask|leaveWindowMask|1<<6|1<<15|1<<17|1<<21|1<<22)
	s.initGestures(w)
	s.initClipboard()
	s.setWindowHints(name, x, y, explicitPosition, w.game.Config)
	if w.game.Config.Restricted || w.game.Config.Locked {
		w.game.constrain = func(width, height int) {
			oldW, oldH := s.width, s.height
			s.width, s.height = int32(width), int32(height)
			cfg := w.game.Config
			if w.game.preview {
				cfg = display.Config{}
			}
			s.setWindowHints(name, x, y, explicitPosition, cfg)
			s.width, s.height = oldW, oldH
			s.flush()
		}
	}
	w.setTitle(name)
	return nil
}

// Set the ICCCM properties before XMapRaised so the window manager can
// apply application rules and placement when it first sees the window.
func (s *xWindow) setWindowHints(title string, x, y int, explicitPosition bool, config display.Config) {
	const (
		xaString        = 31
		xaWMNormalHints = 40
		xaWMSizeHints   = 41
		xaWMClass       = 67
		usPosition      = 1 << 0
		usSize          = 1 << 1
		pPosition       = 1 << 2
		pSize           = 1 << 3
		pMinSize        = 1 << 4
	)
	// WM_CLASS contains two consecutive NUL-terminated strings.
	title, _, _ = strings.Cut(title, "\x00")
	instance := strings.ReplaceAll(strings.ToLower(title), " ", "-")
	class := strings.ReplaceAll(title, " ", "")
	s.putText(s.id, xaWMClass, xaString, instance+"\x00"+class+"\x00")

	// XChangeProperty expects one native long per 32-bit WM_SIZE_HINTS field.
	hints := [18]uintptr{
		pSize | pMinSize, 0, 0, uintptr(s.width), uintptr(s.height),
		uintptr(min(320, s.width)), uintptr(min(200, s.height)),
	}
	if config.Restricted {
		hints[0] |= 1 << 5
		hints[5], hints[6], hints[7], hints[8] = hints[3], hints[4], hints[3], hints[4]
	} else if config.Locked {
		hints[0] |= 1 << 7
		hints[11], hints[12] = uintptr(config.Aspect.Width), uintptr(config.Aspect.Height)
		hints[13], hints[14] = hints[11], hints[12]
	}
	if explicitPosition {
		hints[0] |= usPosition | pPosition | usSize
		hints[1], hints[2] = uintptr(x), uintptr(y)
	}
	dynlib.Call8(xlib["XChangeProperty"], s.d, s.id, xaWMNormalHints, xaWMSizeHints,
		32, 0, uintptr(unsafe.Pointer(&hints[0])), uintptr(len(hints)))
}

func (s *xWindow) metric(name string) int {
	return int(dynlib.Call2(xlib["XDisplay"+name], s.d, s.screen))
}
func (s *xWindow) flush() { dynlib.Call1(xlib["XFlush"], s.d) }
func (s *xWindow) show() {
	dynlib.Call2(xlib["XMapRaised"], s.d, s.id)
	s.flush()
}

func (s *xWindow) destroy() {
	s.cursorMu.Lock()
	defer s.cursorMu.Unlock()
	for _, c := range s.cursors {
		if c != 0 {
			dynlib.Call2(xlib["XFreeCursor"], s.d, c)
		}
	}
	if s.id != 0 {
		dynlib.Call2(xlib["XDestroyWindow"], s.d, s.id)
		s.id = 0
	}
	dynlib.Call1(xlib["XCloseDisplay"], s.d)
	if s.xi.library != 0 {
		s.xi.library.Close()
	}
}

func (w *Window) focus() {
	if wl := w.wayland(); wl != nil {
		wl.requestActivation()
		return
	}
	s := w.x11()
	dynlib.Call2(xlib["XRaiseWindow"], s.d, s.id)
	dynlib.Call4(xlib["XSetInputFocus"], s.d, s.id, 2, 0)
	s.flush()
}
func (w *Window) position() (int, int) {
	// Wayland leaves global positioning to the compositor.
	if w.wayland() != nil {
		return 0, 0
	}
	s := w.x11()
	var x, y int32
	var child uintptr
	dynlib.Call8(xlib["XTranslateCoordinates"], s.d, s.id, s.root, 0, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&child)))
	return int(x), int(y)
}
func (w *Window) setPosition(x, y int) {
	if w.wayland() != nil {
		return
	}
	s := w.x11()
	dynlib.Call4(xlib["XMoveWindow"], s.d, s.id, uintptr(x), uintptr(y))
	s.flush()
}
func (w *Window) setSize(x, y int) {
	if wl := w.wayland(); wl != nil {
		wl.previousW, wl.previousH = wl.logicalW, wl.logicalH
		if wl.fullscreenApplied {
			wl.savedW, wl.savedH = x, y
		}
		wl.resize(w, x, y, false)
		return
	}
	s := w.x11()
	dynlib.Call4(xlib["XResizeWindow"], s.d, s.id, dynlib.Uint32(uint32(max(1, x))), dynlib.Uint32(uint32(max(1, y))))
	s.flush()
}
func (w *Window) setCursorPosition(x, y int) {
	if wl := w.wayland(); wl != nil {
		if wl.pointerSerial != 0 && wl.lock == 0 {
			wlSend(wl.globals["wp_pointer_warp_v1"], 1, wl.surface, wl.pointer,
				uintptr(float32(x)*256/wl.sx), uintptr(float32(y)*256/wl.sy), uintptr(wl.pointerSerial))
		}
		return
	}
	s := w.x11()
	dynlib.Call9(xlib["XWarpPointer"], s.d, 0, s.id, 0, 0, 0, 0, uintptr(x), uintptr(y))
	s.flush()
}
func (s *xWindow) grabPointer() bool {
	// Both confinement and fixed-position locking need button and motion events.
	const pointerMask = 1<<2 | 1<<3 | 1<<6
	const grabModeAsync = 1
	status := dynlib.Call9(xlib["XGrabPointer"], s.d, s.id, 1, pointerMask,
		grabModeAsync, grabModeAsync, s.id, 0, 0)
	if status != 0 {
		slog.Warn("XGrabPointer failed", "status", status)
		return false
	}
	return true
}
func (s *xWindow) ungrabPointer() {
	dynlib.Call2(xlib["XUngrabPointer"], s.d, 0)
	s.flush()
}
func (w *Window) confineCursor() {
	if wl := w.wayland(); wl != nil {
		wl.grab(true)
		return
	}
	s := w.x11()
	if s.confined || !s.grabPointer() {
		return
	}
	// Grab first so an unmapped window fails with GrabNotViewable instead
	// of sending XSetInputFocus to an unviewable window (BadMatch).
	s.confined = true
	dynlib.Call4(xlib["XSetInputFocus"], s.d, s.id, 2, 0)
	s.flush()
}
func (w *Window) releaseCursor() {
	if wl := w.wayland(); wl != nil {
		wl.grab(false)
		return
	}
	if s := w.x11(); s != nil && s.confined {
		s.ungrabPointer()
		s.confined = false
	}
}
func (w *Window) lockCursor(x, y int) {
	if wl := w.wayland(); wl != nil {
		if !w.cursorLocked {
			wl.grab(false)
			w.cursorLocked = wl.setLock(true)
		}
		return
	}
	s := w.x11()
	if !w.cursorLocked && !s.confined && !s.grabPointer() {
		return
	}
	// A lock takes over the same native grab, with no gap between modes.
	s.confined = false
	w.cursorLocked = true
	// Ignore motion already queued before capture, including a fast move
	// between the button press and the grab.
	s.lockSerial = dynlib.Call1(xlib["XNextRequest"], s.d)
	s.warpSerial = 0
	s.lastX, s.lastY = x, y
	w.setCursorPosition(x, y)
}
func (w *Window) unlockCursor() {
	if wl := w.wayland(); wl != nil {
		wl.setLock(false)
		w.cursorLocked = false
		return
	}
	w.x11().ungrabPointer()
	w.cursorLocked = false
}
func (w *Window) setTitle(text string) {
	if wl := w.wayland(); wl != nil {
		wl.setTitle(text)
		return
	}
	s := w.x11()
	buf := append([]byte(strings.TrimRight(text, "\x00")), 0)
	dynlib.Call3(xlib["XStoreName"], s.d, s.id, uintptr(unsafe.Pointer(&buf[0])))
	dynlib.Call8(xlib["XChangeProperty"], s.d, s.id, s.atom("_NET_WM_NAME"), s.clipboard.utf8, 8, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1))
	s.flush()
}
func (w *Window) setIcon(img image.Image) {
	if wl := w.wayland(); wl != nil {
		wl.setIcon(img)
		return
	}
	s := w.x11()
	b := img.Bounds()
	pixels := []uintptr{uintptr(b.Dx()), uintptr(b.Dy())}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			pixels = append(pixels, uintptr(c.A)<<24|uintptr(c.R)<<16|uintptr(c.G)<<8|uintptr(c.B))
		}
	}
	dynlib.Call8(xlib["XChangeProperty"], s.d, s.id, s.atom("_NET_WM_ICON"), 6, 32, 0, uintptr(unsafe.Pointer(&pixels[0])), uintptr(len(pixels)))
	s.flush()
}
func (w *Window) setNativeFullscreen(action uintptr) {
	if wl := w.wayland(); wl != nil {
		wl.fullscreen(action != 0)
		return
	}
	s := w.x11()
	e := xEvent{0: 33, 3: s.d, 4: s.id, 5: s.atom("_NET_WM_STATE"), 6: 32, 7: action, 8: s.atom("_NET_WM_STATE_FULLSCREEN"), 10: 1}
	dynlib.Call5(xlib["XSendEvent"], s.d, s.root, 0, 1<<19|1<<20, uintptr(unsafe.Pointer(&e)))
	s.flush()
}
func (w *Window) setFullscreen()                { w.setNativeFullscreen(1) }
func (w *Window) setWindowed(width, height int) { w.setNativeFullscreen(0); w.setSize(width, height) }
func (w *Window) setNativeBorder(enabled uintptr) {
	if wl := w.wayland(); wl != nil {
		wlSend(wl.decoration, 1, 1+enabled)
		return
	}
	s := w.x11()
	hints := [5]uintptr{2, 0, enabled}
	a := s.atom("_MOTIF_WM_HINTS")
	dynlib.Call8(xlib["XChangeProperty"], s.d, s.id, a, a, 32, 0, uintptr(unsafe.Pointer(&hints)), 5)
	s.flush()
}
func (w *Window) removeBorder()                 { w.setNativeBorder(0) }
func (w *Window) addBorder()                    { w.setNativeBorder(1) }
func (w *Window) setTitleBarMode(TitleBarMode)  {}
func (w *Window) getTitleBarMode() TitleBarMode { return w.titleBarMode }
func (w *Window) enableRawMouse()               {}
func (w *Window) disableRawMouse()              {}
func (w *Window) readApplicationAsset(string) ([]byte, error) {
	return nil, errors.New("linux doesn't support application assets")
}

func (w *Window) defineCursor(name string) {
	if wl := w.wayland(); wl != nil {
		wl.cursorMu.Lock()
		wl.requestedCursor = name
		wl.cursorMu.Unlock()
		return
	}
	s := w.x11()
	s.cursorMu.Lock()
	defer s.cursorMu.Unlock()
	s.cursor = name
	s.applyCursorLocked()
}

func (w *Window) setCursorHidden(hidden bool) {
	if wl := w.wayland(); wl != nil {
		wl.cursorMu.Lock()
		wl.requestedHidden = hidden
		wl.cursorMu.Unlock()
		return
	}
	s := w.x11()
	s.cursorMu.Lock()
	defer s.cursorMu.Unlock()
	s.hidden = hidden
	s.applyCursorLocked()
}

// Keep the native cursor in sync with the cached selection and visibility.
func (s *xWindow) applyCursorLocked() {
	if s.id == 0 {
		return
	}
	name := s.cursor
	if s.hidden {
		name = ""
	} else if name == "" {
		name = "arrow"
	}
	c, ok := s.cursors[name]
	if !ok {
		if name != "" {
			buf := append([]byte(name), 0)
			c = dynlib.Call2(xlib["XcursorLibraryLoadCursor"], s.d, uintptr(unsafe.Pointer(&buf[0])))
		} else {
			var zero [16]byte
			pix := dynlib.Call5(xlib["XCreateBitmapFromData"], s.d, s.id, uintptr(unsafe.Pointer(&zero)), 1, 1)
			c = dynlib.Call7(xlib["XCreatePixmapCursor"], s.d, pix, pix, uintptr(unsafe.Pointer(&zero)), uintptr(unsafe.Pointer(&zero)), 0, 0)
			dynlib.Call2(xlib["XFreePixmap"], s.d, pix)
		}
		s.cursors[name] = c
	}
	dynlib.Call3(xlib["XDefineCursor"], s.d, s.id, c)
	s.flush()
}
func (w *Window) cursorStandard() { w.defineCursor("arrow") }
func (w *Window) cursorHand()     { w.defineCursor("hand2") }
func (w *Window) cursorIbeam()    { w.defineCursor("xterm") }
func (w *Window) cursorSizeAll()  { w.defineCursor("sizing") }
func (w *Window) cursorSizeNS()   { w.defineCursor("sb_v_double_arrow") }
func (w *Window) cursorSizeWE()   { w.defineCursor("sb_h_double_arrow") }
func (w *Window) showCursor()     { w.setCursorHidden(false) }
func (w *Window) hideCursor()     { w.setCursorHidden(true) }

// XRRMonitorInfo, including the trailing pointer to the output array.
type xMonitor struct {
	name                                                                uintptr
	primary, automatic, outputs, x, y, width, height, mmWidth, mmHeight int32
	ids                                                                 uintptr
}

func (w *Window) invalidateMonitorCache() {
	if wl := w.wayland(); wl != nil {
		wl.monitors = nil
		return
	}
	w.x11().monitors = nil
}
func (s *xWindow) screens() []xMonitor {
	if s.monitors == nil {
		var n int32
		p := dynlib.Call4(xlib["XRRGetMonitors"], s.d, s.root, 1, uintptr(unsafe.Pointer(&n)))
		if p != 0 {
			s.monitors = append(s.monitors, unsafe.Slice((*xMonitor)(nativePointer(p)), n)...)
			dynlib.Call1(xlib["XRRFreeMonitors"], p)
		}
		if len(s.monitors) == 0 {
			s.monitors = []xMonitor{{width: int32(s.metric("Width")), height: int32(s.metric("Height")), mmWidth: int32(s.metric("WidthMM")), mmHeight: int32(s.metric("HeightMM"))}}
		}
	}
	return s.monitors
}
func (w *Window) screens() []xMonitor {
	if wl := w.wayland(); wl != nil {
		return wl.screens()
	}
	return w.x11().screens()
}
func (w *Window) monitorCount() int { return len(w.screens()) }
func (w *Window) monitorResolutions() (out []MonitorResolution) {
	for _, m := range w.screens() {
		out = append(out, MonitorResolution{int(m.width), int(m.height)})
	}
	return
}
func (w *Window) monitor() xMonitor {
	screens := w.screens()
	if w.wayland() != nil {
		return screens[0]
	}
	x, y := int32(w.x+w.width/2), int32(w.y+w.height/2)
	for _, m := range screens {
		if x >= m.x && x < m.x+m.width && y >= m.y && y < m.y+m.height {
			return m
		}
	}
	return screens[0]
}
func (w *Window) dotsPerMillimeter() float64 {
	m := w.monitor()
	if m.mmWidth <= 0 {
		return 96 / 25.4
	}
	return float64(m.width) / float64(m.mmWidth)
}
func (w *Window) screenSizeMM() (int, int, error) {
	m := w.monitor()
	if w.wayland() != nil {
		// Estimate with the same fallback density as SizeMM. Wayland may omit
		// physical panel dimensions for Wayland outputs.
		d := w.dotsPerMillimeter()
		return int(float64(m.width) / d), int(float64(m.height) / d), nil
	}
	return int(m.mmWidth), int(m.mmHeight), nil
}
func (w *Window) sizeMM() (int, int, error) {
	d := w.dotsPerMillimeter()
	return int(float64(w.width) / d), int(float64(w.height) / d), nil
}

// XEvent is a union padded to 24 longs. Read the event-specific fields only
// after dispatching on type. XKeyEvent, XButtonEvent and XMotionEvent share
// their coordinate and state offsets.
type xEvent [24]uintptr

func (s *xWindow) poll(w *Window) {
	w.expireDrop()
	for key, tr := range s.clipboard.outgoing {
		if time.Now().After(tr.deadline) {
			delete(s.clipboard.outgoing, key)
		}
	}
	var e xEvent
	for !w.isDestroyed && dynlib.Call1(xlib["XPending"], s.d) > 0 {
		dynlib.Call2(xlib["XNextEvent"], s.d, uintptr(unsafe.Pointer(&e)))
		if s.xi.handle(w, s, &e) || w.dropEvent(&e) || s.scaleEvent(&e) || s.clipEvent(&e) {
			continue
		}
		fields := (*[48]int32)(unsafe.Pointer(&e))
		x, y, code := fields[16], fields[17], fields[21]
		switch fields[0] {
		case 2, 3:
			key := dynlib.Call4(xlib["XkbKeycodeToKeysym"], s.d, uintptr(code), 0, 0)
			w.nativeKeyboardButton(&KeyboardButtonWindowEvent{buttonId: int32(key), action: WindowEventButtonType(fields[0] - 1)})
			if fields[0] == 2 && !w.scriptedInput && fields[20]&4 == 0 {
				var sym uintptr
				var used uint32
				if dynlib.Call5(xlib["XkbLookupKeySym"], s.d, uintptr(code), uintptr(fields[20]), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&sym))) != 0 {
					w.Keyboard.CommitKeysym(sym)
				}
			}
		case 4, 5:
			if code >= 4 && code <= 7 {
				// Core wheel buttons synthesized for a smooth XI2 scroll
				// carry the same X timestamp and axis as the slave event.
				axis := 1 - int(code-4)/2
				if e[7] != 0 && s.xi.scrollTime[axis] == e[7] {
					continue
				}
				if fields[0] == 4 {
					d := [4][2]int32{{0, 1}, {0, -1}, {-1, 0}, {1, 0}}[code-4]
					w.processMouseScrollEvent(&MouseScrollWindowEvent{d[0], d[1], x, y})
				}
				continue
			}
			if code == 8 || code == 9 {
				code -= 4
			}
			if code >= 1 && code <= 5 {
				w.processMouseButtonEvent(&MouseButtonWindowEvent{code - 1, WindowEventButtonType(fields[0] - 3), x, y})
			}
		case 6:
			if w.cursorLocked && !w.scriptedInput {
				serial := e[1]
				if serial < s.lockSerial {
					continue
				}
				// Only a return to the anchor acknowledges a warp. If a
				// compositor ignores it, keep measuring successive positions.
				if s.warpSerial != 0 && serial >= s.warpSerial {
					s.warpSerial = 0
					if int(x) == w.lockX && int(y) == w.lockY {
						s.lastX, s.lastY = w.lockX, w.lockY
						continue
					}
				}
				if int(x) != s.lastX || int(y) != s.lastY {
					w.Mouse.SetMoveDelta(float32(int(x)-s.lastX), float32(s.lastY-int(y)))
					s.lastX, s.lastY = int(x), int(y)
				}
			} else {
				w.processMouseMoveEvent(&MouseMoveWindowEvent{x, y})
			}
		case 7, 8: // EnterNotify, LeaveNotify
			if e[4] == s.id {
				w.waitForMouseEntry = fields[0] == 8
			}
		case 9:
			// Scroll axes are cumulative. Ignore travel while another application
			// owned focus and reestablish the device baselines.
			if s.xi.opcode != 0 {
				s.xi.refresh(s, w)
			}
			w.becameActive()
		case 10:
			// Moving focus from PointerRoot to this window can send a
			// NotifyPointer FocusOut immediately before the real FocusIn.
			// A window manager can also switch focus during a keyboard grab.
			const notifyNormal, notifyWhileGrabbed, notifyPointer = 0, 3, 5
			mode, detail := fields[10], fields[11]
			if (mode == notifyNormal || mode == notifyWhileGrabbed) && detail != notifyPointer {
				w.ReleaseCursor()
			}
			w.becameInactive()
		case 17:
			w.isClosed = true
			s.cursorMu.Lock()
			s.id = 0
			s.cursorMu.Unlock()
			return
		case 18: // UnmapNotify releases the server grab even without FocusOut.
			s.confined = false
			w.waitForMouseEntry = true
			if w.cursorDrag != nil {
				w.suspendMouse()
			}
		case 22:
			px, py := w.position()
			width, height := fields[14], fields[15]
			if px != w.x || py != w.y {
				w.processWindowMoveEvent(&WindowMoveEvent{int32(px), int32(py)})
			}
			if width != s.width || height != s.height {
				s.scaling.recordResize(w, int(width), int(height))
				s.width, s.height = width, height
				w.invalidateMonitorCache()
				w.processWindowResizeEvent(&WindowResizeEvent{width, height, int32(px), int32(py), int32(px) + width, int32(py) + height})
				w.resizedFromNativeAPI = true
			}
		case 33:
			if e[5] == s.wmProtocols && e[7] == s.wmDelete {
				w.RequestClose()
			}
		}
	}
	// Recenter only once per batch. Subtracting the anchor from every
	// absolute sample would count the start of a fast drag many times.
	if w.cursorLocked && !w.isDestroyed && !w.isClosed && s.warpSerial == 0 &&
		(s.lastX != w.lockX || s.lastY != w.lockY) {
		s.warpSerial = dynlib.Call1(xlib["XNextRequest"], s.d)
		w.setCursorPosition(w.lockX, w.lockY)
	}
	if s.scaling.dirty && !w.isDestroyed && !w.isClosed {
		s.refreshScale(w)
	}
}
