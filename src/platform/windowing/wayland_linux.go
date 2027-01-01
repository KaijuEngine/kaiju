//go:build !android

package windowing

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// One connection and event queue per window. Vulkan uses its own queue on
// this same connection. Never dispatch another window from a host update.
type waylandWindow struct {
	display, registry, surface              uintptr
	shell, xdg, top, decoration, activation uintptr
	viewport, fractional                    uintptr
	globals                                 map[string]uintptr
	proxies                                 map[uintptr]bool
	events                                  []wlEvent
	err                                     error
	ready, configured                       bool

	outputs                                               map[uintptr]*wlOutput
	monitors                                              []xMonitor
	scale, preferred, sx, sy                              float32
	savedW, savedH, logicalW, logicalH                    int
	pendingW, pendingH                                    int
	pendingFull, pendingMax, maximized, fullscreenApplied bool
	// Activation can echo either side of a SetSize issued before the first scale.
	previousW, previousH       int
	beforeScaleW, beforeScaleH int

	seat, keyboard, pointer, touch        uintptr
	relative, lock, confine, pinch, shape uintptr
	cursorSurface, theme                  uintptr
	context, keymap, state                uintptr
	pointerSerial                         uint32
	mouseX, mouseY                        int32
	pinchScale                            float32
	keyDown                               map[uintptr]hid.KeyboardKey
	contacts                              map[int32][2]float32

	cursorMu                sync.Mutex
	requestedCursor, cursor string
	requestedHidden, hidden bool
	wlClipboard
}

func (w *Window) createWayland(name string) error {
	if err := loadWayland(); err != nil {
		return err
	}
	wl := &waylandWindow{
		globals: make(map[string]uintptr), proxies: make(map[uintptr]bool),
		outputs:         make(map[uintptr]*wlOutput),
		keyDown:         make(map[uintptr]hid.KeyboardKey),
		contacts:        make(map[int32][2]float32),
		requestedCursor: "arrow", sx: 1, sy: 1, scale: 1,
	}
	wl.display = dynlib.Call1(waylandAPI["wl_display_connect"], 0)
	if wl.display == 0 {
		return errors.New("cannot connect to Wayland display")
	}
	defer func() {
		if !wl.ready {
			wl.destroy()
		}
	}()
	wl.registry = wl.listen(wlMarshal(wl.display, 1, wlInterfaces["wl_registry"], 1, 0, []uintptr{0}))
	// First round trip enumerates globals, second delivers output and seat data.
	for range 2 {
		if err := wl.sync(w); err != nil {
			return err
		}
	}
	if wl.shell == 0 || wl.globals["wl_compositor"] == 0 {
		return errors.New("Wayland compositor lacks xdg-shell or wl_compositor")
	}
	wl.setupSeat()
	wl.surface = wl.makeProxy(wl.globals["wl_compositor"], 0, "wl_surface")
	wl.viewport = wl.makeProxy(wl.globals["wp_viewporter"], 1, "wp_viewport", wl.surface)
	if wl.viewport != 0 {
		wl.fractional = wl.makeProxy(wl.globals["wp_fractional_scale_manager_v1"], 1, "wp_fractional_scale_v1", wl.surface)
	}
	if !w.hidden {
		// Ask for logical output sizes in the existing configure round trip.
		// Some compositors only send preferred_scale after the first buffer.
		if wl.fractional != 0 {
			for p, o := range wl.outputs {
				o.xdg = wl.makeProxy(wl.globals["zxdg_output_manager_v1"], 1, "zxdg_output_v1", p)
			}
		}
		wl.xdg = wl.makeProxy(wl.shell, 2, "xdg_surface", wl.surface)
		wl.top = wl.makeProxy(wl.xdg, 1, "xdg_toplevel")
		wl.decoration = wl.makeProxy(wl.globals["zxdg_decoration_manager_v1"], 1, "zxdg_toplevel_decoration_v1", wl.top)
		wlSend(wl.decoration, 1, 2)
		wl.setTitle(name)
		wlString(wl.top, 3, "kaiju")
		wlSend(wl.surface, 6) // bufferless initial commit before the first present
	}
	if wl.err != nil {
		return wl.err
	}
	if err := wl.sync(w); err != nil {
		return err
	}
	if !w.hidden && !wl.configured {
		if err := wl.wait(w, func() bool { return wl.configured }); err != nil {
			return err
		}
	}
	if wl.surface == 0 {
		return errors.New("Wayland surface unavailable")
	}
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	w.surfaceLocal = true
	w.game.limits = wl.limits
	wl.initialSize(w)
	wl.ready = true
	return nil
}

