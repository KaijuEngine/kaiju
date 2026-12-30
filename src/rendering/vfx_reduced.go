package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// VFXResolution controls the viewport of the opt-in weighted particle pass.
type VFXResolution uint8

const (
	VFXFull VFXResolution = iota
	VFXHalf
	VFXQuarter
	VFXAdaptive
)

const reducedPass = "vfx_reduced"
const reducedFragment = "vfx_reduced.frag.spv"

// Scratch belongs to the render thread. Both push records are copied into
// the command buffer before the next view can overwrite them.
type vfxReduction struct {
	push    [8]matrix.Float
	surface VFXSurface
}

func (r *vfxReduction) extent(full vk.Extent2D) vk.Extent2D {
	div := max(1, uint32(r.push[0]))
	return vk.Extent2D{Width: (full.Width + div - 1) / div, Height: (full.Height + div - 1) / div}
}

// All opt-in layers share one weighted resolve. Respect the finest explicit
// quality requested among visible groups. Adaptive uses total projected area
// (including overlaps), so tiny footprints keep full-resolution detail.
func (r *vfxReduction) prepare(draws []ShaderDraw, view RenderViewFrame, extent vk.Extent2D, reversed bool) {
	proj := matrix.Mat4Identity()
	if cam := renderViewCameraForGlobals(view, nil); cam != nil {
		proj = rasterProjection(cam, reversed)
	}
	div := 4
	adaptive := false
	var area matrix.Float
	var camera geometryProjection
	for i := range draws {
		for j := range draws[i].instanceGroups {
			g := &draws[i].instanceGroups[j]
			state := g.viewStates[view.Key()]
			if state == nil || state.visibleCount == 0 || !g.MatchesLayer(view.LayerMask()) {
				continue
			}
			switch g.spriteResolution {
			case VFXAdaptive:
				if !adaptive {
					camera = view.geometryProjection()
					camera.pixelScale = matrix.Abs(proj[5]) * matrix.Float(extent.Height) * .5
					adaptive = true
				}
				area += estimatedVFXArea(camera, state)
			case VFXHalf:
				div = min(div, 2)
			case VFXFull:
				div = 1
			}
		}
	}
	if adaptive {
		div = min(div, adaptiveVFXDivisor(area, extent))
	}
	r.push = [8]matrix.Float{matrix.Float(div), matrix.Float(extent.Width), matrix.Float(extent.Height), 0, proj[10], proj[11], proj[14], proj[15]}
}

func adaptiveVFXDivisor(area matrix.Float, extent vk.Extent2D) int {
	pixels := matrix.Float(extent.Width) * matrix.Float(extent.Height)
	if area >= pixels*8 {
		return 4
	}
	if area >= pixels {
		return 2
	}
	return 1
}

// Estimate from bounded snapshots, never from the live player. GPU-only
// particles use the birth positions and baked size curve, avoiding readback.
func estimatedVFXArea(camera geometryProjection, state *DrawInstanceViewState) matrix.Float {
	proj := vfxProjection{eye: camera.eye, forward: camera.forward, near: camera.near,
		ortho: camera.ortho, scaleSquared: camera.pixelScale * camera.pixelScale}
	return proj.estimatedArea(state)
}

func (proj *vfxProjection) estimatedArea(state *DrawInstanceViewState) matrix.Float {
	var total matrix.Float
	n := state.visibleCount
	count := min(64, n)
	if count == 0 {
		return 0
	}
	if gpu := state.vfx; gpu != nil {
		if len(gpu.words) < vfxLayerWords+vfxTickWords {
			return 0
		}
		layer := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(gpu.words)))
		if layer.historyLength == 0 || layer.historyLength > uint32((len(gpu.words)-vfxLayerWords)/vfxTickWords) {
			return 0
		}
		for i := range count {
			key := &layer.curve[(2*i+1)*len(layer.curve)/(2*count)]
			at, length := vfxLayerWords, int(layer.historyLength)
			if batch := gpu.batch; batch != nil {
				// Sample across leases rather than treating the directory
				// at the start of the arena as positions.
				row := i * int(batch.y) / count
				entry := (*vfxLease)(unsafe.Pointer(&gpu.words[at+row*vfxLeaseWords]))
				at, length = at+int(entry.start)*4, int(entry.historyLength)
			}
			history := unsafe.Slice((*gpuTick)(unsafe.Pointer(&gpu.words[at])), length)
			total += proj.area(matrix.Vec3FromArray(history[i*len(history)/count].Origin), matrix.Float(key.Width), matrix.Float(key.Height))
		}
	} else {
		raw := state.frameData.raw
		sprites := unsafe.Slice((*packedSprite)(unsafe.Pointer(unsafe.SliceData(raw))), len(raw)/spriteStride)
		if len(sprites) == 0 {
			return 0
		}
		for i := range count {
			s := &sprites[i*len(sprites)/count]
			total += proj.area(matrix.NewVec3(s[0], s[1], s[2]), matrix.Float(s[8]), matrix.Float(s[9]))
		}
	}
	return total * matrix.Float(n) / matrix.Float(count)
}

// SupportsVFXReduction reports whether the opaque depth image can be
// sampled away from the current fragment's framebuffer coordinate.
func (r *RenderPass) SupportsVFXReduction() bool {
	if r != nil {
		for _, a := range r.construction.AttachmentDescriptions {
			if a.Image.Name == "opaque.depth" {
				return a.storedOpaqueDepth() &&
					a.Image.Usage&gpu_types.ImageUsageSampledBit != 0 && a.Image.Filter == gpu_types.FilterNearest
			}
		}
	}
	return false
}
