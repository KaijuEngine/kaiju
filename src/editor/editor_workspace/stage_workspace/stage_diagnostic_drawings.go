package stage_workspace

import (
	"fmt"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

// Diagnostic layers are opt-in. A single set of drawings serves all four
// cameras and is released when the last visible pane turns the layer off.
type stageDiagnosticDrawings struct {
	entities map[*editor_stage_manager.StageEntity]*diagnosticEntity
	slopes   map[slopeKey]*slopeMesh
}

type diagnosticEntity struct {
	seen                     bool
	source, collision, slope rendering.DrawInstance
	surface                  *slopeMesh
}

// Instances with the same scale and orientation share a surface. Translation
// is applied by the entity transform, so moving an instance costs no rebuild.
type slopeKey struct {
	original *rendering.Mesh
	basis    matrix.Mat4
}
type slopeMesh struct {
	mesh *rendering.Mesh
	seen bool
}

func (d *diagnosticEntity) clearSlope() {
	if d.slope != nil {
		d.slope.Destroy()
		d.slope = nil
	}
	d.surface = nil
}

func (d *stageDiagnosticDrawings) sync(w *StageWorkspace, layers rendering.RenderLayerMask) {
	collision := layers&rendering.RenderLayerEditorCollision != 0
	navigation := layers&rendering.RenderLayerEditorNavigation != 0
	if collision || navigation {
		if d.entities == nil {
			d.entities = make(map[*editor_stage_manager.StageEntity]*diagnosticEntity)
			d.slopes = make(map[slopeKey]*slopeMesh)
		}
		for _, e := range w.stageView.Manager().Entities() {
			if e.IsDeleted() || !e.IsActive() {
				continue
			}
			item := d.entities[e]
			if item == nil {
				item = &diagnosticEntity{}
				d.entities[e] = item
			}
			item.seen = true
			if collision {
				item.source, item.collision = data_binding_renderer.SyncCollisionOverlay(w.Host, e, item.source, item.collision)
			}
			if navigation && e.StageData.Mesh != nil {
				d.syncSlope(w, e, item)
			} else if item.surface != nil {
				item.clearSlope()
			}
		}
	}
	for e, item := range d.entities {
		if (!item.seen || !collision) && item.source != nil {
			if item.collision != nil {
				item.collision.Destroy()
			}
			item.source, item.collision = nil, nil
		}
		if !item.seen {
			item.clearSlope()
			delete(d.entities, e)
		}
		item.seen = false
	}
	for key, surface := range d.slopes {
		if !surface.seen {
			if surface.mesh != nil {
				w.Host.MeshCache().RemoveMesh(surface.mesh.Key())
			}
			delete(d.slopes, key)
		}
		surface.seen = false
	}
}

// Stage has no baked navigation asset. Highlight upward surfaces within 45
// degrees of horizontal, without implying reachability. Picking BVHs contain
// only bounds, so use the indexed source mesh for this diagnostic.
func slopeVertices(src []rendering.Vertex, indices []uint32, basis matrix.Mat4) []rendering.Vertex {
	var verts []rendering.Vertex
	for i := 0; i+2 < len(indices); i += 3 {
		ia, ib, ic := indices[i], indices[i+1], indices[i+2]
		if int(max(ia, ib, ic)) >= len(src) {
			continue
		}
		a, b, c := src[ia].Position, src[ib].Position, src[ic].Position
		ab, ac := b.Subtract(a), c.Subtract(a)
		normal := matrix.Vec3Cross(basis.TransformPoint(ab), basis.TransformPoint(ac))
		if normal.Y() <= 0 || normal.Y()*normal.Y() < normal.X()*normal.X()+normal.Z()*normal.Z() {
			continue
		}
		local := matrix.Vec3Cross(ab, ac).Normal()
		offset := local.Scale(.003)
		for _, p := range [3]matrix.Vec3{a, b, c} {
			verts = append(verts, rendering.Vertex{Position: p.Add(offset), Normal: local, Color: matrix.ColorWhite()})
		}
	}
	return verts
}

func (d *stageDiagnosticDrawings) syncSlope(w *StageWorkspace, e *editor_stage_manager.StageEntity, item *diagnosticEntity) {
	basis := e.Transform.WorldMatrix()
	basis[12], basis[13], basis[14] = 0, 0, 0
	key := slopeKey{e.StageData.Mesh, basis}
	surface := d.slopes[key]
	if surface == nil {
		surface = &slopeMesh{}
		d.slopes[key] = surface
		surface.build(w, key)
	}
	surface.seen = true
	if item.surface == surface {
		return
	}
	item.clearSlope()
	item.surface = surface
	if surface.mesh == nil {
		return
	}
	mat, err := w.Host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return
	}
	tex, err := w.Host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		return
	}

	sd := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	sd.Color = matrix.NewColor(.14, .83, .48, 1)
	item.slope = sd
	w.Host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: surface.mesh, ShaderData: sd,
		Transform: &e.Transform, ViewCuller: &w.Host.Cameras.Primary, Layer: rendering.RenderLayerEditorNavigation,
	})
}

func (d *slopeMesh) build(w *StageWorkspace, source slopeKey) {
	key := source.original.Key()
	src, idx, ok := rendering.BuiltInMeshData(key)
	if !ok {
		if !w.Host.AssetDatabase().Exists(kaiju_mesh.ParseMeshRef(key).Asset) {
			return
		}
		mesh, err := kaiju_mesh.ReadMesh(key, w.Host)
		if err != nil {
			return
		}
		src, idx = mesh.Verts, mesh.Indexes
	}
	verts := slopeVertices(src, idx, source.basis)
	if len(verts) == 0 {
		return
	}
	indices := make([]uint32, len(verts))
	for i := range indices {
		indices[i] = uint32(i)
	}
	d.mesh = w.Host.MeshCache().Mesh(fmt.Sprintf("stage-slope-%p", d), verts, indices)
}
