/******************************************************************************/
/* window_headless_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

import (
	"slices"
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestCursorDragInterruptions(t *testing.T) {
	w := NewHeadless(800, 600)
	begin := func() *CursorDrag {
		t.Helper()
		w.processMouseButtonEvent(&MouseButtonWindowEvent{nativeMouseButtonRight, windowEventButtonTypeDown, 43, 78})
		d := w.BeginCursorDrag(hid.MouseButtonRight)
		if !d.Active() || !w.IsCursorLocked() || w.lockX != 43 || w.lockY != 78 {
			t.Fatal("drag did not lock at the press")
		}
		return d
	}
	d := begin()
	w.becameInactive()
	if d.Active() || w.IsCursorLocked() {
		t.Fatal("focus loss left a pending lock")
	}
	w.EndUpdate()
	second := begin()
	d.End()
	if !second.Active() {
		t.Fatal("a stale drag released another lock")
	}
	w.withMouseSuspended(func() error {
		if second.Active() || w.IsCursorLocked() {
			t.Fatal("dialog retained the cursor drag")
		}
		return nil
	})
	third := begin()
	w.updateClientSize(0, 0)
	w.updateClientSize(800, 600)
	if third.Active() || w.IsCursorLocked() {
		t.Fatal("restoring a minimized window recaptured the cursor")
	}
	w.LockCursorCenter()
	if w.BeginCursorDrag(hid.MouseButtonRight) != nil || !w.IsCursorLocked() || w.lockX != 400 {
		t.Fatal("drag stole an existing lock")
	}
}

func TestHeadlessPollUpdatesCursor(t *testing.T) {
	w := NewHeadless(640, 360)
	w.Mouse.TeleportTo(100, 80, 640, 360)
	w.Poll()
	if !w.Cursor.Moved() {
		t.Fatal("Poll did not sample the injected mouse position")
	}
	w.EndUpdate()
	w.Poll()
	if w.Cursor.Moved() {
		t.Fatal("stationary cursor reported movement on the next frame")
	}
}

// UI code changes the cursor and measures the display while it updates, and
// its tests run on a window with no native window behind it. Those calls must
// not reach the platform: on Linux they crashed on the missing X11 display,
// and on macOS they waited for a main thread that never ran.
func TestWindowWithoutNativeStaysOffPlatform(t *testing.T) {
	cases := []struct {
		name          string
		window        *Window
		width, height int
	}{
		{"headless", NewHeadless(1920, 1080), 508, 285},
		{"bare", &Window{}, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := c.window
			w.CursorHand()
			w.CursorIbeam()
			w.CursorSizeAll()
			w.CursorSizeNS()
			w.CursorSizeWE()
			if got := w.CursorChanges(); got != 5 {
				t.Fatalf("CursorChanges() = %d after 5 changes, want 5", got)
			}
			w.CursorStandardN(4)
			w.CursorStandard()
			if got := w.CursorChanges(); got != 0 {
				t.Fatalf("CursorChanges() = %d after undoing 5 changes, want 0", got)
			}
			w.ApplyCSSCursor(&CSSCursor{Fallback: "pointer"})
			w.ApplyCSSCursor(nil)
			if got := w.DotsPerMillimeter(); got != headlessDotsPerMillimeter {
				t.Fatalf("DotsPerMillimeter() = %v, want %v", got, headlessDotsPerMillimeter)
			}
			if wmm, hmm, err := w.SizeMM(); err != nil || wmm != c.width || hmm != c.height {
				t.Fatalf("SizeMM() = %d, %d, %v, want %d, %d", wmm, hmm, err, c.width, c.height)
			}
			if wmm, hmm, err := w.ScreenSizeMM(); err != nil || wmm != c.width || hmm != c.height {
				t.Fatalf("ScreenSizeMM() = %d, %d, %v, want %d, %d", wmm, hmm, err, c.width, c.height)
			}
			if got := w.MonitorCount(); got != 1 {
				t.Fatalf("MonitorCount() = %d, want 1", got)
			}
			want := []MonitorResolution{{w.Width(), w.Height()}}
			if got := w.MonitorResolutions(); !slices.Equal(got, want) {
				t.Fatalf("MonitorResolutions() = %v, want %v", got, want)
			}
		})
	}
}
