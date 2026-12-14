package rendering

import (
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/vfx"
)

// One common bake and frustum, followed by a directory of live leases and
// their tick records. Offsets are in 16-byte lanes from the end of the bake.
// See Lease in vfx_simulation.glsl. Each row in the dispatch is independent.
type vfxLease struct {
	firstSerial                            [2]uint32
	firstSlot, now                         uint32
	generation                             [2]uint32
	seed, historyLength                    uint32
	candidates, sampling, start, stateBase uint32
}

const vfxLeaseWords = int(unsafe.Sizeof(vfxLease{})) / 4

type vfxBatch struct {
	x, y uint32
}

func vfxBatchWords(count, ticks int) int {
	return vfxLayerWords + count*(vfxLeaseWords+ticks*vfxTickWords)
}

func (b *SpriteBatch) capturePool(state *DrawInstanceViewState, camera any) int {
	var planes []geometry.Plane
	if frustum, ok := spriteFrustum(camera); ok {
		planes = frustum.Planes[:]
	}
	n := len(b.Pooled)
	proj := b.coverageProjection(camera)
	v := state.vfx
	var bounds vfxCullBounds
	total, rows, largest := 0, 0, 0
	for index, member := range b.Pooled {
		s := member.GPU
		if !member.IsInView() || s.Live == 0 || bounds.outside(s, planes) {
			continue
		}
		if rows == 0 {
			if v == nil {
				v = &vfxView{
					batch:      &vfxBatch{},
					kernel:     vfxKernelFor(vfx.GPURequirements{Batched: true, Variable: s.Plan.Variable}),
					capacity:   n * b.DrawCapacity(),
					stateSlots: vfxStateSlots(s.Plan.Capacity*n, s.Plan.Analytical),
					analytical: s.Plan.Analytical,
					words:      make([]uint32, 0, vfxBatchWords(n, s.HistoryCapacity())),
				}
				state.vfx = v
			}
			v.words = packVFX(v.words, s, planes)[:vfxLayerWords+n*vfxLeaseWords]
		}
		first := vfxSerialAnchor(s)
		a, z := s.History()
		count := len(a) + len(z)
		k := vfxLayerWords + rows*vfxLeaseWords
		entry := (*vfxLease)(unsafe.Pointer(&v.words[k]))
		entry.firstSerial = [2]uint32{uint32(first), uint32(first >> 32)}
		entry.firstSlot, entry.now = uint32(first%uint64(s.Plan.Capacity)), uint32(s.Tick)
		entry.generation = [2]uint32{uint32(s.Generation), uint32(s.Generation >> 32)}
		entry.seed, entry.historyLength = s.Seed, uint32(count)
		entry.candidates, entry.sampling = member.gpuSampling(&proj)
		entry.start = uint32((len(v.words) - vfxLayerWords) / 4)
		entry.stateBase = uint32(index * s.Plan.Capacity)
		at := len(v.words)
		v.words = v.words[:at+count*vfxTickWords]
		ticks := unsafe.Slice((*vfx.GPUTick)(unsafe.Pointer(&v.words[at])), count)
		packVFXTicks(ticks, a, z, s.Plan.Variable)
		largest = max(largest, int(entry.candidates))
		total += int(entry.candidates)
		rows++
	}
	if rows > 0 {
		// Include row count in the snapshot identity for camera reuse.
		v.words[0] = uint32(rows)
		v.batch.x, v.batch.y = vfxDispatchGroups(largest), uint32(rows)
	}
	return total
}
