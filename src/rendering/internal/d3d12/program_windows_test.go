//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"math"
	"os/exec"
	"strings"
	"testing"
	"unsafe"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/dxil"
)

func TestProgramLayout(t *testing.T) {
	if unsafe.Sizeof(rootParameter{}) != 32 || unsafe.Offsetof(rootParameter{}.ranges) != 16 || unsafe.Sizeof(rootDescription{}) != 40 || unsafe.Sizeof(shaderView{}) != 40 || unsafe.Sizeof(samplerDescription{}) != 52 || unsafe.Sizeof(descriptorRange{}) != 20 {
		t.Fatal("incorrect Windows x64 D3D12 program layout")
	}
	program := Program{VS: []byte{1}, PS: []byte{2}}
	b := Bindings{Textures: map[uint32][]*Texture{2: make([]*Texture, 20), 1: make([]*Texture, 4)}, Cubes: map[uint32]int{3: 20}, Buffers: map[uint32][]byte{8: nil}}
	var cache graphicsCache
	k, err := cache.keyFor(&program, b)
	if err != nil {
		t.Fatal(err)
	}
	if k.bindings[0].index != 1 || k.bindings[3].index != 8 {
		t.Fatal("bindings not sorted")
	}
	b.Textures[2][0] = &Texture{}
	if other, err := cache.keyFor(&program, b); err != nil || k != other {
		t.Fatal("resource content affected pipeline cache key")
	}
	b.Buffers[1] = nil
	if _, err := cache.keyFor(&program, b); err == nil {
		t.Fatal("conflicting register accepted")
	}
}

