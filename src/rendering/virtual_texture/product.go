// Package virtual_texture implements cooked streaming textures (SVT) and
// reusable runtime virtual texture (RVT) settings. A Product is immutable
// and shareable. Its physical Cache is owned by the rendering thread.
package virtual_texture

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"io"
)

type Encoding uint8

const (
	Linear Encoding = iota // independent channels, including masks
	SRGB                   // sRGB RGB, linear alpha
	Normal                 // XYZ tangent-space normal, linear alpha
)

// These constants are also part of the sampling shader's ABI.
const (
	TileSize     = 128
	Border       = 4
	Stride       = TileSize + 2*Border
	pageBytes    = Stride * Stride * 4
	maxDimension = 65536
	signature    = "KSVT"
	version      = 1
	headerSize   = 32
	entrySize    = 8
)

type Page struct{ Mip, X, Y int }

type level struct {
	width, height int
	cols, rows    int
	start, tableY int
}

type block struct {
	offset      int64
	length, crc uint32
}

type Product struct {
	Width, Height, Levels int
	Encoding              Encoding
	levels                []level
	blocks                []block
	source                io.ReaderAt
}

func AssetKey(id string) string { return "#svt/" + id }

func IsProduct(data []byte) bool { return bytes.HasPrefix(data, []byte(signature)) }

