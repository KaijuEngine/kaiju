package windowing

import "kaijuengine.com/platform/windowing/internal/win32"

func init() {
	releaseCSSCursors = func(w *Window) {
		for _, h := range w.cssCursors {
			if h != 0 {
				win32.DestroyCursor(h)
			}
		}
		w.cssCursors = nil
	}
	applyPlatformCSSCursor = func(w *Window, c *CSSCursor) bool {
		if w.handle == nil {
			return false
		}
		var handle uintptr
		if c.Pixels != nil {
			if w.cssCursors == nil {
				w.cssCursors = make(map[string]uintptr)
			}
			var cached bool
			if handle, cached = w.cssCursors[c.CSS]; !cached {
				handle = win32.CreateCursor(c.Pixels, c.HotX, c.HotY)
				w.cssCursors[c.CSS] = handle
			}
		} else {
			var resource uintptr
			switch c.Fallback {
			case "not-allowed":
				resource = 32648
			case "help":
				resource = 32651
			default:
				return false
			}
			handle = win32.LoadSharedCursor(resource)
		}
		if handle == 0 {
			return false
		}
		w.native().SetCursorHandle(handle)
		return true
	}
}
