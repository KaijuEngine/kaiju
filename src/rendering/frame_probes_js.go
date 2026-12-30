// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"syscall/js"

	"kaijuengine.com/rendering/lighting"
)

func (b *webGPU) probeLimit() int {
	return b.device.Get("limits").Get("maxStorageBufferBindingSize").Int()
}

type webProbeBuffer struct {
	buffer js.Value
	used   uint64
}

// Immutable fields can be shared across views. Retire an unused field on
// the following frame, after all passes referencing it have been submitted.
type webProbes struct {
	resident map[*lighting.ProbeField]*webProbeBuffer
	current  *webProbeBuffer
	empty    webProbeBuffer
	frame    uint64
}

func (s *webProbes) begin() {
	s.current = nil
	for field, p := range s.resident {
		if p.used != s.frame {
			p.buffer.Call("destroy")
			delete(s.resident, field)
		}
	}
	s.frame++
}

func (s *webProbes) close() {
	for _, p := range s.resident {
		p.buffer.Call("destroy")
	}
	if s.empty.buffer.Truthy() {
		s.empty.buffer.Call("destroy")
	}
	*s = webProbes{}
}

func (s *webProbes) binding(b *webGPU) *webProbeBuffer {
	if s.current != nil {
		return s.current
	}
	if !s.empty.buffer.Truthy() {
		s.empty.buffer = b.buffer(make([]byte, 16), 128)
	}
	return &s.empty
}

func (s *webProbes) prepare(b *webGPU, device *GPUDevice, v RenderViewFrame, u *GlobalShaderData, lights LightsForRender) {
	s.current = nil
	field := v.Options.ActiveProbeField()
	if field == nil {
		if view := v.Key(); view != nil {
			view.mutex.Lock()
			view.probeStats = ProbeStats{}
			view.mutex.Unlock()
		}
		return
	}
	p := s.resident[field]
	uploaded := 0
	if p == nil {
		if s.resident == nil {
			s.resident = make(map[*lighting.ProbeField]*webProbeBuffer)
		}
		raw := probeBytes(field)
		p = &webProbeBuffer{buffer: b.buffer(raw, 128)}
		uploaded = len(raw)
		s.resident[field] = p
	}
	p.used = s.frame
	s.current = p
	v.applyProbes(u, field, uploaded, lights, device.UsesVertexProbes(v.Options.Lighting.BakedGI))
}
