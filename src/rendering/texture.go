/******************************************************************************/
/* texture.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"uuid"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

type GPUImageWriteRequest struct {
	Region matrix.Vec4i
	Pixels []byte
}

type transparencyReadState int

const (
	transparencyReadStateNone transparencyReadState = iota
	transparencyReadStateRead
	transparencyReadStateFound
)

type Texture struct {
	atlasFormat string               // Mutable virtual atlas storage. Ordinary textures leave this empty.
	stream      *streamImages        // Immutable links on the resident proxy of a streaming material.
	blocks      *textures.BlockChain // immutable base level for CPU readback of cooked textures
	rayImage    *rayImage
	rayMask     *rayCoverage
	TextureId
	Key               string
	TexturePixelCache []byte
	Filter            int
	pendingDataMutex  sync.Mutex
	pendingData       *textures.TextureData
	encodedImage      []byte // Source for variants of memory-only images after upload.
	hasTransparency   transparencyReadState
	rawPixels         bool
	grayView          bool
	profileFilter     bool   // Vulkan upload supports linear filtering across mip levels.
	contentRevision   uint64 // advanced when pixel writes are recorded for GPU consumption
	cleanup           runtime.Cleanup
}

func TextureKeys(textures []*Texture) []string {
	defer tracing.NewRegion("rendering.TextureKeys").End()
	keys := make([]string, len(textures))
	for i, t := range textures {
		keys[i] = t.Key
	}
	return keys
}

func NewTexture(assetDb assets.Database, key string, filter textures.Filter) (*Texture, error) {
	defer tracing.NewRegion("rendering.NewTexture").End()
	key = selectKey(key)
	tex := &Texture{Key: key, Filter: filter}
	if err := tex.Reload(assetDb); err != nil {
		return nil, err
	}
	return tex, nil
}

func NewTextureFromImage(key string, data []byte, filter textures.Filter) (*Texture, error) {
	defer tracing.NewRegion("rendering.NewTextureFromImage").End()
	tex := &Texture{Key: key, Filter: filter}
	if err := tex.create(data, textures.InferFileFormat(key, data)); err != nil {
		return nil, err
	}
	return tex, nil
}

// NewTextureFromMemory treats data matching the supplied RGBA8 dimensions
// as pixels. Pass zero dimensions for an encoded image.
func NewTextureFromMemory(key string, data []byte, width, height int, filter textures.Filter) (*Texture, error) {
	defer tracing.NewRegion("rendering.NewTextureFromMemory").End()
	key = selectKey(key)
	tex := &Texture{Key: key, Filter: filter}
	// Match a complete RGBA8 buffer without multiplying untrusted dimensions.
	// Its first pixels can look like a file header, even to the raw reader.
	pixels := len(data) / 4
	if width > 0 && height > 0 && len(data)%4 == 0 && pixels/width == height && pixels%width == 0 {
		raw := textures.ImageRaw{}.Read(data)
		raw.Width, raw.Height, raw.InputType = width, height, textures.FileFormatRaw
		tex.replacePixels(raw)
		return tex, nil
	}
	format := textures.InferFileFormat(key, data)
	if width > 0 && height > 0 && format == textures.FileFormatSVG {
		format = textures.FileFormatRaw
	}
	if err := tex.create(data, format); err != nil {
		return nil, err
	}
	if tex.Width == 0 {
		tex.Width = width
	}
	if tex.Height == 0 {
		tex.Height = height
	}
	return tex, nil
}

func TexturePixelsFromAsset(assetDb assets.Database, key string) (textures.TextureData, error) {
	defer tracing.NewRegion("rendering.TexturePixelsFromAsset").End()
	key = selectKey(key)
	source, premultiply := strings.CutPrefix(key, premultipliedPrefix)
	data, err := texturePixelsFromSource(assetDb, source)
	if err == nil && premultiply {
		data = data.PremultipliedRGBA()
	}
	return data, err
}

func texturePixelsFromSource(assetDb assets.Database, key string) (textures.TextureData, error) {
	if source, w, h, ok := svgSizeKey(key); ok {
		raw, err := assetDb.Read(source)
		if err != nil {
			return textures.TextureData{}, err
		}
		return textures.ReadSVG(raw, w, h)
	}
	if textures.IsEmbeddedBaked(key) || strings.HasPrefix(key, textures.BakedData) {
		var raw []byte
		var err error
		if id, ok := strings.CutPrefix(key, textures.BakedData); ok {
			raw, err = assetDb.Read(id)
		} else {
			raw, err = textures.EmbeddedBaked(key)
		}
		if err != nil {
			return textures.TextureData{}, err
		}
		return textures.ReadBaked(raw)
	}
	if assetDb != nil && assetDb.Exists(key) {
		if imgBuff, err := assetDb.Read(key); err != nil {
			return textures.TextureData{}, err
		} else if len(imgBuff) == 0 {
			return textures.TextureData{}, errors.New("no data in texture")
		} else {
			return textures.ReadImage(imgBuff, textures.InferFileFormat(key, imgBuff))
		}
	} else {
		return textures.TextureData{}, errors.New("texture does not exist")
	}
}

func (t *Texture) Reload(assetDb assets.Database) error {
	defer tracing.NewRegion("Texture.Reload").End()
	d, err := TexturePixelsFromAsset(assetDb, t.Key)
	if err != nil {
		return err
	}
	t.replacePixels(d)
	return nil
}

func (t *Texture) replacePixels(d textures.TextureData) {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	t.TextureId = TextureId{Width: d.Width, Height: d.Height}
	t.atlasFormat = ""
	t.blocks = nil
	t.grayView = false
	t.profileFilter = false
	t.hasTransparency = transparencyReadStateNone
	t.encodedImage = nil
	t.rawPixels = d.InputType == textures.FileFormatRaw
	t.pendingData = &d
}

// UsesRawPixels reports whether the upload used raw pixels, including
// explicitly converted RGBA variants. It remains available after upload.
func (t *Texture) UsesRawPixels() bool {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	return t.rawPixels
}

func (t *Texture) ReadPendingDataForTransparency() bool {
	defer tracing.NewRegion("Texture.ReadPendingDataForTransparency").End()
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	if t.hasTransparency == transparencyReadStateFound {
		return true
	}
	if t.hasTransparency != transparencyReadStateNone || t.pendingData == nil {
		return false
	}
	t.hasTransparency = transparencyReadStateRead
	if t.pendingData.InputType == textures.FileFormatKTX || t.pendingData.Format == textures.TextureColorFormatLuminance {
		// Baked data and painted masks do not encode UI coverage.
		return false
	}
	for i := 3; i < len(t.pendingData.Mem); i += 4 {
		if t.pendingData.Mem[i] != 255 {
			t.hasTransparency = transparencyReadStateFound
			break
		}
	}
	return t.hasTransparency == transparencyReadStateFound
}

func (t *Texture) SetPendingColorFormat(format textures.ColorFormat) {
	t.pendingDataMutex.Lock()
	if t.pendingData != nil {
		t.pendingData.Format = format
	}
	t.pendingDataMutex.Unlock()
}

func (t *Texture) DelayedCreate(device *GPUDevice) {
	defer tracing.NewRegion("Texture.DelayedCreate").End()
	t.delayedCreate(device, nil)
}

func (t *Texture) DelayedCreateInBatch(device *GPUDevice, batch *TextureUploadBatch) {
	defer tracing.NewRegion("Texture.DelayedCreateInBatch").End()
	t.delayedCreate(device, batch)
}

func (t *Texture) ReadPixel(app *GPUApplication, x, y int) matrix.Color {
	defer tracing.NewRegion("Texture.ReadPixel").End()
	return app.FirstInstance().PrimaryDevice().TextureReadPixel(t, x, y)
}

// ReadAllPixels returns tightly packed texels in the device format, like ReadPixelRegion.
func (t *Texture) ReadAllPixels(app *GPUApplication) ([]byte, error) {
	defer tracing.NewRegion("Texture.ReadPixel").End()
	return app.FirstInstance().PrimaryDevice().TextureRead(t)
}

func (t *Texture) ReadPixelRegion(app *GPUApplication, rect matrix.Vec4i) ([]byte, error) {
	defer tracing.NewRegion("Texture.ReadPixelRegion").End()
	return app.FirstInstance().PrimaryDevice().TextureReadRegion(t, rect)
}

func (t *Texture) WritePixels(device *GPUDevice, requests []GPUImageWriteRequest) {
	defer tracing.NewRegion("Texture.WritePixels").End()
	device.TextureWritePixels(t, requests)
}

// WriteMask applies a tightly packed, one-byte-per-texel rectangle. The first
// upload may still be waiting for the frame's texture budget when another
// stroke arrives. In that case patch the pending pixels before submission.
func (t *Texture) WriteMask(device *GPUDevice, rect image.Rectangle, pixels []byte) error {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	if rect.Empty() || !rect.In(image.Rect(0, 0, t.Width, t.Height)) || len(pixels) != rect.Dx()*rect.Dy() {
		return errors.New("invalid mask update")
	}
	if d := t.pendingData; d != nil && d.Format == textures.TextureColorFormatLuminance {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			copy(d.Mem[y*t.Width+rect.Min.X:], pixels[:rect.Dx()])
			pixels = pixels[rect.Dx():]
		}
		return nil
	}
	if !t.grayView || !t.TextureId.IsValid() || device == nil {
		return errors.New("mask texture unavailable")
	}
	t.WritePixels(device, []GPUImageWriteRequest{{
		Region: matrix.Vec4i{int32(rect.Min.X), int32(rect.Min.Y), int32(rect.Dx()), int32(rect.Dy())},
		Pixels: pixels,
	}})
	return nil
}

// NewMaskTexture takes ownership of a complete grayscale upload. The cache
// key can stay constant as the mask changes independently of saved assets.
func NewMaskTexture(key string, width, height int, filter textures.Filter, pixels []byte) (*Texture, error) {
	if width <= 0 || height <= 0 || len(pixels)/width != height || len(pixels)%width != 0 {
		return nil, errors.New("invalid mask dimensions")
	}
	return &Texture{
		Key: key, Filter: filter, TextureId: TextureId{Width: width, Height: height},
		pendingData: &textures.TextureData{
			Width: width, Height: height, Mem: pixels, InputType: textures.FileFormatPng,
			Format: textures.TextureColorFormatLuminance, InternalFormat: textures.TextureInputTypeR8, Type: textures.TextureMemTypeUnsignedByte,
		},
	}, nil
}

func (t *Texture) Size() matrix.Vec2 {
	return matrix.NewVec2(t.Width, t.Height)
}

func (t *Texture) SetPendingDataDimensions(dim textures.Dimensions) {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	if t.pendingData != nil {
		t.pendingData.Dimensions = dim
	}
}

func readImageTextureData(mem []byte, inputType textures.TextureFileFormat, decode func(io.Reader) (image.Image, error)) textures.TextureData {
	res := textures.TextureData{InputType: inputType}
	img, err := decode(bytes.NewReader(mem))
	if err != nil {
		return res
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if rgba, ok := img.(*image.RGBA); ok {
		res.Mem = rgba.Pix
	} else {
		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(dst, dst.Bounds(), img, bounds.Min, draw.Src)
		res.Mem = dst.Pix
	}
	res.Width = width
	res.Height = height
	res.InternalFormat = textures.TextureInputTypeRgba8
	res.Format = textures.TextureColorFormatRgbaUnorm
	res.Type = textures.TextureMemTypeUnsignedByte
	return res
}

func (t *Texture) create(imgBuff []byte, format textures.TextureFileFormat) error {
	data, err := textures.ReadImage(imgBuff, format)
	if err != nil {
		return err
	}
	t.pendingDataMutex.Lock()
	t.pendingData = &data
	t.rawPixels = data.InputType == textures.FileFormatRaw
	t.hasTransparency = transparencyReadStateNone
	t.pendingDataMutex.Unlock()
	t.Width = data.Width
	t.Height = data.Height
	return nil
}

func (t *Texture) delayedCreate(device *GPUDevice, batch *TextureUploadBatch) {
	if t.TextureId.IsValid() {
		return
	}
	data := t.takePendingData()
	if data == nil {
		return
	}
	if batch != nil {
		device.SetupTextureInBatch(t, data, batch)
	} else {
		if err := device.SetupTexture(t, data); err != nil {
			slog.Error("Failed to upload texture", "texture", t.Key, "error", err)
		}
	}
}

func (t *Texture) takePendingData() *textures.TextureData {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	data := t.pendingData
	t.pendingData = nil
	return data
}

func (t *Texture) pendingDataSize() uintptr {
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	if t.pendingData == nil {
		return 0
	}
	return uintptr(len(t.pendingData.Mem))
}

func selectKey(req string) string {
	if req == textures.GenerateUniqueTextureKey {
		return uuid.NewV4().String()
	}
	return req
}
