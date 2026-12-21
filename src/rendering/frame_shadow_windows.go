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
	if t == nil {
		var err error
		t, err = b.NewTarget(rp.Width, rp.Height, true)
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
	key, ok := g.staticShadowKey(view, pass, lights, lights.directionalShadowLightIndex(), cascade, &changes)
	// Static casters outside the camera may still cast into the view. Cull
	// against the light volume and keep radial LOD aligned with its cache key.
	b.shadowProjection = view.geometryProjection()
	b.shadowProjection.eye = g.shadowDetailEye(b.shadowProjection.eye)
	b.shadowProjection.casterFrusta = casterFrusta{}
	if light := lights.directionalShadowLightIndex(); light >= 0 {
		b.shadowProjection.shadowFrusta(lights.Lights[light].lightSpaceMatrix[cascade], shadowUpdate{})
	}
	g.passes.shadowEyeOverride = false
	stats := &b.detail.stats
	var rect *[4]int32
	if ok {
		hit, u := cache.updateWithDamage(key, b.detail.frame, changes)
		if hit {
			stats.CachedCascades++
			if b.timing != nil {
				b.timing.active.shadowCache[cascade].Cached++
			}
			stats.ShadowPagesReused += shadowPages
			return nil
		}
		// A translated grid requires moving depth too. Redraw the complete
		// map on a grid shift, and use partial updates for local damage.
		if u.w > 0 && u.dx == 0 && u.dy == 0 && rp.Width == lightDepthMapWidth && rp.Height == lightDepthMapHeight {
			rect = &[4]int32{int32(u.x), int32(u.y), int32(u.x + u.w), int32(u.y + u.h)}
			stats.LocalCascades++
			if b.timing != nil {
				b.timing.active.shadowCache[cascade].Partial++
			}
			stats.ShadowPatches++
			stats.ShadowPagesUpdated += u.pages()
			stats.ShadowPagesReused += shadowPages - u.pages()
		}
	} else {
		*cache = staticShadowEntry{}
	}
	if rect == nil {
		stats.FullCascades++
		if b.timing != nil {
			b.timing.active.shadowCache[cascade].Full++
		}
		stats.ShadowPagesUpdated += shadowPages
	}
	b.markPass(rp.Name)
	err := b.BeginShadow(t, rect)
	if err == nil {
		err = errors.Join(b.drawPass(pass, view, [MaxCascades]*d3d12.Texture{}, cascade), b.EndTarget(nil, t))
	}
	if err != nil {
		*cache = staticShadowEntry{}
	}
	return err
}
