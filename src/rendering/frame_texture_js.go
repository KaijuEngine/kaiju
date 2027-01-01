// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"math/bits"
	"syscall/js"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

type webTexture struct {
	revision, rendered         uint64
	handle, view               js.Value
	width, height, levels, bpp int
	format                     string
}

func (t *webTexture) Close() {
	if t != nil && t.handle.Truthy() {
		t.handle.Call("destroy")
		t.handle = js.Undefined()
	}
}

func (b *webGPU) texture(w, h, levels int, format string, bpp int) *webTexture {
	t := &webTexture{width: w, height: h, levels: levels, format: format, bpp: bpp}
	// Copy source, copy destination, sampled texture and render attachment.
	t.handle = b.device.Call("createTexture", webDict{"size": []any{w, h, 1}, "format": format, "mipLevelCount": levels, "usage": 1 | 2 | 4 | 16})
	t.view = t.handle.Call("createView")
	return t
}

func (b *webGPU) newTarget(w, h int, depth bool) (backendResource, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("WebGPU: invalid target extent")
	}
	if depth {
		return b.texture(w, h, 1, "depth32float", 4), nil
	}
	return b.texture(w, h, 1, "rgba8unorm", 4), nil
}

func (t *webTexture) renderTarget(frame uint64) {
	t.revision++
	t.rendered = frame
}

func (b *webGPU) uploadTexture(t *Texture, d *textures.TextureData) error {
	if t == nil || d == nil || d.Dimensions != textures.TextureDimensions2 {
		return errors.New("WebGPU requires a 2D texture")
	}
	w, h := d.Width, d.Height
	if w == 0 && h == 0 {
		w, h = t.Width, t.Height
	}
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return fmt.Errorf("invalid texture dimensions %dx%d", w, h)
	}
	if d.HasBlocks() {
		f := b.device.Get("features")
		if levels, gpu := t.blockUpload(d, f.Call("has", "texture-compression-bc").Bool(), f.Call("has", "texture-compression-astc").Bool()); levels != nil {
			name := "bc7-rgba-unorm"
			if gpu == gpu_types.FormatAstc4x4UnormBlock || gpu == gpu_types.FormatAstc4x4SrgbBlock {
				name = "astc-4x4-unorm"
			}
			if gpu == gpu_types.FormatBc7SrgbBlock || gpu == gpu_types.FormatAstc4x4SrgbBlock {
				name += "-srgb"
			}
			image := &webTexture{width: w, height: h, levels: len(levels), format: name}
			image.handle = b.device.Call("createTexture", webDict{"size": []any{w, h, 1}, "format": name, "mipLevelCount": len(levels), "usage": 1 | 2 | 4})
			for i, level := range levels {
				pw, ph := (max(1, w>>i)+3)&^3, (max(1, h>>i)+3)&^3
				b.queue.Call("writeTexture", webDict{"texture": image.handle, "mipLevel": i}, webArray(level), webDict{"bytesPerRow": pw * 4}, []any{pw, ph, 1})
			}
			image.view = image.handle.Call("createView")
			t.TextureId = TextureId{native: image, Width: w, Height: h, Format: gpu, LayerCount: 1, MipLevels: uint32(len(levels)), Samples: gpu_types.SampleCount1Bit}
			return nil
		}
	}
	pixels := d.Mem
	format, name, bpp := gpu_types.FormatR8g8b8a8Unorm, "rgba8unorm", 4
	switch d.InternalFormat {
	case textures.TextureInputTypeLuminance, textures.TextureInputTypeR8:
		format, name, bpp = gpu_types.FormatR8Unorm, "r8unorm", 1
	case textures.TextureInputTypeRg8:
		format, name, bpp = gpu_types.FormatR8g8Unorm, "rg8unorm", 2
	case textures.TextureInputTypeRgb8:
		if len(pixels) != w*h*3 {
			return errors.New("invalid RGB8 texture length")
		}
		pixels = make([]byte, w*h*4)
		for i := range w * h {
			copy(pixels[4*i:], d.Mem[3*i:3*i+3])
			pixels[4*i+3] = 255
		}
		fallthrough
	case textures.TextureInputTypeRgba8:
		if d.Format == textures.TextureColorFormatRgbaSrgb || d.Format == textures.TextureColorFormatRgbSrgb {
			format, name = gpu_types.FormatR8g8b8a8Srgb, "rgba8unorm-srgb"
		}
	case textures.TextureInputTypeR16F:
		format, name, bpp = gpu_types.FormatR16Sfloat, "r16float", 2
	case textures.TextureInputTypeRg16F:
		format, name, bpp = gpu_types.FormatR16g16Sfloat, "rg16float", 4
	case textures.TextureInputTypeRgba16F:
		format, name, bpp = gpu_types.FormatR16g16b16a16Sfloat, "rgba16float", 8
	case textures.TextureInputTypeRgba32F:
		if !b.device.Get("features").Call("has", "float32-filterable").Bool() {
			return errors.New("WebGPU adapter requires float32-filterable to sample RGBA32F")
		}
		format, name, bpp = gpu_types.FormatR32g32b32a32Sfloat, "rgba32float", 16
	default:
		return fmt.Errorf("unsupported WebGPU texture format %v", d.InternalFormat)
	}
	if len(pixels) != 0 && len(pixels) < w*h*bpp {
		return fmt.Errorf("incomplete texture data for %s", t.Key)
	}
	levels := bits.Len(uint(max(w, h)))
	if t.MipLevels > 0 {
		levels = min(levels, int(t.MipLevels))
	}
	image := b.texture(w, h, levels, name, bpp)
	if len(pixels) > 0 {
		b.writePixels(image, 0, 0, w, h, pixels[:w*h*bpp])
		b.mips(image)
	}
	t.grayView = d.Format == textures.TextureColorFormatLuminance || d.InternalFormat == textures.TextureInputTypeLuminance
	t.TextureId = TextureId{native: image, Width: w, Height: h, Format: format, LayerCount: 1, MipLevels: uint32(levels), Samples: gpu_types.SampleCount1Bit}
	return nil
}

