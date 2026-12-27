//go:build darwin && !ios

package windowing

import (
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

const nsTouchTypeDirect = 0

// NSTouch instances change on each event. Retain the native identity only
// on the AppKit thread and compare it using NSObject equality.
func (s *cocoaWindow) clearTouches() {
	for _, identity := range s.touchIDs {
		send(identity, "release")
	}
	clear(s.touchIDs)
}

// Both AppKit mouse events and window bounds use points, including on Retina.
func cocoaContact(id int64, phase hid.TouchAction, x, y, height float64) cocoaEvent {
	return cocoaEvent{kind: cocoaTouch, touchID: id, touchPhase: phase, dx: float32(x), dy: float32(height - y)}
}

func (s *cocoaWindow) captureTouches(e uintptr) {
	set := send(e, "touchesMatchingPhase:inView:", ^uintptr(0), s.view)
	items := send(set, "objectEnumerator")
	height := dynlib.Rect(s.view, "bounds")[3]
	for t := send(items, "nextObject"); t != 0; t = send(items, "nextObject") {
		if send(t, "type") != nsTouchTypeDirect {
			continue
		} // NSTouchTypeDirect
		var phase hid.TouchAction
		switch send(t, "phase") {
		case 1:
			phase = hid.TouchActionDown
		case 2:
			phase = hid.TouchActionMove
		case 8:
			phase = hid.TouchActionUp
		case 16:
			phase = hid.TouchActionCancel
		default:
			continue // stationary
		}
		identity := send(t, "identity")
		var id int64
		for key, other := range s.touchIDs {
			if byte(send(other, "isEqual:", identity)) != 0 {
				id = key
				break
			}
		}
		if id == 0 {
			if phase != hid.TouchActionDown || identity == 0 {
				continue
			}
			if s.touchIDs == nil {
				s.touchIDs = make(map[int64]uintptr)
			}
			s.nextTouch++
			id = s.nextTouch
			s.touchIDs[id] = send(identity, "retain")
		}
		p := dynlib.FloatMessage(t, "locationInView:", [4]float64{}, s.view).Returned
		s.events = append(s.events, cocoaContact(id, phase, p[0], p[1], height))
		if phase == hid.TouchActionUp || phase == hid.TouchActionCancel {
			send(s.touchIDs[id], "release")
			delete(s.touchIDs, id)
		}
	}
}
