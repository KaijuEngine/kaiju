package virtual_texture

import (
	"errors"
)

func BakeKey(id string) string { return "#rvt/" + id }

const BlockSize = pageBytes

// EncodeBlocks uses the same bounded page decoder and checksums as SVT for
// pre-rendered RVT pages. The renderer supplies complete bordered tiles in
// its own format. No image filtering or mip generation is performed here.
func EncodeBlocks(count int, fill func(int, []byte) bool) ([]byte, error) {
	if count < 1 || count > 512*512 {
		return nil, errors.New("invalid baked page count")
	}
	cols := min(count, 512)
	p, err := layout(cols*TileSize, ((count+cols-1)/cols)*TileSize, Linear)
	if err != nil {
		return nil, err
	}
	return p.encode(func(mip int, dst []byte, x, y int) bool {
		offset := (y/TileSize)*cols + x/TileSize
		if mip != 0 || offset >= count {
			return false
		}
		clear(dst)
		return fill(offset, dst)
	})
}

// ReadBlock reads one physical block from an EncodeBlocks stream.
func (p *Product) ReadBlock(index int, dst, scratch []byte) error {
	base := p.levels[0]
	if index < 0 || index >= base.cols*base.rows || len(dst) < BlockSize || len(scratch) < BlockSize {
		return errors.New("invalid baked page block")
	}
	return p.readTile(index, dst[:BlockSize], scratch[:BlockSize])
}
