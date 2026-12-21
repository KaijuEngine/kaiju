/******************************************************************************/
/* gpu_device_texture.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"log/slog"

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
	if b := g.LogicalDevice.backend; b != nil {
		return b.uploadTexture(texture, data)
	}
	defer tracing.NewRegion("GPUDevice.SetupTexture").End()
	return g.setupTextureImpl(texture, data, nil)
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
		return errors.New("D3D12 mipmap generation is unavailable")
	}
	defer tracing.NewRegion("GPUDevice.GenerateMipMaps").End()
	return g.generateMipMapsImpl(texId, imageFormat, texWidth, texHeight, mipLevels, filter)
}

func (g *GPUDevice) TextureRead(texture *Texture) ([]byte, error) {
	if g.LogicalDevice.backend != nil {
		return nil, errors.New("D3D12 texture readback is unavailable")
	}
	defer tracing.NewRegion("GPUDevice.TextureRead").End()
	if !g.FlushForReadback() {
		return []byte{}, errors.New("failed to flush pending GPU commands before texture readback")
	}
	return g.textureReadImpl(&texture.TextureId)
}

func (g *GPUDevice) TextureReadRegion(texture *Texture, rect matrix.Vec4i) ([]byte, error) {
	if g.LogicalDevice.backend != nil {
		return nil, errors.New("D3D12 texture readback is unavailable")
	}
	defer tracing.NewRegion("GPUDevice.TextureReadRegion").End()
	if texture == nil {
		return []byte{}, errors.New("texture is nil")
	}
	if !g.FlushForReadback() {
		return []byte{}, errors.New("failed to flush pending GPU commands before texture region readback")
	}
	return g.textureReadRegionImpl(&texture.TextureId, rect)
}

func (g *GPUDevice) TextureReadPixel(texture *Texture, x, y int) matrix.Color {
	if g.LogicalDevice.backend != nil {
		return matrix.Color{}
	}
	defer tracing.NewRegion("GPUDevice.TextureReadPixel").End()
	if !g.FlushForReadback() {
		return matrix.Color{}
	}
	return g.textureReadPixelImpl(texture, x, y)
}

func (g *GPUDevice) TextureWritePixels(texture *Texture, requests []GPUImageWriteRequest) {
	if g.LogicalDevice.backend != nil {
		slog.Error("D3D12 partial texture updates are unavailable")
		return
	}
	defer tracing.NewRegion("GPUDevice.TextureWritePixels").End()
	g.textureWritePixelsImpl(texture, requests)
}