func (wl *waylandWindow) sync(w *Window) error {
	cb := wl.listen(wlMarshal(wl.display, 0, wlInterfaces["wl_callback"], 1, 0, []uintptr{0}))
	if cb == 0 {
		return errors.New("Wayland sync failed")
	}
	return wl.wait(w, func() bool { return !wl.proxies[cb] })
}

func (wl *waylandWindow) wait(w *Window, done func() bool) error {
	until := time.Now().Add(3 * time.Second)
	for !done() && wl.err == nil {
		ms := time.Until(until).Milliseconds()
		if ms <= 0 {
			return errors.New("Wayland compositor timed out")
		}
		wl.pump(w, int(ms))
	}
	return wl.err
}

func (wl *waylandWindow) pump(w *Window, timeout int) {
	d := wl.display
	if int32(dynlib.Call1(waylandAPI["wl_display_prepare_read"], d)) == 0 {
		flags := int16(unix.POLLIN)
		if int32(dynlib.Call1(waylandAPI["wl_display_flush"], d)) < 0 {
			flags |= unix.POLLOUT
		}
		fds := [1]unix.PollFd{{Fd: int32(dynlib.Call1(waylandAPI["wl_display_get_fd"], d)), Events: flags}}
		_, err := unix.Poll(fds[:], timeout)
		if fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR) != 0 {
			dynlib.Call1(waylandAPI["wl_display_read_events"], d)
		} else {
			dynlib.Call1(waylandAPI["wl_display_cancel_read"], d)
			if err != nil && err != unix.EINTR {
				wl.err = err
				return
			}
		}
	}
	if int32(dynlib.Call1(waylandAPI["wl_display_dispatch_pending"], d)) < 0 {
		wl.err = fmt.Errorf("Wayland dispatch: %w", unix.Errno(dynlib.Call1(waylandAPI["wl_display_get_error"], d)))
		return
	}
	for len(wl.events) > 0 && !w.isDestroyed {
		e := wl.events[0]
		wl.events = wl.events[1:]
		wl.event(w, e)
	}
	if wl.display != 0 {
		dynlib.Call1(waylandAPI["wl_display_flush"], d)
	}
}

func (wl *waylandWindow) poll(w *Window) {
	wl.flushClipboard()
	wl.flushCursor(false)
	wl.pump(w, 0)
	if wl.err != nil {
		slog.Error("Wayland connection failed", "error", wl.err)
		w.fatalFromNativeAPI = true
		w.isClosed = true
	}
}

func (wl *waylandWindow) bind(e wlEvent) {
	kind := e.text
	version := uintptr(1)
	switch kind {
	case "wl_compositor":
		version = 4
	case "wl_seat":
		version = 5
	case "wl_output":
		version = 3
	case "wl_data_device_manager":
		version = 3
	case "wl_shm", "xdg_wm_base", "wp_viewporter", "wp_fractional_scale_manager_v1", "zxdg_output_manager_v1", "zxdg_decoration_manager_v1",
		"xdg_activation_v1", "xdg_toplevel_icon_manager_v1", "wp_pointer_warp_v1",
		"zwp_relative_pointer_manager_v1", "zwp_pointer_constraints_v1", "zwp_pointer_gestures_v1", "wp_cursor_shape_manager_v1":
	default:
		return
	}
	if kind != "wl_output" && wl.globals[kind] != 0 {
		return
	}
	version = min(version, e.args[2])
	iface := wlInterfaces[kind]
	p := wl.listen(wlMarshal(wl.registry, 0, iface, version, 0, []uintptr{e.args[0], (*wlInterface)(nativePointer(iface)).name, version, 0}))
	if p == 0 {
		wl.err = fmt.Errorf("Wayland: cannot bind %s", kind)
		return
	}
	if kind == "wl_output" {
		wl.outputs[p] = &wlOutput{id: e.args[0], scale: 1}
	} else {
		wl.globals[kind] = p
	}
	if kind == "wl_seat" {
		wl.seat = p
	} else if kind == "xdg_wm_base" {
		wl.shell = p
	}
}

