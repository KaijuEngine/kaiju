// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The raw buffer has a uint per full-resolution pixel. At High, each 4x4
// footprint needs one word for reconstruction. Store two seven-word samples
// after that array, one per submission parity. Partial edge cells can break
// this ratio on small targets, so use the actual allocation as the limit.
const surfaceSampleWords = 7

type surfaceReuseKey struct {
	width, height uint32
	ambient       matrix.Vec4
	lights        [MaxLocalLights]rayLocalLight
	count         int
	meshes, atlas uint64
}

type surfaceReuse struct {
	key       surfaceReuseKey
	materials []uint32
}

func (e *rayEffects) prepareSurfaceReuse(data *rayLighting, cache *surfaceReuse, meshes uint64, materials *rayMaterials) {
	w, h := data.raster[0], data.raster[1]
	cells := ((uint64(w) + 3) / 4) * ((uint64(h) + 3) / 4)
	// The temporary wavefront queue uses uvec2 entries in the destination
	// history. Reserve both paths even for distant single-path receivers.
	const entriesPerCell = 1 + 2 + 2*6 // address, tickets, path records
	history := e.history[e.dst]
	if !e.filtered || e.push.ao[2] != 4 || e.push.shadows[3] != 2 || e.push.filter[3] == 2 ||
		w == 0 || h == 0 || e.raw == nil || cells > uint64(e.raw.capacity/4)/(1+2*surfaceSampleWords) ||
		history == nil || 1+entriesPerCell*cells > uint64(history.capacity/8) || os.Getenv("KAIJU_GI_REUSE") == "0" {
		cache.key = surfaceReuseKey{}
		return
	}
	// Uniform slots retain unused lamps from older frames. Only compare
	// active lighting and the actual packed surface records, including emission.
	next := surfaceReuseKey{width: w, height: h, ambient: e.push.sunlight, count: int(e.push.filter[0]), meshes: meshes, atlas: materials.atlasRevision}
	copy(next.lights[:], data.lights[:next.count])
	changed := !slices.Equal(cache.materials, materials.records)
	if changed {
		cache.materials = append(cache.materials[:0], materials.records...)
	}
	// Software GI has no reflection lobe. Its unused strength selects the
	// write bank (1 or 2), plus 2 when the other bank can be read.
	e.push.ao[1] = matrix.Float(1 + e.dst)
	if next.width != cache.key.width || next.height != cache.key.height ||
		next.ambient != cache.key.ambient || next.count != cache.key.count || next.lights != cache.key.lights {
		// Light changes must also invalidate the display denoiser. A mesh
		// or material table rebuild only requires new rays. Keep the normal
		// reprojection filter in that case to avoid flicker during camera motion.
		e.push.filter[1] = 0
		e.motionReprojection = false
	} else if next == cache.key && !changed && e.push.filter[1] > 0 {
		e.push.ao[1] += 2
	}
	cache.key = next
}

// The display pass overwrites all of nextHistory. Borrow it as a temporary
// work list until tracing completes. Each dispatch consumes only data
// published by earlier dispatches, including the continuation count.
func (e *rayEffects) queueSurfaceTraces(cmd vk.CommandBuffer, layout vk.PipelineLayout, w, h uint32) {
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	dispatch := func(pass matrix.Float, x, y uint32) {
		e.push.filter[2] = pass
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, rayPushBytes, (&pushWords{}).data(&rayPushLayout, unsafe.Pointer(&e.push)))
		vk.CmdDispatch(cmd, x, y, 1)
		e.barrier.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
		vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &e.barrier, 0, nil, 0, nil)
	}
	x, y := (w+7)/8, (h+7)/8
	dispatch(5, 1, 1)    // reset both counts
	dispatch(4, x, y)    // reproject samples and queue misses
	dispatch(6, x, 2*y)  // first segment, up to two paths per missing cell
	dispatch(7, x, 2*y)  // continue only paths with a first hit
	e.push.filter[2] = 1 // reduce both paths and write the new sample bank
}
