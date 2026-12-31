// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

// Exercise the actual Vulkan allocation separately from the CPU readback
// used by TextureRead on immutable block textures.
func (g *GPUDevice) ReadBasisBlocksForTest(t *Texture) ([]byte, error) {
	return g.readTextureBytes(&t.TextureId, matrix.Vec4i{0, 0, int32(t.Width), int32(t.Height)},
		uintptr(textures.BlockBytes(t.Width, t.Height)))
}

func TestBasisTextureUploadSelection(t *testing.T) {
	for _, name := range []string{"basis_etc1s", "basis_uastc", "basis_uastc_raw"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile("loaders/gltfcodec/testdata/" + name + ".ktx2")
			if err != nil {
				t.Fatal(err)
			}
			if got := textures.InferFileFormat("asset-id", raw); got != textures.FileFormatKTX2 {
				t.Fatalf("wrong format %q", got)
			}
			tex, err := NewTextureFromImage("asset-id", raw, textures.TextureFilterLinear)
			if err != nil {
				t.Fatal(err)
			}
			data := tex.takePendingData()
			clear(raw) // No dependency on a caller's mutable buffer after loading.
			if !data.HasBlocks() || data.Width != 8 || data.Height != 8 || len(data.Mem) != 8*8*4 {
				t.Fatalf("missing KTX2 base mip: %+v", data)
			}
			if v := data.PremultipliedRGBA(); v.HasBlocks() || v.InputType != textures.FileFormatRaw {
				t.Fatal("premultiplied variant would still use the unmodified blocks")
			}
			cpu := bytes.Clone(data.Mem)
			for _, tc := range []struct {
				bc, astc bool
				color    textures.ColorFormat
				format   gpu_types.Format
			}{
				{true, true, textures.TextureColorFormatRgbaUnorm, gpu_types.FormatBc7UnormBlock},
				{true, false, textures.TextureColorFormatRgbaSrgb, gpu_types.FormatBc7SrgbBlock},
				{false, true, textures.TextureColorFormatRgbaUnorm, gpu_types.FormatAstc4x4UnormBlock},
				{false, true, textures.TextureColorFormatRgbaSrgb, gpu_types.FormatAstc4x4SrgbBlock},
			} {
				data.Format = tc.color
				levels, format := tex.blockUpload(data, tc.bc, tc.astc)
				if format != tc.format || len(levels) != 4 || tex.blockPixels == nil {
					t.Fatalf("unexpected GPU format %v, want %v, levels %d", format, tc.format, len(levels))
				}
				for i, size := range []int{64, 16, 16, 16} {
					if len(levels[i]) != size {
						t.Fatalf("mip %d has %d bytes, want %d", i, len(levels[i]), size)
					}
				}
				device := new(GPUDevice)
				pixels, err := device.TextureRead(tex)
				if err != nil || !bytes.Equal(cpu, pixels) {
					t.Fatalf("base readback: %v", err)
				}
				sub, err := device.TextureReadRegion(tex, matrix.Vec4i{1, 0, 2, 1})
				if err != nil || !bytes.Equal(cpu[4:12], sub) {
					t.Fatalf("region readback: %v", err)
				}
			}
			if levels, _ := tex.blockUpload(data, false, false); levels != nil || tex.blockPixels != nil || !bytes.Equal(cpu, data.Mem) {
				t.Fatal("device without block compression lost RGBA fallback")
			}
		})
	}
	if _, err := NewTextureFromImage("broken.ktx2", []byte("bad"), textures.TextureFilterLinear); err == nil {
		t.Fatal("accepted malformed KTX2")
	}
}
