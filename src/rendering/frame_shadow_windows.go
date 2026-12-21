//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

func (b *direct3D) shadowSignature(sig DescriptorWriteSignature, group *DrawInstanceGroup) (DescriptorWriteSignature, bool) {
	mesh, _ := group.Mesh.MeshId.native.(*directMesh)
	mat := group.MaterialInstance
	if mesh == nil || mat.Shader == nil || mat.Shader.frameProgram == nil {
		return sig, false
	}
	sig.AddPointer(unsafe.Pointer(mesh))
	sig.AddUint64(uint64(group.Mesh.geometryRevision))
	sig.AddPointer(unsafe.Pointer(mat.Shader.frameProgram))
	for _, tex := range mat.Textures {
		image := directTextureResource(tex)
		if image == nil {
			return sig, false
		}
		sig.AddPointer(unsafe.Pointer(image))
		sig.AddUint64(tex.contentRevision)
	}
	return sig, true
}

func (b *direct3D) drawShadow(g *GPUDevice, state *globalUniformBufferSet, pass *RenderPassGroup, view RenderViewFrame, lights LightsForRender, cascade int) error {
	cache := &g.passes.shadowCache[cascade]
	t := b.shadows[cascade]
	rp := &pass.renderPass.construction
	width, height := rp.Width, rp.Height
	if limitDirectionalTargets {
		width = min(width, lightDepthMapWidth)
		height = min(height, lightDepthMapHeight)
	}
	if t == nil {
		var err error
		t, err = b.NewTarget(width, height, true)
		if err != nil {
			return err
		}
		b.shadows[cascade] = t
		*cache = staticShadowEntry{}
	}
	g.passes.shadows[cascade] = TextureId{native: t}
	g.passes.shadowEye, g.passes.shadowEyeOverride = state.lights.shadowGrid.eye, state.lights.camera.paged
	if v := view.Key(); v != nil {
		projection := view.geometryProjection()
		v.mutex.Lock()
		if !v.geometry.frozen {
			v.geometry.projection = projection
		}
		v.mutex.Unlock()
	}
	var changes shadowChanges
	light := lights.directionalShadowLightIndex()
	key, ok := g.staticShadowKey(view, pass, lights, light, cascade, &changes)
	// Static casters outside the camera may still cast into the view. Cull
	// against the light volume and keep radial LOD aligned with its cache key.
	b.shadowProjection = view.geometryProjection()
	b.shadowProjection.eye = g.shadowDetailEye(b.shadowProjection.eye)
	b.shadowCut = staticCasterCut{light: lights.Lights[light].lightSpaceMatrix[cascade]}
	g.passes.shadowEyeOverride = false
	stats := &b.detail.stats
	var update shadowUpdate
	if ok {
		// Only paged, affine static casters can use the camera receiver
		// bounds. Verify the retained coverage before reusing any depth.
		coverage := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
		var slice shadowReceiverSlice
		crop := false
		if key.paged && !view.Options.disableShadowScroll && view.Options.shadowReceivers && view.Target() == nil &&
			width == lightDepthMapWidth && height == lightDepthMapHeight && state.lights.receiverLensMatches(cascade) {
			ubo := (*GlobalShaderData)(state.mapped[0])
			if projected, valid := receiverSlice(&state.lights.camera, cascade, key.matrix, ubo.ScreenSize); valid {
				slice = projected
				coverage = slice.coverage()
				crop = coverage.w < lightDepthMapWidth || coverage.h < lightDepthMapHeight
			}
		}
		var repair shadowUpdate
		if crop {
			// Preserve texels certified empty in both depth mappings. Only
			// the swept caster bounds can change after a depth translation.
			if area, reusable := cache.depthRepair(key, b.detail.frame, pass, coverage, &changes.residency); reusable {
				cache.coverage = coverage
				cache.depth = shadowDepthVolume{}
				repair = area
				if area.w == 0 {
					cache.key = key
				} else {
					cache.depth = slice.volume(key.matrix, false)
					b.shadowCut.depth = cache.depth
				}
			}
		}
		if cache.depth.end != 0 && (!crop || !cache.depth.covers(&slice, key.matrix)) {
			*cache = staticShadowEntry{}
		}
		if repair.w == 0 && cache.coverage.w != 0 && !cache.coversReceivers(coverage, key) {
			repair = cache.receiverRepair(coverage, key, b.detail.frame, false)
			if repair.w == 0 {
				*cache = staticShadowEntry{}
			}
		}
		receiverRepair := repair.w != 0
		if !receiverRepair && key.paged && !view.Options.disableShadowScroll {
			if area, safe := cache.placementUpdate(key, b.detail.frame, pass, &changes); safe {
				if area.w == 0 {
					cache.key = key
				} else {
					repair = area
				}
			}
		}
		hit, u := cache.updateWithDamage(key, b.detail.frame, changes)
		if repair.w > 0 {
			hit, u = false, repair
		}
		if hit {
			stats.CachedCascades++
			if b.timing != nil {
				b.timing.active.shadowCache[cascade].Cached++
			}
			stats.ShadowPagesReused += shadowPages
			return nil
		}
		b.markPass(rp.Name)
		if u.w > 0 && width == lightDepthMapWidth && height == lightDepthMapHeight &&
			((u.dx == 0 && u.dy == 0) || (!view.Options.disableShadowScroll && b.shadowScroll.Move(t, u.dx, u.dy))) {
			update = u
			if receiverRepair {
				cache.coverage = coverage
			} else {
				cache.coverage = cache.coverage.scrollCoverage(u.dx, u.dy)
			}
			if u.dx == 0 && u.dy == 0 {
				stats.LocalCascades++
			} else {
				stats.ScrolledCascades++
				if u.dx != 0 && u.dy != 0 {
					stats.DiagonalCascades++
					stats.ShadowPatches++
				}
			}
			if b.timing != nil {
				b.timing.active.shadowCache[cascade].Partial++
			}
			stats.ShadowPatches++
			stats.ShadowPagesUpdated += u.pages()
			stats.ShadowPagesReused += shadowPages - u.pages()
		}
		if update.w == 0 {
			cache.coverage, cache.depth = coverage, shadowDepthVolume{}
			if crop {
				cache.depth = slice.volume(key.matrix, false)
				b.shadowCut.area, b.shadowCut.depth = coverage, cache.depth
			}
		}
		// The resident shadow mesh never waits for a second frame
		// slot's virtual-page feedback. A successful draw is reusable
		// immediately. Recording or submission errors invalidate it.
		cache.fullCut, cache.stable = true, maxFramesInFlight
	} else {
		*cache = staticShadowEntry{}
		b.markPass(rp.Name)
	}
	if update.w == 0 {
		stats.FullCascades++
		if b.timing != nil {
			b.timing.active.shadowCache[cascade].Full++
		}
		stats.ShadowPagesUpdated += shadowPages
	}
	// A diagonal scroll exposes two disjoint regions. Clear and scissor
	// them independently so depth in the overlap survives.
	for {
		var rect *[4]int32
		if update.w > 0 {
			b.shadowCut.area = update
			b.shadowCut.area.dx, b.shadowCut.area.dy = 0, 0
			rect = &[4]int32{int32(update.x), int32(update.y), int32(update.x + update.w), int32(update.y + update.h)}
		}
		err := b.BeginShadow(t, rect)
		if err == nil {
			err = errors.Join(b.drawPass(pass, view, [MaxCascades]*d3d12.Texture{}, cascade), b.EndTarget(nil, t))
		}
		if err != nil {
			*cache = staticShadowEntry{}
			return err
		}
		update = update.second()
		if update.w == 0 {
			return nil
		}
	}
}

// Apply the same receiver bounds, proxy overhang and far cascade detail
// threshold that the shared shadow selector uses for paged placement fields.
func (b *direct3D) staticCaster(view RenderViewFrame, field *StaticInstances, shader *Shader, cascade int) bool {
	cut := b.shadowCut
	if field.pages == nil || !field.affine || field.index == nil {
		b.shadowProjection.shadowFrusta(cut.light, shadowUpdate{})
		return true
	}
	if limit := view.Options.Lighting.MinRadius; limit > 0 && cascade > 0 && cascade == view.shadowCascadeCount()-1 {
		scale := shadowPixelScale(cut.light)
		if field.index.MaxRadiusSquared()*scale*scale < limit*limit {
			return false
		}
	}
	if cut.area.w != 0 {
		cut.pad = field.shadowPadding()
		if !shader.clipsShadowDepth() {
			cut.depth = shadowDepthVolume{}
		}
	}
	var test staticCasterTest
	test.resolve(field.index, cut)
	b.shadowProjection.casterFrusta = test.frusta
	return !test.culled
}
