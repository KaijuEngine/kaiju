/******************************************************************************/
/* image_reader.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package textures

import (
	"errors"
	"image"
	"image/draw"
	"strings"

	"kaijuengine.com/platform/profiler/tracing"
)

var imageReaders = []ImageReader{
	ImageAstc{},
	ImagePng{},
	ImageJpeg{},
	ImageRaw{}, // Purposely at the end of the list
}

type ImageReader interface {
	CanRead(path string) bool
	Read(mem []byte) TextureData
	FileFormat() string
	IsMyType(pathOrKey string, mem []byte) bool
}

// BaseRaster marks a cooked PNG, WebP or JPEG with mip generation disabled.
const BaseRaster = "KJRM\x01"

type TextureData struct {
	basis          []byte // Original KTX2 for native block transcoding at device selection.
	BaseOnly       bool
	Blocks         *BlockChain
	Mem            []byte
	InternalFormat InputType
	Format         ColorFormat
	Type           MemType
	Width          int
	Height         int
	InputType      TextureFileFormat
	Dimensions     Dimensions
}

func (t *TextureData) IsValid() bool { return len(t.Mem) == 0 }

// PremultipliedRGBA converts decoded RGBA8 to a private raw upload so linear
// filtering and mip generation weight colors by coverage. Raw pixels are
// already caller-prepared. Other formats retain their original encoding.
func (d TextureData) PremultipliedRGBA() TextureData {
	// Cooked block chains are RGB-only. Preserve their compressed mip levels.
	if d.InputType == FileFormatRaw || d.Blocks != nil || d.InternalFormat != TextureInputTypeRgba8 ||
		d.Width <= 0 || d.Height <= 0 || len(d.Mem)/4/d.Width < d.Height {
		return d
	}
	rect := image.Rect(0, 0, d.Width, d.Height)
	src := &image.NRGBA{Pix: d.Mem, Stride: d.Width * 4, Rect: rect}
	dst := image.NewRGBA(rect)
	draw.Draw(dst, rect, src, rect.Min, draw.Src)
	d.Mem, d.InputType, d.basis = dst.Pix, FileFormatRaw, nil
	return d
}

func ReadImage(mem []byte, pathOrFileFormat string) (TextureData, error) {
	if len(mem) > len(BaseRaster) && string(mem[:len(BaseRaster)]) == BaseRaster {
		raw := mem[len(BaseRaster):]
		if !(isWebP(raw) || len(raw) >= 8 && string(raw[:8]) == "\x89PNG\r\n\x1a\n" || len(raw) > 3 && raw[0] == 255 && raw[1] == 216 && raw[2] == 255) {
			return TextureData{}, errors.New("invalid base texture")
		}
		d, err := ReadImage(raw, InferFileFormat("", raw))
		if d.Width <= 0 || d.Height <= 0 {
			return TextureData{}, errors.New("invalid base texture dimensions")
		}
		d.BaseOnly = true
		return d, err
	}
	if len(mem) >= len(BlockMagic) && string(mem[:len(BlockMagic)]) == BlockMagic {
		return readBlocks(mem)
	}
	if IsKTX2(mem) || strings.HasSuffix(strings.ToLower(pathOrFileFormat), FileFormatKTX2) {
		return readKTX2(mem)
	}
	if strings.HasSuffix(strings.ToLower(pathOrFileFormat), FileFormatSVG) ||
		(pathOrFileFormat != FileFormatRaw && IsSVG(mem)) {
		return ReadSVG(mem, 0, 0)
	}
	if pathOrFileFormat == FileFormatKTX || IsKTX(mem) {
		return readKTX(mem)
	}
	// Project content IDs are opaque and can name converted textures.
	if isWebP(mem) || len(mem) >= 8 && string(mem[:8]) == "\x89PNG\r\n\x1a\n" {
		pathOrFileFormat = ".png"
	}
	defer tracing.NewRegion("textures.ReadImage").End()
	var res TextureData
	for i := range imageReaders {
		if !imageReaders[i].CanRead(pathOrFileFormat) {
			continue
		}
		res = imageReaders[i].Read(mem)
		res.InputType = imageReaders[i].FileFormat()
		break
	}
	return res, nil
}

func InferFileFormat(nameOrKey string, imgBuff []byte) string {
	if IsKTX2(imgBuff) || strings.HasSuffix(strings.ToLower(nameOrKey), FileFormatKTX2) {
		return FileFormatKTX2
	}
	if strings.HasSuffix(strings.ToLower(nameOrKey), FileFormatSVG) || IsSVG(imgBuff) {
		return FileFormatSVG
	}
	if IsKTX(imgBuff) || strings.HasSuffix(strings.ToLower(nameOrKey), FileFormatKTX) {
		return FileFormatKTX
	}
	for i := range imageReaders {
		if imageReaders[i].IsMyType(nameOrKey, imgBuff) {
			return imageReaders[i].FileFormat()
		}
	}
	return FileFormatRaw
}
