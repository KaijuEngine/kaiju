package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type skySlot struct {
	dispatch bool
	block    *geometryBlock
	grids    [2]lighting.Grid
	revision uint64
	bake     *lighting.Bake
	density  []uint32
}
type skyGPU struct {
	world   skyCache
	slots   [maxFramesInFlight]skySlot
	sets    [maxFramesInFlight]gpu_types.DescriptorSet
	pool    gpu_types.DescriptorPool
	barrier vk.MemoryBarrier
	set     vk.DescriptorSet
}

func (g *GPUDevice) releaseSky(state *globalUniformBufferSet, deferFree bool) {
	s := state.sky
	if s == nil {
		return
	}
	for i := range s.slots {
		if b := s.slots[i].block; b != nil {
			if deferFree {
				g.LogicalDevice.retireGeometryBlock(b)
			} else {
				b.destroy(g)
			}
		}
	}
	if s.pool.IsValid() {
		if deferFree {
			g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: s.pool, sets: s.sets})
		} else {
			gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(s.pool, validDescriptorSets(s.sets))
		}
	}
	state.sky = nil
	g.invalidateDescriptorCache()
}

func (g *GPUDevice) skyPipeline(s *skyGPU) bool {
	if g.skyShader == nil {
		db := g.Painter.caches.AssetDatabase()
		shader := newBuiltinComputeShader("sky_visibility.comp.spv")
		if err := g.CreateShader(shader, db); err != nil {
			slog.Error("skylight compute", "error", err)
			return false
		}
		g.skyShader = shader
	}
	if !s.pool.IsValid() {
		sets, pool, err := g.createDescriptorSet(g.skyShader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			slog.Error("skylight descriptors", "error", err)
			return false
		}
		s.sets, s.pool = sets, pool
	}
	return true
}
func (g *GPUDevice) prepareSkylight(state *globalUniformBufferSet, view RenderViewFrame) {
	v := view.Key()
	if v == nil {
		return
	}
	s := view.Options.Lighting.Skylight
	baked := view.Options.skyBake
	if !s.Active() || view.Options.UIIsolation || s.Mode == "baked" && !baked.Matches(s) {
		if state.sky != nil {
			g.releaseSky(state, true)
			v.mutex.Lock()
			v.skyStats = SkylightStats{}
			v.mutex.Unlock()
		}
		return
	}
	if state.sky == nil {
		state.sky = &skyGPU{}
	}
	sky := state.sky
	frame := g.Painter.currentFrame
	ubo := (*GlobalShaderData)(state.mapped[frame])
	slot := &sky.slots[frame]
	stats := SkylightStats{Probes: s.Cells(), Baked: s.Mode == "baked"}
	if !stats.Baked && !g.skyPipeline(sky) {
		return
	}
	if slot.block == nil || slot.block.capacity != s.SlotBytes() {
		b := newGeometryBlock(g, s.SlotBytes(), gpu_types.BufferUsageStorageBufferBit)
		if b == nil {
			return
		}
		if slot.block != nil {
			g.LogicalDevice.retireGeometryBlock(slot.block)
		}
		clear(b.mapped[:64]) // deterministic dispatch header, including unused words
		*slot = skySlot{block: b}
		if !stats.Baked {
			info := bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
			write := prepareSetWriteBuffer(vk.DescriptorSet(sky.sets[frame].Handle), []vk.DescriptorBufferInfo{info}, 0, vc.DescriptorTypeStorageBuffer)
			vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
			slot.density = make([]uint32, s.Cells())
		}
	}
	for i := range sky.slots {
		if b := sky.slots[i].block; b != nil {
			stats.BufferBytes += b.capacity
		}
	}
	if stats.Baked {
		if slot.bake != baked {
			slot.bake = baked
			stats.UploadedBytes = copy(slot.block.mapped[64:], baked.Probes)
			for level := range 2 {
				slot.grids[level] = s.Grid(baked.Center, level)
			}
		}
	} else {
		eye := matrix.Vec3{ubo.CameraPosition[0], ubo.CameraPosition[1], ubo.CameraPosition[2]}
		sky.world.update(&v.skyScene, eye, s, g.geometry.frame, view.Options.skyVersion)
		if slot.revision != sky.world.revision {
			sky.solve(g, frame, &stats)
		} else if slot.dispatch {
			// This frame slot's fence has retired the dispatch. The first word
			// is the grid size, the rest is scratch for the compute pass. Expose
			// a deterministic idle header even after different partial updates.
			clear(slot.block.mapped[4:64])
			slot.dispatch = false
			stats.UploadedBytes += 60
		}
	}
	slot.applySkylight(ubo, s)
	v.mutex.Lock()
	v.skyStats = stats
	if t := g.timing.Load(); t != nil && t.active != nil {
		t.active.sky = stats
	}
	v.mutex.Unlock()
}

