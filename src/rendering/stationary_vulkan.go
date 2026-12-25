// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"slices"
	"sync/atomic"
	"unsafe"
	"weak"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
)

// EnableStationaryProof collects eligibility only. All render passes are
// still recorded and submitted. Enable before creating graphics pipelines.
func (g *GPUDevice) EnableStationaryProof() { g.stationary.enabled = true }

var stationaryPipelines atomic.Uint64

// Workers also record secondary commands. Any recording failure disqualifies the frame.
var recordingFailures atomic.Uint64

// Check the exact modules passed to Vulkan, including replacements. Every
// successfully created pipeline gets a new identity even on a hot reload.
func stationaryPipeline(s *Shader, vertex, fragment []byte) (uint64, bool) {
	d := &s.data
	if !s.RenderId.graphicsPipeline.IsValid() || d.standaloneFragment || d.Geometry != "" ||
		d.Compute != "" || d.TessellationControl != "" || d.TessellationEvaluation != "" ||
		d.samplesScene || d.postField || s.pipelineInfo == nil {
		return 0, false
	}
	shadow := s.pipelineInfo.PushConstant.Size == 4
	if !shadow && s.pipelineInfo.PushConstant.Size != 0 {
		return 0, false
	}
	inspect := spirv.ReuseBindings
	if shadow {
		inspect = spirv.ReuseShadowBindings
	}
	v, ok := inspect(vertex, spirv.Vertex)
	if !ok || !stationaryBindings(v, true, shadow) {
		return 0, false
	}
	var f []spirv.Descriptor
	if s.RenderId.tileReader {
		if shadow || len(d.drawInputs) != 1 || d.drawInputs[0] != (shaderDrawInput{index: 0, binding: 15}) ||
			!d.surfaceGI || !d.surfaceGIVertex || !d.surfaceGIAtlas || !opaqueTilePass(s.renderPass.Value()) {
			return 0, false
		}
		// The single additional binding aliases the tracked HDR attachment.
		// TileBindings proves the guarded access and exact slot. All other
		// resources still need the ordinary stationary descriptor proof.
		f, ok = spirv.TileBindings(fragment)
		if !ok || len(f) == 0 || f[len(f)-1].Binding != 15 {
			return 0, false
		}
		f = f[:len(f)-1]
	} else {
		if len(d.drawInputs) != 0 {
			return 0, false
		}
		f, ok = inspect(fragment, spirv.Fragment)
	}
	if !ok || !stationaryBindings(f, false, shadow) {
		return 0, false
	}
	return stationaryPipelines.Add(1), shadow
}

func stationaryBindings(bindings []spirv.Descriptor, vertex, shadow bool) bool {
	var seen uint32
	for _, b := range bindings {
		if b.Set != 0 || b.Binding > 14 || seen&(1<<b.Binding) != 0 {
			return false
		}
		seen |= 1 << b.Binding
		kind, n := spirv.CombinedImageSampler, uint32(1)
		switch b.Binding {
		case 0:
			kind = spirv.UniformBuffer
		case 1:
			n = 4
		case 2:
			n = 3
		case 3:
			n = 2
		case 8, 12, 14:
			kind = spirv.StorageBuffer
		case 13:
		default:
			return false
		}
		if b.Kind != kind || b.Count != n || shadow && b.Binding != 0 ||
			vertex && b.Binding != 0 && b.Binding != 12 {
			return false
		}
	}
	return true
}

type stationaryTexels = vk.DescriptorBufferInfo

type stationaryImage struct {
	owner           weak.Pointer[Texture]
	image           gpu_types.Image
	memory          gpu_types.DeviceMemory
	view            gpu_types.ImageView
	sampler         gpu_types.Sampler
	upload, content uint64
}

func stationaryTexture(t *Texture) stationaryImage {
	return stationaryImage{weak.Make(t), t.Image, t.Memory, t.View, t.Sampler, t.uploadGeneration, t.contentRevision}
}

