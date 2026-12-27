package windowing

import (
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// NavigationDelta is intended for view navigation. Gameplay can read the
// ordered native samples instead, including simultaneous or discrete gestures.
type NavigationDelta struct {
	Pan, Anchor matrix.Vec2
	Scale       matrix.Float
	Alt         bool
	Direct      bool // Anchor follows the fingers, unlike the stationary touchpad pointer.
}

// BeforePan returns the previous local midpoint for views that zoom first.
// Views that pan first zoom at the current midpoint instead.
func (g NavigationDelta) BeforePan(local matrix.Vec2) matrix.Vec2 {
	if g.Direct {
		return local.Subtract(g.Pan)
	}
	return local
}

// ScrollMode only resolves input whose physical source is unknown.
type ScrollMode string

const (
	ScrollAutomatic ScrollMode = ""
	PreferTouchpad  ScrollMode = "touchpad"
	PreferMouse     ScrollMode = "mouse"
)

// Navigation is opt-in. The first eligible hit target takes a sequence and
// subsequent updates (including inertia) cannot spill into a different view.
type Navigation struct {
	// A nil mode callback leaves legacy wheel delivery untouched.
	Mode                             func() ScrollMode
	direct                           directNavigation
	delta                            NavigationDelta
	last                             time.Time
	owner                            any
	active, taken, finished, blocked bool
	unphased                         bool
	id                               uint64
}

func (n *Navigation) DirectPending() bool { return n.direct.tracking && n.Pending() }

func (n *Navigation) Pending() bool { return n.active && !n.taken && !n.blocked }

// Owner is the captured view. A destroyed view must stop taking updates.
func (n *Navigation) Owner() any { return n.owner }

func (n *Navigation) Owns(target any) bool { return n.owner == target }

func (n *Navigation) Take(target any, inside bool) (NavigationDelta, bool) {
	if n.Pending() && target != nil && (n.owner == target || n.owner == nil && inside) {
		n.owner = target
		n.taken = true
		return n.delta, true
	}
	return NavigationDelta{Scale: 1}, false
}

func (n *Navigation) Cancel() {
	n.owner = nil
	n.active = false
	n.blocked = true
	n.finished = true
}

func (w *Window) PrepareNavigation() {
	n := &w.Navigation
	if n.Mode == nil {
		return
	}
	if !n.prepareDirect(w) {
		n.prepare(w, time.Now())
	}
}

func (n *Navigation) prepare(w *Window, now time.Time) {
	// Drop remaining motion if the previous owner vanished or was blocked.
	if n.active && !n.taken {
		n.Cancel()
	}
	n.active, n.taken = false, false
	n.delta.Direct = false
	n.delta.Pan = matrix.Vec2{}
	n.delta.Scale = 1
	m := &w.Mouse
	mode := n.Mode()
	wheel := w.Touchpad.Wheel(m)
	// UI readers must never also apply a gesture's compatibility wheel values.

	start := func(id uint64, anchor matrix.Vec2, alt bool) {
		n.id = id
		n.delta.Anchor = anchor
		n.delta.Alt = alt
		n.owner = nil
		n.blocked = false
		n.finished = false
	}
	const burst = 160 * time.Millisecond
	for e := range w.Touchpad.Events() {
		// A phased, precise scroll can also originate from a mouse.
		if mode == PreferMouse && e.Source == hid.SourceUnknown && e.Fields&hid.GesturePan != 0 {
			wheel.AddAssign(e.Wheel)
			continue
		}
		if e.Phase == hid.GestureCancel {
			n.Cancel()
			n.finished = true
			continue
		}
		if e.Fields&hid.GestureSwipe != 0 {
			continue
		}
		if !e.Momentum && (e.Phase == hid.GestureBegin || n.last.IsZero() || e.Phase == hid.GestureDiscrete && (n.finished || now.Sub(n.last) > burst)) {
			start(e.ID, e.Position, e.Modifiers.Alt)
		}
		if e.Momentum && n.owner == nil {
			continue
		}
		n.last = now
		n.unphased = e.Phase == hid.GestureDiscrete
		if e.Phase == hid.GestureEnd {
			n.finished = true
		}
		if e.Fields&hid.GesturePan != 0 {
			n.delta.Pan.AddAssign(e.Pan)
		}
		if e.Fields&hid.GesturePinch != 0 {
			n.delta.Scale *= e.Scale
		}
	}
	if mode == PreferTouchpad && wheel != (matrix.Vec2{}) {
		if n.id != 0 || n.last.IsZero() || now.Sub(n.last) > burst || n.finished {
			start(0, m.ScreenPosition(), w.Keyboard.HasAlt())
		}
		n.last = now
		n.unphased = true
		n.delta.Pan.AddAssign(matrix.Vec2{-wheel[0] * 40, wheel[1] * 40})
		wheel = matrix.Vec2{}
	}
	m.SetScroll(float32(wheel[0]), float32(wheel[1]))
	if w.cursorLocked || m.Held(hid.MouseButtonLeft) || m.Held(hid.MouseButtonRight) || m.Held(hid.MouseButtonMiddle) {
		n.Cancel()
		return
	}
	n.active = !n.blocked && (n.delta.Pan != (matrix.Vec2{}) || n.delta.Scale != 1)
	if !n.active && now.Sub(n.last) > burst && (n.finished || n.unphased) {
		n.owner = nil
	}
}
