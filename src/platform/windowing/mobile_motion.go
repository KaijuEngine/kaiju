package windowing

import (
	"kaijuengine.com/platform/hid"
)

// Mobile platforms can deliver a complete tap in one poll. Retain the down position
// for a frame before forwarding motion or release, including on UI buttons.
type mobileMotion struct {
	queue []motionPoint
}

type motionPoint struct {
	id                                int64
	state                             int
	x, y, pressure, distance          float32
	pen, eraser, primary, rejectTouch bool
	cancelContact                     bool
}

func (m *mobileMotion) enqueue(s motionPoint) {
	m.queue = append(m.queue, s)
}

func (m *mobileMotion) cancel() {
	m.queue = m.queue[:0]
	m.enqueue(motionPoint{state: hid.StylusActionNone})
}

func (m *mobileMotion) flush(w *Window) {
	if w.scriptedInput {
		m.queue = m.queue[:0]
		return
	}
	i := 0
	for i < len(m.queue) && m.queue[i].apply(w) {
		i++
	}
	if i > 0 {
		remaining := copy(m.queue, m.queue[i:])
		m.queue = m.queue[:remaining]
	}
}

func (s motionPoint) apply(w *Window) bool {
	t, pen := &w.Touch, &w.Stylus
	height := float32(w.Height())
	if s.cancelContact {
		if s.pen {
			pen.Cancel()
		} else {
			t.CancelPointer(s.id)
		}
		return true
	}
	if s.state == hid.StylusActionNone {
		if len(t.Pointers) != 0 {
			t.Cancel()
		}
		if s.rejectTouch {
			return true
		}
		pen.Cancel()
		return true
	}
	if t.Cancelled() || pen.Cancelled || pen.Released() {
		return false
	}
	if s.pen {
		if pen.Pressed() {
			return false
		}
		switch s.state {
		case hid.StylusActionDown:
			// A palm must not reposition the UI cursor during a pen stroke.
			if len(t.Pointers) != 0 {
				t.Cancel()
				return false
			}
			pen.Eraser, pen.PrimaryButton = s.eraser, s.primary
		case hid.StylusActionMove, hid.StylusActionUp:
			if !pen.Held() {
				return true
			}
		default:
			if pen.Held() || len(t.Pointers) != 0 {
				return true
			}
		}
		pen.Set(s.x, s.y, s.pressure, s.distance, height)
		pen.SetActionState(s.state)
		return true
	}
	if pen.Pressed() || pen.Held() {
		return true
	}
	var pointer *hid.TouchPointer
	for _, p := range t.Pointers {
		if p.Id == s.id {
			pointer = p
			break
		}
	}
	if s.state == hid.StylusActionDown {
		if t.Released() || pointer != nil && (pointer.State == hid.TouchActionUp || pointer.State == hid.TouchActionCancel) {
			return false
		}
		if pointer == nil {
			t.SetDown(s.id, s.x, s.y, height)
		}
	} else if pointer == nil || pointer.State == hid.TouchActionCancel || pointer.State == hid.TouchActionUp {
		// Ignore the tail of a palm or canceled gesture. SetMoved would
		// otherwise synthesize a new press from an unknown contact.
		return true
	} else if pointer.State == hid.TouchActionDown {
		return false
	} else if s.state == hid.StylusActionUp {
		t.SetUp(s.id, s.x, s.y, height)
	} else if s.state == hid.StylusActionMove {
		t.SetMoved(s.id, s.x, s.y, height)
	}
	t.SetPressure(s.id, s.pressure)
	return true
}
