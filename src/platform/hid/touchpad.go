package hid

import (
	"iter"

	"kaijuengine.com/matrix"
)

// GestureFields distinguishes absent measurements from zero. A single native
// transform may carry pan, magnification and rotation at the same time.
type GestureFields uint16

const (
	GesturePan GestureFields = 1 << iota
	GesturePinch
	GestureRotate
	GestureSwipe
	GesturePosition
	GestureMomentum
	GestureLifecycle
)

// GesturePhase identifies the lifetime of a native sequence.
type GesturePhase uint8

const (
	GestureDiscrete GesturePhase = iota // no native sequence information
	GestureBegin
	GestureUpdate
	GestureEnd
	GestureCancel
)

type GestureSource uint8

const (
	SourceUnknown GestureSource = iota
	SourceTouchpad
)

type GestureModifiers struct{ Alt, Ctrl, Shift, Meta bool }

// GestureEvent is a snapshot in window coordinates (+X right, +Y down).
// Pan is content motion, Scale a multiplicative ratio, Rotation CCW radians,
// and Swipe a direction. An ID is scoped to the window and native stream.
type GestureEvent struct {
	ID            uint64
	Phase         GesturePhase
	Source        GestureSource
	Fields        GestureFields
	Position, Pan matrix.Vec2
	// Wheel is the compatibility scroll projection in native wheel units.
	Wheel           matrix.Vec2
	Scale, Rotation matrix.Float
	Swipe           matrix.Vec2
	Modifiers       GestureModifiers
	Momentum        bool
}

// GestureCapabilities describes the backend. Available means the backend
// can deliver the field, not that the OS will release a particular shortcut.
type GestureCapabilities struct{ Available, Unavailable GestureFields }

type Touchpad struct {
	caps      GestureCapabilities
	events    []GestureEvent
	active    map[uint64]GestureEvent
	projected matrix.Vec2
}

func (p *Touchpad) Capabilities() GestureCapabilities { return p.caps }

func (p *Touchpad) SetCapabilities(c GestureCapabilities) { p.caps = c }

// Events iterates by value. The snapshot expires at Window.EndUpdate.
func (p *Touchpad) Events() iter.Seq[GestureEvent] {
	return func(yield func(GestureEvent) bool) {
		for _, e := range p.events {
			if !yield(e) {
				return
			}
		}
	}
}

func finiteGesture(n matrix.Float) bool { return !matrix.IsNaN(n) && !matrix.IsInf(n, 0) }

func (e GestureEvent) Valid() bool {
	if e.Phase > GestureCancel || e.Source > SourceTouchpad || e.Fields & ^(GesturePan|GesturePinch|GestureSwipe|GestureRotate|GesturePosition) != 0 || e.Fields&GesturePinch != 0 && e.Scale <= 0 {
		return false
	}
	for _, v := range [...]matrix.Float{e.Pan[0], e.Pan[1], e.Scale, e.Rotation, e.Swipe[0], e.Swipe[1], e.Position[0], e.Position[1]} {
		if !finiteGesture(v) {
			return false
		}
	}
	return true
}

// Push is for input producers, before the frame is sampled. projection is
// the legacy scroll contribution already added to Mouse, in wheel units.
func (p *Touchpad) Push(e GestureEvent, projection matrix.Vec2) bool {
	if !e.Valid() {
		return false
	}
	if e.Fields&GesturePinch == 0 {
		e.Scale = 1
	}
	switch e.Phase {
	case GestureBegin, GestureUpdate:
		if p.active == nil {
			p.active = make(map[uint64]GestureEvent)
		}
		p.active[e.ID] = e
	case GestureCancel, GestureEnd:
		delete(p.active, e.ID)
	}
	e.Wheel = projection
	p.events = append(p.events, e)
	p.projected.AddAssign(projection)
	return true
}

// Wheel returns independent wheel motion, excluding gesture compatibility events.
func (p *Touchpad) Wheel(m *Mouse) matrix.Vec2 { return m.Scroll().Subtract(p.projected) }

func (p *Touchpad) EndUpdate() {
	p.events = p.events[:0]
	p.projected = matrix.Vec2{}
}

func (p *Touchpad) Reset() {
	p.EndUpdate()
	p.CancelAll()
}

// CancelAll appends cancellation edges without discarding unrelated wheel
// events, for example when a device is unplugged during a polling pass.
func (p *Touchpad) CancelAll() {
	for id, e := range p.active {
		p.Push(GestureEvent{ID: id, Source: e.Source, Phase: GestureCancel}, matrix.Vec2{})
	}
}

// Pan sums the content displacement in window units for this update.
func (p *Touchpad) Pan() (v matrix.Vec2) {
	for _, e := range p.events {
		if e.Fields&GesturePan != 0 && e.Phase != GestureCancel {
			v.AddAssign(e.Pan)
		}
	}
	return
}

// Pinch multiplies incremental scale factors and returns 1 when idle.
func (p *Touchpad) Pinch() matrix.Float {
	v := matrix.Float(1)
	for _, e := range p.events {
		if e.Fields&GesturePinch != 0 && e.Phase != GestureCancel {
			v *= e.Scale
		}
	}
	return v
}

// Rotation returns the total counterclockwise angle in radians.
func (p *Touchpad) Rotation() (v matrix.Float) {
	for _, e := range p.events {
		if e.Fields&GestureRotate != 0 && e.Phase != GestureCancel {
			v += e.Rotation
		}
	}
	return
}

func GestureControls() []string {
	return []string{"pan_x", "pan_y", "pinch", "rotate", "swipe_left", "swipe_right", "swipe_up", "swipe_down"}
}

// Continuous controls express 100 pixels, one octave, or one turn as 1.
// Swipes are digital pulses, independent of the number of native updates.
func (p *Touchpad) action(name string, momentum bool) (v matrix.Float, tap bool) {
	if p == nil {
		return
	}
	for _, e := range p.events {
		if e.Phase == GestureCancel || e.Momentum && !momentum {
			continue
		}
		switch name {
		case "pan_x", "pan_y":
			if e.Fields&GesturePan != 0 {
				i := 0
				if name == "pan_y" {
					i = 1
				}
				v += e.Pan[i] / 100
			}
		case "pinch":
			if e.Fields&GesturePinch != 0 {
				v += matrix.Log2(e.Scale)
			}
		case "rotate":
			if e.Fields&GestureRotate != 0 {
				v += e.Rotation / (matrix.Deg2Rad(360))
			}
		default:
			if e.Fields&GestureSwipe == 0 || (e.Phase != GestureEnd && e.Phase != GestureDiscrete) {
				continue
			}
			x, y := e.Swipe[0], e.Swipe[1]
			if matrix.Abs(x) >= matrix.Abs(y) {
				tap = tap || name == "swipe_left" && x < 0 || name == "swipe_right" && x > 0
			} else {
				tap = tap || name == "swipe_up" && y < 0 || name == "swipe_down" && y > 0
			}
		}
	}
	return
}