func (i stationaryImage) aliases(t *Texture) bool {
	return t == nil || i.image == t.Image || i.view == t.View || i.memory == t.Memory
}

type stationaryDraw struct {
	pipeline                              uint64
	handle                                gpu_types.Pipeline
	depthWrite, depthShade, depthIncident gpu_types.Pipeline
	mesh                                  weak.Pointer[Mesh]
	vertices, indices                     gpu_types.Buffer
	pose, topology, count                 uint32
	instance                              weak.Pointer[DrawInstanceViewState]
	revision                              uint64
	start, size                           int
	maps                                  [4]stationaryImage
	texels                                vk.DescriptorBufferInfo
	shadows                               bool
	lattice                               gpu_types.Buffer
	first, length                         uint32
}

type stationaryTarget struct {
	view        weak.Pointer[RenderView]
	pass        weak.Pointer[RenderPass]
	framebuffer gpu_types.FrameBuffer
	raster      vk.Extent2D
	clears      [4]vk.ClearValue
	attachments [4]stationaryImage
	layer       RenderLayerMask
	depthFirst  bool
}

type stationaryInputs struct {
	texelRevision           uint64
	descriptors             uint64
	atlas                   weak.Pointer[TextureId]
	address                 gpu_types.Buffer
	mirror                  bool
	writes                  uint64
	skyHeader               [64]byte
	skySize                 int
	fallback                [2]stationaryImage
	sky                     weak.Pointer[skyGPU]
	skyVersion, skyRevision uint64
	surface                 weak.Pointer[surfaceGPU]
	settings                SurfaceGISettings
	revision                uint64
}

type stationaryKey struct {
	target    stationaryTarget
	inputs    stationaryInputs
	globals   [16224]byte
	count     int
	draws     [64]stationaryDraw
	used      int
	raw       [16384]byte
	bases     [256]uint32
	instances int
	shadows   stationaryShadows
}

const StationaryKeyBytes = int(unsafe.Sizeof(stationaryKey{}))

var _ [262144 - StationaryKeyBytes]byte

func (k *stationaryKey) compare(old *stationaryKey) string {
	if k.target != old.target {
		return "target"
	}
	if k.globals != old.globals {
		return "globals"
	}
	if k.inputs.skyHeader != old.inputs.skyHeader {
		return "sky_header"
	}
	if k.inputs.texelRevision != old.inputs.texelRevision {
		return "texel_write"
	}
	if k.inputs.writes != old.inputs.writes {
		return "image_write"
	}
	if k.inputs != old.inputs {
		return "resources"
	}
	if !k.shadows.equal(&old.shadows) {
		return "shadows"
	}
	if k.used != old.used || !bytes.Equal(k.raw[:k.used], old.raw[:old.used]) {
		return "instances"
	}
	if k.instances != old.instances || !slices.Equal(k.bases[:k.instances], old.bases[:old.instances]) {
		return "placement"
	}
	if k.count != old.count {
		return "count"
	}
	for i := range k.count {
		if k.draws[i] != old.draws[i] {
			return "draw"
		}
	}
	return "hit"
}

// Store no strong references to scene resources. Rotating fence slots contain
// equivalent logical publications only when the corresponding revision agrees.
// A rejected frame severs the chain even if the next input matches the old key.
type stationaryFrames struct {
	recordingEpoch          uint64
	enabled, reuse, checked bool
	prefix                  [MaxPointShadowMaps * cubeMapSides]vk.CommandBuffer
	commands                int
	keys                    *[2]stationaryKey
	next                    int
	valid                   bool
	phase                   int
	result, last            string
	writes                  atomic.Uint64
}

const (
	stationaryIdle = iota
	stationaryPlan
	stationaryOpaque
	stationaryCombine
	stationaryBlit
	stationaryPresent
	stationaryRejected
)

func (r *stationaryFrames) reject(reason string) {
	if r.phase != stationaryRejected {
		r.result = "reject_" + reason
	}
	r.valid = false
	r.phase = stationaryRejected
}

