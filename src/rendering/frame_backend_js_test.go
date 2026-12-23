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
	// A retained binding should see the rewritten stream on the next frame.
	old := b.bindings[0].group
	record[16] = 0
	if err = b.Begin(32, 32, [4]float32{}, nil); err != nil {
		t.Fatal(err)
	}
	b.sky.prepare(b, RenderViewFrame{}, g)
	pass = b.beginPass(color.(*webTexture), depth.(*webTexture), b.upload(b.packed), -1, [4]float32{}, false)
	err = pass.draw(group, &state, 0, 1)
	pass.encoder.Call("end")
	if err != nil {
		t.Fatal(err)
	}
	if !old.Equal(b.bindings[0].group) {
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
	js.Global().Set("webGPUFrameRan", true)
}
