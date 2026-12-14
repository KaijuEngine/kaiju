package rendering

import (
	"math/bits"
	"unsafe"
)

// DrawCapacity bounds the number of instances submitted by this batch.
func (b *SpriteBatch) DrawCapacity() int {
	if b.GPU == nil {
		return cap(b.Sprites)
	}
	n := b.GPU.Plan.Capacity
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
func (b *SpriteBatch) gpuDrawCount(words []uint32) int {
	live := b.GPU.Live
	target := min(live, b.DrawCapacity())
	if b.DrawPercent > 0 && b.DrawPercent < 100 {
		target = (target*b.DrawPercent + 99) / 100
	}
	if target == live {
		return live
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
	h := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(words)))
	// Keep the first word a safe dispatch bound, even if a project still
	// contains an older compute module that ignores the sampling lane.
	h.candidates = uint32(groups * keep)
	h.sampling = uint32(shift<<8 | keep)
	if b.Additive {
		h.sampling |= 1 << 16
	}
	return int(h.candidates)
}
