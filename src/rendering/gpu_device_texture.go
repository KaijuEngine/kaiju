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
	uploads []textureUpload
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
	err := b.device.endSingleTimeCommands(b.cmd)
	b.finish(err)
}

func (b *TextureUploadBatch) finish(err error) {
	for i := range b.cleanup {
		b.cleanup[i]()
	}
	for i := range b.uploads {
		u := &b.uploads[i]
		if err == nil && u.publish(b.device) {
			continue
		}
		// No draw saw a failed upload or a superseded generation.
		b.device.LogicalDevice.FreeTexture(&u.id)
	}
	b.uploads = nil
	b.cleanup = nil
	b.cmd = nil
}

func (g *GPUDevice) SetupTexture(texture *Texture, data *textures.TextureData) error {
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
	texture.rayImage, texture.rayMask = g.rayTextureInputs(data, width, height)
}

func (g *GPUDevice) rayTextureInputs(data *textures.TextureData, width, height int) (*rayImage, *rayCoverage) {
	surface := g.surfaceInputs.Load()
	if g.rays == nil && !surface || data.InternalFormat != textures.TextureInputTypeRgba8 {
		return nil, nil
	}
	var img *rayImage
	var mask *rayCoverage
	if surface || g.rays.advanced {
		img = newRayImage(width, height, data.Mem)
	}
	if g.rays != nil && g.rays.foliage {
		mask = rayAlphaMask(width, height, data.Mem)
	}
	return img, mask
}

func (g *GPUDevice) SetupTextureInBatch(texture *Texture, data *textures.TextureData, batch *TextureUploadBatch) error {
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
	if g.stationary.enabled {
		g.stationary.writes.Add(1)
	}
	return g.generateMipMapsImpl(texId, imageFormat, texWidth, texHeight, mipLevels, filter)
}

func (g *GPUDevice) TextureRead(texture *Texture) ([]byte, error) {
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
	if b := g.LogicalDevice.backend; b != nil {
		if err := b.writeTexture(texture, requests); err != nil {
			slog.Error("D3D12 partial texture update failed", "error", err)
		}
		return
	}
	defer tracing.NewRegion("GPUDevice.TextureWritePixels").End()
	g.textureWritePixelsImpl(texture, requests)
}
