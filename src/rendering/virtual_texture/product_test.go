package virtual_texture

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"io"
	"testing"
)

func pattern(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(-1, 3, w+5, h+8))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, 4+y, color.NRGBA{byte(x), byte(y), byte(x >> 8), byte(y >> 8)})
		}
	}
	return img.SubImage(image.Rect(0, 4, w, h+4)).(*image.NRGBA)
}

func cooked(t *testing.T, w, h int) []byte {
	t.Helper()
	data, err := Encode(pattern(w, h), Linear)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSVTBorderAndMipAddress(t *testing.T) {
	const w, h = 267, 131
	data := cooked(t, w, h)
	if !IsProduct(data) || !bytes.Equal(data, cooked(t, w, h)) {
		t.Fatal("non-deterministic product")
	}
	p, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != w || p.Height != h || p.Encoding != Linear || p.Levels != 9 {
		t.Fatal("wrong product metadata")
	}
	tile, scratch := make([]byte, pageBytes), make([]byte, pageBytes)
	src := pattern(w, h)
	for _, page := range []Page{{0, 0, 0}, {0, 1, 0}, {0, 2, 1}} {
		if err := p.readTile(p.index(page), tile, scratch); err != nil {
			t.Fatal(err)
		}
		for y := range Stride {
			for x := range Stride {
				px, py := (x+page.X*TileSize-Border+w)%w, (y+page.Y*TileSize-Border+h)%h
				i := (y*Stride + x) * 4
				if got, want := (color.NRGBA{tile[i], tile[i+1], tile[i+2], tile[i+3]}), src.NRGBAAt(px, py+4); got != want {
					t.Fatalf("page %v gutter (%d,%d)=%v, want %v", page, x, y, got, want)
				}
			}
		}
	}
}

func TestSVTMipFilters(t *testing.T) {
	for _, tc := range []struct {
		mode Encoding
		src  []byte
		want color.NRGBA
	}{
		{Linear, []byte{0, 0, 0, 0, 255, 255, 255, 255}, color.NRGBA{128, 128, 128, 128}},
		{SRGB, []byte{0, 0, 0, 0, 255, 255, 255, 255}, color.NRGBA{188, 188, 188, 128}},
		{Normal, []byte{255, 127, 128, 0, 128, 255, 127, 255}, color.NRGBA{218, 217, 128, 128}},
		{Normal, []byte{255, 0, 255, 255, 0, 255, 0, 255}, color.NRGBA{128, 128, 255, 255}},
		{Linear, []byte{0, 0, 0, 0, 0, 0, 0, 0, 255, 255, 255, 255}, color.NRGBA{85, 85, 85, 85}},
	} {
		img := image.NewNRGBA(image.Rect(0, 0, len(tc.src)/4, 1))
		copy(img.Pix, tc.src)
		if got := downsample(img, tc.mode).NRGBAAt(0, 0); got != tc.want {
			t.Errorf("encoding %d got %v want %v", tc.mode, got, tc.want)
		}
	}
}

type readLog struct {
	io.ReaderAt
	offsets []int64
}

func (r *readLog) ReadAt(buf []byte, off int64) (int, error) {
	r.offsets = append(r.offsets, off)
	return r.ReaderAt.ReadAt(buf, off)
}

func TestSVTLazyPageReadsAndFaultIsolation(t *testing.T) {
	raw := cooked(t, 512, 256)
	reader := &readLog{ReaderAt: bytes.NewReader(raw)}
	p, err := Open(reader, int64(len(raw)))
	if err != nil || len(reader.offsets) != 2 {
		t.Fatalf("open %v %v", reader.offsets, err)
	}
	c, err := NewCache(p, 2)
	if err != nil || len(reader.offsets) != 4 {
		t.Fatalf("pinned mip reads %v %v", reader.offsets, err)
	}
	before := bytes.Clone(c.Table.Pix)
	bad := Page{}
	data := p.blocks[p.index(bad)]
	raw[data.offset] ^= 255
	c.Request(bad)
	if changed, err := c.Update(1); err == nil || changed || !bytes.Equal(before, c.Table.Pix) || c.Stats().Resident != 2 {
		t.Fatal("failed read changed cache")
	}
	if len(reader.offsets) != 5 || reader.offsets[4] != data.offset {
		t.Fatal("unexpected range reads")
	}
	raw[data.offset] ^= 255
	if !c.Request(bad) {
		t.Fatal("retry ignored")
	}
	if changed, err := c.Update(1); err != nil || !changed {
		t.Fatal("retry failed", err)
	}
}

func TestSVTRejectMalformed(t *testing.T) {
	for _, img := range []*image.NRGBA{nil, {}, {Rect: image.Rect(0, 0, 3, 7), Stride: 12}, {Rect: image.Rect(0, 0, 65537, 2)}} {
		if _, err := Encode(img, Linear); err == nil {
			t.Fatal("invalid image accepted")
		}
	}
	raw := cooked(t, 1, 1)
	for _, i := range []int{0, 4, 7, 8, 12, 16, 24, 28, 32, 36} {
		raw[i] ^= 64
		if _, err := Decode(raw); err == nil {
			t.Fatal("corrupt metadata accepted", i)
		}
		raw[i] ^= 64
	}
	for _, b := range [][]byte{raw[:4], raw[:len(raw)-1], append(bytes.Clone(raw), 0)} {
		if _, err := Decode(b); err == nil {
			t.Fatal("bad product length accepted")
		}
	}
	binary.LittleEndian.PutUint32(raw[32:], pageBytes+1)
	binary.LittleEndian.PutUint32(raw[24:], crc32.ChecksumIEEE(raw[32:40]))
	binary.LittleEndian.PutUint32(raw[28:], crc32.ChecksumIEEE(raw[:28]))
	if _, err := Decode(raw); err == nil {
		t.Fatal("oversized block accepted")
	}
}
