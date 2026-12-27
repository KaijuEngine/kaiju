// Copyright (c) 2015-present Brent Farris. MIT License.
package virtual_texture

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

// PageFingerprint identifies the cooked page contents without decoding or
// retaining the payload. The directory records the checksum of each complete
// uncompressed page, including the gutters. Sparse holes have zero length.
func (p *Product) PageFingerprint() [32]byte {
	h := sha256.New()
	var buf [12]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(p.Width))
	binary.LittleEndian.PutUint32(buf[4:], uint32(p.Height))
	buf[8] = byte(p.Encoding)
	h.Write(buf[:])
	for _, b := range p.blocks {
		binary.LittleEndian.PutUint32(buf[:], b.crc)
		binary.LittleEndian.PutUint32(buf[4:], b.length)
		h.Write(buf[:8])
	}
	var id [32]byte
	copy(id[:], h.Sum(nil))
	return id
}

// ReadPixel synchronously loads a page on a miss. Use a private cache for
// CPU projection or baking so reads cannot disturb renderer residency.
func (c *Cache) ReadPixel(mip, x, y int) ([4]byte, error) {
	if mip < 0 || mip >= len(c.product.levels) {
		return [4]byte{}, errors.New("invalid SVT mip")
	}
	l := c.product.levels[mip]
	if x < 0 || y < 0 || x >= l.width || y >= l.height {
		return [4]byte{}, errors.New("invalid SVT texel")
	}
	page := Page{Mip: mip, X: x / TileSize, Y: y / TileSize}
	i := c.product.index(page)
	if c.resident[i] == 0 {
		c.Dirty = c.Dirty[:0]
		if err := c.load(page); err != nil {
			return [4]byte{}, err
		}
	}
	slot := int(c.resident[i]) - 1
	c.touched++
	c.slots[slot].touched = c.touched
	r := c.rect(slot)
	offset := c.Atlas.PixOffset(r.Min.X+Border+x%TileSize, r.Min.Y+Border+y%TileSize)
	return [4]byte(c.Atlas.Pix[offset:]), nil
}
