package paint

import (
	"crypto/sha256"
	"encoding/binary"
	"image"
	"math"
	"sync"

	"kaijuengine.com/matrix"
)

type rasterEntry struct {
	image *image.NRGBA
	used  uint64
}

// EffectCache stores immutable CPU rasters, independent of GPU lifetimes.
// Eviction only drops a CPU reference; returned images and in-flight GPU
// textures remain alive. Zero configuration uses a 32MiB/4096-entry LRU bound.
type EffectCache struct {
	mu      sync.Mutex
	entries map[[32]byte]rasterEntry
	bytes   int
	clock   uint64
}

func (c *EffectCache) Shadows(s []Shadow, w, h float32, b matrix.Vec4, inset bool) (*image.NRGBA, error) {
	hash := sha256.New()
	var data [32]byte
	write := func(values ...float32) {
		for i, n := range values {
			binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(n))
		}
		hash.Write(data[:len(values)*4])
	}
	write(w, h, float32(b[0]), float32(b[1]), float32(b[2]), float32(b[3]))
	if inset {
		hash.Write([]byte{1})
	} else {
		hash.Write([]byte{0})
	}
	for _, shadow := range s {
		write(shadow.X, shadow.Y, shadow.Spread, shadow.Color.R(), shadow.Color.G(), shadow.Color.B(), shadow.Color.A())
		if shadow.Inset {
			hash.Write([]byte{1})
		} else {
			hash.Write([]byte{0})
		}
	}
	var key [32]byte
	hash.Sum(key[:0])
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock++
	if c.entries == nil {
		c.entries = make(map[[32]byte]rasterEntry)
	}
	if entry, ok := c.entries[key]; ok {
		entry.used = c.clock
		c.entries[key] = entry
		return entry.image, nil
	}
	raster, err := RasterShadows(s, w, h, b, inset)
	if err != nil {
		return nil, err
	}
	cost := len(raster.Pix)
	for len(c.entries) > 0 && (c.bytes+cost > 32<<20 || len(c.entries) >= 4096) {
		var oldest [32]byte
		age := uint64(math.MaxUint64)
		for k, e := range c.entries {
			if e.used < age {
				oldest = k
				age = e.used
			}
		}
		c.bytes -= len(c.entries[oldest].image.Pix)
		delete(c.entries, oldest)
	}
	c.entries[key] = rasterEntry{raster, c.clock}
	c.bytes += cost
	return raster, nil
}
