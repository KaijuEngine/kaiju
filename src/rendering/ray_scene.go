package rendering

import (
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/scene_visibility"
)

type rayScene struct {
	instances              []rayInstance
	pending                bool
	fields, cached         []*StaticInstances
	sources, cachedSources []rayMaterialSource
	shadeHits              bool
	staticCount            int
	eye                    matrix.Vec3
	scale, reach           matrix.Float
	moving                 []rayInstance
	animated               bool
	poses                  map[*SkinnedShaderDataHeader]*rayPose
}

// Capture after normal instance capture has resolved transforms, before
// gameplay can modify them again.
func (r *rayRenderer) capture(d *Drawings, views []RenderViewFrame) {
	clear(r.moving)
	r.moving = r.moving[:0]
	clear(r.fields)
	r.fields = r.fields[:0]
	clear(r.sources)
	r.sources = r.sources[:0]
	r.pending = false
	if r.failed || len(views) == 0 {
		return
	}
	view := rayPrimaryView(views)
	if view == nil || !r.selectSettings(view) {
		return
	}
	r.animated = r.settings.Animated
	r.shadeHits = r.settings.indirect()
	r.pending = true
	p := view.geometryProjection()
	reach := r.settings.captureReach()
	for i := range d.renderPassGroups {
		pass := &d.renderPassGroups[i]
		if pass.renderPass.construction.Name != "opaque" || !pass.activeForView(view) {
			continue
		}
		for j := range pass.draws {
			groups := pass.draws[j].instanceGroups
			for k := range groups {
				group := &groups[k]
				// Editor helpers can use the same Basic shader as scene geometry.
				if group.MatchesLayer(view.LayerMask()) && !group.MatchesLayer(RenderLayerEditor) && group.MaterialInstance.rayCaster() {
					r.add(group, &p, reach)
				}
			}
		}
	}
	r.resolve(&p, reach)
	if r.settings.Foliage {
		r.captureFoliage(d, view, &p)
	}
	r.retirePoses()
}

// The stock pbr.material has color blending enabled even for solid surfaces.
// Unlike a depth prepass, ray geometry doesn't require unblended color writes.
func (m *Material) rayCaster() bool {
	if m == nil || m.Shader == nil || m.Shader.pipelineInfo == nil {
		return false
	}
	s, p := &m.Shader.data, m.Shader.pipelineInfo
	basic := s.Vertex == "basic.vert.spv" && s.Fragment == "basic.frag.spv"
	pbr := (s.Vertex == "pbr.vert.spv" || s.Vertex == "pbr_skinned.vert.spv") &&
		(s.Fragment == "pbr.frag.spv" || s.Fragment == "pbr_opaque.frag.spv")
	studio := s.modules != nil && s.modules.ray != nil && s.modules.ray.Mask == nil
	return (basic || pbr || studio) &&
		s.Geometry == "" && s.TessellationControl == "" && s.TessellationEvaluation == "" &&
		p.InputAssembly.Topology == gpu_enums.PrimitiveTopologyTriangleList &&
		p.Rasterization.PolygonMode == gpu_enums.PolygonModeFill && p.DepthStencil.DepthWriteEnable
}

func (s RayTracingSettings) captureReach() matrix.Float {
	length := max(s.ContactDistance, s.AORadius)
	if s.DirectionalShadows || s.LocalShadows {
		length = max(length, s.ShadowDistance)
	}
	if s.Reflections {
		length = max(length, s.ReflectionDistance+s.ShadowDistance)
	}
	if s.GlobalIllumination {
		d := s.GIDistance
		if s.GIQuality != "low" {
			d *= 2
		}
		length = max(length, d+s.ShadowDistance)
	}
	return s.MaxDistance + length
}

