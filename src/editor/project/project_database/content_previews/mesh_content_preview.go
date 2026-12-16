/******************************************************************************/
/* mesh_content_preview.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_previews

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func (p *ContentPreviewer) renderMesh(id string) {
	defer tracing.NewRegion("ContentPreviewer.renderMesh").End()
	set, err := readMeshSet(id, p.ed)
	if err != nil {
		slog.Error("failed to generate a preview for mesh", "id", id, "error", err)
		p.completeProc()
		return
	}
	host := p.ed.Host()
	adjustMeshSetColorAndLocation(p.cam, &set)
	verts, indices := previewGeometry(set.Meshes)
	if len(indices) == 0 {
		slog.Error("failed to generate a preview for mesh with no drawable submeshes", "id", id)
		p.completeProc()
		return
	}
	mesh := rendering.NewMesh("tmp_"+id, verts, indices)
	sd := shader_data_registry.Create(p.mat.Shader.DrawInstanceDataName())
	sd.(*shader_data_registry.ShaderDataEdThumbPreviewMesh).SetCamera(p.cam.View(), p.cam.Projection())
	host.Drawings.AddDrawing(rendering.Drawing{Material: p.mat, Mesh: mesh, ShaderData: sd})
	host.RunBeforeRender(func() {
		mesh.DelayedCreate(host.Window.GpuInstance.PrimaryDevice())
		p.readRenderPassAfterNextRender(host, id, sd)
	})
}

// Thumbnail parts share the same camera, transform and material. Submit one
// drawing instead of allocating GPU buffers and waiting on fences per part.
func previewGeometry(parts []kaiju_mesh.KaijuMesh) ([]rendering.Vertex, []uint32) {
	if len(parts) == 1 && len(parts[0].Verts) > 0 {
		return parts[0].Verts, parts[0].Indexes
	}
	nv, ni := 0, 0
	for i := range parts {
		nv += len(parts[i].Verts)
		ni += len(parts[i].Indexes)
	}
	verts := make([]rendering.Vertex, 0, nv)
	indices := make([]uint32, 0, ni)
	for i := range parts {
		part := &parts[i]
		if len(part.Verts) == 0 || len(part.Indexes) == 0 {
			continue
		}
		base := uint32(len(verts))
		verts = append(verts, part.Verts...)
		for _, index := range part.Indexes {
			indices = append(indices, base+index)
		}
	}
	return verts, indices
}

func readMeshSet(id string, ed EditorInterface) (kaiju_mesh.KaijuMeshSet, error) {
	defer tracing.NewRegion("content_previews.readMeshSet").End()
	ref := kaiju_mesh.ParseMeshRef(id)
	cc, err := ed.Cache().Read(ref.Asset)
	if err != nil {
		return kaiju_mesh.KaijuMeshSet{}, err
	}
	if cc.Config.Type != (content_database.Mesh{}).TypeName() {
		return kaiju_mesh.KaijuMeshSet{},
			fmt.Errorf("can't generate a mesh preview image for content, the provided id '%s' is not a mesh", id)
	}
	data, err := ed.ProjectFileSystem().ReadFile(cc.ContentPath())
	if err != nil {
		return kaiju_mesh.KaijuMeshSet{}, err
	}
	set, err := kaiju_mesh.DeserializeSet(data)
	if err != nil {
		return kaiju_mesh.KaijuMeshSet{}, err
	}
	if ref.Key == "" {
		return set, nil
	}
	mesh, ok := set.MeshByKey(ref.Key)
	if !ok {
		return kaiju_mesh.KaijuMeshSet{}, fmt.Errorf("mesh %q not found in %q", ref.Key, ref.Asset)
	}
	return kaiju_mesh.KaijuMeshSet{Name: set.Name, Meshes: []kaiju_mesh.KaijuMesh{mesh}}, nil
}

func adjustMeshColorAndLocation(cam cameras.Camera, km *kaiju_mesh.KaijuMesh) {
	defer tracing.NewRegion("content_previews.adjustMeshColorAndLocation").End()
	set := kaiju_mesh.KaijuMeshSet{Meshes: []kaiju_mesh.KaijuMesh{*km}}
	adjustMeshSetColorAndLocation(cam, &set)
	if len(set.Meshes) > 0 {
		*km = set.Meshes[0]
	}
}

func adjustMeshSetColorAndLocation(cam cameras.Camera, set *kaiju_mesh.KaijuMeshSet) {
	defer tracing.NewRegion("content_previews.adjustMeshSetColorAndLocation").End()
	pointCount := 0
	for meshIndex := range set.Meshes {
		pointCount += len(set.Meshes[meshIndex].Verts)
	}
	if pointCount == 0 {
		return
	}
	points := make([]matrix.Vec3, 0, pointCount)
	center := matrix.Vec3Zero()
	for meshIndex := range set.Meshes {
		km := &set.Meshes[meshIndex]
		for vertIndex := range km.Verts {
			km.Verts[vertIndex].Color = matrix.ColorSlateGrey()
			points = append(points, km.Verts[vertIndex].Position)
			center.AddAssign(km.Verts[vertIndex].Position)
		}
	}
	center = center.Shrink(matrix.Float(len(points)))
	centerOffset := center.Negative()
	for i := range points {
		points[i].AddAssign(centerOffset)
	}
	box := geometry.AABBFromPoints(points)
	previewOffset := cam.Position()
	previewOffset.AddAssign(cam.Forward().Scale(box.Size().Length() * 1.35))
	for meshIndex := range set.Meshes {
		km := &set.Meshes[meshIndex]
		for vertIndex := range km.Verts {
			km.Verts[vertIndex].Position.AddAssign(centerOffset)
			km.Verts[vertIndex].Position.AddAssign(previewOffset)
		}
	}
}
