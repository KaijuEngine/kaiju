package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// SetStaticShadowCache allows a stationary view to reuse its directional
// shadow maps. Mesh buffers, shaders and opacity textures must be immutable
// between invalidations. Camera, caster instance and residency changes are
// tracked automatically. Animated vertex shaders should leave caching off.
func (v *RenderView) SetStaticShadowCache(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.geometry.staticShadows != enabled {
		v.geometry.staticShadows = enabled
		v.geometry.shadowRevision++
	}
}

// InvalidateStaticShadows must be called after an in-place edit to a cached
// caster resource, for example an alpha texture updated under the same handle.
func (v *RenderView) InvalidateStaticShadows() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.geometry.shadowRevision++
}

// A render pass owns one stored depth image across all views and frame slots.
// Only its most recent writer can reuse it.
type staticShadowKey struct {
	view                             *RenderView
	revision, descriptors, evictions uint64
	layer                            RenderLayerMask
	light                            int32
	matrix                           matrix.Mat4
	projection                       geometryProjection
	settings                         vg.Settings
	casters                          DescriptorWriteSignature
}

type staticShadowEntry struct {
	key    staticShadowKey
	frame  uint64
	stable int
}

func (e *staticShadowEntry) reuse(key staticShadowKey, frame uint64) bool {
	// Populate all slots and wait for a complete round of asynchronous
	// page-request feedback before trusting the stored map.
	if e.frame+1 != frame || e.key != key {
		e.key, e.stable = key, 0
	}
	e.frame = frame
	if e.stable < maxFramesInFlight {
		e.stable++
		return false
	}
	return true
}

func (g *GPUDevice) drawShadow(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender, light int32, cascade int) bool {
	s := &g.passes
	entry := &s.shadowCache[cascade]
	key, ok := g.staticShadowKey(view, pass, lights, light, cascade)
	if ok && entry.reuse(key, g.geometry.frame) {
		return true
	}
	before := len(g.Painter.writtenCommands)
	s.shadowFailed = false
	g.DrawView(pass.renderPass, pass.draws, lights, s.shadows[:], view, view.LayerMask())
	if !ok || s.shadowFailed || len(g.Painter.writtenCommands) == before {
		*entry = staticShadowEntry{}
	}
	return false
}

func (g *GPUDevice) staticShadowKey(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender, light int32, cascade int) (staticShadowKey, bool) {
	v := view.Key()
	if v == nil {
		return staticShadowKey{}, false
	}
	v.mutex.RLock()
	enabled := v.geometry.staticShadows && !v.geometry.frozen && v.geometry.mode == GeometryShaded
	revision, projection := v.geometry.shadowRevision, v.geometry.projection
	v.mutex.RUnlock()
	p := &g.geometry
	if !enabled || p.uploaded != 0 || len(p.reads) != 0 || len(p.queue) != 0 || light < 0 || !g.passes.shadows[cascade].IsValid() {
		return staticShadowKey{}, false
	}
	key := staticShadowKey{view: v, revision: revision, projection: projection, layer: view.LayerMask(),
		light: light, matrix: lights.Lights[light].lightSpaceMatrix[cascade], descriptors: g.descriptorGeneration,
		settings: p.settings, evictions: p.evictions, casters: NewDescriptorWriteSignature()}
	sig := &key.casters
	sig.AddHandle(g.passes.shadows[cascade].View.GpuHandle)
	sig.AddInt(int(view.Options.ViewMode))
	for i := range pass.draws {
		draw := &pass.draws[i]
		for j := range draw.instanceGroups {
			group := &draw.instanceGroups[j]
			if !group.MatchesLayer(key.layer) || group.destroyed {
				continue
			}
			state := group.viewStates[v]
			if !group.IsReady() || state == nil || !state.frameData.ready || len(state.frameData.bound) != 0 ||
				(len(state.geometry.indirect) != 0 && state.geometry.gpuStats.PendingPages != 0) {
				return staticShadowKey{}, false
			}
			// Capture compares packed model, light and opacity bytes even if
			// the source has no Transform or dirty flag. Don't hash them again.
			sig.AddPointer(unsafe.Pointer(state))
			sig.AddUint64(state.frameData.revision)
			sig.AddPointer(unsafe.Pointer(group.static))
			sig.AddHandle(group.Mesh.MeshId.vertexBuffer.GpuHandle)
			sig.AddHandle(group.Mesh.MeshId.indexBuffer.GpuHandle)
			sig.AddInt(int(group.Mesh.MeshId.indexCount))
			mat := group.MaterialInstance
			if mat.Shader == nil || !mat.Shader.RenderId.IsValid() {
				return staticShadowKey{}, false
			}
			sig.AddHandle(mat.Shader.RenderId.graphicsPipeline.GpuHandle)
			for _, tex := range mat.Textures {
				if tex == nil || !tex.TextureId.IsValid() {
					return staticShadowKey{}, false
				}
				addTextureIdToDescriptorSignature(sig, &tex.TextureId)
			}
		}
	}
	return key, true
}