func layout(w, h int, mode Encoding) (*Product, error) {
	if w < 1 || h < 1 || w > maxDimension || h > maxDimension || mode > Normal {
		return nil, fmt.Errorf("invalid SVT dimensions %dx%d or encoding %d", w, h, mode)
	}
	p := &Product{Width: w, Height: h, Encoding: mode}
	start, y := 0, 1
	for {
		cols, rows := (w+TileSize-1)/TileSize, (h+TileSize-1)/TileSize
		p.levels = append(p.levels, level{w, h, cols, rows, start, y})
		start += cols * rows
		y += rows
		if w == 1 && h == 1 {
			break
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	p.Levels = len(p.levels)
	p.blocks = make([]block, start)
	return p, nil
}

func (p *Product) index(page Page) int {
	if page.Mip < 0 || page.Mip >= len(p.levels) {
		return -1
	}
	l := p.levels[page.Mip]
	if page.X < 0 || page.X >= l.cols || page.Y < 0 || page.Y >= l.rows {
		return -1
	}
	return l.start + page.Y*l.cols + page.X
}

// Encode cooks a full mip pyramid into independently readable pages. A
// block's stored length distinguishes raw tiles from smaller DEFLATE tiles.
func Encode(src *image.NRGBA, mode Encoding) ([]byte, error) {
	if src == nil {
		return nil, errors.New("nil SVT source")
	}
	p, err := layout(src.Rect.Dx(), src.Rect.Dy(), mode)
	if err != nil {
		return nil, err
	}
	if src.Stride < p.Width*4 || len(src.Pix) < p.Width*4 || (len(src.Pix)-p.Width*4)/src.Stride < p.Height-1 {
		return nil, errors.New("short SVT source pixels")
	}
	return p.encode(func(mip int, tile []byte, x, y int) bool {
		if mip > 0 && x == 0 && y == 0 {
			src = downsample(src, mode)
		}
		fillTile(tile, src, x, y)
		return true
	})
}

func (p *Product) encode(fill func(int, []byte, int, int) bool) ([]byte, error) {
	out := make([]byte, headerSize+entrySize*len(p.blocks))
	little := binary.LittleEndian
	copy(out, signature)
	out[4], out[5], out[6], out[7] = version, byte(p.Encoding), TileSize, Border
	little.PutUint32(out[8:], uint32(p.Width))
	little.PutUint32(out[12:], uint32(p.Height))
	little.PutUint32(out[16:], uint32(len(p.blocks)))
	var buf bytes.Buffer
	zip, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	tile := make([]byte, pageBytes)
	offset := headerSize
	for mip, l := range p.levels {
		for y := range l.rows {
			for x := range l.cols {
				if !fill(mip, tile, x*TileSize, y*TileSize) {
					offset += entrySize
					continue
				}
				buf.Reset()
				zip.Reset(&buf)
				if _, err := zip.Write(tile); err != nil {
					return nil, err
				}
				if err := zip.Close(); err != nil {
					return nil, err
				}
				payload := tile
				if buf.Len() < len(tile) {
					payload = buf.Bytes()
				}
				little.PutUint32(out[offset:], uint32(len(payload)))
				little.PutUint32(out[offset+4:], crc32.ChecksumIEEE(tile))
				offset += entrySize
				out = append(out, payload...)
			}
		}
	}
	little.PutUint32(out[24:], crc32.ChecksumIEEE(out[headerSize:offset]))
	little.PutUint32(out[28:], crc32.ChecksumIEEE(out[:28]))
	return out, nil
}

// fillTile repeats across image edges, including the unused interior of
// partial edge tiles. Adjacent tiles therefore agree under bilinear filtering.
func fillTile(dst []byte, src *image.NRGBA, x, y int) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for row := range Stride {
		sy := ((y+row-Border)%h + h) % h
		sx := ((x-Border)%w + w) % w
		for remaining := Stride; remaining > 0; {
			n := min(remaining, w-sx)
			i := sy*src.Stride + 4*sx
			copy(dst, src.Pix[i:i+4*n])
			dst = dst[4*n:]
			remaining -= n
			sx = 0
		}
	}
}

// Open reads only the fixed header and page directory. The caller owns
// the source and must keep it accessible for the lifetime of the product.
func Open(reader io.ReaderAt, size int64) (*Product, error) {
	if reader == nil || size < headerSize {
		return nil, errors.New("short SVT header")
	}
	var header [headerSize]byte
	if _, err := reader.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	little := binary.LittleEndian
	if !IsProduct(header[:]) || header[4] != version || header[6] != TileSize || header[7] != Border || little.Uint32(header[28:]) != crc32.ChecksumIEEE(header[:28]) {
		return nil, errors.New("invalid or unsupported SVT header")
	}
	p, err := layout(int(little.Uint32(header[8:])), int(little.Uint32(header[12:])), Encoding(header[5]))
	if err != nil {
		return nil, err
	}
	pos := int64(headerSize + entrySize*len(p.blocks))
	if little.Uint32(header[16:]) != uint32(len(p.blocks)) || pos > size {
		return nil, errors.New("invalid SVT page count")
	}
	index := make([]byte, entrySize*len(p.blocks))
	if _, err := reader.ReadAt(index, headerSize); err != nil {
		return nil, err
	}
	if little.Uint32(header[24:]) != crc32.ChecksumIEEE(index) {
		return nil, errors.New("invalid SVT directory checksum")
	}
	for i := range p.blocks {
		length := little.Uint32(index)
		if (length == 0 && little.Uint32(index[4:]) != 0) || length > pageBytes || int64(length) > size-pos {
			return nil, fmt.Errorf("invalid SVT page %d size", i)
		}
		p.blocks[i] = block{pos, length, little.Uint32(index[4:])}
		pos += int64(length)
		index = index[entrySize:]
	}
	if pos != size {
		return nil, errors.New("unexpected trailing SVT data")
	}
	p.source = reader
	return p, nil
}

// Decode retains the encoded slice without copying or expanding its pages.
func Decode(data []byte) (*Product, error) { return Open(bytes.NewReader(data), int64(len(data))) }

// Fallback decodes the highest complete mip that fits the requested bound.
// No source-sized intermediate is required, including for sparse UDIMs.
func (p *Product) Fallback(maxDimension int) (*image.NRGBA, error) {
	if maxDimension < 1 {
		return nil, errors.New("non-positive fallback dimension")
	}
	tile, scratch := make([]byte, pageBytes), make([]byte, pageBytes)
	for _, l := range p.levels {
		if max(l.width, l.height) > maxDimension {
			continue
		}
		out := image.NewNRGBA(image.Rect(0, 0, l.width, l.height))
		for y := range l.rows {
			for x := range l.cols {
				if err := p.readTile(l.start+y*l.cols+x, tile, scratch); err != nil {
					return nil, err
				}
				width := min(TileSize, l.width-x*TileSize)
				for row := range min(TileSize, l.height-y*TileSize) {
					src := ((row+Border)*Stride + Border) * 4
					dst := out.PixOffset(x*TileSize, y*TileSize+row)
					copy(out.Pix[dst:], tile[src:src+width*4])
				}
			}
		}
		return out, nil
	}
	return nil, errors.New("missing SVT fallback")
}

type assetReader interface {
	OpenAssetReader(string) (io.ReaderAt, int64, error)
}

// OpenAsset uses range I/O when supported, including packed game content.
// Use AssetKey(id) for the accompanying SVT product, not the source image.
func OpenAsset(db interface{ Read(string) ([]byte, error) }, key string) (*Product, error) {
	if r, ok := db.(assetReader); ok {
		reader, size, err := r.OpenAssetReader(key)
		if err != nil {
			return nil, err
		}
		return Open(reader, size)
	}
	data, err := db.Read(key)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

func (p *Product) readTile(index int, dst, scratch []byte) error {
	b := p.blocks[index]
	if b.length == 0 {
		clear(dst)
		return nil
	}
	buf := scratch[:b.length]
	if b.length == pageBytes {
		buf = dst
	}
	if _, err := p.source.ReadAt(buf, b.offset); err != nil {
		return err
	}
	if b.length < pageBytes {
		z := flate.NewReader(bytes.NewReader(buf))
		defer z.Close()
		if _, err := io.ReadFull(z, dst); err != nil {
			return err
		}
		if n, err := z.Read(scratch[:1]); n != 0 || err != io.EOF {
			return errors.New("invalid SVT page length")
		}
	}
	if crc32.ChecksumIEEE(dst) != b.crc {
		return fmt.Errorf("invalid SVT page %d checksum", index)
	}
	return nil
}
