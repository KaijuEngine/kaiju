// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"slices"
	"unsafe"
	"weak"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A point cube uses the same unculled, ordered caster stream on every
// face. Store the first stream and compare each subsequent one in full.
// The enclosing frame key owns the final globals (including the light
// matrices), descriptor generation, fallback textures and write epoch.
type stationaryShadows struct {
	view               weak.Pointer[RenderView]
	pass               weak.Pointer[RenderPass]
	owner              weak.Pointer[pointShadowView]
	layer              RenderLayerMask
	clear              vk.ClearValue
	cubes              [MaxPointShadowMaps]stationaryCube
	faces, count, used int
	failed, accepted   bool
	draws              [256]stationaryCaster
	raw                [64 << 10]byte
}

var _ [100<<10 - unsafe.Sizeof(stationaryShadows{})]byte

type stationaryCube struct {
	light   int32
	depth   TextureId
	views   [cubeMapSides]gpu_types.ImageView
	buffers [cubeMapSides]gpu_types.FrameBuffer
}

type stationaryCaster struct {
	pipeline                                uint64
	handle                                  gpu_types.Pipeline
	mesh                                    weak.Pointer[Mesh]
	vertices, indices                       gpu_types.Buffer
	pose, topology, vertexCount, indexCount uint32
	instance                                weak.Pointer[DrawInstanceViewState]
	revision                                uint64
	size, count                             int
}

func (s *stationaryShadows) record(g *GPUDevice, p *RenderPass, view RenderViewFrame, layer RenderLayerMask,
	drawings []ShaderDraw, materials []*Material, active []bool, ext vk.Extent2D, clears []vk.ClearValue) bool {
	if s.failed || s.accepted {
		s.failed = true
		return false
	}
	s.failed = true
	if narrowGPUFloats || g == nil || p == nil || p.Handle == nil || !p.IsShadowPass() ||
		!pointShadowPass(&p.construction) || len(p.subpasses) != 0 || p.subpassIdx != 0 ||
		len(clears) != 1 || clears[0][0] != 0x3f800000 || ext.Width != pointShadowSize || ext.Height != pointShadowSize ||
		view.Key() == nil || !view.Options.pointShadows || view.Target() != nil || view.Options.viewportDisplay() != nil ||
		view.ViewMode() != RenderViewModeNormal || view.Options.UIIsolation || layer != view.LayerMask() ||
		len(drawings) != len(materials) || len(drawings) != len(active) ||
		g.passes.shadowFailed || g.passes.shadowEyeOverride || g.passes.shadowUpdate.w != 0 ||
		g.passes.shadowCoverage.w != 0 || g.passes.shadowPatches.count != 0 ||
		len(g.static.late) != 0 || len(g.static.jobs) != 0 || len(g.vfx.jobs) != 0 {
		return false
	}
	frame := g.Painter.currentFrame
	u := g.globalUniformsForView(view.Key())
	if frame < 0 || frame >= maxFramesInFlight || u == nil || u.points == nil || !u.buffers[frame].IsValid() ||
		u.mapped[frame] == nil || len(g.geometry.compute.frames[frame].jobs) != 0 {
		return false
	}
	points := u.points
	slot, face := s.faces/cubeMapSides, s.faces%cubeMapSides
	if slot >= len(s.cubes) || slot >= points.plan.count || points.plan.invalid != 0 || points.plan.overflow != 0 {
		return false
	}
	light := points.plan.slots[slot].light
	cube := &points.cubes[slot]
	if light < 0 || light >= MaxLocalLights || view.pointFace != (int(light)+1)<<3|face ||
		!p.Buffer.IsValid() || p.Buffer != cube.buffers[face] {
		return false
	}
	if s.faces == 0 {
		s.view, s.pass, s.owner = weak.Make(view.Key()), weak.Make(p), weak.Make(points)
		s.layer, s.clear = layer, clears[0]
	} else if s.view.Value() != view.Key() || s.pass.Value() != p || s.owner.Value() != points ||
		s.layer != layer || s.clear != clears[0] {
		return false
	}
	if face == 0 {
		if !s.captureCube(slot, light, cube) {
			return false
		}
	} else if !s.cubes[slot].matches(light, cube) {
		return false
	}
	n, used := 0, 0
	for i := range drawings {
		m := materials[i]
		if m == nil || m.renderPass != p || !stationaryDepthProgram(m.Shader) {
			return false
		}
		before := n
		for j := range drawings[i].instanceGroups {
			group := &drawings[i].instanceGroups[j]
			if !group.MatchesLayer(layer) {
				continue
			}
			if n >= len(s.draws) {
				return false
			}
			length := s.caster(g, u, m, group, frame, n, used)
			if length < 0 {
				return false
			}
			if length > 0 {
				used += length
				n++
			}
		}
		if active[i] != (before != n) {
			return false
		}
	}
	if n == 0 || s.faces != 0 && (s.count != n || s.used != used) {
		return false
	}
	s.count, s.used = n, used
	s.faces++
	s.failed = false
	return true
}

