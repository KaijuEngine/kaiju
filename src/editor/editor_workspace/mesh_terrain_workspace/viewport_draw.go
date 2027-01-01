// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"cmp"
	"fmt"
	"slices"
	"sync/atomic"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Only topology changes need a new index buffer. Brush updates reuse the
// engine's streaming vertex upload, independent of the published mesh cache.
type previewDrawing struct {
	pages         []string
	data          rendering.DrawInstance
	material, key string
	indices       []uint32
	size          int
}

var nextPreviewMesh atomic.Uint64

func (d *previewDrawing) clear(h *engine.Host) {
	if d.data == nil {
		return
	}
	d.data.Destroy()
	// A render snapshot may still reference this mesh until the next swap.
	cache, key := h.MeshCache(), d.key
	pages, texCache := d.pages, h.TextureCache()
	h.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
		cache.RemoveMesh(key)
		for _, page := range pages {
			texCache.ForceRemoveTexture(page, textures.TextureFilterLinear)
		}
	})
	*d = previewDrawing{}
}

func terrainMaterial(h *engine.Host, id string) (*rendering.Material, rendering.DrawInstance, error) {
	checker := id == inspectorChecker
	if checker {
		id = assets.MaterialDefinitionUnlit
	}
	mat, err := h.MaterialCache().Material(id)
	if err != nil {
		return nil, nil, err
	}
	if id == assets.MaterialDefinitionEdTransformWire {
		return mat, shader_data_registry.Create("ed_transform_wire"), nil
	}
	tex := mat.Textures
	if checker {
		t, ok := h.TextureCache().Find(inspectorChecker, textures.TextureFilterNearest)
		if !ok {
			t, err = h.TextureCache().InsertRawTexture(inspectorChecker, []byte{56, 56, 56, 255, 207, 207, 207, 255, 207, 207, 207, 255, 56, 56, 56, 255}, 2, 2, textures.TextureFilterNearest)
			if err != nil {
				return nil, nil, err
			}
		}
		tex = []*rendering.Texture{t}
	}
	if len(tex) == 0 {
		white, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
		if err != nil {
			return nil, nil, err
		}
		tex = []*rendering.Texture{white}
	}
	mat = mat.CreateInstance(tex)
	data := shader_data_registry.CreateForShader(mat.Shader)
	if checker {
		// A preview material bypasses the editor's property-default pass.
		// Set the full texture region before the shader scales UV0.
		if unlit, ok := data.(*shader_data_registry.ShaderDataUnlit); ok {
			unlit.UVs = matrix.Vec4{0, 0, 1, 1}
		}
	}
	if data == nil || data.SkinningHeader() != nil {
		return nil, nil, localization.Errorf("terrain needs a static material, got %q", id)
	}
	return mat, data, nil
}

func (d *previewDrawing) upload(h *engine.Host, vertices []rendering.Vertex, indices []uint32, material string) error {
	if len(indices) == 0 {
		d.clear(h)
		return nil
	}
	if d.material == material && len(vertices) == d.size && slices.Equal(indices, d.indices) {
		h.MeshCache().UpdateMeshVertices(d.key, vertices)
		d.data.Activate()
		return nil
	}
	mat, data, err := terrainMaterial(h, material)
	if err != nil {
		return err
	}
	d.clear(h)
	d.material, d.data = material, data
	d.indices, d.size = slices.Clone(indices), len(vertices)
	d.key = fmt.Sprintf("mesh-terrain-%d", nextPreviewMesh.Add(1))
	mesh := h.MeshCache().DynamicMesh(d.key, vertices, d.indices)
	h.Drawings.AddDrawing(rendering.Drawing{
		Material: mat, Mesh: mesh, ShaderData: data, Layer: rendering.RenderLayerTerrainPreview, SkipShadows: true,
	})
	return nil
}

func (v *terrainViewport) surfaceMode() displayMode {
	mode := v.mode
	if mode == shaded && v.shadingTool == "" {
		switch v.w.op.Tool {
		case "paint", "paintSmooth", "paintErase":
			if v.w.op.Brush.PaintView == "original" {
				return shaded
			}
			mode = mask
		case "vertexPaint":
			switch v.w.op.Brush.PaintView {
			case "original":
				return shaded
			case "lit":
				return diffuse
			}
			mode = paint
		case "split", "resection":
			mode = sections
		}
	}
	return mode
}

