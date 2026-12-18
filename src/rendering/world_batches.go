package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// WorldBatch describes a visible instance group in the last captured view.
// The payload is inspection data, not a count of Vulkan command buffers or
// hardware draws. Shadows, picking, UI and editor overlays are excluded.
type WorldBatch struct {
	Pass          string     `json:"pass"`
	Material      string     `json:"material"`
	Binding       int        `json:"binding"`
	Mesh          string     `json:"mesh"`
	Texture       string     `json:"texture,omitempty"`
	Width         int        `json:"width,omitempty"`
	Height        int        `json:"height,omitempty"`
	Transparent   bool       `json:"transparent"`
	VFX           bool       `json:"vfx,omitempty"`
	GPUCandidates bool       `json:"gpuCandidates,omitempty"`
	Order         *DrawOrder `json:"order,omitempty"`
	Instances     int        `json:"instances"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	// Geometry is read-only. Visibility meshes can be coarser than a
	// streamed draw. GPU-generated particles have no host geometry.
	Models  []matrix.Mat4 `json:"-"`
	Points  []matrix.Vec3 `json:"-"`
	Indices []uint32      `json:"-"`
	Sprites []vfx.Sprite  `json:"-"`
}

// WorldBatches snapshots the renderer's pass and draw order without
// re-sorting editor entities. Limit geometry copied out of captured buffers,
// keeping complete counts even when a group exceeds the sampling budget.
func (d *Drawings) WorldBatches(view *RenderView, sampleLimit int) []WorldBatch {
	d.mutex.RLock()
	defer d.mutex.RUnlock()
	var rows []WorldBatch
	bindings := map[*Material]int{}
	for _, step := range d.plan {
		if step.shadow {
			continue
		}
		pass := &d.renderPassGroups[step.group]
		for i := range pass.draws {
			draw := &pass.draws[i]
			for j := range draw.instanceGroups {
				g := &draw.instanceGroups[j]
				state := g.viewStates[view]
				if g.destroyed || state == nil || !g.MatchesLayer(RenderLayerWorld) || g.Mesh == nil || state.frameData.visibleCount <= 0 {
					continue
				}
				mat := g.MaterialInstance
				if mat == nil {
					mat = draw.material
				}
				if mat == nil {
					continue
				}
				if bindings[mat] == 0 {
					bindings[mat] = len(bindings) + 1
				}
				data := &state.frameData
				b := WorldBatch{Pass: pass.renderPass.construction.Name, Material: mat.Id, Binding: bindings[mat], Mesh: g.Mesh.Key(),
					Transparent: mat.IsTransparent(), Instances: data.visibleCount, VFX: g.spriteBatch, GPUCandidates: g.gpuSprites}
				// Ordered alpha surfaces blend into the opaque pass. The primary
				// color attachment controls blending independently of the pass.
				if attachments := mat.pipelineInfo.ColorBlendAttachments; len(attachments) > 0 && attachments[0].BlendEnable {
					b.Transparent = true
				}
				b.Vertices = int(g.Mesh.MeshId.VertexCount()) * b.Instances
				b.Triangles = int(g.Mesh.MeshId.IndexCount()/3) * b.Instances
				if draw.order != nil {
					o := *draw.order
					b.Order = &o
				}
				if len(mat.Textures) > 0 && mat.Textures[0] != nil {
					t := mat.Textures[0]
					b.Texture, b.Width, b.Height = t.Key, t.Width, t.Height
				}
				// Read the recorded model, since the instance's current transform
				// may already have been updated for another camera or simulation tick.
				if sampleLimit > 0 && !g.gpuSprites && g.static == nil {
					n := min(sampleLimit, b.Instances)
					if g.spriteBatch {
						size := int(unsafe.Sizeof(vfx.Sprite{}))
						n = min(n, len(data.raw)/size)
						b.Sprites = make([]vfx.Sprite, n)
						copy(unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(b.Sprites))), n*size), data.raw)
						sampleLimit -= n
					} else if g.Mesh.sky != nil && g.instanceSize >= int(ShaderBaseDataSize) {
						n = min(n, len(data.raw)/g.instanceSize)
						b.Models = make([]matrix.Mat4, n)
						for k := range b.Models {
							dst := unsafe.Slice((*byte)(unsafe.Pointer(&b.Models[k])), int(ShaderBaseDataSize))
							copy(dst, data.raw[k*g.instanceSize:])
						}
						b.Points, b.Indices = g.Mesh.sky.points, g.Mesh.sky.indices
						sampleLimit -= n
					}
				}
				rows = append(rows, b)
			}
		}
	}
	return rows
}
