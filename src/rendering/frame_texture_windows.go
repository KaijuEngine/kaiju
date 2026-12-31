//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/textures"
)

func (b *direct3D) uploadTexture(t *Texture, data *textures.TextureData) error {
	if t == nil || data == nil || data.Dimensions != textures.TextureDimensions2 {
		return errors.New("D3D12 requires a 2D texture")
	}
	w, h := data.Width, data.Height
	if w == 0 && h == 0 {
		w, h = t.Width, t.Height
	}
	if levels, gpu := t.blockUpload(data, true, false); levels != nil {
		tex, err := b.NewBC7(levels, w, h, gpu == gpu_types.FormatBc7SrgbBlock, t.Filter != textures.TextureFilterNearest)
		if err == nil {
			t.TextureId = TextureId{native: tex, Width: w, Height: h, Format: gpu, LayerCount: 1, MipLevels: uint32(len(levels)), Samples: gpu_types.SampleCount1Bit}
			return nil
		}
		t.blockPixels = nil
	}
	pixels := data.Mem
	var format gpu_types.Format
	var native uint32
	switch data.InternalFormat {
	case textures.TextureInputTypeR8, textures.TextureInputTypeLuminance:
		format, native = gpu_types.FormatR8Unorm, d3d12.R8UNorm
	case textures.TextureInputTypeRg8:
		format, native = gpu_types.FormatR8g8Unorm, d3d12.RG8UNorm
	case textures.TextureInputTypeRgb8:
		// DXGI has no RGB8 format. Readbacks and subsequent writes use RGBA8.
		if w <= 0 || h <= 0 || w > 16384 || h > 16384 || len(pixels) != w*h*3 {
			return errors.New("invalid D3D12 RGB8 data")
		}
		pixels = make([]byte, w*h*4)
		for i := range w * h {
			copy(pixels[4*i:], data.Mem[3*i:3*i+3])
			pixels[4*i+3] = 255
		}
		fallthrough
	case textures.TextureInputTypeRgba8:
		format, native = gpu_types.FormatR8g8b8a8Unorm, d3d12.RGBA8UNorm
		if data.Format == textures.TextureColorFormatRgbaSrgb || data.Format == textures.TextureColorFormatRgbSrgb {
			format, native = gpu_types.FormatR8g8b8a8Srgb, d3d12.RGBA8SRGB
		}
	case textures.TextureInputTypeR16F:
		format, native = gpu_types.FormatR16Sfloat, d3d12.R16Float
	case textures.TextureInputTypeRg16F:
		format, native = gpu_types.FormatR16g16Sfloat, d3d12.RG16Float
	case textures.TextureInputTypeRgba16F:
		format, native = gpu_types.FormatR16g16b16a16Sfloat, d3d12.RGBA16Float
	case textures.TextureInputTypeRgba32F:
		format, native = gpu_types.FormatR32g32b32a32Sfloat, d3d12.RGBA32Float
	default:
		return fmt.Errorf("unsupported D3D12 texture input format %v", data.InternalFormat)
	}
	gray := data.Format == textures.TextureColorFormatLuminance || data.InternalFormat == textures.TextureInputTypeLuminance
	levels := t.MipLevels
	if levels == 0 {
		levels = uint32(bits.Len(uint(max(w, h))))
	}
	tex, err := b.NewTextureLevels(pixels, w, h, native, t.Filter != textures.TextureFilterNearest, gray, levels)
	if err != nil {
		return err
	}
	t.grayView = gray
	t.TextureId = TextureId{native: tex, Width: w, Height: h, Format: format, LayerCount: 1, MipLevels: levels, Samples: gpu_types.SampleCount1Bit}
	return nil
}

func (b *direct3D) regenerateMips(id *TextureId) error {
	if id == nil {
		return errors.New("nil D3D12 texture")
	}
	t, _ := id.native.(*d3d12.Texture)
	return b.GenerateMips(t)
}

