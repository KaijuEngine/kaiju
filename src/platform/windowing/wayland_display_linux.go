//go:build !android

package windowing

import (
	"math"

	"kaijuengine.com/engine/display"
)

type wlOutput struct {
	id, xdg          uintptr
	scale            float32
	width, height    int32
	entered, rotated bool
}

// Use the monitor mode as a hint until the surface has a preferred scale.
// Logical dimensions are rounded. Match the fractional protocol's 1/120 units.
func (o *wlOutput) estimateScale(x, y int32) {
	w, h := o.width, o.height
	if o.rotated {
		w, h = h, w
	}
	if min(x, y, w, h) <= 0 {
		return
	}
	scale := math.Round(120*float64(max(w, h))/float64(max(x, y))) / 120
	// A desktop may report the unscaled mode as its logical size. Only
	// refine the integer output scale if both axes support the estimate.
	if scale <= 0 || math.Abs(scale-float64(o.scale)) >= 1 {
		return
	}
	if math.Abs(float64(w)/scale-float64(x)) <= 1 && math.Abs(float64(h)/scale-float64(y)) <= 1 {
		o.scale = float32(scale)
	}
}

func (wl *waylandWindow) outputScale() float32 {
	if wl.preferred > 0 {
		return wl.preferred
	}
	// Before enter, use an output scale only if all outputs agree.
	var entered, common float32
	for _, o := range wl.outputs {
		if o.entered {
			entered = max(entered, o.scale)
		}
		if common == 0 {
			common = o.scale
		} else if common != o.scale {
			common = 1
		}
	}
	if entered > 0 {
		return entered
	}
	if common > 0 {
		return common
	}
	return 1
}

func (wl *waylandWindow) initialSize(w *Window) {
	w.x, w.y, w.left, w.top = 0, 0, 0, 0
	if !w.hidden {
		wl.scale = wl.outputScale()
	}
	w.displayScale = wl.scale
	if w.game.configured {
		_, work := wl.limits()
		w.fitStartup(work)
	} else if w.automaticScaling && !w.hidden {
		w.width, w.height = scaled(w.width, w.UIScale()), scaled(w.height, w.UIScale())
	}
	wl.resize(w, w.width, w.height, true)
	if !w.hidden {
		wl.applyConfigure(w)
		// Activation can echo the first buffer's logical size after the
		// compositor has supplied a different fractional scale.
		wl.previousW, wl.previousH = wl.logicalW, wl.logicalH
	}
}

func scaled(n int, f float32) int { return max(1, int(math.Round(float64(n)*float64(f)))) }

func (wl *waylandWindow) refreshScale(w *Window) {
	if !wl.ready || w.hidden {
		return
	}
	scale := wl.outputScale()
	if wl.scale == scale {
		return
	}
	old := w.UIScale()
	wl.scale, w.displayScale = scale, scale
	width, height := w.width, w.height
	if !wl.fixed(w) && (w.UIScale() != old || wl.maximized || w.isFullScreen) {
		width, height = scaled(wl.logicalW, scale), scaled(wl.logicalH, scale)
	}
	if wl.previousW != 0 && wl.beforeScaleW == 0 {
		// SetSize may have replaced the initial surface before it was mapped.
		// Keep both possible acknowledgements until the next configure.
		wl.beforeScaleW, wl.beforeScaleH = wl.logicalW, wl.logicalH
	}
	wl.resize(w, width, height, false)
	if w.UIScale() != old {
		w.OnDisplayScaleChanged.Execute()
	}
}

func (wl *waylandWindow) fixed(w *Window) bool {
	return w.game.Config.Restricted && !w.game.preview && !w.isFullScreen && !wl.maximized
}