func (r *stationaryFrames) begin() {
	if r.phase != stationaryIdle {
		r.valid = false
	}
	r.checked = false
	r.recordingEpoch = recordingFailures.Load()
	clear(r.prefix[:])
	r.phase = stationaryPlan
	r.result = "incomplete"
	if r.keys == nil {
		r.keys = new([2]stationaryKey)
	}
	r.keys[r.next].shadows = stationaryShadows{}
}

func (g *GPUDevice) stationaryPlan(d *Drawings, views []RenderViewFrame, shadows bool) {
	r := &g.stationary
	if r.phase != stationaryPlan || shadows || len(views) != 1 || g.rays != nil ||
		g.LogicalDevice.pipelineStatistics || narrowGPUFloats {
		r.reject("plan")
		return
	}
	v := &views[0]
	if !v.IsEnabled() || v.Target() != nil || v.ViewMode() != RenderViewModeNormal ||
		v.Options.viewportDisplay() != nil || v.Options.TemporalAA || v.Options.UIIsolation {
		r.reject("view")
		return
	}
	// Restrict to a single ordinary scene with no optional attachment writers.
	n := 0
	for _, step := range d.plan {
		group := &d.renderPassGroups[step.group]
		if step.shadow || !group.activeForView(v) {
			continue
		}
		if group.renderPass != g.LogicalDevice.renderPassCache["opaque"] {
			r.reject("other_pass")
			return
		}
		n++
	}
	if n != 1 {
		r.reject("passes")
		return
	}
	r.phase = stationaryOpaque
}

func (g *GPUDevice) stationaryPass(p *RenderPass, view RenderViewFrame, layer RenderLayerMask,
	drawings []ShaderDraw, materials []*Material, active []bool, ext vk.Extent2D, clears []vk.ClearValue, shadows []TextureId, depthFirst bool) {
	r := &g.stationary
	if r.phase == stationaryRejected {
		return
	}
	if r.phase == stationaryOpaque && view.pointFace != 0 {
		idx := r.keys[r.next].shadows.faces
		if idx >= len(r.prefix) || p.activePrimaryCommand() == nil {
			r.reject("prefix")
			return
		}
		r.prefix[idx] = p.activePrimaryCommand().buffer
		if !r.keys[r.next].shadows.record(g, p, view, layer, drawings, materials, active, ext, clears) {
			r.reject("caster")
		}
		return
	}
	if r.phase == stationaryCombine {
		if !r.keys[r.next].combineInputs(drawings, active) {
			r.reject("inputs")
			return
		}
		// One opaque command followed by the existing read transitions.
		if p != g.LogicalDevice.renderPassCache[combineRenderPassName] || len(g.Painter.writtenCommands) != r.commands+2 ||
			view.Target() != nil || len(p.textures) == 0 || !selectionFreeSceneActive(r.keys[r.next].target, g, view) {
			r.reject("combine")
			return
		}
		for i := range p.textures {
			if r.keys[r.next].aliases(&p.textures[i]) {
				r.reject("combine_alias")
				return
			}
		}
		r.phase = stationaryBlit
		return
	}
	if r.phase != stationaryOpaque || p != g.LogicalDevice.renderPassCache["opaque"] ||
		!selectionClearPass(p, []*RenderPass{p}) || g.Painter.drawScratch.selectionFreePass != p ||
		len(clears) != 4 || view.Target() != nil || view.pointFace != 0 {
		r.reject("opaque")
		return
	}
	frame := g.Painter.currentFrame
	if (p.construction.depthPyramid && !p.construction.currentDepth) || len(g.static.late) != 0 ||
		len(g.static.jobs) != 0 || g.static.casters.active != nil || len(g.vfx.jobs) != 0 ||
		len(g.geometry.compute.frames[frame].jobs) != 0 || len(g.pendingImageWrites) != 0 ||
		len(g.Painter.computeTasks) != 0 || g.passes.shadowEyeOverride {
		r.reject("jobs")
		return
	}
	r.commands = len(g.Painter.writtenCommands)
	k := &r.keys[r.next]
	if !k.shadows.accepts(g, shadows, view) {
		r.reject("shadows")
		return
	}
	k.target = stationaryTarget{view: weak.Make(view.Key()), pass: weak.Make(p), framebuffer: p.Buffer, raster: ext, layer: layer, depthFirst: depthFirst}
	copy(k.target.clears[:], clears)
	for i := range p.textures {
		t := &p.textures[i]
		a := &p.construction.AttachmentDescriptions[i]
		want := gpu_types.ImageLayoutColorAttachmentOptimal
		if i == 3 {
			want = gpu_types.ImageLayoutDepthStencilAttachmentOptimal
		}
		if k.shadows.aliases(t) || !t.IsValid() || !t.Memory.IsValid() || !t.View.IsValid() ||
			t.Width != int(ext.Width) || t.Height != int(ext.Height) || t.MipLevels != 1 || t.LayerCount != 1 ||
			a.InitialLayout != want || a.FinalLayout != want || t.Layout != want {
			r.reject("attachment")
			return
		}
		for j := range i {
			if k.target.attachments[j].aliases(t) {
				r.reject("alias")
				return
			}
		}
		k.target.attachments[i] = stationaryTexture(t)
	}
	if reason := k.resources(g, view); reason != "" {
		r.reject(reason)
		return
	}
	k.count, k.used, k.instances = 0, 0, 0
	for i := range drawings {
		d := &drawings[i]
		m := materials[i]
		if m == nil || m.renderPass != p || m.Shader == nil || !m.Shader.RenderId.IsValid() ||
			m.Shader.RenderId.stationary == 0 || m.Shader.RenderId.stationaryShadow || d.pushConstantData != nil {
			r.reject("program")
			return
		}
		before := k.count
		for j := range d.instanceGroups {
			group := &d.instanceGroups[j]
			if !group.MatchesLayer(layer) {
				continue
			}
			if reason := k.draw(g, group, m.Shader, view.Key(), frame); reason != "" {
				r.reject(reason)
				return
			}
		}
		if active[i] != (before != k.count) {
			r.reject("active")
			return
		}
	}
	if k.count == 0 {
		r.reject("empty")
		return
	}
	r.result = "cold"
	if r.valid {
		r.result = k.compare(&r.keys[1-r.next])
	}
	r.phase = stationaryCombine
}

