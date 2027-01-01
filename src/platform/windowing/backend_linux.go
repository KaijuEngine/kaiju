//go:build !android

package windowing

import (
	"log/slog"
	"os"
	"unsafe"
)

// Each window keeps the backend that actually created it. A failed Wayland
// attempt must not switch an X11 fallback's Vulkan surface or event queue.
type linuxWindow struct {
	x    *xWindow
	wl   *waylandWindow
	pads [4]joystick
}

func (w *Window) x11() *xWindow {
	if w.handle == nil {
		return nil
	}
	return (*linuxWindow)(w.handle).x
}

func (w *Window) wayland() *waylandWindow {
	if w.handle == nil {
		return nil
	}
	return (*linuxWindow)(w.handle).wl
}

func linuxWindowBackends() (wayland, x11 bool) {
	switch os.Getenv("KAIJU_WINDOW_BACKEND") {
	case "x11":
		return false, true
	case "wayland":
		return true, false
	case "", "auto":
		wayland = os.Getenv("WAYLAND_DISPLAY") != "" ||
			os.Getenv("WAYLAND_SOCKET") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
		return wayland, !wayland || os.Getenv("DISPLAY") != ""
	default:
		return false, false
	}
}

func (w *Window) createWindow(name string, x, y int, _ any) {
	wayland, x11 := linuxWindowBackends()
	if wayland {
		err := w.createWayland(name)
		if err == nil {
			return
		}
		if x11 {
			slog.Warn("Wayland window creation failed, trying X11", "error", err)
		} else {
			slog.Error("Wayland window creation failed", "error", err)
		}
	} else if !x11 {
		slog.Error("Expected KAIJU_WINDOW_BACKEND to be auto, wayland or x11",
			"value", os.Getenv("KAIJU_WINDOW_BACKEND"))
	}
	if x11 {
		err := w.createX11(name, x, y)
		if err == nil {
			return
		}
		slog.Error("X11 window creation failed", "error", err)
	}
	w.fatalFromNativeAPI = true
	w.removeFromActiveWindows()
}

func (w *Window) showWindow() {
	if w.wayland() != nil {
		// xdg-shell maps the surface when Vulkan presents its first buffer.
		return
	}
	w.x11().show()
}

func destroyWindow(p unsafe.Pointer) {
	s := (*linuxWindow)(p)
	if s == nil {
		return
	}
	for i := range s.pads {
		s.pads[i].close()
	}
	if s.wl != nil {
		s.wl.destroy()
	} else {
		s.x.destroy()
	}
}

// nativePointer interprets an address returned by a native library.
// Pass Go pointers directly in dynlib.CallN expressions instead.
func nativePointer(value uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&value))
}

func (w *Window) cHandle() unsafe.Pointer {
	if wl := w.wayland(); wl != nil {
		return nativePointer(wl.surface)
	}
	return unsafe.Pointer(&w.x11().id)
}

func (w *Window) cInstance() unsafe.Pointer {
	if wl := w.wayland(); wl != nil {
		return nativePointer(wl.display)
	}
	return nativePointer(w.x11().d)
}

func (w *Window) poll() {
	s := (*linuxWindow)(w.handle)
	for i := range s.pads {
		s.pads[i].poll(w, i)
	}
	if s.wl != nil {
		s.wl.poll(w)
	} else {
		s.x.poll(w)
	}
}
