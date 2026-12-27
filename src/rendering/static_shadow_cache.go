package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// SetStaticShadowCache allows a view to reuse its directional
// shadow maps. Mesh buffers, shaders and opacity textures must be immutable
// between invalidations. Camera, caster instance and residency changes are
// tracked automatically. For shader animation invalidate the swept bounds
// every frame or disable caching when conservative bounds are unavailable.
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
	direct                           bool
	ring                             bool
	paged                            bool
	refining                         bool
	view                             *RenderView
	revision, descriptors, evictions uint64
	layer                            RenderLayerMask
	light                            int32
	matrix                           matrix.Mat4
	projection                       geometryProjection
	settings                         vg.Settings
	casters                          DescriptorWriteSignature
	membership                       DescriptorWriteSignature
	instances                        DescriptorWriteSignature
	boundsRevision                   uint64
}

// Once warmed, an integer page shift changes coverage without changing
// depth or LOD in the overlap. Pending residency and caster changes are
// checked by staticShadowKey before every reuse decision.
func (e *staticShadowEntry) update(key staticShadowKey, frame uint64) (bool, shadowUpdate) {
	if key.paged && e.frame+1 == frame {
		if e.stable < maxFramesInFlight {
			// A full redraw still warms a slot if the camera crossed a page
			// boundary. Keep the streak only for a compatible translation.
			if !key.refining && shadowStrip(e.key, key).w != 0 {
				e.key = key
			}
			e.reuse(key, frame)
			return false, shadowUpdate{}
		}
		old := e.key
		old.refining = key.refining
		if old == key {
			e.key, e.frame = key, frame
			return !key.refining, shadowUpdate{}
		}
		// A change of camera grid alone does not make the fenced draw
		// streams cold. Redraw once if the overlap cannot be translated.
		compatible := old
		compatible.matrix, compatible.projection.eye = key.matrix, key.projection.eye
		if compatible == key {
			e.key, e.frame = key, frame
			if !key.refining {
				return false, shadowStrip(old, key)
			}
			return false, shadowUpdate{}
		}
	}
	return e.reuse(key, frame) && !key.refining, shadowUpdate{}
}

type staticShadowEntry struct {
	debt          int
	pendingDetail bool
	hull          shadowHull
	depth         shadowDepthVolume
	coverage      shadowUpdate
	fullCut       bool
	directRaster  bool
	key           staticShadowKey
	origin        shadowOrigin
	frame         uint64
	stable        int
	patch         shadowPatchFeedback
}

// A pending refinement is a request, not a change to the resident cut.
// While the inputs and residency are identical we can keep the last full
// raster and run just the hierarchy selectors. Never extend this shortcut
// across a partial selection, a skipped submission, or an eviction (in key).
func (e *staticShadowEntry) canRefresh(key staticShadowKey, frame uint64, uploaded bool) bool {
	return e.fullCut && key.paged && key.refining && !uploaded && e.frame+1 == frame && e.key == key
}

// Ordinary meshes have no asynchronous geometry feedback to warm.
// Only skip repeated full rasters after checking receiver coverage. A
// complete selector cut can still leave old texels after a strip update,
// so require a full depth write under the current projection as well.
func (e *staticShadowEntry) reuseDirect(key staticShadowKey, frame uint64) bool {
	if !e.directRaster || !key.direct || !key.ring || !key.paged || key.refining ||
		e.frame+1 != frame || e.key != key || e.stable >= maxFramesInFlight {
		return false
	}
	e.frame = frame
	e.stable++
	return true
}

// During warmup or refinement the ordinary strip path cannot drop feedback
// outside the strip. If residency is unchanged, translate the depth but keep
// selecting virtual geometry across the whole map until feedback settles.
func (e *staticShadowEntry) pendingStrip(key staticShadowKey, frame uint64, uploaded bool) shadowUpdate {
	if !e.fullCut || !key.paged || uploaded || e.frame+1 != frame || (!key.refining && e.stable >= maxFramesInFlight) {
		return shadowUpdate{}
	}
	return shadowStrip(e.key, key)
}

// Keep the last single-rectangle submission across intervening cache hits.
// A diagonal update covers two rectangles and requires the full fallback.
type shadowPatchFeedback struct {
	area          shadowUpdate
	frame, source uint64
}

