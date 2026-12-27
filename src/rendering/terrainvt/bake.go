package terrainvt

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"maps"
	"slices"

	vt "kaijuengine.com/rendering/virtual_texture"
)

const bakeHeader = 44

var ErrStaleBake = errors.New("RVT bake no longer matches the volume or its writers")

type bakedPages struct {
	product          *vt.Product
	first, blocks    int
	scratch, decoded []byte
}

// BakeInfo validates a sidecar and returns its number of coarsest levels.
func BakeInfo(data []byte) (int, error) {
	levels, _, err := openBake(data)
	return levels, err
}

func openBake(data []byte) (int, *vt.Product, error) {
	if len(data) < bakeHeader || string(data[:4]) != "KRV1" || data[4] < 1 || data[4] > 6 || binary.LittleEndian.Uint32(data[40:]) != crc32.Update(crc32.ChecksumIEEE(data[:40]), crc32.IEEETable, data[bakeHeader:]) {
		return 0, nil, errors.New("invalid RVT low mip product")
	}
	p, err := vt.Decode(data[bakeHeader:])
	if err != nil {
		return 0, nil, err
	}
	return int(data[4]), p, nil
}

// Keys preserve tie-breaking order, but their process-local values must
// never be part of the fingerprint. Geometry already includes transforms.
func (c *Cache) fingerprint(materials map[uint64][32]byte) ([32]byte, error) {
	h := sha256.New()
	meta := json.NewEncoder(h)
	cfg := c.config
	cfg.WriterMode = ""
	if err := meta.Encode(cfg); err != nil {
		return [32]byte{}, err
	}
	if err := meta.Encode(c.lo); err != nil {
		return [32]byte{}, err
	}
	if err := meta.Encode(c.hi); err != nil {
		return [32]byte{}, err
	}
	var scratch []byte
	for _, key := range slices.Sorted(maps.Keys(c.sources)) {
		writer := c.sources[key]
		if err := meta.Encode(writer.settings); err != nil {
			return [32]byte{}, err
		}
		signature, ok := materials[key]
		h.Write(signature[:])
		if err := meta.Encode(len(writer.triangles)); err != nil {
			return [32]byte{}, err
		}
		for i := range writer.triangles {
			t := &writer.triangles[i]
			if t.Writer != nil && !ok {
				return [32]byte{}, fmt.Errorf("RVT writer %d requires a material fingerprint", key)
			}
			scratch = scratch[:0]
			for _, v := range []any{t.P, t.Color, t.Normal, t.UV, t.Priority, t.Writer != nil} {
				var err error
				scratch, err = binary.Append(scratch, binary.LittleEndian, v)
				if err != nil {
					return [32]byte{}, err
				}
			}
			h.Write(scratch)
		}
	}
	return [32]byte(h.Sum(nil)), nil
}

func (c *Cache) bakeLayers() []*image.NRGBA {
	images := []*image.NRGBA{c.tile}
	if c.surface != nil {
		images = append(images, c.surface)
	}
	if c.extended != nil {
		images = append(images, c.extended)
	}
	return images
}

// Bake rasterizes only the requested coarse levels. Each bordered tile's
// layers occupy contiguous SVT blocks and can be restored independently.
func (c *Cache) Bake(levels int, materials map[uint64][32]byte) ([]byte, error) {
	if levels < 1 || levels > 6 || levels >= len(c.levels) {
		return nil, fmt.Errorf("bake between 1 and %d coarse RVT levels", min(6, len(c.levels)-1))
	}
	key, err := c.fingerprint(materials)
	if err != nil {
		return nil, err
	}
	first := c.levels[len(c.levels)-levels]
	layers := c.bakeLayers()
	size := len(c.tile.Pix)
	blocks := (size*len(layers) + vt.BlockSize - 1) / vt.BlockSize
	temp := make([]byte, blocks*vt.BlockSize)
	nonempty := false
	end := c.levels[len(c.levels)-1] + 1
	encoded, err := vt.EncodeBlocks((end-first)*blocks, func(index int, dst []byte) bool {
		page := &c.pages[first+index/blocks]
		if len(page.refs) == 0 {
			return false
		}
		part := index % blocks
		if part == 0 {
			c.rasterTile(page)
			for i, img := range layers {
				copy(temp[i*size:], img.Pix)
			}
			nonempty = true
		}
		copy(dst, temp[part*vt.BlockSize:])
		return true
	})
	if err != nil {
		return nil, err
	}
	if !nonempty {
		return nil, errors.New("no active writers cover these RVT levels")
	}
	data := make([]byte, bakeHeader+len(encoded))
	copy(data, "KRV1")
	data[4] = byte(levels)
	copy(data[8:], key[:])
	copy(data[bakeHeader:], encoded)
	binary.LittleEndian.PutUint32(data[40:], crc32.Update(crc32.ChecksumIEEE(data[:40]), crc32.IEEETable, encoded))
	return data, nil
}

// SetBake retains an immutable product. A writer change drops the reference
// before it can serve stale pages. Existing unaffected tiles remain valid.
func (c *Cache) SetBake(data []byte, materials map[uint64][32]byte) error {
	c.clearBake()
	if len(data) == 0 {
		return nil
	}
	levels, p, err := openBake(data)
	if err != nil {
		return err
	}
	key, err := c.fingerprint(materials)
	if err != nil {
		return err
	}
	if key != [32]byte(data[8:40]) || levels >= len(c.levels) {
		return ErrStaleBake
	}
	first := c.levels[len(c.levels)-levels]
	blocks := (len(c.tile.Pix)*len(c.bakeLayers()) + vt.BlockSize - 1) / vt.BlockSize
	end := c.levels[len(c.levels)-1] + 1
	if p.Width/vt.TileSize*(p.Height/vt.TileSize) < blocks*(end-first) {
		return errors.New("incomplete RVT low mip product")
	}
	c.bake = &bakedPages{product: p, first: first, blocks: blocks, scratch: make([]byte, vt.BlockSize), decoded: make([]byte, blocks*vt.BlockSize)}
	c.stats.BakedLevels, c.stats.BakedBytes = levels, len(data)
	for id := first; id < end; id++ {
		c.invalidate(id)
	}
	return nil
}

func (c *Cache) clearBake() {
	c.bake = nil
	c.stats.BakedLevels, c.stats.BakedBytes = 0, 0
}

func (c *Cache) restoreTile(p *virtualPage) bool {
	b := c.bake
	if b == nil || p.mip < len(c.levels)-c.stats.BakedLevels {
		return false
	}
	index := c.levels[p.mip] + p.z*(c.config.VirtualSide>>p.mip) + p.x - b.first
	if index < 0 {
		return false
	}
	for i := range b.blocks {
		if err := b.product.ReadBlock(index*b.blocks+i, b.decoded[i*vt.BlockSize:], b.scratch); err != nil {
			c.clearBake()
			return false
		}
	}
	for i, img := range c.bakeLayers() {
		copy(img.Pix, b.decoded[i*len(img.Pix):])
	}
	return true
}
