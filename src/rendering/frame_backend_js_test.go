// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"syscall/js"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/textures"
)

type testBrowserCanvas struct {
	RenderingContainer
	canvas js.Value
}

func (c testBrowserCanvas) WebCanvas() js.Value { return c.canvas }

// Serve the js/wasm rendering test binary with Go's wasm_exec.js and
// -test.run=TestWebGPUFrame in a browser. Node-only tests have no canvas.
func TestWebGPUFrame(t *testing.T) {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		t.Skip("requires a browser")
	}
	canvas := doc.Call("createElement", "canvas")
	canvas.Set("width", 32)
	canvas.Set("height", 32)
	backend, err := newWebGPU(testBrowserCanvas{canvas: canvas})
	if err != nil {
		t.Fatal(err)
	}
	b := backend.(*webGPU)
	defer b.Close()
	b.device.Call("pushErrorScope", "validation")
	defer func() {
		r, err := webAwait(b.device.Call("popErrorScope"))
		if err != nil {
			t.Error(err)
		} else if r.Truthy() {
			t.Error(r.Get("message").String())
		}
	}()

	t.Run("basis_bc7", func(t *testing.T) { testWebBasisBC7(t, b) })
	tex := &Texture{}
	pixel := []byte{255, 16, 32, 255}
	if err = b.uploadTexture(tex, &textures.TextureData{Width: 4, Height: 4, Dimensions: textures.TextureDimensions2, InternalFormat: textures.TextureInputTypeRgba8, Mem: bytes.Repeat(pixel, 16)}); err != nil {
		t.Fatal(err)
	}
	defer tex.native.Close()
	sub := matrix.Vec4i{1, 1, 2, 2}
	patch := bytes.Repeat([]byte{0, 254, 0, 255}, 4)
	if err = b.writeTexture(tex, []GPUImageWriteRequest{{Region: sub, Pixels: patch}}); err != nil {
		t.Fatal(err)
	}
	if raw, err := b.readTexture(tex, sub); err != nil || !bytes.Equal(raw, patch) {
		t.Fatalf("texture update: %v %v", raw, err)
	}
	if err = b.regenerateMips(&tex.TextureId); err != nil {
		t.Fatal(err)
	}

	var mesh Mesh
	verts := []Vertex{{Position: matrix.Vec3{-1, -1, .5}}, {Position: matrix.Vec3{3, -1, .5}}, {Position: matrix.Vec3{-1, 3, .5}}}
	for i := range verts {
		verts[i].Color = matrix.ColorWhite()
	}
	if err = b.uploadMesh(&mesh, verts, []uint32{0, 1, 2}); err != nil {
		t.Fatal(err)
	}
	defer mesh.MeshId.native.Close()
	sd := ShaderData{Name: "unlit", InstanceLayout: stockInstanceLayout("unlit")}
	mat := &Material{renderPass: &RenderPass{}, Shader: &Shader{data: sd.Compile()}, Textures: []*Texture{tex}}
	mat.renderPass.construction.Name = "opaque"
	// A greater test at z=.5 only passes if camera depth clears to zero.
	b.reversedZ = true
	mat.pipelineInfo.DepthStencil.DepthTestEnable = true
	mat.pipelineInfo.DepthStencil.DepthWriteEnable = true
	mat.pipelineInfo.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
	mat.pipelineInfo.reverseDepth()
	mat.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	n := int(sd.InstanceLayout.Stride)
	group := &DrawInstanceGroup{Mesh: &mesh, MaterialInstance: mat, instanceSize: n}
	var state DrawInstanceViewState
	record := make([]float32, n/4)
	for _, i := range []int{0, 5, 10, 15, 16, 17, 18, 19, 22, 23} {
		record[i] = 1
	}
	state.frameData.raw = webBytes(record)
	if err = b.Begin(32, 32, [4]float32{}, nil); err != nil {
		t.Fatal(err)
	}
	var device GPUDevice
	device.LogicalDevice.backend = b
	target := newRenderTarget(RenderTargetOptions{Name: "browser", Width: 32, Height: 32, Depth: true}, nil)
	if err = device.PrepareRenderTarget(target); err != nil {
		t.Fatal(err)
	}
	defer target.releaseOutputsLocked(&device)
	depthTexture, err := target.Texture(RenderTargetOutputDepth)
	if err != nil {
		t.Fatal(err)
	}
	colorTexture, err := target.Texture(RenderTargetOutputColor)
	if err != nil {
		t.Fatal(err)
	}
	depth, color := depthTexture.native, colorTexture.native
	u := new(viewportShaderData)
	g := (*GlobalShaderData)(unsafe.Pointer(u))
	g.View = matrix.Mat4Identity()
	g.Projection = matrix.Mat4Identity()
	b.sky.prepare(b, RenderViewFrame{}, g)
	viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(u))
	pass := b.beginPass(color.(*webTexture), depth.(*webTexture), b.upload(b.packed), -1, [4]float32{}, false)
	err = pass.draw(group, &state, 0, 1)
	pass.encoder.Call("end")
	if err != nil {
		t.Fatal(err)
	}
	b.blit(b.encoder, color.(*webTexture).view, b.screen.view, b.format, g)
	if err = b.End(); err != nil {
		t.Fatal(err)
	}
	raw, w, h, err := b.ScreenshotRGBA()
	if err != nil || w != 32 || h != 32 || len(raw) != w*h*4 {
		t.Fatalf("readback %dx%d: %v", w, h, err)
	}
	if !bytes.Equal(raw[:4], pixel) {
		t.Errorf("rendered %v, want %v", raw[:4], pixel)
	}
	offscreen, err := device.TextureReadRegion(colorTexture, matrix.Vec4i{10, 12, 1, 1})
	if err != nil || !bytes.Equal(offscreen, pixel) {
		t.Fatalf("offscreen color: %v %v", offscreen, err)
	}
	// Shift all the offsets on the next frame, as happens when an earlier
	// draw enters the frustum. The same binding must see the new stream.
	if len(b.bindings) != 1 {
		t.Fatalf("expected one draw binding, got %d", len(b.bindings))
	}
	var old *webBinding
	for _, binding := range b.bindings {
		old = binding
	}
	record[16] = 0
	if err = b.Begin(32, 32, [4]float32{}, nil); err != nil {
		t.Fatal(err)
	}
	b.upload(make([]byte, 256))
	large := b.resize(&b.world, 32, 32, "rgba16float", 8)
	small := b.resize(&b.world, 16, 16, "rgba16float", 8)
	if large == small || b.resize(&b.world, 32, 32, "rgba16float", 8) != large {
		t.Fatal("alternating view sizes discarded a compatible attachment")
	}
	if b.resize(&b.opaqueColor, 16, 16, "rgba16float", 8) == small {
		t.Fatal("sampled color aliased a render attachment")
	}
	b.sky.prepare(b, RenderViewFrame{}, g)
	pass = b.beginPass(color.(*webTexture), depth.(*webTexture), b.upload(b.packed), -1, [4]float32{}, false)
	// The first draw used direct calls. Exercise the production loader's
	// replay path with the same binding and a deliberately short command
	// buffer, ensuring encoder state survives an intermediate flush.
	pass.startBatch()
	if pass.batch == nil {
		t.Fatal("WebGPU test loader did not supply the command replay helper")
	}
	scratch := b.draws.data
	b.draws.data = scratch[:0:16]
	err = pass.draw(group, &state, 0, 1)
	if err == nil && len(b.draws.data) != 0 {
		t.Fatal("short command buffer did not flush")
	}
	b.draws.data = scratch
	if err == nil {
		err = pass.draw(group, &state, 0, 1)
	}
	pass.finishBatch()
	pass.encoder.Call("end")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.bindings) != 1 || old.used != b.bindingFrame {
		t.Fatal("discarded a compatible WebGPU bind group")
	}
	shadow := b.resize(&b.shadows[0], 32, 32, "depth16unorm", 2)
	sd = ShaderData{Name: "light_depth", InstanceLayout: stockInstanceLayout("light_depth")}
	mat.Shader = &Shader{data: sd.Compile()}
	mat.Textures = nil
	mat.pipelineInfo.DepthStencil.DepthWriteEnable = true
	mat.pipelineInfo.DepthStencil.DepthTestEnable = true
	mat.pipelineInfo.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
	group.instanceSize = int(sd.InstanceLayout.Stride)
	pass = b.beginPass(nil, shadow, b.upload(b.packed), 0, [4]float32{}, false)
	err = pass.draw(group, &state, 0, 1)
	pass.encoder.Call("end")
	if err != nil {
		t.Fatal(err)
	}
	plan := cameraPlan{count: 2}
	plan.steps[1].kernel = 6
	plan.steps[1].params = matrix.Vec4{1}
	plan.steps[2].kernel = 5
	plan.steps[2].params = matrix.Vec4{.3}
	g.ScreenSize = matrix.Vec2{32, 32}
	g.Post.Lens = matrix.Vec4{.2, 1}
	b.display(color.(*webTexture), b.screen, g, &plan)
	if err = b.End(); err != nil {
		t.Fatal(err)
	}
	raw, _, _, err = b.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw[:4], []byte{0, 16, 32, 255}) {
		t.Errorf("retained draw produced %v", raw[:4])
	}
	code := []byte(`@group(0) @binding(0) var<storage,read_write> data:array<u32>;
        @compute @workgroup_size(1) fn main(){data[0]+=42u;}`)
	buf := make([]byte, 4)
	if err = b.Dispatch(code, buf, [3]uint32{1, 1, 1}); err != nil || binary.LittleEndian.Uint32(buf) != 42 {
		t.Fatalf("compute %x: %v", buf, err)
	}
	b.reversedZ = false
	t.Run("bloom", func(t *testing.T) { testWebBloom(t, b) })
	t.Run("sun_receiver", func(t *testing.T) { testWebSunReceiver(t, b) })
	testWebGPUMotion(t, b, &device, tex)
	testWebGPULocalLights(t, b, &device)
	testWebGPUGeometry(t, b)
	js.Global().Set("webGPUFrameRan", true)
}

