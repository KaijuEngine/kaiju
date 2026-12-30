//go:build !android

package windowing

import (
	"image"
	"log/slog"
	"strconv"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering"
)

type xScaling struct {
	selection, settings, manager, owner, resources, workArea uintptr
	dirty                                                    bool
	logicalWidth, logicalHeight                              float64
	requested                                                image.Point
}

// Xlib returns format-32 properties in native long slots, even on LP64.
func (s *xWindow) property(window, atom, kind uintptr, format int32) []byte {
	var typ, count, after uintptr
	var bits int32
	var p unsafe.Pointer
	status := dynlib.Call12(xlib["XGetWindowProperty"], s.d, window, atom, 0, 1<<18, 0, kind,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&bits)), uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&after)), uintptr(unsafe.Pointer(&p)))
	if p == nil {
		return nil
	}
	defer dynlib.Call1(xlib["XFree"], uintptr(p))
	if status != 0 || after != 0 || typ != kind || bits != format {
		return nil
	}
	if bits == 32 {
		count *= unsafe.Sizeof(uintptr(0))
	}
	return append([]byte(nil), unsafe.Slice((*byte)(p), count)...)
}

func (s *xWindow) words(window uintptr, name string, kind uintptr) []uintptr {
	data := s.property(window, s.atom(name), kind, 32)
	if len(data) == 0 {
		return nil
	}
	return unsafe.Slice((*uintptr)(unsafe.Pointer(&data[0])), len(data)/int(unsafe.Sizeof(uintptr(0))))
}

func (s *xWindow) readScale() (float32, string) {
	a := &s.scaling
	// Keep the manager alive between looking up its XID and subscribing.
	// Release the server before parsing, logging or dispatching any callbacks.
	dynlib.Call1(xlib["XGrabServer"], s.d)
	owner := dynlib.Call2(xlib["XGetSelectionOwner"], s.d, a.selection)
	var data []byte
	if owner != 0 {
		if owner != a.owner {
			dynlib.Call3(xlib["XSelectInput"], s.d, owner, 1<<22|1<<17)
		}
		data = s.property(owner, a.settings, a.settings, 8)
	}
	a.owner = owner
	dynlib.Call1(xlib["XUngrabServer"], s.d)
	s.flush()
	if scale, source := xSettingsScale(data); scale > 0 {
		return scale, source
	}
	if scale := xResourceScale(s.property(s.root, a.resources, 31, 8)); scale > 0 {
		return scale, "Xft.dpi"
	}
	return 1, "default"
}

func (s *xWindow) initScaling(w *Window, x, y *int) {
	a := &s.scaling
	a.selection = s.atom("_XSETTINGS_S" + strconv.Itoa(int(s.screen)))
	a.settings = s.atom("_XSETTINGS_SETTINGS")
	a.manager = s.atom("MANAGER")
	a.resources = s.atom("RESOURCE_MANAGER")
	a.workArea = s.atom("_NET_WORKAREA")
	dynlib.Call3(xlib["XSelectInput"], s.d, s.root, 1<<22|1<<17)
	var source string
	w.displayScale, source = s.readScale()
	if !w.automaticScaling || w.game.configured {
		return
	}
	a.logicalWidth, a.logicalHeight = float64(w.width), float64(w.height)
	area := s.availableArea(*x, *y)
	a.requested = a.target(w.UIScale(), area)
	w.width, w.height = a.requested.X, a.requested.Y
	if *x < 0 {
		*x = area.Min.X + (area.Dx()-w.width)/2
	}
	if *y < 0 {
		*y = area.Min.Y + (area.Dy()-w.height)/2
	}
	w.logScale(source, a.requested)
}

func (w *Window) logScale(source string, size image.Point) {
	slog.Debug("Window scale", "source", source, "display", w.DisplayScale(), "override", rendering.HasUIScaleOverride(), "ui", w.UIScale(), "size", size)
}

func (s *xWindow) availableArea(x, y int) image.Rectangle {
	monitors := s.screens()
	area := image.Rectangle{}
	for _, m := range monitors {
		bounds := image.Rect(int(m.x), int(m.y), int(m.x+m.width), int(m.y+m.height))
		if area.Empty() || m.primary != 0 {
			area = bounds
		}
		if x >= 0 && y >= 0 && image.Pt(x, y).In(bounds) {
			area = bounds
			break
		}
	}
	const cardinal = 6
	desktop := 0
	if current := s.words(s.root, "_NET_CURRENT_DESKTOP", cardinal); len(current) > 0 {
		desktop = int(uint32(current[0]))
	}
	work := s.words(s.root, "_NET_WORKAREA", cardinal)
	if desktop >= 0 && desktop < len(work)/4 {
		r := work[desktop*4:]
		left, top := int(int32(r[0])), int(int32(r[1]))
		clipped := area.Intersect(image.Rect(left, top, left+int(uint32(r[2])), top+int(uint32(r[3]))))
		if !clipped.Empty() {
			return clipped
		}
	}
	return area
}

