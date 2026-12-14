package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// The depth passes own different instance buffers. Record their visibility
// into a primary queued before the first draw, closing it once all three
// receiver crops and stream addresses are known. Only the swapchain view
// can use this recorder, at most once per fenced slot per frame.
type shadowClassification struct {
	recording shadowRecording
	shader    *Shader
	commands  [maxFramesInFlight]CommandRecorder
	active    *CommandRecorder
	used      bool
	ballot    bool
	jobs      []*staticInstanceFrame
	matches   map[*staticLeafList][3]*staticInstanceFrame
}

type shadowBindings struct {
	sets    [maxFramesInFlight]gpu_types.DescriptorSet
	pool    gpu_types.DescriptorPool
	outputs [maxFramesInFlight][3]staticSlice
}

func supportsCasterBallot(p vk.PhysicalDeviceSubgroupProperties) bool {
	const required = vulkan_const.SubgroupFeatureBasicBit | vulkan_const.SubgroupFeatureBallotBit
	return p.SupportedStages&vk.ShaderStageFlags(vulkan_const.ShaderStageComputeBit) != 0 &&
		p.SupportedOperations&vk.SubgroupFeatureFlags(required) == vk.SubgroupFeatureFlags(required)
}

func (device *GPUPhysicalDevice) casterBallot() bool {
	if device.Properties.ApiVersion < vulkan_const.ApiVersion11 || os.Getenv("KAIJU_SHADOW_BALLOT") == "0" {
		return false
	}
	group := vk.PhysicalDeviceSubgroupProperties{SType: vulkan_const.StructureTypePhysicalDeviceSubgroupProperties}
	p := vk.PhysicalDeviceProperties2{SType: vulkan_const.StructureTypePhysicalDeviceProperties2, PNext: unsafe.Pointer(&group)}
	return vk.GetPhysicalDeviceProperties2(vk.PhysicalDevice(device.handle), &p) && supportsCasterBallot(group)
}

func (c *shadowClassification) init(g *GPUDevice) {
	const path = "scene_casters.comp.spv"
	const ballot = "scene_casters_ballot.comp.spv"
	db := g.Painter.caches.AssetDatabase()
	if os.Getenv("KAIJU_SHADOW_CLASSIFY") == "0" || !db.Exists(path) {
		return
	}
	var layouts []ShaderLayout
	for i := range 4 {
		layouts = append(layouts, ShaderLayout{Binding: i, Type: "StorageBuffer", Count: 1, Source: "buffer"})
	}
	for _, variant := range [...]string{ballot, path} {
		if variant == ballot && (!db.Exists(ballot) || !g.PhysicalDevice.casterBallot()) {
			continue
		}
		shader := NewShader(ShaderDataCompiled{Name: "Cascade visibility", Compute: variant, LayoutGroups: []ShaderLayoutGroup{{Type: "Compute", Layouts: layouts}}})
		if g.CreateShader(shader, db) == nil {
			c.shader = shader
			c.ballot = variant == ballot
			c.matches = make(map[*staticLeafList][3]*staticInstanceFrame)
			return
		}
	}
}

func (c *shadowClassification) destroy(g *GPUDevice) {
	c.recording.stop()
	if c.shader != nil {
		g.destroyShaderHandleImpl(c.shader.RenderId)
	}
	for i := range c.commands {
		if c.commands[i].buffer != nil {
			c.commands[i].Destroy(g)
		}
	}
}

// Start the first shadow timestamp before the shared work so the frame
// and shadow measurements include classification, uploads and readback.
func (c *shadowClassification) begin(g *GPUDevice, r *RenderPass, cmd vk.CommandBuffer) gpuTimingScope {
	name := r.construction.Name
	if c.shader == nil || c.used || name != "light_offscreen" || g.passes.shadowCoverage.w == 0 || len(g.static.jobs) == 0 {
		return g.beginGPUTiming(cmd, name)
	}
	first := &c.commands[g.Painter.currentFrame]
	if first.buffer == nil {
		rec, err := NewCommandRecorder(g)
		if err != nil {
			return g.beginGPUTiming(cmd, name)
		}
		*first = rec
	}
	first.Begin()
	c.used = true
	c.active = first
	g.Painter.forceQueueCommand(*first, false)
	t := g.beginGPUTiming(first.buffer, name)
	t.cmd = cmd
	return t
}