// A single 1.75 HDR pixel on black must survive threshold 1 at every
// quarter-grid offset. Check the raw glow before exposure and tone mapping.
func testWebBloom(t *testing.T, b *webGPU) {
	src := b.texture(32, 32, 1, "rgba16float", 8)
	defer src.Close()
	g := &GlobalShaderData{ScreenSize: matrix.Vec2{32, 32}}
	g.Post.Lens = matrix.Vec4{.2, 1}
	for phase := range 4 {
		x, y := 14+phase, 17-phase
		pixels := make([]byte, 32*32*8)
		for channel := range 3 {
			binary.LittleEndian.PutUint16(pixels[(32*y+x)*8+channel*2:], matrix.PackHalf(1.75))
		}
		b.queue.Call("writeTexture", webDict{"texture": src.handle}, webArray(pixels), webDict{"bytesPerRow": 32 * 8}, []any{32, 32})
		if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
			t.Fatal(err)
		}
		b.blit(b.encoder, src.view, b.screen.view, b.format, g)
		if err := b.End(); err != nil {
			t.Fatal(err)
		}
		raw, err := b.readPixels(b.bloom, 0, 0, 8, 8)
		if err != nil {
			t.Fatal(err)
		}
		var sum, mx, my float32
		for i := range 64 {
			v := matrix.UnpackHalf(binary.LittleEndian.Uint16(raw[i*8:]))
			sum += v
			mx += v * float32(4*(i%8)+2)
			my += v * float32(4*(i/8)+2)
		}
		// The soft knee contributes .75, normalized over 16 source pixels.
		if !(matrix.Abs(sum-.75/16) < .0001 && matrix.Abs(mx/sum-float32(x)-.5) < .01 && matrix.Abs(my/sum-float32(y)-.5) < .01) {
			t.Errorf("pixel (%d,%d): bloom sum %g, center (%g,%g)", x, y, sum, mx/sum, my/sum)
		}
	}
}

