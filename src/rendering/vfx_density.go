package rendering

import (
	"math/bits"
	"unsafe"

	"kaijuengine.com/matrix"
)

// DrawCapacity bounds the number of instances submitted by this batch.
func (b *SpriteBatch) DrawCapacity() int {
	if b.GPU == nil {
		return cap(b.Sprites)
	}
	n := b.GPU.Plan.Capacity * max(1, b.GPU.Plan.RibbonSegments)
	if b.MaxDraw > 0 {
		n = min(n, b.MaxDraw)
	}
	return n
}

// gpuDrawCount patches the unused fourth lane of spread in a fresh packVFX
// snapshot. Keep up to 32 evenly distributed serials per power-of-two block.
// Reversing their bits in the shader makes lower densities nested subsets,
// stable as the oldest live serial advances (including low-word rollover).
// Each block dispatches the same number of candidates. The shader clips the
// last partial block. No live range can write more than the hard ceiling.
func (b *SpriteBatch) gpuDrawCount(words []uint32, view *vfxProjection) int {
	h := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(words)))
	h.candidates, h.sampling = b.gpuSampling(view)
	if len(b.GPU.Plan.Schedule) != 0 && h.sampling == 0 {
		// Only submit the output limit. The schedule kernel derives the
		// live population before writing its own indirect dispatch.
		h.candidates = uint32(b.DrawCapacity())
		return b.GPU.Live
	}
	if n := b.GPU.Plan.RibbonSegments; n > 0 {
		// Sample whole trails. A cap smaller than one trail truncates
		// the tail and always preserves the newest segment.
		stride := min(n, b.DrawCapacity())
		h.curve[0].Reserved[1] = matrix.Float(stride)
		return int(h.candidates) * stride
	}
	return int(h.candidates)
}

func (b *SpriteBatch) gpuSampling(view *vfxProjection) (uint32, uint32) {
	live := b.GPU.Live
	stride := max(1, b.GPU.Plan.RibbonSegments)
	capacity := b.DrawCapacity()
	target := min(live, max(1, capacity/stride))
	percent := b.DrawPercent
	if view != nil && view.scaleSquared > 0 && target > 0 {
		coverage := b.coveragePercent(view, target*min(stride, capacity))
		if percent == 0 || coverage < percent {
			percent = coverage
		}
	}
	if percent > 0 && percent < 100 {
		target = (target*percent + 99) / 100
	}
	if target == live {
		return uint32(live), 0
	}
	// For tiny budgets use direct stratification to guarantee even a
	// one-sprite budget always selects a valid particle.
	shift, keep, groups := 0, target, 1
	if target >= 256 {
		shift = bits.Len(uint(live-1) / (uint(target) / 16))
		period := 1 << shift
		groups = (live + period - 1) / period
		keep = min(period, target/groups)
	}
	// Keep the first word a safe dispatch bound, even if a project still
	// contains an older compute module that ignores the sampling lane.
	sampling := uint32(shift<<8 | keep)
	if b.Additive {
		sampling |= 1 << 16
	}
	return uint32(groups * keep), sampling
}
