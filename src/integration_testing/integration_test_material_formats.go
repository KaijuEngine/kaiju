// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["material-formats"] = checkBakedFormats }

// Odd widths force the narrow KTX formats to depad their rows. Read the
// complete GPU buffer and the final texel after mip generation. Any channel
// expansion, premultiplication or inadvertent gamma conversion fails here.
func checkBakedFormats(host *engine.Host) {
	type sample struct {
		format   string
		texture  *rendering.Texture
		data     []byte
		expected [4]float32
	}
	const width, height = 7, 3
	var samples []sample
	for _, format := range []string{"r8", "rg8", "rgba8", "r16f", "rg16f", "rgba16f", "rgba32f"} {
		rgba := make([]float32, width*height*4)
		for i := range width * height {
			r, g := float32(i)/32, float32(i)/64
			if format[len(format)-1] == 'f' {
				r *= 8
				g *= -2
			}
			copy(rgba[4*i:], []float32{r, g, .25, 0})
		}
		raw, err := textures.EncodeBaked(format, width, height, rgba)
		if err != nil {
			panic(err)
		}
		tex, err := host.TextureCache().Texture(textures.EmbedBaked(raw), textures.TextureFilterLinear)
		if err != nil {
			panic(err)
		}
		data, err := textures.ReadBaked(raw)
		if err != nil {
			panic(err)
		}
		expected := textures.BakedPixel(format, data.Mem[len(data.Mem)-textures.BakedPixelBytes(format):])
		samples = append(samples, sample{format, tex, data.Mem, expected})
	}
	mask := image.NewGray(image.Rect(0, 0, width, height))
	mask.Pix[len(mask.Pix)-1] = 128
	var buf bytes.Buffer
	if err := png.Encode(&buf, mask); err != nil {
		panic(err)
	}
	tex, err := host.TextureCache().Texture(textures.EmbedBaked(buf.Bytes()), textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	const v = 128.0 / 255
	samples = append(samples, sample{"mask", tex, mask.Pix, [4]float32{v, v, v, 1}})
	host.RunAfterFrames(6, func() {
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			for _, s := range samples {
				if !s.texture.IsValid() {
					panic("texture upload failed for " + s.format)
				}
				raw, err := g.TextureRead(s.texture)
				if err != nil {
					panic(err)
				}
				if !bytes.Equal(raw, s.data) {
					panic("GPU format mismatch for " + s.format)
				}
				got := g.TextureReadPixel(s.texture, width-1, height-1)
				for i, x := range s.expected {
					if got[i] != matrix.Float(x) {
						panic(fmt.Sprintf("%s got %v expected %v", s.format, got, s.expected))
					}
				}
				fmt.Printf("material-formats %s read %d bytes, last texel %v\n", s.format, len(raw), got)
			}
			// Queue all formats together before the first read flushes them.
			// The R8 writes would misalign subsequent HDR copies in an unpadded batch.
			for _, s := range samples {
				stride := len(s.data) / (width * height)
				last := s.data[len(s.data)-stride:]
				g.TextureWritePixels(s.texture, []rendering.GPUImageWriteRequest{
					{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: last},
					{Region: matrix.Vec4i{1, 1, 1, 1}, Pixels: last},
				})
				copy(s.data, last)
				copy(s.data[(width+1)*stride:], last)
			}
			for _, s := range samples {
				raw, err := g.TextureRead(s.texture)
				if err != nil || !bytes.Equal(raw, s.data) {
					panic(fmt.Sprintf("mixed-format write failed for %s: %v", s.format, err))
				}
			}
			fmt.Println("material-formats mixed texture writes passed")
		})
		os.Exit(0)
	})
}
