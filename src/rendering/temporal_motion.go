package rendering

import "kaijuengine.com/matrix"

// Six bits in the standard position attachment identify explicitly tracked
// rigid instances. Zero is camera-only reprojection. Slot 63 is reactive.
const TemporalMotionSlots = 63

type temporalInstance struct {
	owner *ShaderDataBase
	model matrix.Mat4
	slot  uint32
}

// Snapshot on the capture thread. The render thread only compares the
// identity, never dereferences it or reads a live transform.
func (s *DrawInstanceViewState) captureTemporalMotion(enabled bool) {
	instances := s.frameData.motion
	clear(instances)
	instances = instances[:0]
	if enabled {
		for _, inst := range s.visible {
			if mover, ok := inst.(interface{ TemporalMotionSlot() uint32 }); ok {
				if slot := mover.TemporalMotionSlot(); slot > 0 && slot < TemporalMotionSlots {
					base := inst.Base()
					instances = append(instances, temporalInstance{base, base.Model(), slot})
				}
			}
		}
	}
	s.frameData.motion = instances
}

type temporalMotion struct {
	previous, current [TemporalMotionSlots]temporalInstance
	transforms        [TemporalMotionSlots]matrix.Mat4
	used              uint32
	hadPrevious       bool
}

func (m *temporalMotion) submit(valid bool) {
	if valid && m.used != 0 {
		m.previous = m.current
		m.hadPrevious = true
	} else if m.hadPrevious {
		clear(m.previous[:])
		m.hadPrevious = false
	}
}

func (m *temporalMotion) begin() {
	if m.used != 0 {
		clear(m.current[:])
		m.used = 0
	}
}

func (m *temporalMotion) add(items []temporalInstance) {
	for _, item := range items {
		slot := item.slot
		if m.current[slot].slot != 0 && m.current[slot].owner != item.owner {
			// A collision must not reproject a surface from the wrong instance.
			item.owner = nil
		}
		m.current[slot] = item
		m.used = max(m.used, slot+1)
	}
}

// Map the current world position to the previous clip position. A zero
// matrix yields w=0, rejecting new, ambiguous or non-invertible transforms.
func (m *temporalMotion) resolve(previousVP matrix.Mat4) {
	for i := uint32(1); i < m.used; i++ {
		prev, cur := &m.previous[i], &m.current[i]
		m.transforms[i] = matrix.Mat4{}
		if cur.owner == nil || prev.owner != cur.owner {
			continue
		}
		inv := cur.model
		inv.Inverse()
		clip := matrix.Mat4Multiply(matrix.Mat4Multiply(inv, prev.model), previousVP)
		finite := true
		for _, v := range clip {
			if !(matrix.Abs(v) <= matrix.FloatMax) {
				finite = false
				break
			}
		}
		if finite {
			m.transforms[i] = clip
		}
	}
}
