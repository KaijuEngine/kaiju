/******************************************************************************/
/* joint_buffer.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/binary"
	"fmt"
	"math"
)

// The vertex shader indexes the table by gl_InstanceIndex. Offsets are in
// uvec4 units, so the table and matrix columns share one std430 binding.
const jointHeaderSize = 16

func packedJoints(binding, stride int) bool {
	return binding == jointBinding && stride == jointHeaderSize
}

// Size only the active palettes. The captured path must use the same
// compacted instance order as the vertex records, including empty rigs.
func jointBufferBytes(instances []DrawInstance) int {
	const limit = min(uint64(math.MaxInt), uint64(math.MaxUint32))
	n := uint64(len(instances)) * jointHeaderSize
	if n > limit {
		return -1
	}
	for _, instance := range instances {
		size := instance.InstanceBoundDataSize()
		if size%mat4Size != 0 || uint64(size) > limit-n {
			return -1
		}
		n += uint64(size)
	}
	return int(n)
}

func packJointBuffer(dst []byte, instances []DrawInstance) bool {
	at := len(instances) * jointHeaderSize
	if at > len(dst) {
		return false
	}
	for i, instance := range instances {
		header := dst[i*jointHeaderSize:][:jointHeaderSize]
		clear(header)
		if !instance.UpdateBoundData() {
			continue
		}
		size := instance.InstanceBoundDataSize()
		if size < 0 || size%mat4Size != 0 || size > len(dst)-at {
			return false
		}
		if ptr := instance.BoundDataPointer(); ptr != nil && size > 0 {
			binary.NativeEndian.PutUint32(header, uint32(at/jointHeaderSize))
			binary.NativeEndian.PutUint32(header[4:], uint32(size/mat4Size))
			copyFromPointer(dst[at:], ptr, size)
			at += size
		}
	}
	return true
}

// Grow independently of the number of draws. A clip swap, late skeleton
// binding or a visibility change can increase palette bytes at constant
// instance count. Never read live bones on the render thread after capture.
func (state *DrawInstanceViewState) jointAllocation(instances []DrawInstance, limit uint32) (uintptr, bool, error) {
	if len(state.boundInstanceData) <= jointBinding || state.boundInstanceData[jointBinding].length != jointHeaderSize {
		return 0, false, nil
	}
	var need int
	if state.frameData.ready {
		if len(state.frameData.bound) <= jointBinding {
			return 0, false, fmt.Errorf("missing captured joint data")
		}
		need = len(state.frameData.bound[jointBinding])
	} else {
		need = jointBufferBytes(instances)
	}
	if need < 0 || uint64(max(need, jointHeaderSize)) > uint64(limit) {
		return 0, false, fmt.Errorf("invalid joint storage size %d, device limit %d bytes", need, limit)
	}
	// Vulkan forbids a zero-byte descriptor even when the view culls all draws.
	want := uintptr(max(need, jointHeaderSize))
	var current uintptr
	if len(state.boundBuffers) > jointBinding {
		current = state.boundBuffers[jointBinding].size
	}
	if current >= want {
		return current, false, nil
	}
	// Avoid reallocating every frame as characters enter the frustum.
	headroom := min(uint64(current)*2, uint64(limit), uint64(math.MaxInt))
	return max(want, uintptr(headroom)/jointHeaderSize*jointHeaderSize), true, nil
}
