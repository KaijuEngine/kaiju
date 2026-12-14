package rendering

import (
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
)

const vfxFlockSamples = 32

// Flocks advance together. Each view snapshots the survivor counts since
// the group's last dispatch. Recording refreshes the submitted tick so a
// second camera never repeats work already performed by the first one.
type vfxFlock struct {
	tick, generation         uint64
	lastTick, lastGeneration uint64
	survivors                []uint32
}

func newVFXFlock(history int) *vfxFlock {
	return &vfxFlock{survivors: make([]uint32, history)}
}

func (f *vfxFlock) capture(s *vfx.GPUStream) {
	f.tick, f.generation = s.Tick, s.Generation
	// On a warm view this copies only the new survivor counts, including
	// neighbors that die between the last submission and the current tick.
	if f.lastGeneration == s.Generation && s.Tick-f.lastTick <= uint64(len(f.survivors)) {
		for i := range int(s.Tick - f.lastTick) {
			f.survivors[i] = uint32(s.FlockSurvivors(i))
		}
	}
}

// Each step reads a frozen sample of at most 32 particles. Its update
// dispatch consumes the sample before the next step can overwrite it.
// Draw all in the final dispatch when possible. At reduced quality, draw
// a subset in a separate pass to keep the simulation camera-independent.
func (v *vfxView) proceduralPasses(emit func(groups, control uint32)) {
	if f := v.flock; f != nil {
		h := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(v.words)))
		ticks := unsafe.Slice((*vfx.GPUTick)(unsafe.Pointer(&v.words[vfxLayerWords])), int(h.historyLength))
		gap := f.tick - f.lastTick
		cold := f.lastGeneration != f.generation || gap > uint64(len(ticks))
		if cold {
			// No usable cache. Reconstruct the retained birth interval,
			// starting with an empty population on its oldest tick.
			gap = uint64(len(ticks))
		}
		f.lastTick, f.lastGeneration = f.tick, f.generation
		for age := int(gap) - 1; age >= 0; age-- {
			t := ticks[len(ticks)-1-age]
			n := f.survivors[age]
			if cold {
				n = t.First - h.firstSerial[0]
			}
			if n+t.Count == 0 {
				continue
			}
			// Match vfx_flock.glsl. 240 ticks and 2^22 particles fit.
			control := (n+1)<<9 | uint32(age)
			if n != 0 {
				emit(1, control|256)
			}
			emit(vfxDispatchGroups(int(n+t.Count)), control)
			if age == 0 && h.sampling == 0 {
				return
			}
		}
	}
	// Ordinary independent motion or a draw from already updated state.
	emit(v.groups, 0)
}

func (c *vfxCompute) recordProcedural(cmd vk.CommandBuffer, layout vk.PipelineLayout, v *vfxView) {
	first := true
	v.proceduralPasses(func(groups, control uint32) {
		if !first {
			const compute = vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit)
			const access = vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessShaderWriteBit)
			c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: access, DstAccessMask: access}
			vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &c.barrier, 0, nil, 0, nil)
		}
		first = false
		c.control = control
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vulkan_const.ShaderStageComputeBit), 0, 4, unsafe.Pointer(&c.control))
		vk.CmdDispatch(cmd, groups, 1, 1)
	})
}
