package rendering

import (
	"slices"
	"unsafe"
)

// Drawings.Render queues each view's compute, draw and any motion pass on
// the same graphics queue before the next view. The barriers in record
// therefore allow all cameras in a group to reuse one pair of buffers.
// State tags prevent advancing the same particle twice at the same tick.
// A different frustum still needs its own visibility compaction.
type vfxStorage struct {
	native                     backendResource
	state, output              staticSlice
	table                      *geometryBlock
	initialized                bool
	refs                       int
	last                       *vfxView
	flockTick, flockGeneration uint64
}

// Binding 0 has a mutable header and tick prefix, then immutable motion
// points and the optional event program. Keep them in one device-local
// buffer and serialize prefix updates on the graphics queue. A single layer
// can contain several 4096-point fields, so split the initial upload at
// Vulkan's 64 KiB vkCmdUpdateBuffer limit.
func (v *vfxView) tableUpdates(write func(offset int, data []uint32)) {
	const limit = (64 << 10) / 4
	if !v.initialized {
		var points []uint32
		if narrowGPUFloats {
			points = make([]uint32, vfxPointWords(len(v.points)))
			packVFXPoints(points, v.points)
			points = points[:len(v.points)*4]
		} else {
			points = unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(v.points))), len(v.points)*4)
		}
		for i := 0; i < len(points); i += limit {
			write(cap(v.words)+i, points[i:min(i+limit, len(points))])
		}
		for i := 0; i < len(v.schedule); i += limit {
			write(cap(v.words)+vfxPointWords(len(v.points))+i, v.schedule[i:min(i+limit, len(v.schedule))])
		}
	}
	// Point-bearing layers have at most 240 stateful ticks. This also
	// handles a larger history if that restriction is relaxed.
	for i := 0; i < len(v.words); i += limit {
		write(i, v.words[i:min(i+limit, len(v.words))])
	}
}

// Attach on the first live capture. Group storage only lives as long as
// at least one participating view, even when cameras are removed in a
// different order from their creation. The drawings lock covers both paths.
func (d *DrawInstanceGroup) shareVFXStorage(v *vfxView) {
	if v.vfxStorage == nil {
		for _, state := range d.viewStates {
			// Depth contacts depend on the visible surface of this camera.
			if other := state.vfx; v.kernel != vfxDepth && other != nil && other.vfxStorage != nil {
				v.vfxStorage = other.vfxStorage
				break
			}
		}
		if v.vfxStorage == nil {
			v.vfxStorage = &vfxStorage{}
		}
		v.refs++
	}
	// An old output cannot be identified by a freshly overwritten snapshot.
	if v.last == v {
		v.last = nil
	}
	v.round = 0
	if d.round.active {
		v.round = d.round.serial
	}
	if f := v.flock; f != nil {
		f.lastTick, f.lastGeneration = v.flockTick, v.flockGeneration
	}
}

// Only reuse a draw in the same capture round. Compare all packed words,
// including frustum, per-lease generation, style overrides and density.
// The immutable point tables are identical within a draw group.
func (v *vfxView) reuseOutput(indices uint32) bool {
	last := v.last
	return last != nil && v.round != 0 && last.round == v.round &&
		last.command[0] == indices && slices.Equal(last.words, v.words)
}
