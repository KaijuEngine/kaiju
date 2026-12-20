package rendering

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

const (
	clusterColumns = 16
	clusterRows    = 8
	clusterSlices  = 8
)

// ClusteredLights mirrors clusterParams and eight std140 uvec4s in kaiju.glsl.
// A light covers a contiguous span along each axis. Intersecting the three
// masks at a fragment recovers its cluster in 32 words instead of 1024.
type ClusteredLights struct {
	// Mode (0 legacy, 1 global only, 2 clustered), depth scale and bias,
	// global light mask (all 20 bits are exact integers in a float32).
	// In legacy mode W holds the four-light fallback for graph materials.
	ClusterParams matrix.Vec4
	ClusterMasks  [clusterColumns + clusterRows + clusterSlices]uint32
}

// Graph materials have no per-object light IDs. Preserve their original
// first-four luminous slots in ascending order, once per view instead of
// scanning the entire light array at every vertex. Read the final uniforms
// so Studio sky keys and atmosphere overrides participate as before.
func (ubo *GlobalShaderData) materialLightMask() {
	if ubo.ClusterParams[0] != 0 {
		return // The cluster builder already supplied the global bits.
	}
	var mask uint32
	count := 0
	for i := range ubo.LightInfos {
		l := &ubo.LightInfos[i]
		if l.Intensity > 0 || l.Ambient[0] > 0 || l.Ambient[1] > 0 || l.Ambient[2] > 0 {
			mask |= 1 << i
			count++
			if count == 4 {
				break
			}
		}
	}
	ubo.ClusterParams[3] = matrix.Float(mask)
}

func (ubo *GlobalShaderData) buildLightClusters(camera cameras.Camera, lights LightsForRender) {
	grid := &ubo.ClusteredLights
	*grid = ClusteredLights{}
	if camera == nil {
		return
	}
	near, far := matrix.Float(camera.NearPlane()), matrix.Float(camera.FarPlane())
	ortho := camera.IsOrthographic()
	if !(far > near) || (!ortho && near <= 0) {
		return
	}
	grid.ClusterParams[0] = 1
	var global uint32
	var xPlanes [clusterColumns + 1]matrix.Float
	var yPlanes [clusterRows + 1]matrix.Float
	for i := range min(len(lights.Lights), MaxLocalLights) {
		if !lights.Lights[i].IsValid() {
			continue
		}
		info := &ubo.LightInfos[i]
		bit := uint32(1) << i
		if LightType(info.Type) == LightTypeDirectional || info.ClusterRange <= 0 {
			global |= bit
			continue
		}
		center := matrix.Mat4MultiplyVec4(ubo.View, info.Position.AsVec4WithW(1))
		depth, radius := -center[2], matrix.Float(info.ClusterRange)
		if depth+radius < near || depth-radius > far {
			continue
		}
		if grid.ClusterParams[0] == 1 {
			clusterPlaneLengths(xPlanes[:], &ubo.Projection, 0)
			clusterPlaneLengths(yPlanes[:], &ubo.Projection, 1)
			first, last := near, far
			if !ortho {
				first, last = matrix.Log2(near), matrix.Log2(far)
			}
			scale := clusterSlices / (last - first)
			grid.ClusterParams = matrix.Vec4{2, scale, -first * scale, 0}
		}
		clip := matrix.Mat4MultiplyVec4(ubo.Projection, center)
		const zBase = clusterColumns + clusterRows
		if !clusterTiles(grid.ClusterMasks[:clusterColumns], xPlanes[:], clip[0], clip[3], radius, bit) ||
			!clusterTiles(grid.ClusterMasks[clusterColumns:zBase], yPlanes[:], clip[1], clip[3], radius, bit) {
			continue
		}
		lo, hi := max(near, depth-radius), min(far, depth+radius)
		if !ortho {
			lo, hi = matrix.Log2(lo), matrix.Log2(hi)
		}
		// Pad both endpoints by a fraction of a slice for CPU/GPU rounding.
		scale, bias := grid.ClusterParams[1], grid.ClusterParams[2]
		begin := max(0, int(lo*scale+bias-matrix.Tiny))
		end := min(clusterSlices-1, int(hi*scale+bias+matrix.Tiny))
		for z := begin; z <= end; z++ {
			grid.ClusterMasks[zBase+z] |= bit
		}
	}
	grid.ClusterParams[3] = matrix.Float(global)
}

// The NDC boundary b is the view-space plane (P_axis - b*P_w) dot p = 0.
// Compare against radius times the plane normal length, avoiding a divide by
// w even for spheres crossing the camera. Includes off-axis/jittered views.
func clusterPlaneLengths(lengths []matrix.Float, projection *matrix.Mat4, axis int) {
	step := matrix.Float(2) / matrix.Float(len(lengths)-1)
	for i := range lengths {
		b := matrix.Float(i)*step - 1
		x := projection[axis] - b*projection[3]
		y := projection[axis+4] - b*projection[7]
		z := projection[axis+8] - b*projection[11]
		lengths[i] = matrix.Sqrt(x*x + y*y + z*z)
	}
}

func clusterTiles(masks []uint32, lengths []matrix.Float, coord, w, radius matrix.Float, bit uint32) bool {
	step := matrix.Float(2) / matrix.Float(len(masks))
	left := coord + w
	hit := false
	for i := range masks {
		right := coord - (matrix.Float(i+1)*step-1)*w
		if left >= -radius*lengths[i] && right <= radius*lengths[i+1] {
			masks[i] |= bit
			hit = true
		}
		left = right
	}
	return hit
}
