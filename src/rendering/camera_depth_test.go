// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
)

func TestRasterProjectionDepth(t *testing.T) {
	for _, cam := range []*cameras.StandardCamera{
		cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()),
		cameras.NewStandardCameraOrthographic(8, 6, 800, 600, matrix.Vec3Zero()),
	} {
		cam.SetProperties(60, .01, 10000, 800, 600)
		before := cam.Projection()
		p := rasterProjection(cameras.NewSnapshotCamera(cam), true)
		if before != cam.Projection() || rasterProjection(cam, false) != before {
			t.Fatal("raster projection changed camera state or forward path")
		}
		for i := range p {
			if i%4 != 2 && p[i] != before[i] {
				t.Fatalf("projection changed outside Z at %d", i)
			}
		}
		depth := func(distance matrix.Float) matrix.Float {
			clip := matrix.Mat4MultiplyVec4(p, matrix.Vec4{0, 0, -distance, 1})
			return clip.Z() / clip.W()
		}
		if matrix.Abs(depth(.01)-1) > 1e-6 || matrix.Abs(depth(10000)) > 1e-6 ||
			depth(.005) <= 1 && !cam.IsOrthographic() || depth(10001) >= 0 {
			t.Fatalf("wrong clip range for %v", p)
		}
		if !(float32(depth(1000)) > float32(depth(1000.1))) {
			t.Fatalf("distant surfaces collapsed in D32: %v", p)
		}
		if !cam.IsOrthographic() && matrix.Abs(depth(9500)-matrix.Float(.01*(10000-9500)/(9500*(10000-.01)))) > 1e-11 {
			t.Fatalf("far depth lost precision: %g", depth(9500))
		}
	}
}

func TestReversedDepthExtremeRange(t *testing.T) {
	// At this ratio the forward float32 coefficient rounds to -1.
	// Subtracting that coefficient from W would silently drop far clipping.
	cam := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero())
	cam.SetProperties(60, .001, 100000, 800, 600)
	p := rasterProjection(cam, true)
	depth := func(distance matrix.Float) matrix.Float {
		z := matrix.Mat4MultiplyVec4(p, matrix.Vec4{0, 0, -distance, 1})
		return z.Z() / z.W()
	}
	if depth(99999) <= 0 || depth(100001) >= 0 || depth(.0009) <= 1 || depth(.0011) >= 1 {
		t.Fatalf("lost finite clip planes: %v", p)
	}
}

func TestCameraDepthFormatFallback(t *testing.T) {
	const attachment = gpu_types.FormatFeatureDepthStencilAttachmentBit
	const sampled = gpu_types.FormatFeatureSampledImageBit
	t.Setenv("KAIJU_REVERSED_Z", "")
	if !cameraReversedZ(attachment|sampled) || cameraReversedZ(attachment) || cameraReversedZ(sampled) {
		t.Fatal("reversed depth requires sampleable D32 attachments")
	}
	t.Setenv("KAIJU_REVERSED_Z", "0")
	if cameraReversedZ(attachment | sampled) {
		t.Fatal("ignored conventional depth override")
	}
}

func TestReversedDepthPass(t *testing.T) {
	g := &GPUDevice{reversedZ: true}
	pass := RenderPassData{Name: "opaque", AttachmentDescriptions: []RenderPassAttachmentDescription{{
		Format: detectDepthFormatKey, Samples: "1Bit", LoadOp: "Clear", StoreOp: "Store",
		InitialLayout: "Undefined", FinalLayout: "DepthStencilAttachmentOptimal",
		Image: RenderPassAttachmentImage{Name: "test.depth", MipLevels: 1, LayerCount: 1,
			Tiling: "Optimal", Filter: "Nearest", Usage: []string{"DepthStencilAttachmentBit"},
			Aspect: []string{"DepthBit"}, Clear: RenderPassAttachmentImageClear{Depth: 1}},
	}}}
	compiled := pass.Compile(g)
	if !compiled.reversedZ || compiled.ImageClears[0].Depth != 0 || compiled.AttachmentDescriptions[0].Format != gpu_types.FormatD32Sfloat {
		t.Fatal("camera pass must clear float depth to zero")
	}
	pass.Name = "light_offscreen_csm1"
	pass.AttachmentDescriptions[0].Format = "D16Unorm"
	shadow := pass.Compile(g)
	if shadow.reversedZ || shadow.ImageClears[0].Depth != 1 || shadow.AttachmentDescriptions[0].Format != gpu_types.FormatD16Unorm {
		t.Fatal("camera depth changed the shadow pass or authored clear")
	}
	var p ShaderPipelineDataCompiled
	p.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLessOrEqual
	p.DepthStencil.DepthBoundsTestEnable = true
	p.DepthStencil.MinDepthBounds, p.DepthStencil.MaxDepthBounds = .125, .75
	p.Rasterization.DepthBiasConstantFactor = 8
	p.Rasterization.DepthBiasSlopeFactor = 2
	p.Rasterization.DepthBiasClamp = 1
	p.reverseDepth()
	if p.DepthStencil.DepthCompareOp != gpu_enums.CompareOpGreaterOrEqual || p.Rasterization.DepthBiasConstantFactor != -8 ||
		p.Rasterization.DepthBiasSlopeFactor != -2 || p.Rasterization.DepthBiasClamp != -1 {
		t.Fatal("inconsistent depth test and bias")
	}
	if p.DepthStencil.MinDepthBounds != .25 || p.DepthStencil.MaxDepthBounds != .875 {
		t.Fatal("depth bounds lost their order")
	}
	for op := gpu_enums.CompareOpNever; op <= gpu_enums.CompareOpAlways; op++ {
		if reverseDepthCompare(reverseDepthCompare(op)) != op {
			t.Fatalf("lost depth comparison %v", op)
		}
	}
}

func TestReversedDepthOcclusion(t *testing.T) {
	cam := cameras.NewStandardCamera(8, 8, 8, 8, matrix.Vec3Zero())
	cam.SetProperties(60, .1, 100, 8, 8)
	p := rasterProjection(cam, true)
	pixels := make([]float32, 64)
	for i := range pixels {
		pixels[i] = .25
	}
	occluded := func(z matrix.Float) bool {
		return depthOccluded(referenceDepth(8, 8, pixels), 8, 8, matrix.Vec3{0, 0, -z}, .01, p, true)
	}
	if !occluded(2) || occluded(.2) || occluded(.1) {
		t.Fatal("incorrect reversed occlusion order")
	}
	pixels[4*8+4] = 0
	if occluded(2) {
		t.Fatal("clear pixel occluded the box")
	}
	v := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: cameras.NewSnapshotCamera(cam)}, 0))
	k, ok := depthViewKey(v, 8, 8, true)
	if !ok {
		t.Fatal("expected depth history")
	}
	if k.projection != p || k.packedWidth() != 0x80000008 {
		t.Fatal("history lost raster convention")
	}
}