func directTextureResource(t *Texture) *d3d12.Texture {
	if t != nil {
		switch v := t.native.(type) {
		case *d3d12.Texture:
			return v
		case *d3d12.Target:
			return v.Sample()
		}
	}
	return nil
}

func (b *direct3D) readTexture(t *Texture, rect matrix.Vec4i) ([]byte, error) {
	if err := b.flushWrites(); err != nil {
		return nil, err
	}
	tex := directTextureResource(t)
	if tex == nil {
		return nil, errors.New("D3D12 texture unavailable for readback")
	}
	r, err := clampTextureReadRegion(&t.TextureId, rect)
	if err != nil {
		return nil, err
	}
	return b.ReadTexture(tex, int(r.X()), int(r.Y()), int(r.Width()), int(r.Height()))
}

// The update thread may paint a graph while the render thread is recording
// its preceding frame. Own a copy of the patch until the next command list.
// Never write into an image that has since been replaced or retired.
type directTextureWrite struct {
	texture *Texture
	image   *d3d12.Texture
	patches []d3d12.Update
}

type directTextureWrites struct {
	sync.Mutex
	queued, batch []directTextureWrite
}

func (b *direct3D) Begin(width, height int, clear [4]float32, timer *gpuTimer) error {
	between := timer.checkpoint()
	b.Device.MeasureWaits(timer != nil && timer.requested())
	if err := b.flushWrites(); err != nil {
		return err
	}
	if err := b.Device.Begin(width, height, clear); err != nil {
		return err
	}
	b.beginTiming(timer, between)
	return nil
}

func (b *direct3D) flushWrites() error {
	w := &b.writes
	w.Lock()
	w.batch, w.queued = w.queued, w.batch[:0]
	w.Unlock()
	var first error
	for _, op := range w.batch {
		if directTextureResource(op.texture) != op.image {
			continue
		}
		if err := b.WriteTexture(op.image, op.patches); err != nil {
			if first == nil {
				first = err
			}
		} else {
			op.texture.contentRevision++
		}
	}
	clear(w.batch)
	w.batch = w.batch[:0]
	return first
}

func (b *direct3D) writeTexture(t *Texture, requests []GPUImageWriteRequest) error {
	if len(requests) == 0 {
		return nil
	}
	image := directTextureResource(t)
	if image == nil {
		return errors.New("D3D12 texture unavailable for update")
	}
	updates := make([]d3d12.Update, len(requests))
	for i, req := range requests {
		r := req.Region
		updates[i] = d3d12.Update{X: int(r.X()), Y: int(r.Y()), Width: int(r.Width()), Height: int(r.Height()), Pixels: slices.Clone(req.Pixels)}
	}
	w := &b.writes
	w.Lock()
	// Publish the same immutable snapshots as Vulkan before scene capture.
	// WriteTexture rejects the entire batch if any rectangle is invalid.
	if t.rayMask != nil || t.rayImage != nil {
		if err := updateDirectRayTexture(t, requests); err != nil {
			w.Unlock()
			return err
		}
	}
	w.queued = append(w.queued, directTextureWrite{t, image, updates})
	w.Unlock()
	return nil
}

func updateDirectRayTexture(t *Texture, requests []GPUImageWriteRequest) error {
	patches := make([]stagedImageWrite, len(requests))
	for i, req := range requests {
		r := req.Region
		x, y, w, h := int(r.X()), int(r.Y()), int(r.Width()), int(r.Height())
		if w <= 0 || h <= 0 || x < 0 || y < 0 || x > t.Width-w || y > t.Height-h || len(req.Pixels) < w*h*4 {
			return errors.New("invalid D3D12 texture update")
		}
		patches[i].GPUImageWriteRequest = req
	}
	if t.rayMask != nil {
		t.rayMask = t.rayMask.updated(patches)
	}
	if t.rayImage != nil {
		t.rayImage = t.rayImage.updated(patches)
	}
	return nil
}
