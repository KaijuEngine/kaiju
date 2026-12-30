// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"fmt"
	"runtime"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
)

// ProbeStats reports the last submitted view. BufferBytes is the size of the
// shared allocation. Only the view that uploaded it reports UploadedBytes.
type ProbeStats struct {
	Regions, BufferBytes, UploadedBytes int
	LiveLights, BakedLights             int
	VertexSampling                      bool
}

// UsesVertexProbes selects the same policy for Stage mesh preparation and
// shader dispatch. Explicit overrides allow quality comparisons on one GPU.
func (g *GPUDevice) UsesVertexProbes(cfg lighting.BakedGI) bool {
	if !cfg.Enabled {
		return false
	}
	switch cfg.Sampling {
	case "vertex":
		return true
	case "pixel":
		return false
	}
	return g.PhysicalDevice.Properties.autoVertexProbes(runtime.GOOS, g.Backend())
}

func (p *GPUPhysicalDeviceProperties) autoVertexProbes(platform, backend string) bool {
	if platform == "android" || platform == "js" {
		return true
	}
	if p.DeviceType != gpu_types.PhysicalDeviceTypeIntegratedGpu {
		return false
	}
	// This Iris Xe ran many more vertex than fragment invocations on dense
	// geometry, even without receiver subdivision. Limit the exception to
	// the measured adapter and graphics API.
	if platform == "windows" && backend == BackendVulkan && p.VendorID == 0x8086 && p.DeviceID == 0x46aa {
		return false
	}
	return true
}

// CheckProbeCapacity runs before a view drops its fallback lights.
func (g *GPUDevice) CheckProbeCapacity(field *lighting.ProbeField) error {
	if b, ok := g.LogicalDevice.backend.(interface{ probeLimit() int }); ok && len(field.Words)*4 > b.probeLimit() {
		return fmt.Errorf("probe field requires %d bytes, storage binding limit is %d", len(field.Words)*4, b.probeLimit())
	}
	return nil
}

// SetProbeSamplingDisabled isolates shader cost for matched diagnostic
// captures. It keeps the same live lights, shadows and resident buffers.
func (v *RenderView) SetProbeSamplingDisabled(disabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.probeSamplingDisabled != disabled {
		v.options.probeSamplingDisabled = disabled
		v.options.temporalRevision++
	}
}

func (v *RenderView) ProbeStats() ProbeStats {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.probeStats
}

// SetProbeField installs an immutable, decoded Stage product. The rendering
// thread retains old snapshots until all of their draws have retired.
func (v *RenderView) SetProbeField(field *lighting.ProbeField) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.setProbeFieldLocked(field)
}

func (v *RenderView) setProbeFieldLocked(field *lighting.ProbeField) {
	if v.options.probeField == field {
		return
	}
	v.options.probeField = field
	v.options.temporalRevision++
	v.geometry.shadowRevision++
	v.probeStats = ProbeStats{}
}

// A failed upload should leave the scene drawable. Fall back to the live
// light list on the next snapshot without dropping a newer Stage product.
func (v RenderViewFrame) discardFailedProbes() {
	if view := v.Key(); view != nil {
		view.mutex.Lock()
		defer view.mutex.Unlock()
		if view.options.probeField == v.Options.probeField {
			view.setProbeFieldLocked(nil)
		}
	}
}

func (o *RenderViewOptions) ActiveProbeField() *lighting.ProbeField {
	if o.UIIsolation || o.NativeUI || o.SkyLightOnly || !o.Lighting.BakedGI.Enabled || o.probeField == nil || len(o.probeField.Words) < 4 {
		return nil
	}
	return o.probeField
}

// The screen-space bounce term is clamped to nonnegative in camera_scene.
// Values below zero reserve the same UBO lane for baked diffuse and its
// diagnostics. Strength is validated in [0,16] and defaults to one.
func (v RenderViewFrame) applyProbes(ubo *GlobalShaderData, field *lighting.ProbeField, uploaded int, lights LightsForRender, vertex bool) {
	cfg := v.Options.Lighting.BakedGI
	strength := cfg.Strength
	if strength == 0 {
		strength = 1
	}
	switch cfg.Debug {
	case "gi":
		strength += 32
	case "coverage":
		strength += 64
	}
	if vertex {
		strength += 128 // vertexProbeMode in baked_probes.glsl
	}
	ubo.SceneIndirect[2] = -strength
	if v.Options.probeSamplingDisabled {
		ubo.SceneIndirect[2] = 0
	}
	v.View.mutex.Lock()
	v.View.probeStats = ProbeStats{Regions: int(field.Words[0]), BufferBytes: len(field.Words) * 4, UploadedBytes: uploaded, LiveLights: len(lights.Lights), BakedLights: lights.BakedCount, VertexSampling: vertex && !v.Options.probeSamplingDisabled}
	v.View.mutex.Unlock()
}

func probeBytes(f *lighting.ProbeField) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(f.Words))), len(f.Words)*4)
}

type residentProbeField struct {
	field *lighting.ProbeField
	block *geometryBlock
	refs  int
}

func (g *GPUDevice) releaseProbeField(state *globalUniformBufferSet, deferFree bool) {
	p := state.probes
	if p == nil {
		return
	}
	state.probes = nil
	p.refs--
	if p.refs != 0 {
		return
	}
	delete(g.probeBuffers, p.field)
	if deferFree {
		g.LogicalDevice.retireGeometryBlock(p.block)
	} else {
		p.block.destroy(g)
	}
	g.invalidateDescriptorCache()
}

func (g *GPUDevice) prepareProbeField(state *globalUniformBufferSet, view RenderViewFrame) error {
	field := view.Options.ActiveProbeField()
	if state.probes != nil && state.probes.field != field {
		g.releaseProbeField(state, true)
		if v := view.Key(); v != nil {
			v.mutex.Lock()
			v.probeStats = ProbeStats{}
			v.mutex.Unlock()
		}
	}
	if field == nil {
		return nil
	}
	uploaded := 0
	if state.probes == nil {
		p := g.probeBuffers[field]
		if p == nil {
			size := len(field.Words) * 4
			if size > int(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
				return fmt.Errorf("baked GI field exceeds storage buffer limit (%d bytes)", size)
			}
			block := newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit)
			if block == nil {
				return fmt.Errorf("cannot allocate %d bytes for baked GI", size)
			}
			uploaded = copy(block.mapped, probeBytes(field))
			if g.probeBuffers == nil {
				g.probeBuffers = make(map[*lighting.ProbeField]*residentProbeField)
			}
			p = &residentProbeField{field: field, block: block}
			g.probeBuffers[field] = p
		}
		p.refs++
		state.probes = p
	}
	view.applyProbes((*GlobalShaderData)(state.mapped[g.Painter.currentFrame]), field, uploaded, state.localSources, g.UsesVertexProbes(view.Options.Lighting.BakedGI))
	return nil
}
