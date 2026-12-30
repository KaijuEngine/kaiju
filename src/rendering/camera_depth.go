// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
)

func reversedZRequested() bool { return os.Getenv("KAIJU_REVERSED_Z") != "0" }

func cameraClearDepth(reversed bool) float32 {
	if reversed {
		return 0
	}
	return 1
}

// Resolve once, before creating attachments or pipelines. The native frame
// backends use D32_FLOAT/depth32float. Vulkan also needs sampled depth for
// scene inputs, particles and hierarchical occlusion.
func cameraReversedZ(d32 gpu_types.FormatFeatureFlags) bool {
	const required = gpu_types.FormatFeatureDepthStencilAttachmentBit | gpu_types.FormatFeatureSampledImageBit
	return reversedZRequested() && d32&required == required
}

// ReversedZ reports the convention of camera depth attachments. Camera APIs
// and shadow maps retain their original near=0, far=1 convention.
func (g *GPUDevice) ReversedZ() bool { return g.reversedZ }

func (g *GPUDevice) cameraDepthFormat() gpu_types.Format {
	if g.reversedZ || g.LogicalDevice.backend != nil {
		return gpu_types.FormatD32Sfloat
	}
	return g.PhysicalDevice.FindSupportedFormat(depthFormatCandidates(),
		gpu_types.ImageTilingOptimal, gpu_types.FormatFeatureDepthStencilAttachmentBit)
}

// Change only the raster projection. Keep camera snapshots, picking rays,
// CPU frusta and cascade fitting independent of the graphics device.
func rasterProjection(cam cameras.Camera, reversed bool) matrix.Mat4 {
	p := cam.Projection()
	if !reversed {
		return p
	}
	n, f := matrix.Float(cam.NearPlane()), matrix.Float(cam.FarPlane())
	// Compute the small coefficient directly. Subtracting rounded clip Z
	// from W here would lose the very far-plane precision we want to keep.
	if p[2] == 0 && p[6] == 0 && p[3] == 0 && p[7] == 0 && f > n {
		if p[11] == -1 && p[15] == 0 && p[10] == f/(n-f) && p[14] == n*p[10] {
			p[10] = n / (f - n)
			p[14] = n + n*p[10]
			return p
		}
		if p[11] == 0 && p[15] == 1 && p[10] == -1/(f-n) && p[14] == -n/(f-n) {
			p[10], p[14] = 1/(f-n), f/(f-n)
			return p
		}
	}
	// Preserve oblique and custom clip planes.
	for i := 2; i < len(p); i += 4 {
		p[i] = p[i+1] - p[i]
	}
	return p
}

func reverseDepthCompare(op gpu_enums.CompareOp) gpu_enums.CompareOp {
	switch op {
	case gpu_enums.CompareOpLess:
		return gpu_enums.CompareOpGreater
	case gpu_enums.CompareOpLessOrEqual:
		return gpu_enums.CompareOpGreaterOrEqual
	case gpu_enums.CompareOpGreater:
		return gpu_enums.CompareOpLess
	case gpu_enums.CompareOpGreaterOrEqual:
		return gpu_enums.CompareOpLessOrEqual
	}
	return op
}

// Translate authored state once. A positive bias must still push a surface
// away from the camera after the direction of the depth test changes.
func (p *ShaderPipelineDataCompiled) reverseDepth() {
	d := &p.DepthStencil
	d.DepthCompareOp = reverseDepthCompare(d.DepthCompareOp)
	if d.DepthBoundsTestEnable {
		d.MinDepthBounds, d.MaxDepthBounds = 1-d.MaxDepthBounds, 1-d.MinDepthBounds
	}
	r := &p.Rasterization
	r.DepthBiasConstantFactor = -r.DepthBiasConstantFactor
	r.DepthBiasSlopeFactor = -r.DepthBiasSlopeFactor
	r.DepthBiasClamp = -r.DepthBiasClamp
}
