/******************************************************************************/
/* gpu_device_mesh.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"log/slog"
	"runtime"
	"weak"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
)

type MeshCleanup struct {
	id     MeshId
	device weak.Pointer[GPUDevice]
}

func (g *GPUDevice) CreateVertexBuffer(verts []Vertex) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	defer tracing.NewRegion("GPUDevice.CreateVertexBuffer").End()
	uploads := meshUploadBatch{device: g}
	defer uploads.close()
	return uploads.vertices(verts, nil, shadowStream{})
}

func (g *GPUDevice) CreateIndexBuffer(indices []uint32) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	defer tracing.NewRegion("GPUDevice.CreateIndexBuffer").End()
	uploads := meshUploadBatch{device: g}
	defer uploads.close()
	return uploads.indices(indices)
}

func (g *GPUDevice) MeshIsReady(mesh Mesh) bool {
	return mesh.MeshId.native != nil || mesh.MeshId.vertexBuffer.IsValid()
}

func (g *GPUDevice) MeshRead(id MeshId) ([]Vertex, []uint32, error) {
	if g.LogicalDevice.backend != nil {
		return nil, nil, errors.New("D3D12 mesh readback is unavailable")
	}
	defer tracing.NewRegion("GPUDevice.MeshRead").End()
	if !id.IsValid() {
		return nil, nil, errors.New("cannot read mesh data from invalid mesh id")
	}
	return g.meshReadImpl(id)
}

// UpdateMeshVertices re-uploads vertex data to an existing mesh's GPU
// buffer. The vertex count must match the original. Use CreateMesh for
// topology changes.
func (g *GPUDevice) UpdateMeshVertices(mesh *Mesh, verts []Vertex) {
	defer tracing.NewRegion("GPUDevice.UpdateMeshVertices").End()
	if len(verts) == 0 || uint32(len(verts)) != mesh.MeshId.vertexCount {
		return
	}
	if g.LogicalDevice.backend != nil {
		g.uploadMesh(mesh, verts, nil)
		return
	}
	if mesh.trackDeformation {
		g.deformUploads.submit(g, []deformUpload{{mesh, verts}})
		return
	}
	if err := g.updateVertexBufferImpl(mesh.MeshId.vertexBuffer, verts); err != nil {
		slog.Error("failed to update mesh vertices", "error", err)
		return
	}
	g.vertexUploadComplete(mesh, verts)
}

func (g *GPUDevice) vertexUploadComplete(mesh *Mesh, verts []Vertex) {
	mesh.captureVertexUpdate(verts)
	mesh.invalidateCacheSuffix()
	if mesh.dynamic {
		if g.rays != nil {
			mesh.rayData.captureDynamic(verts)
		}
		return
	}
	// A formerly shared shadow vertex may split. Keep the allocation
	// until retirement, but use the updated interleaved mesh for depth.
	mesh.MeshId.shadow.offset = 0
	if (g.surfaceInputs.Load() || g.rays != nil && g.rays.foliage) && mesh.sky != nil {
		// The lattice is immutable. A vertex update invalidates its captured
		// attributes and disables that receiver until a full mesh upload.
		mesh.sky.corners = nil
		// A fixed transfer snapshot must also reject a culled donor
		// whose position, UV or paint changed in place.
		mesh.sky.chartVertices = nil
		mesh.sky.chartSource = nil
		mesh.sky.captureUV(verts)
	}
}

// CreateDynamicMesh creates a mesh with a HOST_VISIBLE vertex buffer and
// a DEVICE_LOCAL index buffer. Tracked deformation uses ordered GPU writes.
func (g *GPUDevice) CreateDynamicMesh(mesh *Mesh, verts []Vertex, indices []uint32) {
	if g.LogicalDevice.backend != nil {
		g.uploadMesh(mesh, verts, indices)
		return
	}
	defer tracing.NewRegion("GPUDevice.CreateDynamicMesh").End()
	id := &mesh.MeshId
	id.vertexCount = uint32(len(verts))
	id.indexCount = uint32(len(indices))
	id.vertexBuffer, id.vertexBufferMemory, _ = g.createDynamicVertexBufferImpl(verts)
	id.indexBuffer, id.indexBufferMemory, _ = g.CreateIndexBuffer(indices)
	mesh.resetVertexHistory()
	if g.rays != nil && g.rays.advanced {
		mesh.rayData = g.rayMeshAddresses(id)
		mesh.rayData.captureDynamic(verts)
	}
	mesh.cleanup = runtime.AddCleanup(mesh, func(state MeshCleanup) {
		d := state.device.Value()
		if d == nil {
			return
		}
		d.Painter.scheduleCleanup(func() {
			d.destroyMeshHandle(state.id)
		})
	}, MeshCleanup{mesh.MeshId, weak.Make(g)})
}

// UpdateDynamicMeshVertices writes directly to host-visible memory unless
// prior temporal draws may still be reading these vertices.
func (g *GPUDevice) UpdateDynamicMeshVertices(mesh *Mesh, verts []Vertex) {
	if g.LogicalDevice.backend != nil {
		g.UpdateMeshVertices(mesh, verts)
		return
	}
	defer tracing.NewRegion("GPUDevice.UpdateDynamicMeshVertices").End()
	if len(verts) == 0 || uint32(len(verts)) != mesh.MeshId.vertexCount {
		return
	}
	if mesh.trackDeformation {
		g.deformUploads.submit(g, []deformUpload{{mesh, verts}})
		return
	}
	if err := g.updateDynamicVertexBufferImpl(mesh.MeshId.vertexBufferMemory, verts); err != nil {
		slog.Error("failed to update dynamic vertices", "error", err)
		return
	}
	g.vertexUploadComplete(mesh, verts)
}

func (g *GPUDevice) CreateMesh(mesh *Mesh, verts []Vertex, indices []uint32) {
	uploads := meshUploadBatch{device: g}
	defer uploads.close()
	// A direct replacement can keep the same mesh pointer and vertex
	// count while changing indices. Restore the old surface on failure.
	previous := mesh.sky
	if !mesh.dynamic {
		mesh.setVisibilityGeometry(verts, indices)
	}
	if !g.createMesh(mesh, verts, indices, &uploads) {
		mesh.sky = previous
	}
}

func (g *GPUDevice) uploadMesh(mesh *Mesh, verts []Vertex, indices []uint32) bool {
	if err := g.LogicalDevice.backend.uploadMesh(mesh, verts, indices); err != nil {
		slog.Error("Failed to upload mesh", "mesh", mesh.key, "error", err)
		return false
	} else if (g.surfaceInputs.Load() || g.rays != nil && g.rays.foliage) && !mesh.dynamic && mesh.sky != nil {
		mesh.sky.captureUV(verts)
	}
	return true
}

func (g *GPUDevice) createMesh(mesh *Mesh, verts []Vertex, indices []uint32, uploads *meshUploadBatch) bool {
	if g.LogicalDevice.backend != nil {
		return g.uploadMesh(mesh, verts, indices)
	}
	defer tracing.NewRegion("GPUDevice.CreateMesh").End()
	if (g.surfaceInputs.Load() || g.rays != nil && g.rays.foliage) && mesh.sky != nil {
		mesh.sky.captureUV(verts)
		if g.surfaceInputs.Load() && !mesh.dynamic {
			mesh.sky.captureCorners(verts)
			// A virtual root never supplies the full source. Its original
			// mesh can read the existing, immutable hierarchy input directly.
			if g.chartInputs.Load() && mesh.virtual == nil && mesh.sky.chartSource == nil && len(verts) <= 3*65536 && len(verts) == len(mesh.sky.points) {
				mesh.sky.chartVertices = make([]gpuVertex, len(verts))
				copyGPUVertices(mesh.sky.chartVertices, verts)
			}
		}
	}
	id := &mesh.MeshId
	vNum := uint32(len(verts))
	iNum := uint32(len(indices))
	id.indexCount = iNum
	id.vertexCount = vNum
	id.shadow = shadowLayout{}
	suffix, available := g.cacheVertexSuffix(mesh, verts, indices)
	if mesh.packShadow && useShadowStream() {
		stream := buildShadowStream(verts, indices)
		if len(stream.vertices) > 0 {
			var err error
			id.vertexBuffer, id.vertexBufferMemory, err = uploads.vertices(verts, suffix, stream)
			if err == nil {
				id.shadow = stream.layout(len(verts) + len(suffix))
			}
		}
	}
	var err error
	if id.shadow.offset == 0 {
		id.vertexBuffer, id.vertexBufferMemory, err = uploads.vertices(verts, suffix, shadowStream{})
		if err != nil {
			slog.Error("failed to create mesh vertices", "error", err)
			*id = MeshId{}
			return false
		}
	}
	id.indexBuffer, id.indexBufferMemory, err = uploads.indices(indices)
	if err != nil {
		// The queued vertex copy still references its destination.
		uploads.flush()
		g.DestroyBuffer(id.vertexBuffer)
		g.FreeMemory(id.vertexBufferMemory)
		*id = MeshId{}
		slog.Error("failed to create mesh indices", "error", err)
		return false
	}
	mesh.resetVertexHistory()
	g.publishCacheSuffix(mesh, suffix, available)
	g.static.pages.stats.ShadowVertexBytes += int(id.shadow.bytes)
	if g.rays != nil && g.rays.advanced {
		mesh.rayData = g.rayMeshAddresses(id)
	}
	mesh.cleanup = runtime.AddCleanup(mesh, func(state MeshCleanup) {
		d := state.device.Value()
		if d == nil {
			return
		}
		d.Painter.scheduleCleanup(func() {
			d.destroyMeshHandle(state.id)
		})
	}, MeshCleanup{mesh.MeshId, weak.Make(g)})
	return true
}

func (g *GPUDevice) destroyMeshHandle(handle MeshId) MeshId {
	if handle.native != nil {
		handle.native.Close()
		return MeshId{}
	}
	defer tracing.NewRegion("GPUDevice.DestroyMesh").End()
	g.static.pages.stats.ShadowVertexBytes -= int(handle.shadow.bytes)
	g.LogicalDevice.WaitIdle()
	g.DestroyBuffer(handle.indexBuffer)
	g.LogicalDevice.dbg.remove(handle.indexBuffer.Handle)
	g.FreeMemory(handle.indexBufferMemory)
	g.LogicalDevice.dbg.remove(handle.indexBufferMemory.Handle)
	g.DestroyBuffer(handle.vertexBuffer)
	g.LogicalDevice.dbg.remove(handle.vertexBuffer.Handle)
	g.FreeMemory(handle.vertexBufferMemory)
	g.LogicalDevice.dbg.remove(handle.vertexBufferMemory.Handle)
	g.releaseCacheSuffix(handle)
	return MeshId{}
}
