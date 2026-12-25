// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// EnableStationaryReuse opts into reusing identical opaque attachments on
// Vulkan. The caller must enable this before creating graphics pipelines.
// Every other command (including shadow draws and transitions) still runs.
func (g *GPUDevice) EnableStationaryReuse() {
	g.EnableStationaryProof()
	g.stationary.reuse = true
}

func (k *stationaryKey) combineInputs(draws []ShaderDraw, active []bool) bool {
	if len(draws) != 1 || len(active) != 1 || !active[0] || len(draws[0].instanceGroups) != 1 {
		return false
	}
	m := draws[0].instanceGroups[0].MaterialInstance
	if m == nil || len(m.Textures) != 3 {
		return false
	}
	for i, t := range m.Textures {
		if t == nil || stationaryTexture(t) != k.target.attachments[i] ||
			t.Layout != gpu_types.ImageLayoutShaderReadOnlyOptimal || t.Access != gpu_types.AccessShaderReadBit {
			return false
		}
	}
	return true
}

// Render recording has released the draw lock. A texture reload or
// eviction can now be preparing the next frame. Never wait for it.
func (i stationaryImage) current(t *Texture) bool {
	if t == nil || !t.pendingDataMutex.TryLock() {
		return false
	}
	defer t.pendingDataMutex.Unlock()
	return i == stationaryTexture(t)
}

// Check the actual final inputs after flushUniforms. Never revisit mutable
// simulation data or the draw queues outside the draw lock.
func (k *stationaryKey) late(g *GPUDevice, f int) bool {
	in := &k.inputs
	if in.writes != g.stationary.writes.Load() || in.texelRevision != g.LogicalDevice.materialTexels.revision.Load() || in.descriptors != g.descriptorGeneration ||
		in.mirror != g.LogicalDevice.materialTexels.enabled.Load() || g.rays != nil ||
		len(g.pendingImageWrites) != 0 || len(g.Painter.computeTasks) != 0 || g.geometry.depthPyramid.frames[f].recorded ||
		len(g.geometry.compute.frames[f].jobs) != 0 || len(g.static.late) != 0 || len(g.static.jobs) != 0 ||
		g.static.casters.active != nil || len(g.vfx.jobs) != 0 || g.passes.shadowEyeOverride || g.passes.shadowFailed {
		return false
	}
	v := k.target.view.Value()
	if v == nil {
		return false
	}
	u := g.globalUniformsForView(v)
	if u == nil || u.mapped[f] == nil || narrowGPUFloats || globalUniformBytes != uintptr(len(k.globals)) ||
		u.temporal != nil && u.temporal.active || u.post != nil && u.post.recorded ||
		u.sky != in.sky.Value() || u.surface != in.surface.Value() || u.points != k.shadows.owner.Value() {
		return false
	}
	raw := (*[16224]byte)(u.mapped[f])
	if !bytes.Equal(raw[:284], k.globals[:284]) || !bytes.Equal(raw[288:], k.globals[288:]) {
		return false
	}
	if p := u.points; p != nil {
		if p.plan.count*cubeMapSides != k.shadows.faces {
			return false
		}
		for i := range p.plan.count {
			c := &k.shadows.cubes[i]
			if !c.matches(p.plan.slots[i].light, &p.cubes[i]) || c.depth != p.sampled[i] {
				return false
			}
		}
	}
	if sky := u.sky; sky != nil {
		b := sky.slots[f].block
		if b == nil || b.capacity != in.skySize || len(b.mapped) < 64 || !bytes.Equal(b.mapped[:64], in.skyHeader[:]) {
			return false
		}
		if sky.slots[f].revision != in.skyRevision || sky.world.revision != in.skyRevision ||
			sky.world.version != in.skyVersion || sky.world.pending || sky.slots[f].bake != nil {
			return false
		}
	}
	if s := u.surface; s != nil {
		if !s.ready || s.settings != in.settings || s.failure != nil || s.revision != in.revision ||
			s.chart == nil || s.chartTexture == nil || s.chartTexture != in.atlas.Value() ||
			s.chart.addresses == nil || s.chart.addresses.buffer != in.address {
			return false
		}
	} else if in.settings.Mode != SurfaceGIOff {
		return false
	}
	for i, t := range [...]*Texture{g.Painter.fallbackShadowMap, g.Painter.fallbackCubeShadowMap} {
		if !in.fallback[i].current(t) {
			return false
		}
	}
	for i := range k.count {
		for _, img := range k.draws[i].maps {
			t := img.owner.Value()
			if !img.current(t) {
				return false
			}
		}
	}
	return true
}

func (k *stationaryKey) stored(p *RenderPass) bool {
	if p == nil || p != k.target.pass.Value() || p.Buffer != k.target.framebuffer || !selectionClearPass(p, []*RenderPass{p}) {
		return false
	}
	for i := range p.textures {
		t := &p.textures[i]
		if k.target.attachments[i] != stationaryTexture(t) {
			return false
		}
		if i == 3 {
			if t.Layout != gpu_types.ImageLayoutDepthStencilAttachmentOptimal {
				return false
			}
		} else if t.Layout != gpu_types.ImageLayoutColorAttachmentOptimal || t.Access != gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit {
			return false
		}
	}
	return true
}

