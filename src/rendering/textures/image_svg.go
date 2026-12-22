package textures

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"image"
	"image/color"
	"sync"

	"kaijuengine.com/engine/assets/svg"
)

// IsSVG recognizes XML sources even when the database key is an opaque ID.
// Parsing, including the static resource policy, always happens before use.
func IsSVG(raw []byte) bool {
	if len(raw) == 0 || raw[0] != '<' && raw[0] != 0xef && raw[0] > ' ' {
		return false
	}
	raw = bytes.TrimLeft(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), " \t\n\r")
	if len(raw) < 4 || raw[0] != '<' {
		return false
	}
	if bytes.HasPrefix(raw, []byte("<svg")) || bytes.HasPrefix(raw, []byte("<?xml")) || bytes.HasPrefix(raw, []byte("<!--")) || bytes.HasPrefix(raw, []byte("<!DOCTYPE")) {
		return true
	}
	// Namespace-qualified root such as <s:svg>.
	end := bytes.IndexAny(raw, " \r\n\t/>")
	return end > 0 && bytes.HasSuffix(raw[:end], []byte(":svg"))
}

// DecodeConfig and DecodeImage keep CPU tools (sprite editors, UI and
// previews) on the same raster size as a normal texture upload.
func DecodeConfig(raw []byte) (image.Config, string, error) {
	if !IsSVG(raw) {
		return image.DecodeConfig(bytes.NewReader(raw))
	}
	doc, err := svg.Parse(raw)
	if err != nil {
		return image.Config{}, "", err
	}
	w, h, err := doc.RasterSize(0, 0)
	return image.Config{ColorModel: color.NRGBAModel, Width: w, Height: h}, "svg", err
}

func DecodeImage(raw []byte) (image.Image, string, error) {
	if !IsSVG(raw) {
		return image.Decode(bytes.NewReader(raw))
	}
	img, err := RasterizeSVG(raw, 0, 0)
	if err != nil {
		return nil, "", err
	}
	return img, "svg", nil
}

type svgKey struct {
	digest        [sha256.Size]byte
	width, height int
}

type svgEntry struct {
	key   svgKey
	ready chan struct{}
	img   *image.NRGBA
	err   error
	node  *list.Element
}

// Source hashes allow the editor, previews, filters and path aliases to
// share work without retaining XML, project pointers or stale asset IDs.
type rasterCache struct {
	sync.Mutex
	entries map[svgKey]*svgEntry
	lru     list.List
	bytes   int
}

var svgRasters = rasterCache{entries: make(map[svgKey]*svgEntry)}

func (c *rasterCache) get(raw []byte, width, height int) (*image.NRGBA, error) {
	key := svgKey{sha256.Sum256(raw), width, height}
	c.Lock()
	if e := c.entries[key]; e != nil {
		if e.node != nil {
			c.lru.MoveToFront(e.node)
		}
		c.Unlock()
		<-e.ready
		return e.img, e.err
	}
	e := &svgEntry{key: key, ready: make(chan struct{})}
	c.entries[key] = e
	c.Unlock()

	doc, err := svg.Parse(raw)
	if err == nil {
		e.img, err = doc.Rasterize(width, height)
	}
	e.err = err
	c.Lock()
	defer c.Unlock()
	close(e.ready)
	if err != nil {
		delete(c.entries, key)
		return nil, err
	}
	e.node = c.lru.PushFront(e)
	c.bytes += len(e.img.Pix)
	for c.bytes > 64<<20 || c.lru.Len() > 256 {
		oldest := c.lru.Remove(c.lru.Back()).(*svgEntry)
		delete(c.entries, oldest.key)
		c.bytes -= len(oldest.img.Pix)
	}
	return e.img, nil
}

// RasterizeSVG returns an independently editable image. Use zero dimensions
// for the document's natural size or one zero to preserve its aspect ratio.
func RasterizeSVG(raw []byte, width, height int) (*image.NRGBA, error) {
	src, err := svgRasters.get(raw, width, height)
	if err != nil {
		return nil, err
	}
	dst := *src
	dst.Pix = bytes.Clone(src.Pix)
	return &dst, nil
}

// ReadSVG keeps straight alpha for translucent shaders that multiply RGB by
// coverage themselves. The GPU upload owns its copy of the pixels.
func ReadSVG(raw []byte, width, height int) (TextureData, error) {
	dst, err := RasterizeSVG(raw, width, height)
	if err != nil {
		return TextureData{}, err
	}
	return TextureData{Mem: dst.Pix, Width: dst.Rect.Dx(), Height: dst.Rect.Dy(),
		InternalFormat: TextureInputTypeRgba8, Format: TextureColorFormatRgbaUnorm,
		Type: TextureMemTypeUnsignedByte, InputType: FileFormatSVG}, nil
}