func (v *terrainViewport) weightChannel() string {
	m := &v.w.previewSession().Mesh
	for _, key := range []string{v.channel, v.w.op.Channel, v.w.op.Mask} {
		if _, ok := m.Weights[key]; ok {
			return key
		}
	}
	if v.mode == mask {
		var first string
		for key := range m.Weights {
			if first == "" || key < first {
				first = key
			}
		}
		return first
	}
	return ""
}

func (v *terrainViewport) showSurface(preview *mesh_terrain.Mesh) {
	s, mode := v.w.previewSession(), v.surfaceMode()
	if mode == shaded || mode == wireframe {
		v.showWater(s.Mesh.Water)
	} else {
		v.showWater(nil)
	}
	material := assets.MaterialDefinitionBasic
	switch mode {
	case shaded:
		material = cmp.Or(s.Doc.Material, assets.MaterialDefinitionPBROpaque)
		if s.Doc.OutputChannels != "" {
			compiled, err := s.Doc.BuildProfile().PrepareColors(*preview)
			if err != nil {
				v.w.status(v.w.terrainDiagnostic(err))
			} else {
				preview = &compiled
			}
		}
	case diffuse, grey, soft, normals, paint:
		material = assets.MaterialDefinitionUnlit
	}
	v.view.SetViewMode(rendering.RenderViewModeNormal)
	if mode == wireframe {
		v.view.SetViewMode(rendering.RenderViewModeWireframe)
	}
	verts, indices := previewGeometry(preview, mode, v.weightChannel())
	if v.w.op.Tool == "inspect" && mode == shaded {
		verts, indices, material = v.diagnostics.surface(preview, verts, indices, material)
	}
	if mode == mask && v.mode == shaded {
		if v.w.op.Brush.PaintView == "colorOnly" {
			material = assets.MaterialDefinitionUnlit
		} else if v.w.op.Brush.FlatShading {
			verts, indices = flatPaintPreview(verts, indices)
		}
	}
	if err := v.surface.upload(v.w.Host, verts, indices, material); err != nil {
		// Keep invalid asset references visible to the artist while preserving
		// access to the shape and the tools needed to repair the document.
		v.w.status(v.w.terrainDiagnostic(err))
		if err := v.surface.upload(v.w.Host, verts, indices, assets.MaterialDefinitionBasic); err != nil {
			v.surface.clear(v.w.Host)
		}
	}
}

func (v *terrainViewport) showWater(bodies []mesh_terrain.WaterSurface) {
	h := v.w.Host
	for len(v.waters) > len(bodies) {
		i := len(v.waters) - 1
		v.waters[i].clear(h)
		v.waters = v.waters[:i]
	}
	for i := range bodies {
		if i == len(v.waters) {
			v.waters = append(v.waters, previewDrawing{})
		}
		b := &bodies[i]
		if err := v.waters[i].upload(h, publish.Vertices(&b.Mesh), b.Mesh.Indices, cmp.Or(b.Material, assets.MaterialDefinitionPBROpaque)); err != nil {
			v.waters[i].clear(h)
			v.w.status(v.w.terrainDiagnostic(err))
		}
	}
}

