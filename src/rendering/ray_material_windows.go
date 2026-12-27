//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

// Hit records use the same texture tiles, instance lookup and skin palettes
// as Vulkan. DXR shaders index one raw SRV containing the native raster
// vertex and index streams. No host copy of the mesh is required.
type directRayHits struct {
	materials               rayMaterials
	table, texels, geometry d3d12.RayBuffer
	meshes                  map[*d3d12.Mesh]directRayRange
	updates                 []d3d12.RayMeshCopy
	lastRecords             []uint32
	words, repackAfter      int
}

type directRayRange struct {
	offset   int
	revision uint64
}

func (h *directRayHits) close() {
	h.table.Close()
	h.texels.Close()
	h.geometry.Close()
	*h = directRayHits{}
}

func (h *directRayHits) appendRecord(item *rayInstance) uint32 {
	m := item.mesh
	native := m.MeshId.native.(*directMesh).Mesh
	entry, exists := h.meshes[native]
	verts := int(m.MeshId.vertexCount) * int(unsafe.Sizeof(d3d12.Vertex{})/4)
	if !exists {
		entry.offset = h.words
		h.words += verts + int(m.MeshId.indexCount)
	}
	if !exists || entry.revision != m.rayRevision() {
		entry.revision = m.rayRevision()
		h.meshes[native] = entry
		h.updates = append(h.updates, d3d12.RayMeshCopy{Mesh: native, WordOffset: entry.offset})
	}
	return h.materials.appendHit(item, uint64(entry.offset), uint64(entry.offset+verts))
}

func (h *directRayHits) pack(instances []rayInstance) (count, keepMesh, keepTexels int) {
	if h.meshes == nil {
		h.meshes = make(map[*d3d12.Mesh]directRayRange)
	}
	clear(h.updates)
	h.updates = h.updates[:0]
	m := &h.materials
	keepMesh, keepTexels = h.words, len(m.atlas)
	count = m.packWith(instances, h.appendRecord)
	// Reclaim stale meshes or texture revisions after a camera cut without
	// continually repacking a scene whose working set exceeds the budget.
	if h.words > max(64<<20, h.repackAfter) || uint64(len(m.atlas))*4 > max(64<<20, m.repackAfter) {
		clear(h.meshes)
		clear(h.updates)
		h.updates = h.updates[:0]
		h.words, keepMesh, keepTexels = 0, 0, 0
		m.resetAtlas()
		count = m.packWith(instances, h.appendRecord)
		h.repackAfter = h.words + h.words/2
		m.repackAfter = uint64(len(m.atlas)) * 6
	}
	return
}

func (h *directRayHits) upload(b *direct3D, r *rayRenderer, scene *d3d12.RayScene, stats *RayTracingStats) error {
	// Texture writes publish a new snapshot while holding the queue lock.
	// Release it before any driver calls.
	b.writes.Lock()
	h.materials.diffuseOnly = r.settings.GlobalIllumination && !r.settings.Reflections
	n, keepMesh, keepTexels := h.pack(r.instances)
	b.writes.Unlock()
	if n != stats.Instances || n == 0 {
		return errors.New("DXR material table does not match TLAS")
	}
	m := &h.materials
	var err error
	if scene.MeshWords, err = h.geometry.UploadMeshes(b.Device, h.words, keepMesh, h.updates); err != nil {
		return err
	}
	if scene.HitTexels, err = h.texels.Upload(b.Device, m.atlas, keepTexels); err != nil {
		return err
	}
	// Rigid motion changes TLAS transforms but usually leaves this table
	// unchanged. Avoid a GPU copy and a read/write barrier pair in that case.
	first := 0
	if slices.Equal(m.records, h.lastRecords) {
		first = len(m.records)
	} else {
		h.lastRecords = append(h.lastRecords[:0], m.records...)
	}
	if scene.HitData, err = h.table.Upload(b.Device, m.records, first); err != nil {
		return err
	}
	stats.Materials = m.count
	stats.MaterialBytes = m.bytes + uint64(h.words)*4
	return nil
}
