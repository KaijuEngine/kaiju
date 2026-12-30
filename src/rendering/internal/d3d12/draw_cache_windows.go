//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"bytes"
	"crypto/sha256"
	"unsafe"
)

// Shader bytecode is immutable. Recompiling a shader supplies a new slice.
// Keep typed pointers through the next frame so the allocator cannot recycle a
// slice's address before the reference cache is cleared. The persistent PSO
// cache still uses content hashes, including across reloads and views.
type shaderRef struct {
	start  *byte
	length int
}

func (g *graphicsCache) digest(code []byte) [32]byte {
	if len(code) == 0 {
		return [32]byte{}
	}
	key := shaderRef{unsafe.SliceData(code), len(code)}
	if sum, ok := g.digests[key]; ok {
		return sum
	}
	if g.digests == nil {
		g.digests = make(map[shaderRef][32]byte)
	}
	sum, ok := g.lastDigests[key]
	if !ok {
		sum = sha256.Sum256(code)
	}
	g.digests[key] = sum
	return sum
}

// State here belongs to one command list. Compute dispatches can replace
// the current PSO and descriptor heaps even though graphics and compute
// otherwise have independent root signatures.
type drawBindings struct {
	state         pipeline
	meshBuffer    uintptr
	globals, push uintptr
	instances     uintptr
	stride, size  uint32
	heaps         [2]uintptr
	descriptors   descriptorSnapshot
}

func (g *graphicsCache) unbind() {
	views := g.bound.descriptors.views[:0]
	g.bound = drawBindings{}
	g.bound.descriptors.views = views
}

type constantUpload struct {
	data []byte
	gpu  uintptr
}

// Host slices are reusable scratch space. Compare their bytes to the last
// upload rather than using the address as a proxy for their contents.
func (d *Device) stageConstant(c *constantUpload, src []byte) (uintptr, error) {
	if c.gpu != 0 && bytes.Equal(c.data, src) {
		return c.gpu, nil
	}
	addr, err := d.stage(src)
	if err != nil {
		return 0, err
	}
	c.data = append(c.data[:0], src...)
	c.gpu = addr
	return addr, nil
}

// Snapshot actual views, not pointers to the renderer's mutable texture
// arrays. The mip generator also changes the exposed level of one image.
type descriptorView struct {
	image                    uintptr
	format, firstMip, levels uint32
	linear, gray, depth      bool
}

func textureView(t *Texture) descriptorView {
	if t == nil {
		return descriptorView{}
	}
	return descriptorView{t.image, t.format, t.firstMip, t.levels, t.linear, t.grayView, t.depthSRV}
}

// A COM pointer may be recycled after a frame retires. Texture.Close and
// image replacement reset viewID so a recycled resource never matches the
// prior SRV, even if the same Texture object is reused at the same address.
type singleTextureView struct {
	id   uint64
	view descriptorView
}

func (g *graphicsCache) singleView(t *Texture) singleTextureView {
	if t == nil {
		return singleTextureView{id: ^uint64(0)}
	} // null SRV, distinct from an unwritten slot
	if t.viewID == 0 {
		g.nextViewID++
		t.viewID = g.nextViewID
	}
	return singleTextureView{id: t.viewID, view: textureView(t)}
}

func (v descriptorView) samplerIndex(limit uint32) int {
	if v.depth {
		if !v.linear {
			return 6
		}
		if v.levels <= 1 {
			return 7
		}
		return 8
	}
	if !v.linear {
		return 0
	}
	if v.levels <= 1 || limit == 1 {
		return 1
	}
	switch limit {
	case 2:
		return 2
	case 4:
		return 3
	case 8:
		return 4
	}
	return 5 // default or 16x
}

type descriptorSnapshot struct {
	maxAnisotropy                  int
	single                         singleTextureView
	sampler                        uintptr
	views                          []descriptorView
	sky, post, localLights, probes cameraBuffer
	valid                          bool
}

func (b Bindings) bufferView(index uint32) cameraBuffer {
	switch index {
	case 14: // Baked GI field
		if b.Probes != nil {
			return b.Probes.data
		}
	case 8:
		if b.Sky != nil {
			return b.Sky.data
		}
	case 9:
		if b.post != nil {
			return *b.post
		}
	case localLightBinding:
		if b.LocalLights != nil && b.LocalLights.data.bytes != 0 {
			return b.LocalLights.data
		}
	}
	return cameraBuffer{}
}

func (s *descriptorSnapshot) matches(layout []binding, b Bindings) bool {
	if !s.valid || s.single.id != 0 || s.maxAnisotropy != b.MaxAnisotropy || s.sky != b.bufferView(8) || s.post != b.bufferView(9) ||
		s.localLights != b.bufferView(localLightBinding) || s.probes != b.bufferView(14) {
		return false
	}
	i := 0
	for _, entry := range layout {
		switch entry.dimension {
		case view2D:
			for _, tex := range b.Textures[entry.index] {
				if s.views[i] != textureView(tex) {
					return false
				}
				i++
			}
		case viewBuffer:
			// Dynamic host buffers need fresh staging, even if their Go
			// slices have the same pointer. Device-resident buffers keep
			// the same descriptor when only their contents change.
			if len(b.Buffers[entry.index]) != 0 {
				return false
			}
		}
	}
	return true
}