func (s *stationaryShadows) captureCube(slot int, light int32, c *pointShadowCube) bool {
	d := c.depth
	if d.native != nil || !d.Image.IsValid() || !d.Memory.IsValid() || !d.View.IsValid() || !d.Sampler.IsValid() ||
		d.Format != gpu_types.FormatD16Unorm || d.Layout != gpu_types.ImageLayoutShaderReadOnlyOptimal ||
		d.Samples != gpu_types.SampleCount1Bit || d.Width != pointShadowSize || d.Height != pointShadowSize ||
		d.MipLevels != 1 || d.LayerCount != cubeMapSides {
		return false
	}
	for j := range slot {
		other := &s.cubes[j]
		if light <= other.light || other.aliases(&d) {
			return false
		}
		for face := range cubeMapSides {
			if other.depth.View == c.faces[face] || slices.Contains(other.views[:], c.faces[face]) || slices.Contains(other.buffers[:], c.buffers[face]) {
				return false
			}
		}
	}
	for i := range cubeMapSides {
		if !c.buffers[i].IsValid() || !c.faces[i].IsValid() || c.faces[i] == d.View {
			return false
		}
		for j := range i {
			if c.faces[i] == c.faces[j] || c.buffers[i] == c.buffers[j] {
				return false
			}
		}
	}
	s.cubes[slot] = stationaryCube{light, d, c.faces, c.buffers}
	return true
}

func (k *stationaryCube) aliases(t *TextureId) bool {
	return t.Image == k.depth.Image || t.Memory == k.depth.Memory || t.View == k.depth.View || slices.Contains(k.views[:], t.View)
}

func (s *stationaryShadows) aliases(t *Texture) bool {
	if t == nil {
		return true
	}
	for i := range s.faces / cubeMapSides {
		if s.cubes[i].aliases(&t.TextureId) {
			return true
		}
	}
	return false
}

func (k *stationaryCube) matches(light int32, c *pointShadowCube) bool {
	return k.light == light && k.depth == c.depth && k.views == c.faces && k.buffers == c.buffers
}

// The program proof binds the actual pipeline lifetime. Both built-in
// and graph-generated solid casters may qualify. Reject texture reads,
// joints, additional stages, alternate instance sources and push layouts.
func stationaryDepthProgram(shader *Shader) bool {
	if shader == nil || !shader.RenderId.IsValid() || shader.RenderId.stationary == 0 ||
		!shader.RenderId.stationaryShadow || shader.pipelineInfo == nil || !pointShadowShader(&shader.data) ||
		shader.pipelineInfo.PushConstant.Size != 4 || shader.data.uniformMaps ||
		shader.pipelineInfo.PushConstant.StageFlags.ToVulkan() != vk.ShaderStageFlags(vc.ShaderStageVertexBit) {
		return false
	}
	b := shader.DriverData.Types
	return len(b) == 1 && b[0].Set == 0 && b[0].Binding == 0 &&
		b[0].Type == vc.DescriptorTypeUniformBuffer && b[0].Count == 1
}

