// Build the inputs for the standalone Android Vulkan sampler using
// Kaiju's own runtime codec. No CGO or Android app install is involved.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"

	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func main() {
	if len(os.Args) != 4 {
		panic("usage: go run ./rendering/textures/testdata/astc_android fixture.h sample.spv compress.spv")
	}
	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	out := bufio.NewWriter(f)
	emit := func(name string, data []byte) {
		if len(data)%4 != 0 {
			panic("unaligned fixture")
		}
		fmt.Fprintf(out, "static const uint32_t %s[] = {\n", name)
		for i := 0; i < len(data); i += 4 {
			fmt.Fprintf(out, "0x%08x,", binary.LittleEndian.Uint32(data[i:]))
			if i%64 == 60 {
				fmt.Fprintln(out)
			}
		}
		fmt.Fprintln(out, "};")
	}
	for i, name := range []string{"sample_spv", "compress_spv"} {
		data, err := os.ReadFile(os.Args[2+i])
		if err != nil {
			panic(err)
		}
		emit(name, data)
	}
	// Two physical pages per axis. Page replacement starts at a nonzero
	// offset on both axes and all three neighboring pages must survive.
	const side = vt.Stride * 2
	fmt.Fprintf(out, "enum { SIDE = %d, PAGE = %d };\n", side, vt.Stride)
	fill := func(name string, size, phase int) {
		src := image.NewNRGBA(image.Rect(0, 0, size, size))
		// Every block has two exact RGBA endpoints plus the two intermediate
		// weights. Varying alpha, row, column and tile expose flips or swizzles.
		for y := range size {
			for x := range size {
				i := (x/4*3 + y/4*7 + phase) % 51
				a := [4]int{3 + i, 24 + i, 124 - i, 247 - i}
				b := [4]int{239 - i, 200 - i, 162 + i, 5 + i}
				weight := [4]int{0, 21, 43, 64}[(x+3*y+phase)%4]
				var c [4]uint8
				for j := range 4 {
					c[j] = uint8((a[j]*(64-weight) + b[j]*weight + 32) / 64)
				}
				src.SetNRGBA(x, y, color.NRGBA{R: c[0], G: c[1], B: c[2], A: c[3]})
			}
		}
		blocks, err := textures.EncodeAtlasRegion(src, src.Rect, textures.AtlasASTC)
		if err != nil {
			panic(err)
		}
		emit(name+"_rgba", src.Pix)
		emit(name+"_astc", blocks)
	}
	fill("full", side, 0)
	fill("patch", vt.Stride, 17)
	if err := out.Flush(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}