func (b *webGPU) writePixels(image *webTexture, x, y, w, h int, data []byte) {
	image.revision++
	b.queue.Call("writeTexture", webDict{"texture": image.handle, "origin": []any{x, y, 0}}, webArray(data), webDict{"bytesPerRow": w * image.bpp}, []any{w, h, 1})
}
func (b *webGPU) writeTexture(t *Texture, requests []GPUImageWriteRequest) error {
	image, _ := t.native.(*webTexture)
	if image == nil {
		return errors.New("WebGPU: missing texture for update")
	}
	for _, req := range requests {
		r := req.Region
		x, y, w, h := int(r.X()), int(r.Y()), int(r.Width()), int(r.Height())
		if x < 0 || y < 0 || w <= 0 || h <= 0 || x > image.width-w || y > image.height-h || len(req.Pixels) < w*h*image.bpp {
			return errors.New("WebGPU: invalid texture write rectangle")
		}
	}
	for _, req := range requests {
		r := req.Region
		b.writePixels(image, int(r.X()), int(r.Y()), int(r.Width()), int(r.Height()), req.Pixels)
	}
	t.contentRevision++
	return nil
}

func (b *webGPU) regenerateMips(id *TextureId) error {
	image, _ := id.native.(*webTexture)
	if image == nil {
		return errors.New("WebGPU: missing texture for mipmaps")
	}
	b.mips(image)
	return nil
}
func (b *webGPU) mips(t *webTexture) {
	if t.levels <= 1 {
		return
	}
	t.revision++
	enc := b.device.Call("createCommandEncoder")
	prev := t.handle.Call("createView", webDict{"baseMipLevel": 0, "mipLevelCount": 1})
	for i := 1; i < t.levels; i++ {
		next := t.handle.Call("createView", webDict{"baseMipLevel": i, "mipLevelCount": 1})
		b.blit(enc, prev, next, t.format, nil)
		prev = next
	}
	b.queue.Call("submit", []any{enc.Call("finish")})
}

func (b *webGPU) readTexture(t *Texture, rect matrix.Vec4i) ([]byte, error) {
	image, _ := t.native.(*webTexture)
	if image == nil {
		return nil, errors.New("WebGPU: missing texture for readback")
	}
	r, err := clampTextureReadRegion(&t.TextureId, rect)
	if err != nil {
		return nil, err
	}
	return b.readPixels(image, int(r.X()), int(r.Y()), int(r.Width()), int(r.Height()))
}
func (b *webGPU) ScreenshotRGBA() ([]byte, int, int, error) {
	if b.screen == nil {
		return nil, 0, 0, errors.New("WebGPU: no rendered frame")
	}
	data, err := b.readPixels(b.screen, 0, 0, b.width, b.height)
	if b.format == "bgra8unorm" {
		for i := 0; i < len(data); i += 4 {
			data[i], data[i+2] = data[i+2], data[i]
		}
	}
	return data, b.width, b.height, err
}
func (b *webGPU) readPixels(t *webTexture, x, y, w, h int) ([]byte, error) {
	// Depth copies must cover a complete subresource.
	cx, cy, cw, ch := x, y, w, h
	if t.format == "depth32float" {
		cx, cy, cw, ch = 0, 0, t.width, t.height
	}
	stride := (cw*t.bpp + 255) &^ 255
	buf := b.device.Call("createBuffer", webDict{"usage": 1 | 8, "size": ch * stride})
	defer buf.Call("destroy")
	enc := b.device.Call("createCommandEncoder")
	enc.Call("copyTextureToBuffer", webDict{"texture": t.handle, "origin": []any{cx, cy, 0}}, webDict{"buffer": buf, "bytesPerRow": stride}, []any{cw, ch, 1})
	b.queue.Call("submit", []any{enc.Call("finish")})
	if _, err := webAwait(buf.Call("mapAsync", 1)); err != nil {
		return nil, err
	}
	raw := js.Global().Get("Uint8Array").New(buf.Call("getMappedRange"))
	data := make([]byte, w*h*t.bpp)
	for i := range h {
		off := (i+y-cy)*stride + (x-cx)*t.bpp
		js.CopyBytesToGo(data[i*w*t.bpp:], raw.Call("subarray", off, off+w*t.bpp))
	}
	buf.Call("unmap")
	return data, nil
}
