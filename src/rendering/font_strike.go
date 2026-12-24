package rendering

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"strconv"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// Optional pre-hinted device-pixel masks. The archive index is opened on
// first use. Only the sizes actually painted get a GPU texture.
type fontStrikeSet struct {
	key     string
	mu      sync.Mutex
	archive *zip.Reader
	loaded  map[int]*fontStrike
}

type fontStrike struct {
	texture       *Texture
	width, height int
	glyphs        map[rune][4]strikeGlyph
}

type strikeGlyph struct {
	plane [4]float32
	uv    matrix.Vec4
}

func (set *fontStrikeSet) selectSize(cache *FontCache, pixels float32) *fontStrike {
	size := int(math.Round(float64(pixels)))
	if set == nil || size < 1 || size > 256 || matrix.Abs(float32(size)-pixels) > 0.0001 {
		return nil
	}
	set.mu.Lock()
	defer set.mu.Unlock()
	if set.loaded == nil {
		set.loaded = make(map[int]*fontStrike)
		data, err := cache.assetDb.Read(set.key)
		if err == nil {
			set.archive, err = zip.NewReader(bytes.NewReader(data), int64(len(data)))
		}
		if err != nil {
			slog.Warn("invalid optional font strikes", "asset", set.key, "error", err)
		}
	}
	if set.archive == nil {
		return nil
	}
	if strike, seen := set.loaded[size]; seen {
		return strike
	}
	strike, err := set.load(cache, size)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("invalid optional font strike", "asset", set.key, "size", size, "error", err)
	}
	set.loaded[size] = strike
	return strike
}

func (set *fontStrikeSet) load(cache *FontCache, size int) (*fontStrike, error) {
	name := strconv.Itoa(size)
	metrics, err := fs.ReadFile(set.archive, name+".bin")
	if err != nil {
		return nil, err
	}
	strike, w, h, err := parseFontStrike(metrics, size)
	if err != nil {
		return nil, err
	}
	file, err := set.archive.Open(name + ".png")
	if errors.Is(err, fs.ErrNotExist) {
		file, err = set.archive.Open(name + ".webp")
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 64<<20))
	if err != nil {
		return nil, err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != w || config.Height != h {
		return nil, fmt.Errorf("font strike mask does not match %dx%d metrics", w, h)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	mask, _ := img.(*image.Gray)
	if format == "webp" {
		mask = image.NewGray(img.Bounds())
		draw.Draw(mask, mask.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	if mask == nil {
		return nil, fmt.Errorf("font strike expected 8-bit grayscale")
	}
	// Native raw textures store RGBA. Store the mask as white with glyph coverage in alpha.
	rgba := make([]byte, 4*w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := mask.GrayAt(x, y).Y
			i := (y*w + x) * 4
			rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 255, 255, 255, c
		}
	}
	strike.texture, err = cache.renderCaches.TextureCache().InsertRawTexture(set.key+"/"+name, rgba, w, h, textures.TextureFilterNearest)
	if err != nil {
		return nil, err
	}
	return strike, nil
}

// uint16 atlas width/height, then one Unicode scalar and four phase records
// per glyph. Each phase stores signed pixel bearings and an unsigned atlas
// rectangle. Normalize these once when the size is first used.
func parseFontStrike(data []byte, size int) (*fontStrike, int, int, error) {
	const recordSize = 4 + 4*12
	if size < 1 || len(data) < 4 || (len(data)-4)%recordSize != 0 {
		return nil, 0, 0, fmt.Errorf("invalid font strike metrics")
	}
	u16 := binary.LittleEndian.Uint16
	w, h := int(u16(data)), int(u16(data[2:]))
	if w < 256 || h < 8 || w > 8192 || h > 8192 {
		return nil, 0, 0, fmt.Errorf("invalid font strike atlas size %dx%d", w, h)
	}
	data = data[4:]
	strike := &fontStrike{width: w, height: h, glyphs: make(map[rune][4]strikeGlyph, len(data)/recordSize)}
	scale := float32(size)
	for len(data) != 0 {
		code := rune(binary.LittleEndian.Uint32(data))
		data = data[4:]
		var phases [4]strikeGlyph
		for i := range phases {
			left := float32(int16(u16(data))) - float32(i)/4
			top := float32(int16(u16(data[2:])))
			x, y := int(u16(data[4:])), int(u16(data[6:]))
			gw, gh := int(u16(data[8:])), int(u16(data[10:]))
			if x+gw > w || y+gh > h || y < 8 {
				return nil, 0, 0, fmt.Errorf("glyph %U exceeds strike atlas", code)
			}
			phases[i].plane = [4]float32{left / scale, top / scale, (left + float32(gw)) / scale, (top - float32(gh)) / scale}
			phases[i].uv = matrix.NewVec4(float32(x)/float32(w), float32(y)/float32(h), float32(gw)/float32(w), float32(gh)/float32(h))
			data = data[12:]
		}
		strike.glyphs[code] = phases
	}
	return strike, w, h, nil
}