func (slot *skySlot) applySkylight(ubo *GlobalShaderData, s lighting.Skylight) {
	for level, grid := range slot.grids {
		ubo.SkyGrids[level] = grid.Origin.AsVec4WithW(1 / matrix.Float(grid.Cell))
	}
	debug := float32(0)
	switch s.Debug {
	case "sky_visibility":
		debug = 1
	case "bent_normals":
		debug = 2
	case "occlusion":
		debug = 3
	}
	ubo.SkyParams = matrix.NewVec4(float32(s.Resolution), s.Strength, s.Indoor, s.Outdoor)
	ubo.SkyTint = s.Color.Scale(matrix.Float(s.Intensity)).AsVec4WithW(matrix.Float(debug))
	ubo.SceneIndirect[0] = matrix.Float(s.ScreenRadius)
	ubo.SceneIndirect[1] = matrix.Float(s.ScreenStrength)
}

// Each in-flight slot owns a coherent field. On a changed grid dispatch just
// the receiver prism below changed voxels. The other probes stay resident.
func (s *skyGPU) solve(g *GPUDevice, frame int, stats *SkylightStats) {
	f := &s.slots[frame]
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[0])), f.block.capacity/4)
	groups := s.world.packSkyUpdate(f, words, stats)
	f.dispatch = true
	if groups > 0 {
		cmd, err := g.Painter.nextTargetBlitCommand(g)
		if err != nil {
			slog.Error("recording skylight", "error", err)
			f.grids = [2]lighting.Grid{}
			return
		}
		t := g.beginGPUTiming(cmd.buffer, "sky_visibility")
		id := g.skyShader.RenderId
		s.set = vk.DescriptorSet(s.sets[frame].Handle)
		vk.CmdBindPipeline(cmd.buffer, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
		vk.CmdBindDescriptorSets(cmd.buffer, vc.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &s.set, 0, nil)
		vk.CmdDispatch(cmd.buffer, uint32(groups), 2, 1)
		s.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit)}
		vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 1, &s.barrier, 0, nil, 0, nil)
		t.end()
		cmd.End()
		g.Painter.forceQueueCommand(*cmd, true)
	}
	f.revision = s.world.revision
}

func (s *skyCache) packSkyUpdate(f *skySlot, words []uint32, stats *SkylightStats) int {
	n := s.config.Resolution
	cells := n * n * n
	words[0] = uint32(n)
	groups := 0
	for l := range 2 {
		volume := &s.combined[l]
		start := l * cells
		mirror := f.density[start : start+cells]
		dst := words[16+2*cells+start:]
		lo, hi := [3]int{n, n, n}, [3]int{-1, -1, -1}
		if f.grids[l] != volume.Grid {
			f.grids[l] = volume.Grid
			copy(mirror, volume.Density)
			copy(dst, volume.Density)
			stats.UploadedBytes += 4 * cells
			lo, hi = [3]int{}, [3]int{n - 1, n - 1, n - 1}
		} else {
			for i, d := range volume.Density {
				if mirror[i] == d {
					continue
				}
				mirror[i], dst[i] = d, d
				stats.UploadedBytes += 4
				pt := [3]int{i % n, (i / n) % n, i / (n * n)}
				for k, x := range pt {
					lo[k] = min(lo[k], x)
					hi[k] = max(hi[k], x)
				}
			}
		}
		off := 2 + 7*l
		words[off+6] = 0
		if hi[0] < 0 {
			continue
		}
		reach := n
		if l == 1 {
			reach = n / 4
		}
		count := 1
		for k := range 3 {
			lo[k] = max(0, lo[k]-reach)
			if k != 1 {
				hi[k] = min(n-1, hi[k]+reach)
			}
			words[off+k] = uint32(lo[k])
			words[off+3+k] = uint32(hi[k] - lo[k] + 1)
			count *= hi[k] - lo[k] + 1
		}
		words[off+6] = uint32(count)
		stats.Updated += count
		groups = max(groups, (count+63)/64)
	}
	if groups > 0 {
		stats.UploadedBytes += 64
	}
	return groups
}
