// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"syscall/js"
	"testing"

	"kaijuengine.com/rendering/textures"
)

func testWebBasisBC7(t *testing.T, b *webGPU) {
	required := js.Global().Get("requireWebGPUHardware").Truthy()
	info := b.device.Get("adapterInfo")
	var fallback js.Value
	if info.Truthy() {
		fallback = info.Get("isFallbackAdapter")
		t.Logf("WebGPU adapter %s %s %s, fallback %v", info.Get("vendor"), info.Get("architecture"), info.Get("description"), fallback)
	}
	if fallback.Type() != js.TypeBoolean || fallback.Bool() {
		if required {
			t.Fatal("--hardware requires an adapter reporting isFallbackAdapter=false")
		}
		t.Skip("BC7 hardware test requires a confirmed non-fallback WebGPU adapter")
	}
	if !b.device.Get("features").Call("has", "texture-compression-bc").Bool() {
		if required {
			t.Fatal("--hardware requires texture-compression-bc")
		}
		t.Skip("WebGPU device lacks texture-compression-bc")
	}

	// TextureRead can decode the source on the CPU. Load every texel from
	// the uploaded GPU texture instead, packing the four mips in order.
	const code = `
@group(0) @binding(0) var image: texture_2d<f32>;
@group(0) @binding(1) var<storage, read_write> pixels: array<u32>;

@compute @workgroup_size(8, 8)
fn main(@builtin(local_invocation_id) id: vec3u) {
    var offset = 0u;
    for (var level = 0u; level < 4u; level++) {
        let width = 8u >> level;
        if (id.x < width && id.y < width) {
            pixels[offset + id.y * width + id.x] = pack4x8unorm(textureLoad(image, id.xy, level));
        }
        offset += width * width;
    }
}`
	d := b.device
	shader := d.Call("createShaderModule", webDict{"code": code})
	pipe, err := webAwait(d.Call("createComputePipelineAsync", webDict{
		"layout": "auto", "compute": webDict{"module": shader, "entryPoint": "main"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	testBasisBC7(t, func(t *testing.T, data *textures.TextureData) []byte {
		tex := &Texture{}
		if err := b.uploadTexture(tex, data); err != nil {
			t.Fatal(err)
		}
		defer tex.native.Close()
		image := tex.native.(*webTexture)
		format := image.handle.Get("format").String()
		levels := image.handle.Get("mipLevelCount").Int()
		if format != "bc7-rgba-unorm" || levels != 4 {
			t.Fatalf("expected BC7 with four mips, got %s with %d", format, levels)
		}
		pixels := make([]byte, basisChainBytes)
		work := d.Call("createBuffer", webDict{"size": len(pixels), "usage": 128 | 4}) // STORAGE | COPY_SRC
		defer work.Call("destroy")
		staging := d.Call("createBuffer", webDict{"size": len(pixels), "usage": 1 | 8}) // MAP_READ | COPY_DST
		defer staging.Call("destroy")
		bind := d.Call("createBindGroup", webDict{"layout": pipe.Call("getBindGroupLayout", 0), "entries": []any{
			webDict{"binding": 0, "resource": image.view},
			webDict{"binding": 1, "resource": webDict{"buffer": work}},
		}})
		enc := d.Call("createCommandEncoder")
		pass := enc.Call("beginComputePass")
		pass.Call("setPipeline", pipe)
		pass.Call("setBindGroup", 0, bind)
		pass.Call("dispatchWorkgroups", 1)
		pass.Call("end")
		enc.Call("copyBufferToBuffer", work, 0, staging, 0, len(pixels))
		b.queue.Call("submit", []any{enc.Call("finish")})
		if _, err := webAwait(staging.Call("mapAsync", 1)); err != nil {
			t.Fatal(err)
		}
		defer staging.Call("unmap")
		if js.CopyBytesToGo(pixels, js.Global().Get("Uint8Array").New(staging.Call("getMappedRange"))) != len(pixels) {
			t.Fatal("incomplete BC7 readback")
		}
		return pixels
	})
	js.Global().Set("webGPUHardwareRan", true)
}