func (e *staticShadowEntry) selectUpdate(key staticShadowKey, frame, completed uint64, changes shadowChanges, scroll, uploaded bool) (bool, shadowUpdate) {
	p := &e.patch
	if scroll && key.refining && !changes.cpuPending && key.paged && e.frame+1 == frame &&
		e.stable == maxFramesInFlight && p.frame > 0 && frame-p.frame <= maxFramesInFlight {
		prev := e.key
		prev.refining = true
		if prev == key {
			if completed == p.frame {
				// Only the newly exposed area requested finer geometry. Its
				// translation has already been applied to the stored depth.
				e.key, e.frame = key, frame
				p.source, p.frame = completed, frame
				return false, p.area
			}
			// PendingPages still refers to the original cut until the
			// repair's fence retires. Hold that repair while intervening
			// slots arrive in order and no new geometry became resident.
			if !uploaded && e.key.refining && p.source != 0 && completed < p.frame && completed == p.source+(frame-p.frame) {
				e.frame = frame
				return true, shadowUpdate{}
			}
		}
	}
	reuse, update := e.updateWithDamage(key, frame, changes)
	if reuse {
		return true, shadowUpdate{}
	}
	*p = shadowPatchFeedback{}
	if !scroll {
		return false, shadowUpdate{}
	}
	if update.w != 0 && (update.dx == 0 || update.dy == 0) {
		p.frame, p.area = frame, update
		p.area.dx, p.area.dy = 0, 0
	}
	return false, update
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

// Charge a full far redraw in pages. An existing complete depth image
// survives changes to mesh residency, even after its source mesh is evicted.
// Only defer optional refinement. A new basis, visibility set, caster edit,
// cut, invalidation or lost frame always wins over the budget.
func (e *staticShadowEntry) deferRefinement(key staticShadowKey, frame uint64, pages int, upload bool) bool {
	e.debt = max(0, e.debt-pages)
	if e.debt == 0 || !e.fullCut || e.frame+1 != frame || e.key.view == nil {
		return false
	}
	old := e.key
	if !e.pendingDetail && old.evictions == key.evictions && old.refining == key.refining && !upload {
		return false
	}
	old.evictions, old.refining = key.evictions, key.refining
	if old != key {
		return false
	}
	e.frame = frame
	e.pendingDetail = true
	return true
}

func (g *GPUDevice) drawShadow(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender, light int32, cascade int) bool {
	s := &g.passes
	entry := &s.shadowCache[cascade]
	state := g.globalUniformsForView(view.Key())
	if state != nil && state.lights.camera.paged {
		s.shadowEye, s.shadowEyeOverride = state.lights.shadowGrid.eye, true
	}
	defer func() {
		s.shadowDepth = shadowDepthVolume{}
		s.shadowCoverage = shadowUpdate{}
		s.shadowEyeOverride = false
		s.shadowUpdate = shadowUpdate{}
		s.shadowFullSelection = false
		s.shadowPatches.count = 0
		s.shadowRing = false
	}()
	var changes shadowChanges
	key, ok := g.staticShadowKey(view, pass, lights, light, cascade, &changes)
	// Allocate transfer scratch at initial population, never on the first
	// movement of an already warmed view.
	scroll := s.shadowEyeOverride && !view.Options.disableShadowScroll
	s.shadowRing = scroll && view.Options.shadowRing && pass.renderPass.canRetainShadow()
	scroll = scroll && (s.shadowRing || g.ensureShadowScroll(pass.renderPass))
	key.ring = s.shadowRing
	counters := g.observeShadowCache(cascade, entry, &key, &changes.residency, ok)
	coverage := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	var slice shadowReceiverSlice
	var cropped bool
	cut := entry.key.view != key.view || matrix.Abs(key.matrix[12]-entry.key.matrix[12]) >= 2 || matrix.Abs(key.matrix[13]-entry.key.matrix[13]) >= 2
	fastTurn := entry.fastTurn(key)
	var repair shadowUpdate
	anchor := ok && scroll && state.lights.profileCamera.anchored && cascade == state.lights.camera.count-1
	if anchor && view.Options.Lighting.Pages > 0 && entry.deferRefinement(key, g.geometry.frame, view.Options.Lighting.Pages, changes.residency.uploaded) {
		if counters != nil {
			counters.Cached++
			counters.Deferred++
		}
		if s.shadowRing {
			ubo := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
			ubo.ShadowOrigins |= entry.origin.pack(cascade)
		}
		s.geometry.ShadowPagesReused += shadowPages
		return true
	}
	if entry.pendingDetail {
		// A resident update may no longer appear in this frame's change log.
		// Replay the entire cut once credit returns or an urgent change arrives.
		*entry = staticShadowEntry{}
	}
	if !anchor && ok && scroll && view.Options.shadowReceivers && view.Target() == nil && state.lights.receiverLensMatches(cascade) {
		ubo := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
		if projected, valid := receiverSlice(&state.lights.camera, cascade, key.matrix, ubo.ScreenSize); valid {
			slice = projected
			coverage = slice.coverage()
			cropped = coverage.w < lightDepthMapWidth || coverage.h < lightDepthMapHeight
		}
		if cropped {
			if area, reusable := entry.depthRepair(key, g.geometry.frame, pass, coverage, &changes.residency); reusable {
				// Retained texels within the new footprint are clear under
				// both mappings. Publish only the certified volume.
				entry.depth = shadowDepthVolume{}
				entry.hull = shadowHull{}
				if area.w != 0 {
					entry.depth = slice.volume(key.matrix, false)
					s.shadowDepth = entry.depth
				}
				entry.coverage = coverage
				entry.patch = shadowPatchFeedback{}
				repair = area
				if area.w == 0 {
					entry.key = key
				}
				if counters != nil {
					counters.Persistent++
				}
			}
		}
		if entry.depth.end != 0 && (!cropped || !entry.depth.covers(&slice, key.matrix) || !entry.hull.covers(&slice, key.matrix)) {
			*entry = staticShadowEntry{}
			if counters != nil {
				counters.DepthExtent++
			}
		}
		if repair.w == 0 && entry.coverage.w != 0 && !entry.coversReceivers(coverage, key) {
			repair = entry.receiverRepair(coverage, key, g.geometry.frame, changes.residency.uploaded)
			if repair.w == 0 {
				*entry = staticShadowEntry{}
			}
			if counters != nil {
				counters.Coverage++
			}
		}
	} else if entry.coverage.w != 0 && entry.coverage != coverage {
		*entry = staticShadowEntry{}
	}
	// Origin belongs to the last writer of the attachment. Publish it on
	// cache hits too, since each fenced frame slot has its own fresh UBO.
	publishOrigin := func() {
		if s.shadowRing {
			ubo := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
			ubo.ShadowOrigins |= entry.origin.pack(cascade)
		}
	}
	if repair.w != 0 {
		entry.key, entry.frame = key, g.geometry.frame
		entry.patch = shadowPatchFeedback{}
		s.shadowUpdate, s.shadowFullSelection = repair, true
	} else if ok {
		if entry.reuseDirect(key, g.geometry.frame) {
			if counters != nil {
				counters.Cached++
			}
			publishOrigin()
			s.geometry.ShadowPagesReused += shadowPages
			return true
		}
		uploaded := changes.residency.uploaded
		var placement shadowUpdate
		if scroll {
			if area, safe := entry.placementUpdate(key, g.geometry.frame, pass, &changes); safe {
				if area.w == 0 {
					// No caster crossed a detail boundary in this cascade.
					entry.key = key
				} else {
					placement = area
				}
			}
		}
		if entry.canRefresh(key, g.geometry.frame, uploaded) && g.refreshShadowFeedback(view, pass, lights) {
			// Do not count a selector-only pass toward draw-stream warmup.
			entry.frame = g.geometry.frame
			if counters != nil {
				counters.Cached++
				counters.Feedback++
			}
			publishOrigin()
			s.geometry.ShadowPagesReused += shadowPages
			return true
		}
		var pending shadowUpdate
		if scroll {
			pending = entry.pendingStrip(key, g.geometry.frame, uploaded)
		}
		reuse, update := entry.selectUpdate(key, g.geometry.frame, g.static.feedbackFrame, changes, scroll, uploaded)
		if reuse {
			if counters != nil {
				counters.Cached++
			}
			publishOrigin()
			s.geometry.ShadowPagesReused += shadowPages
			return true
		}
		s.shadowUpdate = update
		if placement.w != 0 {
			s.shadowUpdate = placement
			s.shadowFullSelection = true
			entry.patch = shadowPatchFeedback{}
		} else if pending.w != 0 && update.w == 0 {
			s.shadowUpdate = pending
			s.shadowFullSelection = true
		}
	}
	if u := s.shadowUpdate; u.w != 0 {
		if repair.w != 0 {
			entry.coverage = coverage
		} else {
			entry.coverage = entry.coverage.scrollCoverage(u.dx, u.dy)
		}
		if counters != nil {
			counters.Partial++
		}
		if s.shadowRing {
			entry.origin = entry.origin.shift(u)
			s.geometry.RingCascades++
		}
		s.shadowPatches.prepare(u, entry.origin)
		s.geometry.ShadowPatches += s.shadowPatches.count
		dirty := u.pages()
		if u.dx == 0 && u.dy == 0 {
			s.geometry.LocalCascades++
		} else {
			s.geometry.ScrolledCascades++
			if u.dx != 0 && u.dy != 0 {
				s.geometry.DiagonalCascades++
			}
		}
		s.geometry.ShadowPagesUpdated += dirty
		s.geometry.ShadowPagesReused += shadowPages - dirty
	} else {
		entry.origin = shadowOrigin{}
		entry.hull = shadowHull{}
		entry.depth = shadowDepthVolume{}
		entry.coverage = coverage
		if cropped {
			entry.depth = slice.volume(key.matrix, cut)
			if g.static.casters.shader != nil && (cascade == 0 || g.static.casters.active != nil) {
				entry.hull = slice.hull(key.matrix, fastTurn)
			}
			s.shadowDepth = entry.depth
			s.shadowCoverage = coverage
		}
		if counters != nil {
			counters.Full++
		}
		if anchor {
			entry.debt = shadowPages
		}
		s.geometry.FullCascades++
		s.geometry.ShadowPagesUpdated += shadowPages
	}
	publishOrigin()
	before := len(g.Painter.writtenCommands)
	s.shadowFailed = false
	g.DrawView(pass.renderPass, pass.draws, lights, s.shadows[:], view, view.LayerMask())
	if !ok || s.shadowFailed || len(g.Painter.writtenCommands) == before {
		if counters != nil {
			counters.Fallback++
		}
		*entry = staticShadowEntry{}
	} else {
		entry.fullCut = s.shadowUpdate.w == 0 || s.shadowFullSelection
		entry.directRaster = key.direct && s.shadowUpdate.w == 0
	}
	return false
}

func (g *GPUDevice) staticShadowKey(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender, light int32, cascade int, changes *shadowChanges) (staticShadowKey, bool) {
	v := view.Key()
	if v == nil {
		return staticShadowKey{}, false
	}
	v.mutex.RLock()
	enabled := v.geometry.staticShadows && !v.geometry.frozen && v.geometry.mode == GeometryShaded
	revision, projection := v.geometry.shadowRevision, v.geometry.projection
	previous := g.passes.shadowCache[cascade].key
	*changes = shadowChanges{from: NewDescriptorWriteSignature(), fromMembership: NewDescriptorWriteSignature()}
	if previous.view == v {
		v.geometry.shadowBounds.collect(previous.boundsRevision, view.shadowBoundsRevision, changes)
	}
	v.mutex.RUnlock()
	p := &g.geometry
	streaming := p.uploaded != 0 || len(p.reads) != 0 || len(p.queue) != 0
	if !enabled || (!g.passes.shadowEyeOverride && streaming) || light < 0 || !g.passes.shadows[cascade].IsValid() {
		return staticShadowKey{}, false
	}
	key := staticShadowKey{direct: g.LogicalDevice.backend == nil && view.Target() == nil, view: v, revision: revision, projection: projection, layer: view.LayerMask(),
		membership: NewDescriptorWriteSignature(),
		instances:  NewDescriptorWriteSignature(), boundsRevision: view.shadowBoundsRevision,
		light: light, matrix: lights.Lights[light].lightSpaceMatrix[cascade], descriptors: g.descriptorGeneration,
		settings: p.settings, evictions: p.evictions, casters: NewDescriptorWriteSignature()}
	if g.passes.shadowEyeOverride {
		// Shadow visibility comes from the light matrix. Keep the camera
		// scale only if a caster actually follows the visible silhouette.
		key.paged = true
		key.projection = geometryProjection{eye: g.passes.shadowEye}
	}
	if d := view.Options.Lighting.Detail; d > 0 {
		key.settings.PixelError /= d
	}
	// Native frame backends draw shadows from the resident mesh. Their
	// camera-only geometry cache does not affect the light's caster cut.
	if g.LogicalDevice.backend == nil {
		changes.residency.begin(p, key, previous)
	}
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
			if !group.Mesh.IsReady() || state == nil || !state.frameData.ready || len(state.frameData.bound) != 0 {
				return staticShadowKey{}, false
			}
			// A missing refinement affects the cascade that requested it.
			// Camera-only uploads do not change the orthographic shadow cut.
			// Keep selecting until the CPU or fenced GPU reports no requests.
			geo := &state.geometry
			if group.Mesh.virtual != nil || group.Mesh.dynamic || group.static != nil ||
				group.spriteBatch || group.gpuSprites || group.spriteSurface != nil || state.litSurface != nil || state.lattice != nil {
				key.direct = false
			}
			changes.residency.include(group.Mesh.virtual, state)
			// The CPU fallback can pack indirect draws too. Only GPU
			// hierarchy dispatches produce page feedback for this cut.
			if state.frameData.visibleCount > 0 && (geo.shadowPending || (geo.indirectPages > 0 && geo.gpuStats.PendingPages != 0)) {
				if !key.paged {
					return staticShadowKey{}, false
				}
				key.refining = true
				changes.cpuPending = changes.cpuPending || geo.shadowPending
			}
			// Capture compares packed model, light and opacity bytes even if
			// the source has no Transform or dirty flag. Don't hash them again.
			sig.AddPointer(unsafe.Pointer(state))
			key.instances.AddUint64(state.frameData.revision)
			changes.addGroup(&state.frameData)
			if s := group.static; key.paged && s != nil && (s.minPixels != 0 || s.maxPixels != 0) &&
				(s.pages == nil || s.pages.shadowScale == 0) {
				key.projection.pixelScale = projection.pixelScale
			}
			sig.AddPointer(unsafe.Pointer(group.static))
			if group.static != nil && group.static.pages != nil {
				for k := range group.static.pages.chunks {
					current, prior, bounds, changed := group.static.shadowMembership(k, p.frame)
					key.membership.AddUint64(current)
					changes.fromMembership.AddUint64(prior)
					if changed {
						changes.include(bounds)
					}
				}
			}
			if backend := g.LogicalDevice.backend; backend != nil {
				var ok bool
				*sig, ok = backend.shadowSignature(*sig, group)
				if !ok {
					return staticShadowKey{}, false
				}
				continue
			}
			sig.AddHandle(group.Mesh.MeshId.vertexBuffer.GpuHandle)
			sig.AddHandle(group.Mesh.MeshId.indexBuffer.GpuHandle)
			sig.AddInt(int(group.Mesh.MeshId.indexCount))
			mat := group.MaterialInstance
			if mat.Shader == nil || !mat.Shader.RenderId.IsValid() {
				return staticShadowKey{}, false
			}
			sig.AddHandle(mat.Shader.RenderId.graphicsPipeline.GpuHandle)
			for _, tex := range mat.Textures {
				// All caster references participate, including maps never
				// sampled by the depth shader. Immutable content survives
				// raster eviction. Descriptor bindings track actual uploads
				// separately and a failed draw cannot populate the cache.
				if tex != nil && tex.stream != nil {
					sig.AddString(tex.Key)
					sig.AddInt(tex.Filter)
					sig.AddInt(int(tex.stream.format))
					continue
				}
				if tex == nil || !tex.TextureId.IsValid() {
					return staticShadowKey{}, false
				}
				addTextureIdToDescriptorSignature(sig, &tex.TextureId)
			}
		}
	}
	changes.residency.finish(&key, previous)
	return key, true
}
