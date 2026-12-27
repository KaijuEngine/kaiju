package windowing

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// Native adapters supply top-left client coordinates, in the same units
// as the window. Share the mobile queue's press and release ordering.
func (w *Window) directTouch(id int64, phase hid.TouchAction, x, y float32) {
	if w.scriptedInput {
		return
	}
	p := motionPoint{id: id, x: x, y: y, pressure: 1}
	switch phase {
	case hid.TouchActionDown:
		p.state = hid.StylusActionDown
	case hid.TouchActionMove:
		p.state = hid.StylusActionMove
	case hid.TouchActionUp:
		p.state = hid.StylusActionUp
	case hid.TouchActionCancel:
		p.cancelContact = true
	default:
		return
	}
	w.mobileMotion.enqueue(p)
}

// CaptureTouchDrag is called by UI controls when a press becomes an edit.
// UI managers can run concurrently. The window releases capture at the
// initiating contact's terminal edge, before Touch removes it from slot 0.
func (w *Window) CaptureTouchDrag() {
	if (w.Touch.Pressed() && w.Cursor.Pressed()) || (w.Touch.Held() && w.Cursor.Held()) {
		w.touchDrag.Store(true)
	}
}

type directNavigation struct {
	ids      [2]int64
	center   matrix.Vec2
	span     matrix.Float
	tracking bool
	// Once a pair breaks, remaining fingers cannot start another gesture.
	wait bool
}

// NavigationPosition is in top-left window coordinates. A touch gesture
// does not warp the mouse or affect its position when navigation ends.
func (w *Window) NavigationPosition() matrix.Vec2 {
	if w.Navigation.direct.tracking {
		return w.Navigation.direct.center
	}
	if w.touchDrag.Load() {
		return w.Cursor.ScreenPosition()
	}
	return w.Mouse.ScreenPosition()
}

func (w *Window) NavigationCenteredPosition() matrix.Vec2 {
	if w.Navigation.direct.tracking || w.touchDrag.Load() {
		p := w.NavigationPosition()
		return matrix.Vec2{p[0] - matrix.Float(w.width)/2, matrix.Float(w.height)/2 - p[1]}
	}
	return w.Mouse.CenteredPosition()
}

// prepareDirect runs before UI hit testing. Touch.Pointers also includes
// released contacts for a frame. Never substitute a third finger for one
// of the original pair, including when an ID is reused.
func (n *Navigation) prepareDirect(w *Window) bool {
	d := &n.direct
	points := w.Touch.Pointers
	if d.wait {
		return false
	}
	live := func(p *hid.TouchPointer) bool {
		return p.State != hid.TouchActionUp && p.State != hid.TouchActionCancel
	}
	pair := len(points) >= 2 && live(points[0]) && live(points[1])
	if d.tracking {
		if !pair || points[0].Id != d.ids[0] || points[1].Id != d.ids[1] || w.cursorLocked {
			n.Cancel()
			*d = directNavigation{wait: true}
			w.Cursor.EndTouchPress()
			return false
		}
	} else if !pair || w.touchDrag.Load() || w.cursorLocked || w.Mouse.Held(hid.MouseButtonLeft) || w.Mouse.Held(hid.MouseButtonRight) || w.Mouse.Held(hid.MouseButtonMiddle) {
		return false
	}
	a, b := points[0], points[1]
	p, q := matrix.NewVec2(a.SX, a.SY), matrix.NewVec2(b.SX, b.SY)
	center, span := p.Add(q).Scale(0.5), p.Distance(q)
	first := !d.tracking
	if first {
		*d = directNavigation{tracking: true, ids: [2]int64{a.Id, b.Id}, center: center, span: span}
		n.owner, n.blocked, n.finished = nil, false, false
		n.delta.Alt = w.Keyboard.HasAlt()
	} else if n.active && !n.taken {
		n.Cancel()
	}
	// Capture the target on the first frame, even before any motion.
	n.delta.Direct = true
	n.delta.Anchor = center
	n.delta.Pan = center.Subtract(d.center)
	n.delta.Scale = 1
	if span > 0 && d.span > 0 {
		n.delta.Scale = span / d.span
	}
	d.center, d.span = center, span
	n.taken = false
	n.active = !n.blocked && (first || n.delta.Pan != (matrix.Vec2{}) || n.delta.Scale != 1)
	w.Cursor.NavigateTouch(center, w.height, first && !w.Touch.Pressed())
	wheel := w.Touchpad.Wheel(&w.Mouse)
	w.Mouse.SetScroll(float32(wheel[0]), float32(wheel[1]))
	return true
}
