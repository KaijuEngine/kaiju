/******************************************************************************/
/* gpu_device_texture.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

type TextureUploadBatch struct {
	device  *GPUDevice
	cmd     *CommandRecorder
	cleanup []func()
}

func (g *GPUDevice) BeginTextureUploadBatch() *TextureUploadBatch {
	defer tracing.NewRegion("GPUDevice.BeginTextureUploadBatch").End()
	if g == nil || g.LogicalDevice.backend != nil {
		return nil
	}
	return &TextureUploadBatch{
		device: g,
		cmd:    g.beginSingleTimeCommands(),
	}
}

func (b *TextureUploadBatch) DeferCleanup(call func()) {
	if b == nil || call == nil {
		return
	}
	b.cleanup = append(b.cleanup, call)
}

func (b *TextureUploadBatch) End() {
	defer tracing.NewRegion("TextureUploadBatch.End").End()
	if b == nil || b.device == nil || b.cmd == nil {
		return
	}
	b.device.endSingleTimeCommands(b.cmd)
	for i := range b.cleanup {
		b.cleanup[i]()
	}
	b.cleanup = nil
	b.cmd = nil
}

func (g *GPUDevice) SetupTexture(texture *Texture, data *textures.TextureData) error {
	if data != nil && texture != nil && data.BaseOnly {
		texture.MipLevels = 1
	}
	if b := g.LogicalDevice.backend; b != nil {
		if err := b.uploadTexture(texture, data); err != nil {
			return err
		}
		g.captureRayTexture(texture, data, texture.Width, texture.Height)
		return nil
	}
	defer tracing.NewRegion("GPUDevice.SetupTexture").End()
	return g.setupTextureImpl(texture, data, nil)
}

func (g *GPUDevice) captureRayTexture(texture *Texture, data *textures.TextureData, width, height int) {
	if g.rays == nil {
		return
	}
	texture.rayImage, texture.rayMask = nil, nil
	if data.InternalFormat != textures.TextureInputTypeRgba8 {
		return
	}
	if g.rays.advanced {
		texture.rayImage = newRayImage(width, height, data.Mem)
	}
	if g.rays.foliage {
		texture.rayMask = rayAlphaMask(width, height, data.Mem)
	}
}

func (g *GPUDevice) SetupTextureInBatch(texture *Texture, data *textures.TextureData, batch *TextureUploadBatch) error {
	if data != nil && texture != nil && data.BaseOnly {
		texture.MipLevels = 1
	}
	if g.LogicalDevice.backend != nil {
		return g.SetupTexture(texture, data)
	}
	defer tracing.NewRegion("GPUDevice.SetupTextureInBatch").End()
	return g.setupTextureImpl(texture, data, batch)
}

func (g *GPUDevice) GenerateMipMaps(texId *TextureId, imageFormat gpu_types.Format, texWidth, texHeight, mipLevels uint32, filter gpu_types.Filter) error {
	if g.LogicalDevice.backend != nil {
		return g.LogicalDevice.backend.regenerateMips(texId)
	}
	defer tracing.NewRegion("GPUDevice.GenerateMipMaps").End()
	return g.generateMipMapsImpl(texId, imageFormat, texWidth, texHeight, mipLevels, filter)
}

// Select the already validated mip chain without changing data.Mem, which
// ray queries, transparency checks and CPU pixel APIs still use as RGBA.
func (texture *Texture) blockUpload(d *textures.TextureData, bc, astc bool) ([][]byte, gpu_types.Format) {
	texture.blockPixels = nil
	c := d.Blocks
	if !d.HasBlocks() || d.Dimensions != textures.TextureDimensions2 {
		return nil, 0
	}
	srgb := d.Format == textures.TextureColorFormatRgbaSrgb || d.Format == textures.TextureColorFormatRgbSrgb
	var kind byte
	var format gpu_types.Format
	if bc && (c == nil || c.Encoding != textures.ASTC) {
		kind, format = textures.BC7, gpu_types.FormatBc7UnormBlock
		if srgb {
			format = gpu_types.FormatBc7SrgbBlock
		}
	} else if astc && (c == nil || c.Encoding != textures.BC7) {
		kind, format = textures.ASTC, gpu_types.FormatAstc4x4UnormBlock
		if srgb {
			format = gpu_types.FormatAstc4x4SrgbBlock
		}
	} else {
		return nil, 0
	}
	levels, read := d.GPUBlocks(kind)
	if len(levels) == 0 {
		return nil, 0
	}
	if texture.MipLevels > 0 {
		levels = levels[:min(len(levels), int(texture.MipLevels))]
	}
	texture.blockPixels = read
	return levels, format
}

func (g *GPUDevice) TextureRead(texture *Texture) ([]byte, error) {
	if texture != nil && compressedAtlas(texture.atlasFormat) {
		return nil, errors.New("read the virtual texture source or resident page cache instead of its compressed GPU atlas")
	}
	if texture != nil && texture.blockPixels != nil {
		return texture.blockPixels()
	}
	if texture == nil {
		return nil, errors.New("texture is nil")
	}
	if b := g.LogicalDevice.backend; b != nil {
		return b.readTexture(texture, matrix.Vec4i{0, 0, int32(texture.Width), int32(texture.Height)})
	}
	defer tracing.NewRegion("GPUDevice.TextureRead").End()
	if !g.FlushForReadback() {
		return []byte{}, errors.New("failed to flush pending GPU commands before texture readback")
	}
	return g.textureReadImpl(&texture.TextureId)
}

func (g *GPUDevice) TextureReadRegion(texture *Texture, rect matrix.Vec4i) ([]byte, error) {
	if texture != nil && compressedAtlas(texture.atlasFormat) {
		return nil, errors.New("compressed virtual atlas readback requires the resident page cache")
	}
	if texture != nil && texture.blockPixels != nil {
		r, err := clampTextureReadRegion(&texture.TextureId, rect)
		if err != nil {
			return nil, err
		}
		pixels, err := texture.blockPixels()
		if err != nil {
			return nil, err
		}
		stride := int(r.Width()) * 4
		out := make([]byte, stride*int(r.Height()))
		for i := range int(r.Height()) {
			start := ((int(r.Y())+i)*texture.Width + int(r.X())) * 4
			copy(out[i*stride:], pixels[start:start+stride])
		}
		return out, nil
	}
	defer tracing.NewRegion("GPUDevice.TextureReadRegion").End()
	if texture == nil {
		return []byte{}, errors.New("texture is nil")
	}
	if b := g.LogicalDevice.backend; b != nil {
		return b.readTexture(texture, rect)
	}
	if !g.FlushForReadback() {
		return []byte{}, errors.New("failed to flush pending GPU commands before texture region readback")
	}
	return g.textureReadRegionImpl(&texture.TextureId, rect)
}

func (g *GPUDevice) TextureReadPixel(texture *Texture, x, y int) matrix.Color {
	if texture == nil || x < 0 || y < 0 || x >= texture.Width || y >= texture.Height {
		return matrix.Color{}
	}
	defer tracing.NewRegion("GPUDevice.TextureReadPixel").End()
	raw, err := g.TextureReadRegion(texture, matrix.Vec4i{int32(x), int32(y), 1, 1})
	if err != nil {
		return matrix.Color{}
	}
	if texture.Format == gpu_types.FormatD32Sfloat && len(raw) == 4 {
		depth := math.Float32frombits(binary.LittleEndian.Uint32(raw))
		return matrix.Color{depth, depth, depth, 1}
	}
	return texturePixelColor(texture, raw)
}

func (g *GPUDevice) TextureWritePixels(texture *Texture, requests []GPUImageWriteRequest) {
	if texture != nil && compressedAtlas(texture.atlasFormat) {
		slog.Error("Use WriteRegions to update compressed physical pages", "key", texture.Key)
		return
	}
	if texture != nil && texture.blockPixels != nil {
		slog.Error("Cannot update an immutable GPU block texture. Set its compression to lossless for pixel writes", "key", texture.Key)
		return
	}
	if b := g.LogicalDevice.backend; b != nil {
		if err := b.writeTexture(texture, requests); err != nil {
			slog.Error("D3D12 partial texture update failed", "error", err)
		}
		return
	}
	defer tracing.NewRegion("GPUDevice.TextureWritePixels").End()
	g.textureWritePixelsImpl(texture, requests)
}
