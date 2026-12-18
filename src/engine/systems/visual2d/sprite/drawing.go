package sprite

import (
	"fmt"
	"slices"
	"sync/atomic"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

var meshID atomic.Uint64

// QuadData bakes the local frame, rather than writing size and pivot into
// the entity transform. Editor picking and bounds use these same vertices.
func QuadData(quad visual2d.Quad, tint matrix.Color) ([]rendering.Vertex, []uint32) {
	verts, indices := rendering.MeshQuadData()
	for i := range verts {
		v := &verts[i]
		v.Position[0] = quad.Center[0] + quad.Size[0]*v.Position[0]
		v.Position[1] = quad.Center[1] + quad.Size[1]*v.Position[1]
		v.UV0[0] = quad.UVs[0] + v.UV0[0]*quad.UVs[2]
		v.UV0[1] = 1 - quad.UVs[1] - (1-v.UV0[1])*quad.UVs[3]
		v.Color = tint
	}
	return verts, indices
}

// NewDrawing binds an existing transform and gives the caller ownership of
// the draw and mesh. The first material slot samples the selected image.
func NewDrawing(host *engine.Host, transform *matrix.Transform, texture *rendering.Texture, quad visual2d.Quad, tint matrix.Color, material string, layer, order int32, id string) (rendering.Drawing, error) {
	if material == "" {
		material = assets.MaterialDefinitionSpriteOrdered
	}
	mat, err := host.MaterialCache().Material(material)
	if err != nil {
		return rendering.Drawing{}, err
	}
	textures := slices.Clone(mat.Textures)
	if len(textures) == 0 {
		return rendering.Drawing{}, fmt.Errorf("sprite material %q requires a texture slot", material)
	}
	textures[0] = texture
	data := shader_data_registry.CreateForShader(mat.Shader)
	switch d := data.(type) {
	case *shader_data_registry.ShaderDataUnlit:
		d.Color = matrix.ColorWhite()
		d.UVs = matrix.Vec4{0, 0, 1, 1}
		if material == assets.MaterialDefinitionSpriteOrdered {
			d.UVs = quad.UVs
		}
	case *rendering.PropertyDrawInstance:
		// Material Studio controls keep their declared defaults. Custom graphs
		// sample the region through UV0 and opt into tint via vertex color.
	default:
		return rendering.Drawing{}, fmt.Errorf("sprite material %q requires an unlit or Material Studio surface", material)
	}
	verts, indices := QuadData(quad, tint)
	mesh := host.MeshCache().Mesh(fmt.Sprintf("sprite:quad:%d", meshID.Add(1)), verts, indices)
	return rendering.Drawing{Material: mat.CreateInstance(textures), Mesh: mesh, ShaderData: data,
		Transform: transform, ViewCuller: &host.Cameras.Primary, SkipShadows: true,
		Order: &rendering.DrawOrder{Layer: layer, Order: order, Entity: id}}, nil
}

// ReleaseDrawing must follow removal of any picking draw sharing the mesh.
func ReleaseDrawing(host *engine.Host, draw rendering.Drawing) {
	if draw.ShaderData != nil {
		draw.ShaderData.Destroy()
	}
	if draw.Mesh != nil {
		// The render thread can still be submitting the last captured frame.
		// Retire the surface and pick groups before freeing their buffers.
		cache, key := host.MeshCache(), draw.Mesh.Key()
		host.RunAfterFrames(2, func() { cache.RemoveMesh(key) })
	}
}