func (c *shadowClassification) collect(jobs []*staticInstanceFrame, cascade int, full bool) {
	c.jobs = append(c.jobs, jobs...)
	if !full {
		return
	}
	for _, f := range jobs {
		p := f.chunk.pages
		// A host fallback may change which buffer a leaf addresses.
		// Keep diagonal repairs and host promotions on the normal shader.
		if p == nil || !p.compact || p.retry || f.key.twoStrips {
			continue
		}
		group := c.matches[p.list]
		if group[cascade] == nil {
			group[cascade] = f
			c.matches[p.list] = group
		}
	}
}

func compatibleCasters(group [3]*staticInstanceFrame) bool {
	first := group[0]
	if first == nil {
		return false
	}
	for _, f := range group[1:] {
		if f == nil || f.chunk.pages.src != first.chunk.pages.src || f.chunk.pages.list != first.chunk.pages.list ||
			f.batch.GroupsX != first.batch.GroupsX || f.pageVersion != first.pageVersion || f.key.detail != first.key.detail {
			return false
		}
	}
	return true
}

// SplitStaticTail reserves sixteen words for either a diagonal strip
// (mode 1) or the receiver hull (mode 2). update resets the mode before
// each dispatch. The fused shader reads all planes even for an empty hull.
func (f *staticInstanceFrame) writeCasterHull() {
	at := int(f.chunk.template.Words[1]) - 16
	f.batch.Words[at] = 2
	for j, p := range f.key.hull {
		for k, v := range p {
			f.batch.Words[at+1+4*j+k] = floatWord(v)
		}
	}
}

func (c *shadowClassification) bind(g *GPUDevice, group [3]*staticInstanceFrame) bool {
	ch := group[0].chunk
	if ch.cascades == nil {
		sets, pool, err := g.createDescriptorSet(c.shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return false
		}
		ch.cascades = &shadowBindings{sets: sets, pool: pool}
	}
	b := ch.cascades
	slot := g.Painter.currentFrame
	set := vk.DescriptorSet(b.sets[slot].Handle)
	update := func(binding uint32, s staticSlice) {
		info := bufferInfo(vk.Buffer(s.block.buffer.Handle), vk.DeviceSize(s.size))
		info.Offset = s.offset
		write := prepareSetWriteBuffer(set, []vk.DescriptorBufferInfo{info}, binding, vulkan_const.DescriptorTypeStorageBuffer)
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	}
	if b.outputs[slot][0].block == nil {
		src := ch.pages.src
		update(0, staticSlice{block: src.local, size: len(src.batch.Words) * 4})
	}
	for i, f := range group {
		f.writeCasterHull()
		out := f.chunk.output
		if b.outputs[slot][i] != out {
			update(uint32(i+1), out)
			b.outputs[slot][i] = out
		}
	}
	group[0].cascadeSet = set
	group[1].joined, group[2].joined = true, true
	return true
}

func (g *GPUDevice) finishShadowClassification() {
	c := &g.static.casters
	c.recording.finish(g)
	if c.active == nil {
		return
	}
	for _, group := range c.matches {
		if compatibleCasters(group) && c.bind(g, group) {
			g.passes.geometry.ShadowStaticDispatches -= 2
			g.static.pages.stats.VisibilityDispatches -= 2
			if c.ballot {
				g.static.pages.stats.ShadowBallotDispatches++
			}
		}
	}
	g.static.dispatch(c.active.buffer, c.jobs)
	c.active.End()
	c.active = nil
	clear(c.matches)
	clear(c.jobs)
	c.jobs = c.jobs[:0]
}