func (s *rayScene) add(group *DrawInstanceGroup, p *geometryProjection, reach matrix.Float) {
	mesh := group.Mesh
	if group.destroyed || group.shadowCaster || group.spriteBatch || mesh == nil || (mesh.dynamic && !s.animated) {
		return
	}
	mat := group.MaterialInstance
	skinned := mat != nil && mat.Shader != nil && (mat.Shader.data.Vertex == "pbr_skinned.vert.spv" ||
		(mat.Shader.data.modules != nil && len(mat.Shader.data.DrawBuffers()) != 0))
	for _, item := range group.Instances {
		b := item.Base()
		skin := item.SkinningHeader()
		if !b.isActive() || b.destroyed || skinned != (skin != nil) || (skinned && !s.animated) {
			continue
		}
		if field := group.static; field != nil {
			// Spatial children share the same complete mesh. The leading
			// interval represents it once, as in directional shadow capture.
			if field.firstIndex != 0 || field.index == nil {
				return
			}
			s.fields = append(s.fields, field)
			if s.shadeHits {
				s.sources = append(s.sources, raySource(mat, item))
			}
			return
		}
		// Include the pinned root cut for virtual geometry, independent
		// of streamed pages, and never filter by camera visibility.
		delta := b.aabb.Center.Subtract(p.eye)
		if matrix.Abs(delta[0]) <= reach+b.aabb.Extent[0] && matrix.Abs(delta[1]) <= reach+b.aabb.Extent[1] && matrix.Abs(delta[2]) <= reach+b.aabb.Extent[2] {
			start := len(s.moving)
			if skinned {
				// Skinning already produces world-space positions.
				s.moving = append(s.moving, rayInstance{mesh: mesh, model: matrix.Mat4Identity(), pose: s.capturePose(skin)})
			} else {
				s.moving = appendRay(s.moving, mesh, b.model)
			}
			if s.shadeHits && len(s.moving) > start {
				s.moving[start].material = raySource(mat, item)
			}
		}
	}
}

// The immutable placement trees and radial LOD do not change on camera
// rotation. Keep their instance prefix intact while updating rigid bodies.
func (s *rayScene) resolve(p *geometryProjection, reach matrix.Float) {
	if s.eye != p.eye || s.scale != p.pixelScale || s.reach != reach || !slices.Equal(s.cached, s.fields) || !slices.Equal(s.sources, s.cachedSources) {
		clear(s.cached)
		s.cached = append(s.cached[:0], s.fields...)
		clear(s.cachedSources)
		s.cachedSources = append(s.cachedSources[:0], s.sources...)
		s.eye, s.scale, s.reach = p.eye, p.pixelScale, reach
		clear(s.instances)
		s.instances = s.instances[:0]
		for i, field := range s.fields {
			band := scene_visibility.DetailBand{Eye: p.eye, PixelScale: p.pixelScale, MinPixels: field.minPixels, MaxPixels: field.maxPixels}
			field.index.VisitNearby(band, reach, func(id uint32) {
				start := len(s.instances)
				s.instances = appendRay(s.instances, field.mesh, field.models[id])
				if s.shadeHits && len(s.instances) > start {
					s.instances[start].material = s.sources[i]
				}
			})
		}
		s.staticCount = len(s.instances)
	}
	clear(s.instances[s.staticCount:])
	s.instances = append(s.instances[:s.staticCount], s.moving...)
}

func appendRay(dst []rayInstance, mesh *Mesh, m matrix.Mat4) []rayInstance {
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return dst
	}
	// Vulkan requires a finite, invertible affine instance transform.
	x, y, z := matrix.Vec3{m[0], m[1], m[2]}, matrix.Vec3{m[4], m[5], m[6]}, matrix.Vec3{m[8], m[9], m[10]}
	det := matrix.Abs(x.Dot(y.Cross(z)))
	if !(det > 0 && det <= matrix.FloatMax) {
		return dst
	}
	for _, v := range m[12:15] {
		if !(matrix.Abs(v) <= matrix.FloatMax) {
			return dst
		}
	}
	return append(dst, rayInstance{mesh: mesh, model: m})
}