func selectionFreeSceneActive(target stationaryTarget, g *GPUDevice, view RenderViewFrame) bool {
	return target.view.Value() == view.Key() && target.pass.Value() == g.Painter.drawScratch.selectionFreePass
}

func (k *stationaryKey) aliases(t *Texture) bool {
	if k.shadows.aliases(t) {
		return true
	}
	for _, a := range k.target.attachments {
		if a.aliases(t) {
			return true
		}
	}
	return false
}

func (k *stationaryKey) resources(g *GPUDevice, view RenderViewFrame) string {
	u := g.globalUniformsForView(view.Key())
	frame := g.Painter.currentFrame
	if u == nil || u.mapped[frame] == nil || u.temporal != nil && u.temporal.active ||
		uintptr(len(k.globals)) != unsafe.Sizeof(GlobalShaderData{}) ||
		unsafe.Offsetof(GlobalShaderData{}.Time) != 284 || globalUniformBytes != uintptr(len(k.globals)) {
		return "uniforms"
	}
	k.globals = *(*[16224]byte)(u.mapped[frame])
	clear(k.globals[284:288]) // Only the audited pair may ignore the unused clock.
	in := &k.inputs
	*in = stationaryInputs{descriptors: g.descriptorGeneration, mirror: g.LogicalDevice.materialTexels.enabled.Load(),
		writes: g.stationary.writes.Load(), texelRevision: g.LogicalDevice.materialTexels.revision.Load(), settings: view.Options.surfaceGI}
	for i, t := range [...]*Texture{g.Painter.fallbackShadowMap, g.Painter.fallbackCubeShadowMap} {
		if !textureDescriptorReady(t) || k.aliases(t) {
			return "fallback"
		}
		in.fallback[i] = stationaryTexture(t)
	}
	if sky := u.sky; sky != nil {
		slot := &sky.slots[frame]
		if slot.block == nil || !slot.block.buffer.IsValid() || slot.bake != nil || sky.world.pending ||
			slot.revision == 0 || slot.revision != sky.world.revision || sky.world.version != view.Options.skyVersion {
			return "sky"
		}
		if len(slot.block.mapped) < 64 {
			return "sky_header"
		}
		copy(in.skyHeader[:], slot.block.mapped[:64])
		in.skySize = slot.block.capacity
		in.sky, in.skyVersion, in.skyRevision = weak.Make(sky), sky.world.version, slot.revision
	} else if view.Options.Lighting.Skylight.Active() {
		return "missing_sky"
	}
	if s := u.surface; s != nil {
		if !s.ready || s.failure != nil || s.scene == nil || s.scene != view.surface || s.settings != in.settings ||
			s.settings.ChartCheck == SurfaceChartOff || s.stats.Skipped != 0 || s.chart == nil || s.chart.addresses == nil ||
			s.chartTexture == nil || !s.chartTexture.IsValid() || !s.chart.addresses.buffer.IsValid() {
			return "surface"
		}
		in.surface, in.revision = weak.Make(s), s.revision
		if k.aliases(&Texture{TextureId: *s.chartTexture}) {
			return "alias"
		}
		in.atlas, in.address = weak.Make(s.chartTexture), s.chart.addresses.buffer
	} else if in.settings.Mode != SurfaceGIOff {
		return "missing_surface"
	}
	return ""
}

