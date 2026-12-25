//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"sync/atomic"
)

type cacheSuffixDevice struct {
	cacheSuffixEnabled atomic.Bool
	cacheSuffixBytes   atomic.Int64 // all resident suffixes, including edited and pending retirement
	cacheSuffixSerial  uint64       // render thread only
}

// Match the captured surface to its actual immutable vertex allocation.
// Epoch zero means unavailable. A valid mesh can need zero extra vertices.
type cacheSuffixID struct {
	cacheSuffixEpoch uint64
	cacheSuffixBytes int
}

// EnableSurfaceCacheSuffix opts future static Vulkan uploads into storing
// duplicate provoking vertices. Chart attribute capture is independent.
func (g *GPUDevice) EnableSurfaceCacheSuffix() {
	g.cacheSuffixEnabled.Store(true)
}

func (g *GPUDevice) cacheVertexSuffix(m *Mesh, verts []Vertex, indices []uint32) ([]uint32, bool) {
	if !g.cacheSuffixEnabled.Load() || m.dynamic || m.virtual != nil || m.sky == nil ||
		len(verts) != len(m.sky.points) || !slices.Equal(indices, m.sky.indices) {
		return nil, false
	}
	// Pending edits can precede the first upload. Never publish an epoch
	// against a captured pose that differs from the actual vertex stream.
	for i := range verts {
		if verts[i].Position != m.sky.points[i] {
			return nil, false
		}
	}
	sources, _, _, err := cacheTopology(indices, len(verts))
	if err != nil {
		return nil, false
	}
	return sources[len(verts):], true
}

// Publish only once both the vertex and original index uploads succeeded.
func (g *GPUDevice) publishCacheSuffix(m *Mesh, suffix []uint32, available bool) {
	var id cacheSuffixID
	if available {
		g.cacheSuffixSerial++
		id = cacheSuffixID{cacheSuffixEpoch: g.cacheSuffixSerial, cacheSuffixBytes: len(suffix) * geometryStride}
		if id.cacheSuffixBytes != 0 {
			g.cacheSuffixBytes.Add(int64(id.cacheSuffixBytes))
		}
	}
	m.MeshId.cacheSuffixID = id
	if m.sky != nil {
		m.sky.cacheSuffixID = id
	}
}

func (m *Mesh) invalidateCacheSuffix() {
	if m.MeshId.cacheSuffixEpoch != 0 {
		// Updates write the original prefix only. Keep charging the tail
		// until the corresponding allocation is actually retired.
		m.MeshId.cacheSuffixEpoch = 0
		if m.sky != nil {
			m.sky.cacheSuffixEpoch = 0
		}
	}
}

func (g *GPUDevice) releaseCacheSuffix(id MeshId) {
	if id.cacheSuffixBytes != 0 {
		g.cacheSuffixBytes.Add(-int64(id.cacheSuffixBytes))
	}
}

// Validate before binding a GI descriptor or recording commands. Legacy
// replacements contain both streams and start indices after the vertices.
func (v *surfaceVisible) validCacheSuffix(state *DrawInstanceViewState, m *Mesh) bool {
	if v.cache == nil {
		return true
	}
	d := v.cache.draws[state]
	if d == nil || m == nil || m.sky == nil || d.mesh != m.sky {
		return false
	}
	if d.cacheSuffixEpoch == 0 {
		return d.replacement == nil || d.first != 0
	}
	id := &m.MeshId
	return id.cacheSuffixEpoch == d.cacheSuffixEpoch && id.cacheSuffixID == m.sky.cacheSuffixID &&
		id.cacheSuffixBytes > 0 && id.vertexBuffer.IsValid() && id.indexBuffer.IsValid() &&
		int(id.vertexCount) == len(m.sky.points) && d.count == id.indexCount && int(d.count) == len(m.sky.indices) &&
		d.first == 0 && d.replacement != nil && d.replacement.buffer.IsValid() && d.replacement.capacity >= 4*int(d.count)
}
