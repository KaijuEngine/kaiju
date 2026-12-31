/******************************************************************************/
/* mesh_cache.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/json"
	"log/slog"
	"sync"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type MeshCache struct {
	device           *GPUDevice
	assetDatabase    assets.Database
	meshes           map[string]*Mesh
	pendingMeshes    []*Mesh
	pendingFree      []retiredMesh
	instances        []weak.Pointer[Mesh]
	geometrySettings vg.Settings
	probeTriangles   int
	refresh          map[*Mesh]*Mesh
	mutex            sync.Mutex
}

func NewMeshCache(device *GPUDevice, assetDatabase assets.Database) MeshCache {
	return MeshCache{
		device:           device,
		geometrySettings: vg.DefaultSettings(),
		assetDatabase:    assetDatabase,
		meshes:           make(map[string]*Mesh),
		pendingMeshes:    make([]*Mesh, 0),
		mutex:            sync.Mutex{},
	}
}

// Try to add the mesh to the cache, if it already exists,
// return the existing mesh
func (m *MeshCache) AddMesh(mesh *Mesh) *Mesh {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if found, ok := m.meshes[mesh.key]; !ok {
		m.pendingMeshes = append(m.pendingMeshes, mesh)
		m.meshes[mesh.key] = mesh
		return mesh
	} else {
		return found
	}
}

func (m *MeshCache) FindMesh(key string) (*Mesh, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if mesh, ok := m.meshes[key]; ok {
		return mesh, true
	} else {
		return nil, false
	}
}

// RemoveMesh evicts a mesh from the cache and reclaims its GPU memory. The
// mesh handle (if it has already been created) is queued into pendingFree so
// ProcessPending destroys it on the next frame, and any still-queued creation
// for the mesh is dropped so an evicted mesh is never created after removal.
// Callers must ensure no live Drawing still references the mesh.
func (m *MeshCache) RemoveMesh(key string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	mesh, ok := m.meshes[key]
	if !ok {
		return
	}
	if m.probeTriangles > 0 {
		for depth := 1; depth <= probeLevels; depth++ {
			k := probeMeshKey(key, depth)
			if variant := m.meshes[k]; variant != nil {
				m.probeTriangles -= len(variant.sky.indices) / 3
				m.release(variant)
				m.removePendingMeshLocked(variant)
				delete(m.meshes, k)
			}
		}
	}
	m.release(mesh)
	delete(m.refresh, mesh)
	m.removePendingMeshLocked(mesh)
	delete(m.meshes, key)
}

// removePendingMeshLocked drops any queued creation referencing the given mesh
// so a mesh that is evicted before its deferred creation runs is not created
// after removal.
func (m *MeshCache) removePendingMeshLocked(mesh *Mesh) {
	for i := 0; i < len(m.pendingMeshes); {
		if m.pendingMeshes[i] == mesh {
			m.pendingMeshes = klib.RemoveUnordered(m.pendingMeshes, i)
		} else {
			i++
		}
	}
}

func (m *MeshCache) Mesh(key string, verts []Vertex, indexes []uint32) *Mesh {
	defer tracing.NewRegion("MeshCache.Mesh").End()
	return m.MeshWithGeometry(key, verts, indexes, nil)
}

// MeshWithGeometry uploads just the pinned coarse cut. All instances and
// render views of this mesh share its immutable hierarchy and resident pages.
func (m *MeshCache) MeshWithGeometry(key string, verts []Vertex, indexes []uint32, h *vg.Hierarchy) *Mesh {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if mesh, ok := m.meshes[key]; ok {
		return mesh
	}
	mesh := prepareGeometryMesh(key, verts, indexes, h)
	m.meshes[key] = mesh
	m.pendingMeshes = append(m.pendingMeshes, mesh)
	return mesh
}

func (m *MeshCache) LoadGeometrySettings() {
	if m.assetDatabase == nil || !m.assetDatabase.Exists(vg.SettingsKey) {
		return
	}
	s := vg.DefaultSettings()
	data, err := m.assetDatabase.Read(vg.SettingsKey)
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		slog.Warn("Invalid Virtualized Geometry settings", "error", err)
		return
	}
	m.SetGeometrySettings(s)
}

func (m *MeshCache) SetGeometrySettings(s vg.Settings) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.geometrySettings = s.Normalized()
}

func (m *MeshCache) GeometrySettings() vg.Settings {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.geometrySettings
}

// Keep the Mesh pointer used by drawings. Replace its buffers only on the
// render thread, at the same boundary as other pending mesh uploads.
func (m *MeshCache) SetVirtualizedGeometry(key string, verts []Vertex, indexes []uint32, h *vg.Hierarchy) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	mesh := m.meshes[key]
	if mesh == nil || mesh.dynamic {
		return
	}
	if m.refresh == nil {
		m.refresh = make(map[*Mesh]*Mesh)
	}
	m.refresh[mesh] = prepareGeometryMesh(key, verts, indexes, h)
}

// An update can retire a mesh after the renderer captured its final UI run.
// Invalidate that run's mesh on the render thread before freeing the buffers.
// A hot refresh may already have replaced the contents at the same address.
type retiredMesh struct {
	MeshId
	mesh *Mesh
}

func (r retiredMesh) invalidate() {
	if r.mesh.MeshId.vertexBuffer == r.vertexBuffer && r.mesh.MeshId.native == r.native {
		r.mesh.MeshId = MeshId{}
	}
}

func (m *MeshCache) release(mesh *Mesh) {
	if mesh.MeshId.IsValid() {
		mesh.cleanup.Stop()
		m.pendingFree = append(m.pendingFree, retiredMesh{mesh.MeshId, mesh})
	}
	if mesh.virtual != nil && mesh.virtual.original != nil {
		m.release(mesh.virtual.original)
	}
}

// DynamicMesh creates or retrieves a mesh backed by a HOST_VISIBLE vertex
// buffer, suitable for frequent CPU updates without GPU synchronization.
func (m *MeshCache) DynamicMesh(key string, verts []Vertex, indexes []uint32) *Mesh {
	defer tracing.NewRegion("MeshCache.DynamicMesh").End()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if mesh, ok := m.meshes[key]; ok {
		return mesh
	}
	mesh := NewDynamicMesh(key, verts, indexes)
	m.pendingMeshes = append(m.pendingMeshes, mesh)
	m.meshes[key] = mesh
	return mesh
}

// UpdateMeshVertices queues a vertex data re-upload for an existing mesh.
// The vertex count must match the original. The update is processed in
// the next CreatePending call alongside new mesh creations.
func (m *MeshCache) UpdateMeshVertices(key string, verts []Vertex) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if mesh, ok := m.meshes[key]; ok {
		if mesh.virtual != nil {
			if !mesh.virtual.ensureSource() || len(verts) != len(mesh.virtual.vertices) {
				return
			}
			if m.refresh == nil {
				m.refresh = make(map[*Mesh]*Mesh)
			}
			m.refresh[mesh] = NewMesh(key, append([]Vertex(nil), verts...), mesh.virtual.indices)
			return
		}
		mesh.SetPendingVertices(verts)
		if mesh.IsReady() {
			m.pendingMeshes = append(m.pendingMeshes, mesh)
		}
	}
}

func (m *MeshCache) ProcessPending() {
	defer tracing.NewRegion("MeshCache.CreatePending").End()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for mesh, next := range m.refresh {
		m.release(mesh)
		m.removePendingMeshLocked(mesh)
		// Buffer creation advances this generation on the retained pointer.
		next.topologyRevision = mesh.topologyRevision
		if m.device != nil && m.device.rays != nil {
			// Hot reload retains the mesh pointer and Vulkan can recycle both
			// buffer handles. Keep old acceleration keys distinct.
			next.geometryRevision = mesh.geometryRevision + 1
		}
		*mesh = *next
		m.pendingMeshes = append(m.pendingMeshes, mesh)
	}
	clear(m.refresh)
	for _, old := range m.pendingFree {
		old.invalidate()
		m.device.destroyMeshHandle(old.MeshId)
	}
	clear(m.pendingFree)
	m.pendingFree = klib.WipeSlice(m.pendingFree)
	uploads := meshUploadBatch{device: m.device, target: meshStagingSize(m.pendingMeshes)}
	for _, mesh := range m.pendingMeshes {
		if mesh.HasMorphs() && mesh.morph.queued {
			mesh.morph.queued = false
			if !mesh.IsReady() {
				mesh.delayedCreate(m.device, &uploads)
			}
			if !mesh.IsReady() {
				continue
			}
			if mesh.MeshId.morph != nil {
				q := &m.device.deformUploads
				q.pending = append(q.pending, deformUpload{mesh: mesh})
				continue
			}
			src := mesh.character.source
			verts, err := BlendMorphs(src.base, src.targets, mesh.morph.weights)
			if err != nil {
				slog.Error("failed to blend mesh", "error", err)
				continue
			}
			mesh.SetPendingVertices(verts)
		}
		if mesh.trackDeformation && mesh.IsReady() && len(mesh.pendingVerts) > 0 && len(mesh.pendingVerts) == int(mesh.MeshId.vertexCount) && m.device.LogicalDevice.backend == nil {
			q := &m.device.deformUploads
			q.pending = append(q.pending, deformUpload{mesh, mesh.pendingVerts})
			mesh.clearPendingVertices()
			continue
		}
		mesh.delayedCreate(m.device, &uploads)
	}
	uploads.close()
	if m.device != nil && len(m.device.deformUploads.pending) != 0 {
		q := &m.device.deformUploads
		q.submit(m.device, q.pending)
		clear(q.pending)
		q.pending = q.pending[:0]
	}
	m.pendingMeshes = klib.WipeSlice(m.pendingMeshes)
}

func (m *MeshCache) Destroy() {
	m.pendingMeshes = klib.WipeSlice(m.pendingMeshes)
	m.probeTriangles = 0
	for _, p := range m.instances {
		if mesh := p.Value(); mesh != nil {
			m.release(mesh)
		}
	}
	m.instances = nil
	for _, mesh := range m.meshes {
		m.release(mesh)
	}
	for _, old := range m.pendingFree {
		old.invalidate()
		m.device.destroyMeshHandle(old.MeshId)
	}
	m.pendingFree = nil
	clear(m.refresh)
	if m.device != nil {
		m.device.geometry.destroy(m.device)
		if c := &m.device.static; c.shader != nil {
			c.casters.destroy(m.device)
			if c.pages.shader != nil {
				c.pages.arena.destroy(m.device)
				m.device.destroyShaderHandleImpl(c.pages.shader.RenderId)
				if c.pages.compactShader != nil {
					m.device.destroyShaderHandleImpl(c.pages.compactShader.RenderId)
				}
			}
			m.device.destroyShaderHandleImpl(c.shader.RenderId)
			*c = staticInstanceCompute{}
		}
	}
	m.meshes = make(map[string]*Mesh)
}