func (r *stationaryFrames) batch(g *GPUDevice, k *stationaryKey, f int) bool {
	sc := &g.LogicalDevice.SwapChain
	s := &g.submission
	info := &s.info
	n := r.commands
	idx := g.Painter.imageIndex[f]
	if n != k.shadows.faces || n > len(r.prefix) || s.fence == nil || s.fence != vk.Fence(sc.renderFences[f].Handle) ||
		int(idx) >= len(sc.renderFinishedSemaphores) || info.WaitSemaphoreCount != 1 || info.SignalSemaphoreCount != 1 ||
		info.PWaitSemaphores != &s.wait[0] || info.PSignalSemaphores != &s.signal[0] || info.PWaitDstStageMask != &s.stages[0] ||
		s.wait[0] == nil || s.signal[0] == nil || s.wait[0] != vk.Semaphore(sc.imageSemaphores[f].Handle) ||
		s.signal[0] != vk.Semaphore(sc.renderFinishedSemaphores[idx].Handle) ||
		s.stages[0] != vk.PipelineStageFlags(vc.PipelineStageColorAttachmentOutputBit|vc.PipelineStageTransferBit) ||
		len(g.Painter.writtenCommands) != n+4 || len(s.commands) != n+4 || int(info.CommandBufferCount) != n+4 || info.PCommandBuffers != &s.commands[0] {
		return false
	}
	p, c := g.LogicalDevice.renderPassCache["opaque"], g.LogicalDevice.renderPassCache[combineRenderPassName]
	if c == nil || !k.stored(p) || c.frame != f || p.frame != f || c.activeCmds != nil || p.activeCmds != nil {
		return false
	}
	tail := [...]vk.CommandBuffer{p.cmd[f].buffer, g.Painter.combineCmds[f].buffer, c.cmd[f].buffer, g.Painter.blitCmds[f].buffer}
	for i, cmd := range s.commands {
		if cmd == nil || g.Painter.writtenCommands[i].stage != 1 || g.Painter.writtenCommands[i].buffer != cmd {
			return false
		}
		if i < n {
			if cmd != r.prefix[i] {
				return false
			}
		} else if cmd != tail[i-n] {
			return false
		}
		for j := range i {
			if cmd == s.commands[j] {
				return false
			}
		}
	}
	return true
}

// Each query belongs to one primary command. Require the full sequence
// before omitting an opaque pair. The transitions are measured separately.
func (s *gpuQuerySlot) stationaryQueries(cmds []vk.CommandBuffer, n int, hit bool) bool {
	if n < 0 || len(cmds) != n+4 || s.count > len(s.names) || s.dropped != 0 || s.omitted != 0 ||
		s.submitted || s.selectionFreeScenes != 1 || s.statistics.sample != (GPUPipelineStatistics{}) {
		return false
	}
	i := 0
	for j, c := range cmds {
		name := "point_shadow"
		if j >= n {
			if j == n+1 && !hit {
				continue
			}
			name = [...]string{"opaque", "stationary-inputs", "combine", "blit"}[j-n]
		}
		if i >= s.count || s.names[i] != name || s.stationaryCmds[i] != c {
			return false
		}
		i++
	}
	return i == s.count
}

// The sorted queue batch is the last reversible choice. Until this point
// the ordinary opaque command and its timestamp pair remain intact.
func (g *GPUDevice) stationarySubmit(options queuedCommandSubmitOptions) {
	r := &g.stationary
	if r.phase != stationaryPresent || options.waitForFence || options.errorContext != "present" || r.checked {
		r.reject("incomplete")
		return
	}
	k, f := &r.keys[r.next], g.Painter.currentFrame
	if r.recordingEpoch != recordingFailures.Load() {
		r.reject("recording")
		return
	}
	if !k.late(g, f) {
		r.reject("late")
		return
	}
	if !r.batch(g, k, f) {
		r.reject("batch")
		return
	}
	omit := r.reuse && r.result == "hit"
	cmds := g.submission.commands
	var slot *gpuQuerySlot
	if t := g.timing.Load(); t != nil {
		slot = t.active
		if slot != nil && (slot != &t.slots[f] || t.pool == nil || !slot.stationaryQueries(cmds, r.commands, omit)) {
			r.reject("queries")
			return
		}
	}
	if omit {
		if !r.valid || k.compare(&r.keys[1-r.next]) != "hit" {
			r.reject("changed")
			return
		}
		if slot != nil {
			slot.omitted = r.commands + 1
		}
		copy(cmds[r.commands:], cmds[r.commands+1:])
		g.submission.info.CommandBufferCount--
		r.result = "reused"
	}
	r.checked = true
}

// Read only queries that were actually executed, after the existing fence.
// Pack both spans into the same contiguous order that publish expects.
func (s *gpuQuerySlot) readSubmitted(count uint32, read func(uint32, uint32, uint32) vc.Result) vc.Result {
	if s.omitted == 0 {
		return read(0, count, 0)
	}
	index := s.omitted - 1
	if index < 0 || index >= s.count || count != uint32(s.count*2) || s.names[index] != "opaque" {
		return vc.ErrorInitializationFailed
	}
	start := uint32(2 * index)
	if start != 0 {
		if res := read(0, start, 0); res != vc.Success {
			return res
		}
	}
	if n := count - start - 2; n != 0 {
		if res := read(start+2, n, start); res != vc.Success {
			return res
		}
	}
	copy(s.names[index:], s.names[index+1:s.count])
	s.count--
	s.names[s.count] = ""
	return vc.Success
}