func previewGeometry(m *mesh_terrain.Mesh, mode displayMode, channel string) ([]rendering.Vertex, []uint32) {
	verts := publish.Vertices(m)
	switch mode {
	case wireframe:
		// A dark paint channel can make edges disappear into the backdrop.
		// Use a common light tint, keeping the shading cues for orientation.
		for i := range verts {
			verts[i].Color = matrix.Color{.47, .79, .97, 1}
		}
	case diffuse, grey, soft, normals:
		// The unlit shader preserves the diagnostic colors across camera
		// angles. Keep the same grazing light as the material preview.
		sun := terrainSun()
		for i := range verts {
			v := &verts[i]
			n := v.Normal
			dot := float32(n.Dot(sun))
			value := .09 + .78*max(dot, 0)
			switch mode {
			case diffuse:
				v.Color = matrix.Color{v.Color[0] * value, v.Color[1] * value, v.Color[2] * value, 1}
			case grey:
				v.Color = matrix.Color{value, value, value, 1}
			case soft:
				// Wrap the key around the terminator and fill from the sky.
				key, sky := .5+.5*dot, .5+.5*float32(n[1])
				v.Color = matrix.Color{.04 + .55*key + .08*sky, .05 + .44*key + .12*sky, .07 + .34*key + .19*sky, 1}
			case normals:
				v.Color = matrix.Color{.5 + .5*float32(n[0]), .5 + .5*float32(n[1]), .5 + .5*float32(n[2]), 1}
			}
		}
	case mask:
		weights := m.Weights[channel]
		for i := range verts {
			t := float32(0)
			if i < len(weights) {
				t = float32(matrix.Clamp(weights[i], 0, 1))
			}
			verts[i].Color = matrix.Color{.035 + .84*t*t, .06 + .65*t, .16 + .42*t*(1-t), 1}
		}
	case paint:
		// The alpha component is paint data, not visibility.
		for i := range verts {
			verts[i].Color[3] = 1
		}
	case sections:
		// A seam can share vertices. Assign colors per section without
		// splitting vertices in the author's mesh.
		palette := [...]matrix.Color{
			{.14, .57, .58, 1}, {.85, .44, .13, 1}, {.29, .42, .84, 1}, {.8, .24, .33, 1},
			{.4, .68, .2, 1}, {.52, .25, .81, 1}, {.82, .68, .18, 1},
		}
		type key struct {
			vertex  uint32
			section int
		}
		seen := make(map[key]uint32, len(verts))
		out := make([]rendering.Vertex, 0, len(verts))
		idx := make([]uint32, len(m.Indices))
		for i, id := range m.Indices {
			part := 0
			if i/3 < len(m.Sections) {
				part = m.Sections[i/3]
			}
			k := key{id, part}
			n, ok := seen[k]
			if !ok {
				n = uint32(len(out))
				seen[k] = n
				vertex := verts[id]
				vertex.Color = palette[uint(part)%uint(len(palette))]
				out = append(out, vertex)
			}
			idx[i] = n
		}
		return out, idx
	}
	return verts, m.Indices
}

func (v *terrainViewport) clearPlants() {
	for _, data := range v.plants {
		data.Destroy()
	}
	v.plants = nil
	v.plantVisible = nil
}

func (v *terrainViewport) showPlants() {
	v.clearPlants()
	h, s := v.w.Host, v.w.previewSession()
	if len(s.Placements) == 0 || v.mode != shaded {
		return
	}
	v.plantVisible = make([]bool, len(s.Doc.Foliage))
	for i := range s.Doc.Foliage {
		v.plantVisible[i] = plantMainPass(h, &s.Doc.Foliage[i])
	}
	models := v.plantModels(s, v.plantVisible)
	doc := authoring.Document{Files: v.w.ed.ProjectFileSystem(), Cache: v.w.ed.Cache()}
	for i, group := range models {
		if len(group) == 0 {
			continue
		}
		species := s.Doc.Foliage[i]
		mesh, err := doc.PreviewMesh(h.MeshCache(), species.Mesh)
		if err != nil {
			v.w.status(v.w.terrainDiagnostic(err))
			continue
		}
		id, err := doc.TerrainMaterial(species.Material)
		if err != nil {
			v.w.status(v.w.terrainDiagnostic(err))
			continue
		}
		mat, data, err := terrainMaterial(h, id)
		if err != nil {
			v.w.status(v.w.terrainDiagnostic(err))
			continue
		}
		draw := rendering.Drawing{Mesh: mesh, Material: mat, ShaderData: data, Layer: rendering.RenderLayerTerrainPreview, SkipShadows: true}
		if !mat.IsTransparent() && data.InstanceBoundDataSize() == 0 {
			draw.Static, _ = rendering.NewStaticInstances(mesh, group)
		}
		if draw.Static != nil {
			h.Drawings.AddDrawing(draw)
			v.plants = append(v.plants, data)
			continue
		}
		// Per-placement selection preserves refinable virtualized foliage.
		for j, model := range group {
			if j > 0 {
				draw.ShaderData = shader_data_registry.CreateForShader(mat.Shader)
			}
			draw.ShaderData.SetModel(model)
			h.Drawings.AddDrawing(draw)
			v.plants = append(v.plants, draw.ShaderData)
		}
	}
}