func (s *stationaryShadows) caster(g *GPUDevice, u *globalUniformBufferSet, material *Material, group *DrawInstanceGroup, frame, index, offset int) int {
	mesh, state := group.Mesh, group.viewStates[s.view.Value()]
	if mesh == nil || !group.IsReady() || group.destroyed || mesh.dynamic || mesh.trackDeformation ||
		group.MaterialInstance == nil || group.static != nil || group.spriteBatch || group.gpuSprites || group.spriteSurface != nil ||
		state == nil || state.static != nil || !state.frameData.ready || state.visibleCount != state.frameData.visibleCount ||
		len(state.frameData.bound) != 0 || len(state.boundBuffers) != 0 {
		return -1
	}
	if state.visibleCount == 0 {
		return 0
	}
	// Point passes force virtual meshes back to their complete source.
	// Capture the mesh that recordInstanceRange actually binds.
	if source := mesh.virtual; source != nil {
		mesh = state.geometry.original
		if mesh == nil || mesh != source.original || mesh.virtual != nil || mesh.dynamic || mesh.trackDeformation || !mesh.IsReady() {
			return -1
		}
	} else if state.geometry.original != nil {
		return -1
	}
	if mesh.MeshId.native != nil || mesh.MeshId.indexCount == 0 || mesh.MeshId.vertexCount == 0 {
		return -1
	}
	shader := material.Shader
	n, size := state.visibleCount, group.instanceSize
	if n < 0 || n > len(group.Instances) || size < int(ShaderBaseDataSize) || size != int(shader.DriverData.Stride) ||
		n > (len(s.raw)-offset)/size || len(state.frameData.raw) != n*size || state.upload.needs(frame) ||
		state.geometry.debug || state.geometry.culled ||
		len(state.geometry.ranges) != 0 || len(state.geometry.indirect) != 0 || state.chart != nil || state.lattice != nil ||
		!state.generatedSets || state.descriptorLayout != shader.RenderId.descriptorSetLayout ||
		!state.descriptorSets[frame].IsValid() || len(state.imageInfos) != 0 || !state.descriptorCache.valid[frame] {
		return -1
	}
	// A descriptor-cache match is a consistency check only. Equality
	// below uses the full caster data and the enclosing global snapshot.
	sig := descriptorSignatureForDrawGroup(material, group, state, frame, g.descriptorGeneration,
		state.descriptorSets[frame], u.buffers[frame], nil, NewDescriptorWriteSignature())
	if !sig.Equal(state.descriptorCache.signatures[frame]) || !stationaryShadowUpload(state, frame, size, g.PhysicalDevice.instanceVertexStride(shader)) {
		return -1
	}
	draw := stationaryCaster{
		pipeline: shader.RenderId.stationary, handle: shader.RenderId.graphicsPipeline,
		mesh: weak.Make(mesh), vertices: mesh.MeshId.vertexBuffer, indices: mesh.MeshId.indexBuffer,
		pose: mesh.geometryRevision, topology: mesh.topologyRevision,
		vertexCount: mesh.MeshId.vertexCount, indexCount: mesh.MeshId.indexCount,
		instance: weak.Make(state), revision: state.frameData.revision, size: size, count: n,
	}
	dst := s.raw[offset : offset+n*size]
	if s.faces == 0 {
		s.draws[index] = draw
		copy(dst, state.frameData.raw)
	} else if index >= s.count || draw != s.draws[index] || !bytes.Equal(dst, state.frameData.raw) {
		return -1
	}
	return len(dst)
}

