//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/textures"
)

// Draw all four mips into an 8x11 RGBA8 target, packed in row-major order.
// TextureRead on a compressed Basis image would just decode its CPU copy.
const basisD3D12Shader = `
Texture2D<float4> image : register(t0);

float4 vertexMain(float3 position : TEXCOORD0) : SV_Position {
	return float4(position, 1);
}

float4 pixelMain(float4 position : SV_Position) : SV_Target {
	uint index = uint(position.y) * 8 + uint(position.x);
	for (uint level = 0; level < 4; ++level) {
		uint width = 8 >> level;
		if (index < width * width)
			return image.Load(int3(index % width, index / width, level));
		index -= width * width;
	}
	return 0;
}
`

func TestBasisTextureD3D12(t *testing.T) {
	if os.Getenv("KAIJU_TEST_D3D12_HARDWARE") != "1" {
		t.Skip("set KAIJU_TEST_D3D12_HARDWARE=1 to test BC7 on a physical GPU with dxc")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "basis.hlsl")
	if err := os.WriteFile(src, []byte(basisD3D12Shader), 0600); err != nil {
		t.Fatal(err)
	}
	compile := func(entry, profile string) []byte {
		t.Helper()
		dst := filepath.Join(dir, entry+".dxil")
		cmd := exec.CommandContext(t.Context(), "dxc", "-E", entry, "-T", profile, "-Fo", dst, src)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dxc %s: %v: %s", profile, err, out)
		}
		code, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	program := d3d12.Program{
		VS:     compile("vertexMain", "vs_6_0"),
		PS:     compile("pixelMain", "ps_6_0"),
		Inputs: []d3d12.Input{{Location: 0, Format: 6}}, // R32G32B32_FLOAT
	}
	testBasisBC7(t, func(t *testing.T, data *textures.TextureData) []byte {
		// Create and present on the same thread as the hidden Win32 window.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		const width, height = 8, 11
		user32 := windows.NewLazySystemDLL("user32.dll")
		class, err := windows.UTF16PtrFromString("STATIC")
		if err != nil {
			t.Fatal(err)
		}
		const popup = 0x80000000
		hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, width, height, 0, 0, 0, 0)
		if hwnd == 0 {
			t.Fatal("CreateWindowExW:", err)
		}
		defer user32.NewProc("DestroyWindow").Call(hwnd)
		d, err := d3d12.New(hwnd, width, height, false)
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		vendor, id := d.AdapterID()
		t.Logf("D3D12 adapter %s (%04x:%04x)", d.AdapterName(), vendor, id)
		if vendor == 0x1414 && id == 0x008c {
			t.Fatal("Microsoft Basic Render Driver cannot verify hardware BC7")
		}

		backend := direct3D{Device: d}
		var tex Texture
		if err := backend.uploadTexture(&tex, data); err != nil {
			t.Fatal(err)
		}
		defer tex.native.Close()
		if tex.Format != gpu_types.FormatBc7UnormBlock || tex.MipLevels != 4 {
			t.Fatalf("expected four BC7 mips, got format %v with %d levels", tex.Format, tex.MipLevels)
		}
		mesh, err := d.NewMesh([]d3d12.Vertex{
			{Position: [3]float32{-1, -1, .5}},
			{Position: [3]float32{3, -1, .5}},
			{Position: [3]float32{-1, 3, .5}},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer mesh.Close()
		bindings := d3d12.Bindings{
			InstanceCount: 1,
			Textures:      map[uint32][]*d3d12.Texture{0: {directTextureResource(&tex)}},
		}
		if err := d.Begin(width, height, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawProgram(&program, mesh, nil, 0, bindings); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		pixels, w, h, err := d.ScreenshotRGBA()
		if err != nil || w != width || h != height || len(pixels) != width*height*4 {
			t.Fatalf("D3D12 readback %dx%d (%d bytes): %v", w, h, len(pixels), err)
		}
		return pixels[:basisChainBytes]
	})
}
