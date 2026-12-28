// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"encoding/binary"
	"image"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
)

func TestRVTCompressionLayout(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, 36, 68))
	small := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	pages := []terrainvt.RenderPage{{Tile: tile, Surface: tile, Extended: tile, LayerHeight: 136}, {Tile: small, AtlasOffset: image.Pt(8, 4)}}
	for _, format := range []string{textures.AtlasBC3, textures.AtlasASTC} {
		meta, n, groups, err := packRVTCompression(pages, format)
		if err != nil {
			t.Fatal(err)
		}
		mode := uint32(0)
		if format == textures.AtlasASTC {
			mode = 1 << 31
		}
		const count = 36 * 68
		want := []uint32{0, 0, 36, mode | 68, count, count / 4, 36, mode | 68, 2 * count, 2 * count / 4, 36, mode | 68, 3 * count, 3 * count / 4, 12, mode | 8}
		if !slices.Equal(meta, want) || n != (3*count+12*8)/4 || groups != [3]uint32{2, 3, 4} {
			t.Fatal(format, meta, n, groups)
		}
	}
	for _, p := range []terrainvt.RenderPage{
		{}, {Tile: tile, Extended: tile}, {Tile: tile, Surface: small},
		{Tile: tile, AtlasOffset: image.Pt(2, 0)}, {Tile: tile, LayerHeight: 31},
		{Tile: image.NewNRGBA(image.Rect(0, 0, 18, 36))},
	} {
		if _, _, _, err := packRVTCompression([]terrainvt.RenderPage{p}, textures.AtlasBC3); err == nil {
			t.Fatal("accepted incompatible tile")
		}
	}
	if _, _, _, err := packRVTCompression(pages, textures.AtlasRGBA); err == nil {
		t.Fatal("uncompressed input requested a block encoder")
	}
}

// The test inspects encoded bytes directly, so both formats can be
// verified even when the device lacks hardware sampling for one of them.
func TestRVTCompressionVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to run the RVT compression shader")
	}
	shader, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/" + rvtCompressShader)
	if err != nil {
		t.Fatal(err)
	}
	const width, height = 132, 68
	tile := image.NewNRGBA(image.Rect(0, 0, width, height))
	// Include constant blocks, varying alpha only, endpoint ties and
	// random colors. Neither axis ends exactly at a workgroup boundary.
	seed := uint32(131)
	for i := range tile.Pix {
		seed = 1664525*seed + 1013904223
		tile.Pix[i] = byte(seed >> 24)
	}
	for y := range 4 {
		for x := range 12 {
			v := uint32(85 * (x % 4))
			value := [3]uint32{0x37cf03e0, 0x005749a9 | v<<24, 0x010101*v | (255-v)<<24}[x/4]
			binary.LittleEndian.PutUint32(tile.Pix[tile.PixOffset(x, y):], value)
		}
	}
	const prefix = 8
	input := make([]uint32, prefix+width*height)
	for i := range width * height {
		input[prefix+i] = binary.LittleEndian.Uint32(tile.Pix[4*i:])
	}
	for _, format := range []string{textures.AtlasBC3, textures.AtlasASTC} {
		meta, n, groups, err := packRVTCompression([]terrainvt.RenderPage{{Tile: tile}}, format)
		if err != nil {
			t.Fatal(err)
		}
		meta[0], meta[1] = prefix, prefix
		output := make([]uint32, prefix+n+1)
		for i := range output {
			output[i] = 0xfeedbeef
		}
		want, err := textures.EncodeAtlasRegion(tile, tile.Rect, format)
		if err != nil {
			t.Fatal(err)
		}
		if err := offscreen.RunBindings(shader, [][]uint32{input, output, meta}, groups[0], groups[1]); err != nil {
			t.Fatal(err)
		}
		for i, w := range output {
			expected := uint32(0xfeedbeef)
			if i >= prefix && i < prefix+n {
				expected = binary.LittleEndian.Uint32(want[4*(i-prefix):])
			}
			if w != expected {
				t.Fatalf("%s word %d GPU %08x CPU %08x", format, i, w, expected)
			}
		}
		t.Logf("%s matched %d encoded blocks", format, n/4)
	}
}
