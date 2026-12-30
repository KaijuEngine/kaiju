//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/lighting"
)

type directSkylight struct {
	probes       map[*lighting.ProbeField]*directProbes
	activeProbes *d3d12.SkyField
	views        map[*RenderView]*directSkyView
	current      *d3d12.SkyField
	frame        uint64
}

type directSkyView struct {
	field *d3d12.SkyField
	world skyCache
	slot  skySlot
	words []uint32
	used  bool
}

type directProbes struct {
	buffer *d3d12.SkyField
	used   bool
}

func (b *direct3D) prepareProbes(view RenderViewFrame, u *GlobalShaderData, lights LightsForRender, vertex bool) error {
	s := &b.skylight
	s.activeProbes = nil
	field := view.Options.ActiveProbeField()
	if field == nil {
		return nil
	}
	p := s.probes[field]
	uploaded := 0
	if p == nil {
		raw := probeBytes(field)
		buffer, err := b.NewSkyField(len(raw), true)
		if err != nil {
			return err
		}
		if err = b.UpdateSky(buffer, raw, 0); err != nil {
			buffer.Close()
			return err
		}
		p = &directProbes{buffer: buffer}
		if s.probes == nil {
			s.probes = make(map[*lighting.ProbeField]*directProbes)
		}
		s.probes[field] = p
		uploaded = len(raw)
	}
	s.activeProbes, p.used = p.buffer, true
	view.applyProbes(u, field, uploaded, lights, vertex)
	return nil
}

func (s *directSkylight) reset() {
	for f, p := range s.probes {
		if !p.used {
			p.buffer.Close()
			delete(s.probes, f)
		}
		p.used = false
	}
	s.frame++
	for key, v := range s.views {
		if !v.used {
			v.field.Close()
			delete(s.views, key)
		}
		v.used = false
	}
}

// One persistent field per view is sufficient with a single frame in flight.
func (b *direct3D) prepareSkyField(view RenderViewFrame, u *GlobalShaderData) error {
	s := &b.skylight
	s.current = nil
	v := view.Key()
	if v == nil {
		return nil
	}
	cfg, bake := view.Options.Lighting.Skylight, view.Options.skyBake
	if !cfg.Active() || view.Options.UIIsolation || cfg.Mode == "baked" && !bake.Matches(cfg) {
		if s.views[v] != nil {
			v.mutex.Lock()
			v.skyStats = SkylightStats{}
			v.mutex.Unlock()
		}
		return nil
	}
	stats := SkylightStats{Baked: cfg.Mode == "baked", Probes: cfg.Cells(), BufferBytes: cfg.SlotBytes()}
	if s.views == nil {
		s.views = make(map[*RenderView]*directSkyView)
	}
	sky := s.views[v]
	if sky == nil || len(sky.words)*4 != stats.BufferBytes || (sky.slot.density == nil) != stats.Baked {
		field, err := b.NewSkyField(stats.BufferBytes, stats.Baked)
		if err != nil {
			return err
		}
		if sky != nil {
			sky.field.Close()
		}
		sky = &directSkyView{field: field, words: make([]uint32, stats.BufferBytes/4)}
		if !stats.Baked {
			sky.slot.density = make([]uint32, cfg.Cells())
		}
		s.views[v] = sky
	}
	sky.used = true
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&sky.words[0])), stats.BufferBytes)
	slot := &sky.slot
	if stats.Baked {
		if slot.bake != bake {
			copy(raw[64:], bake.Probes)
			if err := b.UpdateSky(sky.field, raw, 0); err != nil {
				return err
			}
			slot.bake = bake
			stats.UploadedBytes = len(raw)
			for i := range slot.grids {
				slot.grids[i] = cfg.Grid(bake.Center, i)
			}
		}
	} else {
		eye := matrix.Vec3{u.CameraPosition[0], u.CameraPosition[1], u.CameraPosition[2]}
		sky.world.update(&v.skyScene, eye, cfg, s.frame, view.Options.skyVersion)
		if slot.revision != sky.world.revision {
			if groups := sky.world.packSkyUpdate(slot, sky.words, &stats); groups > 0 {
				if err := b.UpdateSky(sky.field, raw, groups); err != nil {
					slot.grids = [2]lighting.Grid{}
					return err
				}
				stats.UploadedBytes = 64 + 4*stats.Probes
			}
			slot.revision = sky.world.revision
		}
	}
	slot.applySkylight(u, cfg)
	s.current = sky.field
	v.mutex.Lock()
	v.skyStats = stats
	if b.timing != nil {
		b.timing.active.sky = stats
	}
	v.mutex.Unlock()
	return nil
}