func unlitTriangle(t testing.TB, d *Device) (*Mesh, Program, Bindings) {
	t.Helper()
	white := [4]float32{1, 1, 1, 1}
	mesh, err := d.NewMesh([]Vertex{
		{Position: [3]float32{-1, -1, 0.5}, Color: white},
		{Position: [3]float32{3, -1, 0.5}, Color: white},
		{Position: [3]float32{-1, 3, 0.5}, Color: white},
	}, []uint32{0, 0, 0, 0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mesh.Close)
	tex, err := d.NewTexture([]byte{255, 255, 255, 255}, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tex.Close)
	program := Program{VS: dxil.LookupName("unlit.vert.spv"), PS: dxil.LookupName("unlit.frag.spv")}
	for i, a := range [][2]uint32{{6, 0}, {6, 36}, {2, 48}, {16, 12}, {2, 20}, {4, 64}, {2, 80}, {6, 96}} {
		program.Inputs = append(program.Inputs, Input{uint32(i), a[0], 0, a[1]})
	}
	for i := range 6 {
		program.Inputs = append(program.Inputs, Input{8 + uint32(i), 2, 1, 16 * uint32(i)})
	}
	program.Inputs = append(program.Inputs, Input{14, 42, 1, 96})
	var globals [4096]float32
	id := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	copy(globals[:], id[:])
	copy(globals[16:], id[:])
	b := Bindings{Globals: unsafe.Slice((*byte)(unsafe.Pointer(&globals)), int(unsafe.Sizeof(globals))), Textures: map[uint32][]*Texture{1: {tex}, 2: make([]*Texture, 20)}, Cubes: map[uint32]int{3: 20}, Buffers: map[uint32][]byte{8: {1, 2, 3, 4}}, FirstIndex: 3, IndexCount: 3}
	return mesh, program, b
}

func TestWARPProgram(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, program, b := unlitTriangle(t, d)
	id := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	inst := struct {
		Model     [16]float32
		Color, UV [4]float32
		Flags     uint32
	}{id, [4]float32{1, 0, 0, 1}, [4]float32{0, 0, 1, 1}, 0}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 100)
	for frame := range 4 {
		if err := d.Begin(80, 64, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if frame >= 2 {
			if err := d.BeginWorld(); err != nil {
				t.Fatal(err)
			}
		}
		program.OIT = false
		program.PS = dxil.LookupName("unlit.frag.spv")
		inst.Color = [4]float32{1, 0, 0, 1}
		if frame == 3 {
			inst.Color = [4]float32{0, 0, 1, 1}
			if err := d.DrawProgram(&program, mesh, raw, 100, b); err != nil {
				t.Fatal(err)
			}
		}
		if frame%2 == 1 {
			program.OIT = true
			program.PS = dxil.LookupName("unlit_transparent_unlit.frag.spv")
			inst.Color = [4]float32{1, 0, 0, .5}
		}
		if err := d.DrawProgram(&program, mesh, raw, 100, b); err != nil {
			t.Fatal(err)
		}
		if frame >= 2 {
			if err := d.EndWorld(b.Globals); err != nil {
				t.Fatal(err)
			}
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, w, h, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		got := [4]byte(data[4*(w*h/2+w/2):])
		if frame%2 == 0 && got != [4]byte{255, 0, 0, 255} || frame%2 == 1 && (got[0] < 126 || got[0] > 129 || got[2] < 126 || got[2] > 129 || got[1] != 0) {
			t.Errorf("frame %d, unexpected color %v", frame, got)
		}
	}
}

func TestWARPParticleMotion(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, base, b := unlitTriangle(t, d)
	if err := d.Begin(80, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginWorld(); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginParticleMotion(); err != nil {
		t.Fatal(err)
	}
	p := Program{
		VS: dxil.LookupName("vfx_motion.vert.spv"), PS: dxil.LookupName("vfx_motion.frag.spv"),
		Inputs: base.Inputs[:12], Motion: true, Additive: true,
	}
	// Identity previous VP, delta 1/4 s, velocity +1 along X. Each
	// half-opaque sprite contributes half of the -1/8 UV displacement.
	push := [32]float32{12: 1, 17: 1, 22: 1, 27: 1, 28: .25}
	b.Push = unsafe.Slice((*byte)(unsafe.Pointer(&push)), 128)
	b.Textures = map[uint32][]*Texture{1: make([]*Texture, 4), 2: {nil}}
	b.Buffers, b.Cubes = nil, nil
	sprite := [16]float32{2: .5, 7: .5, 8: 1, 9: 1, 11: 6, 12: 1} // plain sprite, no procedural mask
	instances := [2][16]float32{sprite, sprite}
	if err := d.DrawProgram(&p, mesh, unsafe.Slice((*byte)(unsafe.Pointer(&instances)), 128), 64, b); err != nil {
		t.Fatal(err)
	}
	d.EndParticleMotion()
	if d.MotionFlags() != 4 {
		t.Fatalf("unexpected motion flags %d", d.MotionFlags())
	}
	if err := d.EndWorld(b.Globals); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	data, err := d.ReadTexture(d.particleMotion, 40, 32, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if [8]byte(data) != [8]byte{1: 0xb0, 7: 0x3c} { // RGBA16F (-.125,0,0,1)
		t.Fatalf("weighted particle velocity and alpha = %x", data)
	}
}

func TestWARPWorldSky(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	// kaiju.glsl std140 view, projection, sceneSky, sceneHorizon and sceneGround.
	var globals [4096]float32
	for i := range 4 {
		globals[i*5] = 1
		globals[16+i*5] = 1
	}
	globals[21] = -1 // Vulkan projection in the shared camera buffer
	globals[680*4+2], globals[680*4+3] = 1, 1
	globals[681*4+3] = 1
	globals[682*4] = 1
	if err := d.Begin(80, 64, [4]float32{0, 1, 0, 1}); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginWorld(); err != nil {
		t.Fatal(err)
	}
	if err := d.EndWorld(unsafe.Slice((*byte)(unsafe.Pointer(&globals)), unsafe.Sizeof(globals))); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	data, w, h, err := d.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	top, bottom := [4]byte(data[4*(w+w/2):]), [4]byte(data[4*((h-2)*w+w/2):])
	if top[2] < 160 || top[0] > 2 || bottom[0] < 160 || bottom[2] > 2 {
		t.Fatalf("expected blue zenith and red ground after sky resolve, got %v and %v", top, bottom)
	}
	// Force every pixel to use the same pixelation sample in the lower
	// half. The output must come from the last dispatch, not the base image.
	if err := d.Begin(80, 64, [4]float32{0, 1, 0, 1}); err != nil {
		t.Fatal(err)
	}
	shadow, err := d.NewTarget(16, 16, true)
	if err != nil {
		t.Fatal(err)
	}
	defer shadow.Close()
	if err := d.BeginTarget(nil, shadow, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	if err := d.EndTarget(nil, shadow); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginWorld(); err != nil {
		t.Fatal(err)
	}
	chain, err := d.NewCameraChain(true, true, true, false, false, [][]byte{nil, nil})
	if err != nil {
		t.Fatal(err)
	}
	defer chain.Close()
	globals[72], globals[73] = 80, 64
	globals[74] = math.Float32frombits(1)
	globals[76] = 8
	globals[14128/4+1] = 4 // atmoControls.y, number of shaft integration samples
	globals[15344/4+3] = 1 // postLens.w selects slot zero
	frame := CameraFrame{Chain: chain, Blend: 1, Steps: []CameraPush{
		{2: 80 * 64, 11: math.Float32bits(1)},
		{0: 3, 1: 80 * 64, 4: math.Float32bits(128)},
	}}
	for i := range frame.Shadows {
		frame.Shadows[i] = shadow.Sample()
	}
	if err := d.EndWorldCamera(unsafe.Slice((*byte)(unsafe.Pointer(&globals)), unsafe.Sizeof(globals)), &frame); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	data, _, _, err = d.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	top, bottom = [4]byte(data[4*(w+w/2):]), [4]byte(data[4*((h-2)*w+w/2):])
	if top != bottom || top[0] < 150 || top[2] > 2 {
		t.Fatalf("expected pixelated red from final camera pass, got %v and %v", top, bottom)
	}
}

// Exercise the exact camera graph ABI with a two-frame previous-image read.
func TestWARPStudioCameraHistory(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	for _, tool := range []string{"glslc", "spirv-cross", "dxc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires " + tool)
		}
	}
	doc := materials.New("history", materials.DomainCamera)
	doc.Nodes = []materials.Node{
		materials.Apply("uv", "screen_uv"),
		materials.Apply("previous", "history_color", "uv"),
	}
	doc.Outputs["color"] = "previous"
	program, err := materials.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	src, err := program.Emit(materials.CameraGLSL{})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("glslc", "-O", "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(src[0].Code)
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	code, err := dxil.Compile(data, "Compute")
	if err != nil {
		t.Fatal(err)
	}
	var globals [4096]float32
	for i := range 4 {
		globals[5*i], globals[16+5*i] = 1, 1
	}
	globals[72], globals[73] = 64, 64
	globals[680*4+3], globals[681*4+3] = 1, 1
	var chain *CameraChain
	const n = 64 * 64
	for i := range 2 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.BeginWorld(); err != nil {
			t.Fatal(err)
		}
		if chain == nil {
			chain, err = d.NewCameraChain(false, false, false, true, false, [][]byte{nil, code})
			if err != nil {
				t.Fatal(err)
			}
			defer chain.Close()
		}
		// Sky changes from red to blue; the second frame must remain red.
		for _, row := range []int{680, 681, 682} {
			globals[row*4], globals[row*4+2] = float32(1-i), float32(i)
		}
		globals[15344/4+3] = float32(1 + 2*i)
		f := CameraFrame{Chain: chain, Slot: i, Steps: []CameraPush{
			{2: n, 11: math.Float32bits(1)},
			{0: uint32(i), 1: n, 2: uint32(2 * i * n), 4: math.Float32bits(1)},
		}}
		if err := d.EndWorldCamera(unsafe.Slice((*byte)(unsafe.Pointer(&globals)), unsafe.Sizeof(globals)), &f); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, _, _, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if data[0] < 180 || data[2] > 2 {
			t.Fatalf("frame %d: camera history got %v", i, data[:4])
		}
	}
}
