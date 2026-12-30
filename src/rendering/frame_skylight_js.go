// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/matrix"
	"syscall/js"
)

// Probe density and damage tracking are shared with native. The output
// half of the buffer stays resident and is updated only over dirty volumes.
type webSkyBuffer struct {
	revision uint64
	field    js.Value
	bind     js.Value
	world    skyCache
	slot     skySlot
	words    []uint32
	used     uint64
}

type webSkylight struct {
	frame    uint64
	views    map[*RenderView]*webSkyBuffer
	current  *webSkyBuffer
	empty    webSkyBuffer
	pipeline js.Value
}

func (s *webSkylight) begin() {
	for key, f := range s.views {
		if f.used != s.frame {
			f.field.Call("destroy")
			delete(s.views, key)
		}
	}
	s.frame++
}

func (s *webSkylight) close() {
	for _, f := range s.views {
		f.field.Call("destroy")
	}
	if s.empty.field.Truthy() {
		s.empty.field.Call("destroy")
	}
}

func (s *webSkylight) prepare(b *webGPU, view RenderViewFrame, u *GlobalShaderData) {
	v := view.Key()
	cfg, bake := view.Options.Lighting.Skylight, view.Options.skyBake
	if v == nil || !cfg.Active() || view.Options.UIIsolation || cfg.Mode == "baked" && !bake.Matches(cfg) {
		if !s.empty.field.Truthy() {
			s.empty.field = b.buffer(make([]byte, 16), 128)
		}
		s.current = &s.empty
		if v != nil && s.views[v] != nil {
			v.mutex.Lock()
			v.skyStats = SkylightStats{}
			v.mutex.Unlock()
		}
		return
	}
	if s.views == nil {
		s.views = make(map[*RenderView]*webSkyBuffer)
	}
	stats := SkylightStats{Baked: cfg.Mode == "baked", Probes: cfg.Cells(), BufferBytes: cfg.SlotBytes()}
	sky := s.views[v]
	if sky == nil || len(sky.words)*4 != stats.BufferBytes || (sky.slot.density == nil) != stats.Baked {
		if sky != nil {
			sky.field.Call("destroy")
		}
		sky = &webSkyBuffer{words: make([]uint32, stats.BufferBytes/4)}
		sky.field = b.device.Call("createBuffer", webDict{"size": stats.BufferBytes, "usage": 128 | 8})
		if !stats.Baked {
			sky.slot.density = make([]uint32, stats.Probes)
			if !s.pipeline.Truthy() {
				mod := b.device.Call("createShaderModule", webDict{"code": webSkySolve, "label": "sky visibility"})
				s.pipeline = b.device.Call("createComputePipeline", webDict{"layout": "auto", "compute": webDict{"module": mod, "entryPoint": "main"}})
			}
			sky.bind = b.device.Call("createBindGroup", webDict{"layout": s.pipeline.Call("getBindGroupLayout", 0), "entries": []any{webEntry(0, webDict{"buffer": sky.field})}})
		}
		s.views[v] = sky
	}
	sky.used = s.frame
	s.current = sky
	slot := &sky.slot
	if stats.Baked {
		if slot.bake != bake {
			b.queue.Call("writeBuffer", sky.field, 64, webArray(bake.Probes))
			slot.bake = bake
			stats.UploadedBytes = len(bake.Probes)
			for i := range slot.grids {
				slot.grids[i] = cfg.Grid(bake.Center, i)
			}
		}
	} else {
		eye := matrix.Vec3{u.CameraPosition[0], u.CameraPosition[1], u.CameraPosition[2]}
		sky.world.update(&v.skyScene, eye, cfg, s.frame, view.Options.skyVersion)
		if slot.revision != sky.world.revision {
			if groups := sky.world.packSkyUpdate(slot, sky.words, &stats); groups > 0 {
				b.writeBuffer(sky.field, webBytes(sky.words[:16]))
				start := 16 + stats.Probes
				b.queue.Call("writeBuffer", sky.field, 4*start, webArray(webBytes(sky.words[start:])))
				stats.UploadedBytes = 64 + 4*stats.Probes
				pass := b.encoder.Call("beginComputePass")
				pass.Call("setPipeline", s.pipeline)
				pass.Call("setBindGroup", 0, sky.bind)
				pass.Call("dispatchWorkgroups", groups, 2, 1)
				pass.Call("end")
			}
			slot.revision = sky.world.revision
		}
	}
	if stats.UploadedBytes != 0 {
		sky.revision++
	}
	slot.applySkylight(u, cfg)
	v.mutex.Lock()
	v.skyStats = stats
	v.mutex.Unlock()
}