func (k *stationaryKey) draw(g *GPUDevice, group *DrawInstanceGroup, shader *Shader, view *RenderView, frame int) string {
	m := group.Mesh
	state := group.viewStates[view]
	if m == nil || !group.IsReady() || group.destroyed || m.dynamic || m.trackDeformation ||
		group.gpuSprites || group.spriteBatch || group.spriteSurface != nil || group.static != nil ||
		state == nil || state.static != nil || !state.frameData.ready || len(state.frameData.bound) != 0 ||
		state.frameData.visibleCount != state.visibleCount {
		return "group"
	}
	if state.visibleCount == 0 {
		return ""
	}
	if shader.RenderId.tileReader && (shader.renderPass.Value() != k.target.pass.Value() || !opaqueTilePass(k.target.pass.Value())) {
		return "incident_pass"
	}
	if source := m.virtual; source != nil {
		m = state.geometry.original
		if m == nil || m != source.original || m.virtual != nil || m.dynamic || m.trackDeformation || !m.IsReady() {
			return "paged"
		}
	} else if state.geometry.original != nil {
		return "source"
	}
	if m.MeshId.native != nil || m.MeshId.indexCount == 0 || m.MeshId.vertexCount == 0 {
		return "mesh"
	}
	n := state.visibleCount
	stride := int(group.instanceSize)
	if stride != int(shader.DriverData.Stride) || len(state.boundBuffers) != 0 || !state.descriptorCache.valid[frame] {
		return "stream"
	}
	if k.count >= len(k.draws) || n < 1 || n > len(k.bases)-k.instances || stride <= 0 ||
		stride > (len(k.raw)-k.used)/n || len(state.frameData.raw) != n*stride ||
		state.geometry.debug || state.geometry.culled || len(state.geometry.ranges) != 0 || len(state.geometry.indirect) != 0 ||
		state.upload.needs(frame) || !state.generatedSets || state.descriptorLayout != shader.RenderId.descriptorSetLayout ||
		!state.instanceBuffer.buffers[frame].IsValid() || !state.InstanceDriverData.descriptorSets[frame].IsValid() {
		return "instance"
	}
	if !stationaryShadowUpload(state, frame, stride, g.PhysicalDevice.instanceVertexStride(shader)) {
		return "upload"
	}
	mat := group.MaterialInstance
	if mat == nil || len(mat.Textures) != 4 || len(state.imageInfos) != 4 {
		return "material"
	}
	d := &k.draws[k.count]
	*d = stationaryDraw{pipeline: shader.RenderId.stationary, handle: shader.RenderId.graphicsPipeline,
		mesh: weak.Make(m), vertices: m.MeshId.vertexBuffer, indices: m.MeshId.indexBuffer,
		pose: m.geometryRevision, topology: m.topologyRevision, count: m.MeshId.indexCount,
		instance: weak.Make(state), revision: state.frameData.revision, shadows: mat.ReceivesShadows}
	if k.target.depthFirst {
		d.depthWrite, d.depthShade = shader.RenderId.depthWrite, shader.RenderId.depthShade
		if !d.depthWrite.IsValid() || !d.depthShade.IsValid() {
			return "depth_program"
		}
	}
	d.texels = state.stationaryTexels
	d.start, d.size = k.used, n*stride
	copy(k.raw[k.used:], state.frameData.raw)
	k.used += d.size
	for i, t := range mat.Textures {
		if !textureDescriptorReady(t) || !t.Memory.IsValid() || k.aliases(t) ||
			state.imageInfos[i].ImageView != t.View || state.imageInfos[i].Sampler != t.Sampler {
			return "texture"
		}
		d.maps[i] = stationaryTexture(t)
	}
	if a := k.inputs.surface.Value(); a != nil {
		c := state.chart
		if c == nil || a.chart.draws[state] != c || len(c.offsets) < n || !shader.data.surfaceGIAtlas {
			return "chart"
		}
		if c.replacement != nil {
			d.lattice = c.replacement.buffer
		}
		d.first, d.length = c.first, c.count
		tile := k.inputs.settings.ChartCheck.tileInput()
		if tile != shader.RenderId.tileReader || tile != (a.chart.relayShape == 1) {
			return "incident_mode"
		}
		if a.chart.relayShape != 0 {
			d.depthIncident = shader.RenderId.depthIncident
			row := a.chart.relayRow(state, frame)
			if !d.depthIncident.IsValid() || !k.target.depthFirst || row == nil || row[0] != a.chart.relayShape ||
				tile && row[2] != tileTag {
				return "incident_header"
			}
			// Culled or reordered instances require the same conservative
			// redraw as any other noncanonical chart binding.
			if !a.chart.relayCanonical(state, frame) {
				return "mutable_chart"
			}
		} else if !a.chart.fixed || state.stationaryOffset != a.chart.stride*maxFramesInFlight+c.offset {
			return "mutable_chart"
		}
		// Compare the immutable header consumed by this draw.
		row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.chart.addresses.mapped[a.chart.stride*maxFramesInFlight+c.offset])), 4+n)
		copy(k.bases[k.instances:], row[4:])
		k.instances += n
	} else if state.chart != nil || state.lattice != nil {
		return "unexpected_chart"
	}
	k.count++
	return ""
}

func (r *stationaryFrames) finishBlit(commands int) {
	if r.phase != stationaryBlit || commands != r.commands+4 {
		r.reject("blit")
		return
	}
	r.phase = stationaryPresent
}

// The current key becomes the sole predecessor only after queue submission
// and presentation both succeeded. Never stitch over an unobserved frame.
func (g *GPUDevice) stationaryPresented(success bool) {
	r := &g.stationary
	if !success || r.phase != stationaryPresent || !r.checked {
		r.reject("present")
	} else if in := &r.keys[r.next].inputs; in.descriptors != g.descriptorGeneration ||
		in.writes != r.writes.Load() || in.texelRevision != g.LogicalDevice.materialTexels.revision.Load() {
		r.reject("late_write")
	} else {
		r.valid = true
		r.next = 1 - r.next
	}
	r.last = r.result
	r.phase = stationaryIdle
	if t := g.timing.Load(); t != nil && t.active != nil {
		t.active.stationary = r.last
	}
}

// StationaryProof reports the preceding presentation on the render thread.
func (g *GPUDevice) StationaryProof() string { return g.stationary.last }
