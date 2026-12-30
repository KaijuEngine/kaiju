// Copyright (c) 2015-present Brent Farris. MIT License.
package textures

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBakeFormats(t *testing.T) {
	for _, name := range []string{"r8", "rg8", "rgba8", "r16f", "rg16f", "rgba16f", "rgba32f"} {
		t.Run(name, func(t *testing.T) {
			f := bakedLayout(name)
			for _, width := range []int{1, 2, 3, 4, 5, 17} {
				const height = 3
				in := make([]float32, width*height*4)
				for i := range width * height {
					in[i*4] = float32(i+1) / 64
					in[i*4+1] = .5
					in[i*4+2] = 1
					if f.size > 1 {
						in[i*4] *= 16
						in[i*4+1] = -1.5
					}
					if f.size == 4 {
						in[i*4+2] = 1.123456
					}
				}
				raw, err := EncodeBaked(name, width, height, in)
				if err != nil {
					t.Fatal(err)
				}
				key := EmbedBaked(raw)
				decoded, err := EmbeddedBaked(key)
				if !IsEmbeddedBaked(key) || err != nil || !bytes.Equal(decoded, raw) {
					t.Fatalf("invalid key %v", err)
				}
				if w, h, format, err := BakedInfo(raw); w != width || h != height || format != name || err != nil {
					t.Fatalf("metadata %d %d %s %v", w, h, format, err)
				}
				if f.name != "rgba8" {
					if !IsKTX(raw) || len(raw) != 68+((width*BakedPixelBytes(name)+3)&^3)*height {
						t.Fatal("bad KTX row alignment")
					}
					data, err := ReadImage(raw, InferFileFormat("asset", raw))
					if err != nil || len(data.Mem) != width*height*BakedPixelBytes(name) || data.InternalFormat != f.input {
						t.Fatalf("incorrect packed upload %v", err)
					}
				}
				out, w, h, err := DecodeBaked(raw)
				if w != width || h != height || err != nil {
					t.Fatal(w, h, err)
				}
				for i, x := range in {
					if i%4 >= f.channels {
						x = 0
						if i%4 == 3 {
							x = 1
						}
					} else if f.size == 1 {
						x = float32(byte(x*255+.5)) / 255
					}
					if out[i] != x {
						t.Fatalf("at %d got %g want %g", i, out[i], x)
					}
				}
				thumb, err := BakedThumbnail(raw)
				if err != nil || thumb.Bounds().Dx() != width || thumb.Bounds().Dy() != height || thumb.Pix[0] != byte(min(out[0], 1)*255+.5) {
					t.Fatal("thumbnail", err)
				}
				if f.channels == 1 && thumb.Pix[0] != thumb.Pix[1] {
					t.Fatal("expected grayscale thumbnail")
				}
			}
		})
	}
}

func TestBakedHalfRounding(t *testing.T) {
	for bits := range 65536 {
		if bits&0x7c00 == 0x7c00 {
			continue
		}
		v := matrix.UnpackHalf(uint16(bits))
		if int(matrix.PackHalf(v)) != bits {
			t.Fatalf("%04x decoded %g", bits, v)
		}
	}
	for _, p := range []struct {
		x    float32
		bits uint16
	}{
		{0x1p-25, 0}, {0x1.8p-25, 1}, {0x1p-24, 1}, {0x1p-14, 1024},
		{1 + 0x1p-11, 0x3c00}, {1 + 3*0x1p-11, 0x3c02}, {-65504, 0xfbff},
	} {
		if got := matrix.PackHalf(p.x); got != p.bits {
			t.Fatalf("%g got %04x want %04x", p.x, got, p.bits)
		}
	}
}

func TestGrayMaskKeepsSamplingChannels(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 3, 1))
	copy(im.Pix, []byte{0, 128, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	if _, _, format, err := BakedInfo(buf.Bytes()); err != nil || format != "r8" {
		t.Fatal("expected one channel", format, err)
	}
	gray, err := ReadBaked(buf.Bytes())
	if err != nil || gray.InternalFormat != TextureInputTypeR8 || gray.Format != TextureColorFormatLuminance || !bytes.Equal(gray.Mem, im.Pix) {
		t.Fatal(gray, err)
	}
	standard, err := ReadDataPNG(buf.Bytes())
	if err != nil || !bytes.Equal(standard.Mem, []byte{0, 0, 0, 255, 128, 128, 128, 255, 255, 255, 255, 255}) {
		t.Fatal(standard, err)
	}
	thumb, err := BakedThumbnail(buf.Bytes())
	if err != nil || !bytes.Equal(standard.Mem, thumb.Pix) {
		t.Fatal(thumb, err)
	}
	pixels, _, _, err := DecodeBaked(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range standard.Mem {
		if pixels[i] != float32(b)/255 {
			t.Fatalf("channel %d got %g expected %d/255", i, pixels[i], b)
		}
	}
}

func TestInvalidBake(t *testing.T) {
	for _, p := range []struct {
		format string
		x      float32
	}{
		{"r8", -1}, {"rg8", 1.00001}, {"rgba8", float32(math.NaN())}, {"rgba16f", 65505}, {"r16f", float32(math.Inf(-1))}, {"rgba32f", float32(math.NaN())}, {"etc", 0},
	} {
		if _, err := EncodeBaked(p.format, 1, 1, []float32{p.x, 0, 0, 0}); err == nil {
			t.Errorf("accepted %g in %s", p.x, p.format)
		}
	}
	for _, dims := range [][2]int{{0, 0}, {-1, 2}, {2, 1}, {1, 8193}, {math.MaxInt, 1}, {8192, 8192}} {
		if _, err := EncodeBaked("r16f", dims[0], dims[1], make([]float32, 4)); err == nil {
			t.Errorf("accepted dimensions %v", dims)
		}
	}
	raw, err := EncodeBaked("rgba16f", 1, 1, []float32{0, 1, -1, 2})
	if err != nil {
		t.Fatal(err)
	}
	for i := range len(raw) {
		if _, err := ReadBaked(raw[:i]); err == nil {
			t.Errorf("accepted truncation to %d bytes", i)
		}
	}
	for _, offset := range []int{0, 12, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68} {
		mut := bytes.Clone(raw)
		binary.LittleEndian.PutUint32(mut[offset:], 0xffffffff)
		if _, err := ReadBaked(mut); err == nil {
			t.Errorf("accepted corrupt field at %d", offset)
		}
	}
	if _, err := ReadBaked(append(raw, 0)); err == nil {
		t.Error("accepted trailing data")
	}
	if _, err := EmbeddedBaked(BakedKTX + "eHl6"); err == nil {
		t.Error("accepted invalid embedded texture")
	}
}