// Coherent, CPU-owned direct streams only. Verify the current slot's
// actual bytes after upload without depending on padding or slot identity.
func stationaryShadowUpload(state *DrawInstanceViewState, frame, size int, stride uintptr) bool {
	b, n := &state.instanceBuffer, state.visibleCount
	base, capacity := state.rawData.byteMapping[frame], state.instanceCapacity.Capacity()
	if base == nil || b.bindingId != 1 || !b.buffers[frame].IsValid() || stride < uintptr(size) ||
		b.size != stride || n > capacity || uintptr(capacity) > (^uintptr(0)>>1)/stride {
		return false
	}
	if span := state.instanceStream; span.block != nil {
		data := span.block.mapped
		if span.block.buffer != b.buffers[frame] || span.size <= 0 || span.size > len(data) ||
			uint64(span.offset) > uint64(len(data)-span.size) || uintptr(capacity)*stride > uintptr(span.size/maxFramesInFlight) ||
			base != unsafe.Pointer(&data[state.instanceOffset(frame)]) {
			return false
		}
	} else if !b.memories[frame].IsValid() {
		return false
	}
	mapped := unsafe.Slice((*byte)(base), n*int(stride))
	for i := range n {
		at := i * int(stride)
		if !bytes.Equal(mapped[at:at+size], state.frameData.raw[i*size:(i+1)*size]) {
			return false
		}
	}
	return true
}

// Called at opaque submission, after drawPointShadows has published all
// successful descriptors and set ShadowIndex on the view's final lights.
func (s *stationaryShadows) accepts(g *GPUDevice, shadows []TextureId, view RenderViewFrame) bool {
	if s.failed || s.accepted {
		s.failed = true
		return false
	}
	s.failed = true
	if g == nil || view.Key() == nil || view.pointFace != 0 || g.passes.shadowFailed {
		return false
	}
	for i := range shadows {
		if shadows[i].IsValid() {
			return false // directional maps have a separate repair/cache protocol
		}
	}
	u := g.globalUniformsForView(view.Key())
	frame := g.Painter.currentFrame
	if u == nil || frame < 0 || frame >= maxFramesInFlight || u.mapped[frame] == nil || narrowGPUFloats {
		return false
	}
	points := u.points
	if view.Options.pointShadows != (points != nil) {
		return false
	}
	if s.faces == 0 {
		s.view, s.layer = weak.Make(view.Key()), view.LayerMask()
		s.owner = weak.Make(points)
	}
	if points == nil {
		if s.faces != 0 {
			return false
		}
	} else {
		n := points.plan.count
		if n < 0 || n > len(s.cubes) || points.plan.invalid != 0 || points.plan.overflow != 0 ||
			s.faces != n*cubeMapSides || n != 0 && (s.owner.Value() != points || s.view.Value() != view.Key() || s.layer != view.LayerMask()) {
			return false
		}
		u := (*GlobalShaderData)(u.mapped[frame])
		for i := range points.sampled {
			if i >= n {
				if points.sampled[i].IsValid() {
					return false
				}
				continue
			}
			k := &s.cubes[i]
			if !k.matches(points.plan.slots[i].light, &points.cubes[i]) || k.depth != points.sampled[i] ||
				u.LightInfos[k.light].Type != int32(LightTypePoint) || u.LightInfos[k.light].ShadowIndex != int32(i) {
				return false
			}
		}
	}
	s.failed, s.accepted = false, true
	return true
}

func (s *stationaryShadows) equal(old *stationaryShadows) bool {
	return old != nil && s.accepted && old.accepted && !s.failed && !old.failed &&
		s.view == old.view && s.pass == old.pass && s.owner == old.owner && s.layer == old.layer && s.clear == old.clear &&
		s.faces == old.faces && s.cubes == old.cubes && s.count == old.count && s.used == old.used &&
		s.draws == old.draws && bytes.Equal(s.raw[:s.used], old.raw[:old.used])
}