func testWebGPUMotion(t *testing.T, b *webGPU, device *GPUDevice, tex *Texture) {
	t.Helper()
	target := newRenderTarget(RenderTargetOptions{Name: "motion-test", Width: 32, Height: 32, Depth: true}, nil)
	if err := device.PrepareRenderTarget(target); err != nil {
		t.Fatal(err)
	}
	defer target.releaseOutputsLocked(device)
	colorTex, err := target.Texture(RenderTargetOutputColor)
	if err != nil {
		t.Fatal(err)
	}
	depthTex, err := target.Texture(RenderTargetOutputDepth)
	if err != nil {
		t.Fatal(err)
	}

	// Build a motion rounded-rect quad covering [0..16, 0..32] (left half of 32x32)
	// in canvas space, where motion.vert negates Position.y and translates by (-16, +16).
	makeMotionQuad := func(x0, y0, x1, y1 float32, mode matrix.Vec3, fillA matrix.Color, half matrix.Vec2) []Vertex {
		hw, hh := (x1-x0)*0.5, (y1-y0)*0.5
		corners := [4]matrix.Vec2{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
		locals := [4]matrix.Vec2{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
		v := func(i int) Vertex {
			return Vertex{
				Position:     matrix.Vec3{corners[i][0], corners[i][1], 1},
				Normal:       mode,
				UV0:          locals[i],
				Color:        fillA,
				JointWeights: matrix.Vec4{half[0], half[1], 0, 0},
			}
		}
		return []Vertex{v(0), v(1), v(2), v(0), v(2), v(3)}
	}

	var rectMesh, multMesh Mesh
	// Left half [0..16, 0..32]: solid red rect (mode.x = 1)
	rectVerts := makeMotionQuad(0, 0, 16, 32, matrix.Vec3{1, 0, 0}, matrix.Color{1, 0, 0, 1}, matrix.Vec2{8, 16})
	if err := b.uploadMesh(&rectMesh, rectVerts, []uint32{0, 1, 2, 3, 4, 5}); err != nil {
		t.Fatal(err)
	}
	defer rectMesh.MeshId.native.Close()

	// Full canvas [0..32, 0..32]: 50% gray multiply quad (mode.x = 1, mode.z = 2)
	multVerts := makeMotionQuad(0, 0, 32, 32, matrix.Vec3{1, 0, 2}, matrix.Color{0.5, 0.5, 0.5, 1}, matrix.Vec2{16, 16})
	if err := b.uploadMesh(&multMesh, multVerts, []uint32{0, 1, 2, 3, 4, 5}); err != nil {
		t.Fatal(err)
	}
	defer multMesh.MeshId.native.Close()

	// Sample identical half-alpha bytes with the two image encodings.
	// The straight image contributes half as much red as the raw one.
	pixels := bytes.Repeat([]byte{128, 0, 0, 128}, 16)
	if err := b.writeTexture(tex, []GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 4, 4}, Pixels: pixels}}); err != nil {
		t.Fatal(err)
	}
	var imageMesh Mesh
	images := makeMotionQuad(26, 0, 29, 32, matrix.Vec3{3}, matrix.ColorWhite(), matrix.Vec2{})
	images = append(images, makeMotionQuad(29, 0, 32, 32, matrix.Vec3{3}, matrix.ColorWhite(), matrix.Vec2{1})...)
	for i := range images {
		images[i].UV0 = matrix.Vec2{.5, .5}
	}
	if err := b.uploadMesh(&imageMesh, images, []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}); err != nil {
		t.Fatal(err)
	}
	defer imageMesh.MeshId.native.Close()

	sd := ShaderData{Name: "motion", InstanceLayout: modelRecord()}
	shader := &Shader{data: sd.Compile()}

	matNormal := &Material{renderPass: &RenderPass{}, Shader: shader, Textures: []*Texture{tex}}
	matNormal.renderPass.construction.Name = "ui_css"
	matNormal.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	matNormal.pipelineInfo.ColorBlendAttachments = []ShaderPipelineColorBlendAttachmentsCompiled{{
		BlendEnable:         true,
		SrcColorBlendFactor: gpu_enums.BlendFactorSrcAlpha,
		DstColorBlendFactor: gpu_enums.BlendFactorOneMinusSrcAlpha,
		SrcAlphaBlendFactor: gpu_enums.BlendFactorOne,
		DstAlphaBlendFactor: gpu_enums.BlendFactorOneMinusSrcAlpha,
	}}

	matMultiply := &Material{renderPass: &RenderPass{}, Shader: shader, Textures: []*Texture{tex}}
	matMultiply.renderPass.construction.Name = "ui_css"
	matMultiply.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	matMultiply.pipelineInfo.ColorBlendAttachments = []ShaderPipelineColorBlendAttachmentsCompiled{{
		BlendEnable:         true,
		SrcColorBlendFactor: gpu_enums.BlendFactorDstColor,
		DstColorBlendFactor: gpu_enums.BlendFactorOneMinusSrcAlpha,
		SrcAlphaBlendFactor: gpu_enums.BlendFactorZero,
		DstAlphaBlendFactor: gpu_enums.BlendFactorOne,
	}}

	model := matrix.Mat4Identity()
	model.Translate(matrix.Vec3{-16, 16, 0})
	packed := packMat4(model)
	var state DrawInstanceViewState
	state.frameData.raw = webBytes(packed[:])

	rectGroup := &DrawInstanceGroup{Mesh: &rectMesh, MaterialInstance: matNormal, instanceSize: int(sd.InstanceLayout.Stride)}
	multGroup := &DrawInstanceGroup{Mesh: &multMesh, MaterialInstance: matMultiply, instanceSize: int(sd.InstanceLayout.Stride)}

	u := new(viewportShaderData)
	g := (*GlobalShaderData)(unsafe.Pointer(u))
	g.UIView = matrix.Mat4Identity()
	g.UIProjection.Orthographic(-16, 16, -16, 16, -1, 1)

	if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
		t.Fatal(err)
	}
	b.sky.prepare(b, RenderViewFrame{}, g)
	viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(u))
	pass := b.beginPass(colorTex.native.(*webTexture), depthTex.native.(*webTexture), b.upload(b.packed), -1, [4]float32{0, 0, 0, 0}, false)
	if err := pass.draw(rectGroup, &state, 0, 1); err != nil {
		pass.encoder.Call("end")
		t.Fatal(err)
	}
	if err := pass.draw(multGroup, &state, 0, 1); err != nil {
		pass.encoder.Call("end")
		t.Fatal(err)
	}
	imageGroup := &DrawInstanceGroup{Mesh: &imageMesh, MaterialInstance: matNormal, instanceSize: int(sd.InstanceLayout.Stride)}
	if err := pass.draw(imageGroup, &state, 0, 1); err != nil {
		pass.encoder.Call("end")
		t.Fatal(err)
	}
	pass.encoder.Call("end")
	if err := b.End(); err != nil {
		t.Fatal(err)
	}

	// Left half (x=8, y=16): red (255,0,0,255) multiplied by 0.5 gray -> ~(128,0,0,255)
	left, err := device.TextureReadRegion(colorTex, matrix.Vec4i{8, 16, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	if left[0] < 120 || left[0] > 136 || left[1] > 4 || left[2] > 4 || left[3] != 255 {
		t.Fatalf("motion multiplied left pixel = %v, want ~(128, 0, 0, 255)", left)
	}
	// Right half (x=24, y=16): transparent (0,0,0,0) multiplied -> must stay transparent (alpha == 0)
	right, err := device.TextureReadRegion(colorTex, matrix.Vec4i{24, 16, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	if right[0] != 0 || right[1] != 0 || right[2] != 0 || right[3] != 0 {
		t.Fatalf("motion multiplied transparent pixel = %v, want [0 0 0 0]", right)
	}
	for x, red := range map[int32]byte{27: 64, 30: 128} {
		got, err := device.TextureReadRegion(colorTex, matrix.Vec4i{x, 16, 1, 1})
		if err != nil || got[0] < red-1 || got[0] > red+1 || got[3] != 128 {
			t.Fatalf("motion image at x=%d: %v, %v, want red %d and alpha 128", x, got, err, red)
		}
	}
}
