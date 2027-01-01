package rendering

import (
	"errors"
	"image"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

// WriteRegions copies dirty rectangles from a complete RGBA8 image. Rectangles
// are in the source image's coordinate system, including for a subimage. The
// caller can reuse the image after this returns. Pending uploads receive the
// same changes in place, so a page can arrive before its texture is resident.
func (t *Texture) WriteRegions(device *GPUDevice, src *image.NRGBA, dirty []image.Rectangle) error {
	if len(dirty) == 0 {
		return nil
	}
	if t == nil || src == nil {
		return errors.New("missing RGBA texture or source")
	}
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	width, height := t.Width, t.Height
	if width <= 0 || height <= 0 || src.Rect.Dx() != width || src.Rect.Dy() != height ||
		width > len(src.Pix)/4 || src.Stride < width*4 || height-1 > (len(src.Pix)-width*4)/src.Stride {
		return errors.New("invalid RGBA texture source")
	}
	for _, r := range dirty {
		if r.Empty() || !r.In(src.Rect) {
			return errors.New("invalid RGBA texture region")
		}
		if compressedAtlas(t.atlasFormat) && ((r.Min.X-src.Rect.Min.X)|(r.Min.Y-src.Rect.Min.Y)|r.Dx()|r.Dy())&3 != 0 {
			return errors.New("physical atlas updates must align to whole 4x4 blocks")
		}
	}
	if data := t.pendingData; data != nil {
		if data.HasBlocks() || data.Dimensions == textures.TextureDimensionsCube ||
			data.InternalFormat != textures.TextureInputTypeRgba8 || len(data.Mem)/4/width < height ||
			(data.Format != textures.TextureColorFormatRgbaUnorm && data.Format != textures.TextureColorFormatRgbaSrgb) {
			return errors.New("pending texture does not contain RGBA8 pixels")
		}
		for _, r := range dirty {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				offset := src.PixOffset(r.Min.X, y)
				dst := ((y-src.Rect.Min.Y)*width + r.Min.X - src.Rect.Min.X) * 4
				copy(data.Mem[dst:], src.Pix[offset:offset+4*r.Dx()])
			}
		}
		t.hasTransparency = transparencyReadStateNone
		return nil
	}
	if compressedAtlas(t.atlasFormat) {
		if device == nil || device.LogicalDevice.backend != nil || !t.TextureId.IsValid() || t.Format != atlasGPUFormat(t.atlasFormat) || t.MipLevels != 1 {
			return errors.New("writable compressed atlas unavailable")
		}
		requests := make([]GPUImageWriteRequest, len(dirty))
		for i, r := range dirty {
			pixels, err := textures.EncodeAtlasRegion(src, r, t.atlasFormat)
			if err != nil {
				return err
			}
			min := r.Min.Sub(src.Rect.Min)
			requests[i] = GPUImageWriteRequest{Region: matrix.Vec4i{int32(min.X), int32(min.Y), int32(r.Dx()), int32(r.Dy())}, Pixels: pixels}
		}
		return device.textureWritePixelsImpl(t, requests)
	}
	if device == nil || !t.TextureId.IsValid() || t.blockPixels != nil || t.grayView || t.LayerCount > 1 ||
		(t.Format != gpu_types.FormatR8g8b8a8Unorm && t.Format != gpu_types.FormatR8g8b8a8Srgb) {
		return errors.New("writable RGBA8 texture unavailable")
	}
	requests := make([]GPUImageWriteRequest, len(dirty))
	for i, r := range dirty {
		w, h := r.Dx(), r.Dy()
		off := src.PixOffset(r.Min.X, r.Min.Y)
		var pixels []byte
		if h == 1 || src.Stride == w*4 {
			pixels = src.Pix[off : off+w*h*4]
		} else {
			pixels = make([]byte, w*h*4)
			for y := range h {
				copy(pixels[y*w*4:], src.Pix[off:off+4*w])
				off += src.Stride
			}
		}
		min := r.Min.Sub(src.Rect.Min)
		requests[i] = GPUImageWriteRequest{Region: matrix.Vec4i{int32(min.X), int32(min.Y), int32(w), int32(h)}, Pixels: pixels}
	}
	t.hasTransparency = transparencyReadStateNone
	if backend := device.LogicalDevice.backend; backend != nil {
		return backend.writeTexture(t, requests)
	}
	return device.textureWritePixelsImpl(t, requests)
}
