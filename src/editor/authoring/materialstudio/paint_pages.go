// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
)

func pageCount(n int) int       { return (n + MaxMaskDimension - 1) / MaxMaskDimension }
func (g maskGrid) columns() int { return pageCount(g.width) }

func (g maskGrid) pageBounds(i int) image.Rectangle {
	x, y := i%g.columns()*MaxMaskDimension, i/g.columns()*MaxMaskDimension
	return image.Rect(x, y, min(g.width, x+MaxMaskDimension), min(g.height, y+MaxMaskDimension))
}

func pageKey(key string, i int) string {
	if i == 0 {
		return key
	}
	return fmt.Sprintf("%spage%d.", key, i)
}

// TextureIDs are in row-major page order. All existing masks keep the same
// texture parameter, including multi-tile grids fitting in one image.
func (m PaintMask) TextureIDs() []string {
	g, err := m.grid()
	if err != nil {
		return nil
	}
	ids := make([]string, g.columns()*pageCount(g.height))
	for i := range ids {
		ids[i] = pageKey(m.Layer+".paint.", i) + "texture"
	}
	return ids
}

func PaintTextureLayer(id string) (string, bool) {
	if !strings.HasSuffix(id, ".texture") {
		return "", false
	}
	for i := range MaxMaskPages {
		if layer, ok := strings.CutSuffix(id, pageKey(".paint.", i)+"texture"); ok && layer != "" {
			return layer, true
		}
	}
	return "", false
}

func IsPaintTexture(id string) bool {
	_, ok := PaintTextureLayer(id)
	return ok
}

// MaskUpdate describes one changed texture. Pixels is a read-only, zero-based
// page view whose Stride may exceed its width. Dirty is in page coordinates.
// An empty Previous requires replacing the entire image.
type MaskUpdate struct {
	ID, Previous, Asset string
	Pixels              *image.Gray
	Dirty               image.Rectangle
}

// Updates is valid until the next SetMask on the same painter.
func (p *MaskPainter) Updates() []MaskUpdate { return p.updates }

type maskPage struct {
	pixels *image.Gray
	asset  string
	dirty  image.Rectangle
	strips []maskStrip
}

func (g maskGrid) pages(img *image.Gray) []maskPage {
	pages := make([]maskPage, g.columns()*pageCount(g.height))
	for i := range pages {
		rect := g.pageBounds(i)
		view := img.SubImage(rect).(*image.Gray)
		view.Rect = rect.Sub(rect.Min)
		pages[i] = maskPage{pixels: view, dirty: view.Rect, strips: make([]maskStrip, rect.Dy()/blockSide)}
	}
	return pages
}

// A coverage block never straddles pages or strips. Multiple gestures in the
// same strip need a single re-encode, even if they touch opposite edges.
func (p *maskPage) invalidate(x, y int) {
	p.dirty = p.dirty.Union(image.Rect(x, y, x+blockSide, y+blockSide))
	p.strips[y/blockSide] = maskStrip{}
}

// Embedded textures remain standard 8-bit grayscale PNGs. Split the single
// zlib stream at byte-aligned DEFLATE flush points. Each strip starts with
// an empty dictionary and no row prediction, so its compressed data and
// checksum depend solely on those rows, regardless of stroke order.
type maskStrip struct {
	encoded  []byte
	checksum uint32
}

type stripEncoder struct {
	rows   []byte
	writer *flate.Writer
}

func (e *stripEncoder) encode(img *image.Gray, start int) (maskStrip, error) {
	w := img.Rect.Dx()
	size := (w + 1) * blockSide
	if cap(e.rows) < size {
		e.rows = make([]byte, size)
	}
	rows := e.rows[:size]
	for y := range blockSide {
		i, off := y*(w+1), (start+y)*img.Stride
		rows[i] = 0 // PNG filter None
		copy(rows[i+1:i+w+1], img.Pix[off:off+w])
	}
	var buf bytes.Buffer
	if e.writer == nil {
		var err error
		e.writer, err = flate.NewWriter(&buf, flate.BestSpeed)
		if err != nil {
			return maskStrip{}, err
		}
	} else {
		e.writer.Reset(&buf)
	}
	if _, err := e.writer.Write(rows); err != nil {
		return maskStrip{}, err
	}
	// Flush emits an empty, non-final stored block. Only the assembled
	// stream below may carry the final block flag.
	if err := e.writer.Flush(); err != nil {
		return maskStrip{}, err
	}
	chunk := appendPNGChunk(nil, "IDAT", alignDeflate(buf.Bytes()))
	encoded := base64.StdEncoding.AppendEncode(nil, chunk)
	return maskStrip{encoded, adler32.Checksum(rows)}, nil
}