func (a *xScaling) target(scale float32, area image.Rectangle) image.Point {
	dimension := func(logical float64, limit int) int {
		return max(1, int(min(matrix.Round(logical*float64(scale)), float64(limit))))
	}
	return image.Pt(dimension(a.logicalWidth, area.Dx()), dimension(a.logicalHeight, area.Dy()))
}

func (s *xWindow) managedSize(w *Window) bool {
	if w.IsFullScreen() || w.IsMinimized() {
		return true
	}
	for _, state := range s.words(s.id, "_NET_WM_STATE", 4) {
		if state == s.atom("_NET_WM_STATE_MAXIMIZED_VERT") || state == s.atom("_NET_WM_STATE_MAXIMIZED_HORZ") || state == s.atom("_NET_WM_STATE_FULLSCREEN") {
			return true
		}
	}
	return false
}

func (a *xScaling) recordResize(w *Window, width, height int) {
	if !w.automaticScaling || a.requested == image.Pt(width, height) || width <= 0 || height <= 0 {
		return
	}
	// Retain the unrounded logical dimensions across our own ConfigureNotify events.
	a.recordClientSize(w, width, height)
}

func (a *xScaling) recordClientSize(w *Window, width, height int) {
	// A per-window UI override leaves the client size alone. Keep the size
	// used for future desktop DPI changes in desktop logical pixels.
	a.logicalWidth = float64(width) / float64(w.DisplayScale())
	a.logicalHeight = float64(height) / float64(w.DisplayScale())
	a.requested = image.Pt(width, height)
}

// Filter settings events before clipboard INCR handling and window destruction.
func (s *xWindow) scaleEvent(e *xEvent) bool {
	a := &s.scaling
	switch uint32(e[0]) {
	case 28: // PropertyNotify
		if !(e[4] == s.root && (e[5] == a.resources || e[5] == a.workArea) || e[4] == a.owner && e[5] == a.settings) {
			return false
		}
	case 33: // MANAGER ClientMessage
		if e[5] != a.manager || e[8] != a.selection {
			return false
		}
	case 17: // DestroyNotify
		if e[5] == s.id {
			return false
		}
		if e[5] != a.owner {
			return true
		}
		a.owner = 0
	case 18: // UnmapNotify from a settings owner must not release our grab.
		return e[5] != s.id
	case 22: // ConfigureNotify on root or manager
		if e[5] == s.id {
			return false
		}
		if e[5] != s.root {
			return true
		}
	default:
		return false
	}
	a.dirty = true
	return true
}

func (s *xWindow) refreshScale(w *Window) {
	a := &s.scaling
	a.dirty = false
	w.invalidateMonitorCache()
	old := w.UIScale()
	oldDisplay := w.DisplayScale()
	scale, source := s.readScale()
	w.displayScale = scale
	if w.UIScale() == old {
		if w.automaticScaling && w.uiScaleOverride > 0 && oldDisplay != w.DisplayScale() && !s.managedSize(w) {
			// Returning to Automatic after a monitor change must use the
			// current client size as the baseline for the next DPI change.
			a.recordClientSize(w, w.width, w.height)
		}
		return
	}
	if !s.managedSize(w) && w.automaticScaling && !w.game.configured {
		area := s.availableArea(w.x+w.width/2, w.y+w.height/2)
		a.requested = a.target(w.UIScale(), area)
		if a.requested != image.Pt(w.width, w.height) {
			// Keep a growing window reachable even when its old origin was
			// centered for a much smaller client. ConfigureNotify publishes
			// the actual bounds chosen by the window manager.
			x := max(area.Min.X, min(w.x, area.Max.X-a.requested.X))
			y := max(area.Min.Y, min(w.y, area.Max.Y-a.requested.Y))
			dynlib.Call6(xlib["XMoveResizeWindow"], s.d, s.id, uintptr(x), uintptr(y),
				dynlib.Uint32(uint32(a.requested.X)), dynlib.Uint32(uint32(a.requested.Y)))
			s.flush()
		}
	}
	w.logScale(source, a.requested)
	w.OnDisplayScaleChanged.Execute()
}