func (wl *waylandWindow) applyConfigure(w *Window) {
	wasManaged := wl.maximized || wl.fullscreenApplied
	wl.maximized, w.isFullScreen = wl.pendingMax, wl.pendingFull
	wl.fullscreenApplied = wl.pendingFull
	x, y := wl.pendingW, wl.pendingH
	wl.pendingW, wl.pendingH = 0, 0
	previous := (x == wl.previousW && y == wl.previousH) ||
		(x == wl.beforeScaleW && y == wl.beforeScaleH)
	wl.previousW, wl.previousH = 0, 0
	wl.beforeScaleW, wl.beforeScaleH = 0, 0
	if previous && !wasManaged && !wl.maximized && !w.isFullScreen {
		return
	}
	if wl.fixed(w) {
		if wasManaged && wl.savedW > 0 {
			wl.resize(w, wl.savedW, wl.savedH, false)
		}
		return
	}
	if wl.maximized || w.isFullScreen {
		if !wasManaged {
			wl.savedW, wl.savedH = w.width, w.height
		}
	} else if x == 0 || y == 0 {
		if wasManaged && wl.savedW > 0 {
			wl.resize(w, wl.savedW, wl.savedH, false)
		}
		return
	}
	if x > 0 && y > 0 && (x != wl.logicalW || y != wl.logicalH) {
		width, height := scaled(x, wl.scale), scaled(y, wl.scale)
		if cfg := w.game.Config; cfg.Locked && cfg.Aspect.Valid() && !w.game.preview && !wl.maximized && !w.isFullScreen {
			size := display.Fit(display.Size{Width: width, Height: height}, cfg.Aspect)
			width, height = size.Width, size.Height
		}
		wl.resize(w, width, height, false)
	}
}

// Keep a requested drawable size exact, even for hidden captures or when
// converting to integer surface coordinates loses a fraction of a pixel.
// Only input mapping uses the rounded ratios. Never feed them back into a
// later resize. xdg-shell does not send a configure for client resizes.
func (wl *waylandWindow) resize(w *Window, width, height int, initial bool) {
	width, height = max(1, width), max(1, height)
	x, y := scaled(width, 1/wl.scale), scaled(height, 1/wl.scale)
	if wl.viewport != 0 {
		wlSend(wl.viewport, 2, uintptr(x), uintptr(y))
	} else if wl.surface != 0 {
		scale := max(1, int(wl.scale))
		if wlVersion(wl.surface) < 3 || width%scale != 0 || height%scale != 0 {
			scale = 1
		}
		if wlVersion(wl.surface) >= 3 {
			wlSend(wl.surface, 8, uintptr(scale))
		}
		x, y = width/scale, height/scale
	}
	wl.logicalW, wl.logicalH = x, y
	wl.sx, wl.sy = float32(width)/float32(x), float32(height)/float32(y)
	if wl.top != 0 {
		wlSend(wl.xdg, 3, 0, 0, uintptr(x), uintptr(y))
		if wl.fixed(w) {
			wlSend(wl.top, 7, uintptr(x), uintptr(y))
			wlSend(wl.top, 8, uintptr(x), uintptr(y))
		} else {
			wlSend(wl.top, 7, 0, 0)
			wlSend(wl.top, 8, uintptr(min(x, 320)), uintptr(min(y, 200)))
		}
	}
	if initial {
		w.width, w.height, w.right, w.bottom = width, height, width, height
	} else if w.width != width || w.height != height || w.right != width || w.bottom != height {
		w.processWindowResizeEvent(&WindowResizeEvent{int32(width), int32(height), 0, 0, int32(width), int32(height)})
		w.resizedFromNativeAPI = true
	}
}

func (wl *waylandWindow) screens() []xMonitor {
	if wl.monitors != nil {
		return wl.monitors
	}
	for _, o := range wl.outputs {
		if o.width <= 0 || o.height <= 0 {
			continue
		}
		m := xMonitor{width: o.width, height: o.height}
		if o.rotated {
			m.width, m.height = m.height, m.width
		}
		wl.monitors = append(wl.monitors, m)
		if o.entered {
			i := len(wl.monitors) - 1
			wl.monitors[i], wl.monitors[0] = wl.monitors[0], wl.monitors[i]
		}
	}
	if len(wl.monitors) == 0 {
		return []xMonitor{{width: int32(scaled(wl.logicalW, wl.scale)), height: int32(scaled(wl.logicalH, wl.scale))}}
	}
	return wl.monitors
}

func (wl *waylandWindow) limits() (display.Size, display.Size) {
	m := wl.screens()[0]
	s := display.Size{Width: int(m.width), Height: int(m.height)}
	return s, s
}