// Make each IDAT individually base64 encodable with no trailing '='. Its
// framing is 12 bytes, so only the payload needs aligning. At a flush point
// up to two empty, non-final stored blocks can provide any missing alignment.
// This lets edits reuse the compressed data, CRC and base64 of clean strips.
func alignDeflate(data []byte) []byte {
	for len(data)%3 != 0 {
		data = append(data, 0, 0, 0, 255, 255)
	}
	return data
}

func appendPNGChunk(buf []byte, kind string, data []byte) []byte {
	buf = binary.BigEndian.AppendUint32(buf, uint32(len(data)))
	from := len(buf)
	buf = append(buf, kind...)
	buf = append(buf, data...)
	return binary.BigEndian.AppendUint32(buf, crc32.ChecksumIEEE(buf[from:]))
}

func (p *maskPage) encode(e *stripEncoder) (string, error) {
	width, height := p.pixels.Rect.Dx(), p.pixels.Rect.Dy()
	var header [13]byte
	binary.BigEndian.PutUint32(header[:], uint32(width))
	binary.BigEndian.PutUint32(header[4:], uint32(height))
	header[8] = 8 // bit depth, grayscale, no interlace
	buf := appendPNGChunk([]byte("\x89PNG\r\n\x1a\n"), "IHDR", header[:])
	buf = appendPNGChunk(buf, "IDAT", alignDeflate([]byte{0x78, 0x01})) // zlib header
	prefix := EmbeddedTexture(buf)
	length := len(prefix)
	const prime = 65521
	// A concatenated Adler-32 adds the left running sum (minus its seed)
	// to every term of the right weighted sum.
	a, b := uint64(1), uint64(0)
	n := uint64((width + 1) * blockSide)
	for i, s := range p.strips {
		if s.encoded == nil {
			var err error
			s, err = e.encode(p.pixels, i*blockSide)
			if err != nil {
				return "", err
			}
			p.strips[i] = s
		}
		b = (b + uint64(s.checksum>>16) + n*(a+prime-1)) % prime
		a = (a + uint64(s.checksum&0xffff) + prime - 1) % prime
		length += len(s.encoded)
	}
	trailer := binary.BigEndian.AppendUint32([]byte{1, 0, 0, 255, 255}, uint32(b<<16|a))
	buf = appendPNGChunk(buf[:0], "IDAT", trailer)
	suffix := base64.StdEncoding.AppendEncode(nil, appendPNGChunk(buf, "IEND", nil))
	var asset strings.Builder
	asset.Grow(length + len(suffix))
	asset.WriteString(prefix)
	for _, s := range p.strips {
		asset.Write(s.encoded)
	}
	asset.Write(suffix)
	return asset.String(), nil
}

// Older masks used image/png directly. Accept alternate encodings only if
// they contain exactly the grayscale pixels reproduced by the saved strokes.
func (p *maskPage) matches(asset string) bool {
	if p.asset == asset {
		return true
	}
	data, err := EmbeddedPNG(asset)
	if err != nil {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.ColorModel != color.GrayModel || cfg.Width != p.pixels.Rect.Dx() || cfg.Height != p.pixels.Rect.Dy() {
		return false
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	gray, ok := img.(*image.Gray)
	if !ok {
		return false
	}
	for y := range cfg.Height {
		a, b := y*gray.Stride, y*p.pixels.Stride
		if !bytes.Equal(gray.Pix[a:a+cfg.Width], p.pixels.Pix[b:b+cfg.Width]) {
			return false
		}
	}
	return true
}