func (wl *waylandWindow) event(w *Window, e wlEvent) {
	a := e.args
	if output := wl.outputs[e.target]; output != nil {
		switch e.name {
		case "mode":
			if a[0]&1 != 0 {
				output.width, output.height = int32(a[1]), int32(a[2])
			}
		case "geometry":
			output.rotated = a[7]&1 != 0
		case "scale":
			output.scale = float32(a[0])
		case "done":
			wl.refreshScale(w)
		}
		wl.monitors = nil
		return
	}
	switch e.name {
	case "global":
		wl.bind(e)
	case "global_remove":
		for p, o := range wl.outputs {
			if o.id == a[0] {
				delete(wl.outputs, p)
				wl.release(p, -1)
				wl.monitors = nil
				wl.refreshScale(w)
			}
		}
	case "done":
		if e.target == wl.activation {
			token := append([]byte(e.text), 0)
			wlSend(wl.globals["xdg_activation_v1"], 2, uintptr(unsafe.Pointer(&token[0])), wl.surface)
			wl.release(wl.activation, 4)
			wl.activation = 0
		} else if e.target != wl.globals["xdg_toplevel_icon_manager_v1"] {
			wl.release(e.target, -1)
		}
	case "ping":
		wlSend(wl.shell, 3, a[0])
	case "configure":
		switch e.target {
		case wl.top:
			wl.pendingW, wl.pendingH = int(a[0]), int(a[1])
			wl.pendingMax, wl.pendingFull = false, false
			for _, s := range e.states {
				wl.pendingMax = wl.pendingMax || s == 1
				wl.pendingFull = wl.pendingFull || s == 2
			}
		case wl.xdg:
			wlSend(wl.xdg, 4, a[0])
			wl.configured = true
			if wl.ready {
				wl.applyConfigure(w)
			}
		}
	case "logical_size":
		for _, o := range wl.outputs {
			if o.xdg == e.target {
				o.estimateScale(int32(a[0]), int32(a[1]))
				o.xdg = 0
				break
			}
		}
		wl.release(e.target, 0)
	case "preferred_scale":
		wl.preferred = float32(a[0]) / 120
		wl.refreshScale(w)
	case "close":
		w.RequestClose()
	default:
		if e.target == wl.surface {
			if o := wl.outputs[a[0]]; o != nil {
				o.entered = e.name == "enter"
				wl.monitors = nil
				wl.refreshScale(w)
			}
		} else if e.target == wl.device || e.target == wl.source || wl.offers[e.target] != nil {
			wl.dataEvent(w, e)
		} else {
			wl.input(w, e)
		}
	}
}

func (wl *waylandWindow) setTitle(text string) { wlString(wl.top, 2, text) }
func (wl *waylandWindow) fullscreen(on bool) {
	if on {
		wlSend(wl.top, 11, 0)
	} else {
		wlSend(wl.top, 12)
	}
}

func (wl *waylandWindow) destroy() {
	if wl.display == 0 {
		return
	}
	wl.freeInput()
	wl.release(wl.decoration, 0)
	wl.release(wl.top, 0)
	wl.release(wl.xdg, 0)
	wl.release(wl.viewport, 0)
	wl.release(wl.fractional, 0)
	wl.release(wl.surface, 0)
	for p := range wl.proxies {
		wl.release(p, -1)
	}
	for _, e := range wl.events {
		if e.name == "keymap" || e.name == "send" {
			unix.Close(int(e.args[1]))
		}
	}
	dynlib.Call1(waylandAPI["wl_display_flush"], wl.display)
	dynlib.Call1(waylandAPI["wl_display_disconnect"], wl.display)
	wl.display = 0
}
