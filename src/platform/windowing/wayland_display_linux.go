//go:build !android

package windowing

import (
	"math"
	"unsafe"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/platform/dynlib"
)

// All Kaiju layout, picking and Vulkan extents are in drawable pixels.
// Wayland sizes and input coordinates are in surface-local points. Query
// both axes after a configure, including moves between fractional scales.
func (wl *waylandWindow) refreshSize(w *Window, initial bool) {
	var width, height, px, py int32
	dynlib.Call3(sdl["SDL_GetWindowSize"], wl.id, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height)))
	dynlib.Call3(sdl["SDL_GetWindowSizeInPixels"], wl.id, uintptr(unsafe.Pointer(&px)), uintptr(unsafe.Pointer(&py)))
	if width <= 0 || height <= 0 || px <= 0 || py <= 0 {
		return
	}
	wl.configure(w, width, height, px, py, initial)
}

func (wl *waylandWindow) configure(w *Window, width, height, px, py int32, initial bool) {
	wl.sx, wl.sy = float32(px)/float32(width), float32(py)/float32(height)
	wl.monitors = nil
	// wp_fractional_scale_v1 uses steps of 1/120. The backing store
	// rounds to whole pixels. Use its exact ratios to pick, but do not
	// rebuild the entire UI when resizing a surface by one point.
	scale := float32(math.Round(float64(wl.sx)*120) / 120)
	scaleChanged := w.displayScale != scale
	w.displayScale = scale
	if initial {
		w.x, w.y, w.left, w.top = 0, 0, 0, 0
		w.width, w.height, w.right, w.bottom = int(px), int(py), int(px), int(py)
		return
	}
	// SetSize can already have updated the client size. The local bounds
	// still describe the last native configure in that case.
	if w.width != int(px) || w.height != int(py) ||
		w.right != int(px) || w.bottom != int(py) || scaleChanged {
		w.processWindowResizeEvent(&WindowResizeEvent{px, py, 0, 0, px, py})
		w.resizedFromNativeAPI = true
	}
	if scaleChanged {
		w.OnDisplayScaleChanged.Execute()
	}
}

func (wl *waylandWindow) points(x, y int) (uintptr, uintptr) {
	width := max(1, int(math.Round(float64(x)/float64(wl.sx))))
	height := max(1, int(math.Round(float64(y)/float64(wl.sy))))
	return uintptr(width), uintptr(height)
}

func (wl *waylandWindow) requestSize(x, y int) {
	width, height := wl.points(x, y)
	dynlib.Call3(sdl["SDL_SetWindowSize"], wl.id, width, height)
}

func (wl *waylandWindow) constrain(w *Window, x, y int) {
	cfg := w.game.Config
	if w.game.preview {
		cfg = display.Config{}
	}
	width, height := wl.points(x, y)
	// Clear the previous maximum before growing a fixed-size window.
	dynlib.Call3(sdl["SDL_SetWindowMaximumSize"], wl.id, 0, 0)
	if cfg.Restricted {
		dynlib.Call3(sdl["SDL_SetWindowMinimumSize"], wl.id, width, height)
		dynlib.Call3(sdl["SDL_SetWindowMaximumSize"], wl.id, width, height)
	} else {
		dynlib.Call3(sdl["SDL_SetWindowMinimumSize"], wl.id, min(width, 320), min(height, 200))
	}
	var aspect uintptr
	if cfg.Locked && cfg.Aspect.Valid() {
		aspect = uintptr(math.Float32bits(float32(cfg.Aspect.Width) / float32(cfg.Aspect.Height)))
	}
	dynlib.CallFloats(sdl["SDL_SetWindowAspectRatio"], wl.id, aspect, aspect, 0)
}

// Wayland gives a surface no global origin. Put its own output first for
// monitor() and use the remaining modes only to report their resolutions.
func (wl *waylandWindow) screens() []xMonitor {
	if wl.monitors != nil {
		return wl.monitors
	}
	current := uint32(dynlib.Call1(sdl["SDL_GetDisplayForWindow"], wl.id))
	var count int32
	ids := dynlib.Call1(sdl["SDL_GetDisplays"], uintptr(unsafe.Pointer(&count)))
	if ids != 0 {
		defer dynlib.Call1(sdl["SDL_free"], ids)
		for _, id := range unsafe.Slice((*uint32)(nativePointer(ids)), count) {
			ptr := dynlib.Call1(sdl["SDL_GetDesktopDisplayMode"], dynlib.Uint32(id))
			if ptr == 0 {
				continue
			}
			// Prefix of SDL_DisplayMode through pixel_density.
			mode := (*struct {
				display, format uint32
				width, height   int32
				density         float32
			})(nativePointer(ptr))
			m := xMonitor{width: int32(math.Round(float64(mode.width) * float64(mode.density))),
				height: int32(math.Round(float64(mode.height) * float64(mode.density)))}
			wl.monitors = append(wl.monitors, m)
			if id == current {
				last := len(wl.monitors) - 1
				wl.monitors[0], wl.monitors[last] = wl.monitors[last], wl.monitors[0]
			}
		}
	}
	if len(wl.monitors) == 0 {
		var width, height int32
		dynlib.Call3(sdl["SDL_GetWindowSizeInPixels"], wl.id, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height)))
		wl.monitors = []xMonitor{{width: width, height: height}}
	}
	return wl.monitors
}

func (wl *waylandWindow) limits() (display.Size, display.Size) {
	m := wl.screens()[0]
	monitor := display.Size{Width: int(m.width), Height: int(m.height)}
	id := uint32(dynlib.Call1(sdl["SDL_GetDisplayForWindow"], wl.id))
	var rect [4]int32
	if uint8(dynlib.Call2(sdl["SDL_GetDisplayUsableBounds"], dynlib.Uint32(id), uintptr(unsafe.Pointer(&rect[0])))) == 0 {
		return monitor, monitor
	}
	return monitor, display.Size{
		Width:  int(math.Round(float64(rect[2]) * float64(wl.sx))),
		Height: int(math.Round(float64(rect[3]) * float64(wl.sy))),
	}
}
