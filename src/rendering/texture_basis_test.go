// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"embed"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

// The browser test has no local filesystem. Embed the same fixtures and
// reference pixels for all three drivers, only in the test executable.
//
//go:embed loaders/gltfcodec/testdata/basis_*.ktx2 loaders/gltfcodec/testdata/basis_*.rgba
var basisFixtures embed.FS

func basisFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := basisFixtures.ReadFile("loaders/gltfcodec/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

var basisTextureNames = [...]string{"basis_etc1s", "basis_uastc", "basis_uastc_raw"}

const basisChainBytes = 4 * (8*8 + 4*4 + 2*2 + 1)

func testBasisBC7(t *testing.T, sample func(*testing.T, *textures.TextureData) []byte) {
	t.Helper()
	testBasisSamples(t, "bc7", sample)
}

func testBasisASTC(t *testing.T, sample func(*testing.T, *textures.TextureData) []byte) {
	t.Helper()
	testBasisSamples(t, "astc", sample)
}

// sample must return actual GPU texels in row-major RGBA8 order, largest
// mip first. TextureRead can decode from the KTX2 source on the CPU.
func testBasisSamples(t *testing.T, format string, sample func(*testing.T, *textures.TextureData) []byte) {
	t.Helper()
	for _, name := range basisTextureNames {
		t.Run(name, func(t *testing.T) {
			data, err := textures.ReadImage(basisFixture(t, name+".ktx2"), name+".ktx2")
			if err != nil {
				t.Fatal(err)
			}
			// The two UASTC containers encode identical blocks.
			want := basisFixture(t, strings.TrimSuffix(name, "_raw")+"."+format+".rgba")
			got := sample(t, &data)
			if len(want) != basisChainBytes || len(got) != basisChainBytes {
				t.Fatalf("%s readback %d bytes, reference %d, expected %d", format, len(got), len(want), basisChainBytes)
			}
			for mip, w := 0, 8; w > 0; mip, w = mip+1, w/2 {
				for i := range w * w {
					if [4]byte(got) != [4]byte(want) {
						t.Fatalf("%s mip %d pixel (%d,%d) RGBA %v, want %v", format, mip, i%w, i/w, got[:4], want[:4])
					}
					got, want = got[4:], want[4:]
				}
			}
		})
	}
}

// Exercise the actual Vulkan allocation separately from the CPU readback
// used by TextureRead on immutable block textures.
func (g *GPUDevice) ReadBasisBlocksForTest(t *Texture) ([]byte, error) {
	return g.readTextureBytes(&t.TextureId, matrix.Vec4i{0, 0, int32(t.Width), int32(t.Height)},
		uintptr(textures.BlockBytes(t.Width, t.Height)))
}

func TestBasisTextureUploadSelection(t *testing.T) {
	for _, name := range basisTextureNames {
		t.Run(name, func(t *testing.T) {
			raw := basisFixture(t, name+".ktx2")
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
