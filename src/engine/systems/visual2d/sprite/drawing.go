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
	return Geometry([]Part{{Quad: quad, Tint: tint}})
}

// NewDrawing binds an existing transform and gives the caller ownership of
// the draw and mesh. The first material slot samples the selected image.
func NewDrawing(host *engine.Host, transform *matrix.Transform, texture *rendering.Texture, quad visual2d.Quad, tint matrix.Color, material string, layer, order int32, id string) (rendering.Drawing, error) {
	return Part{Quad: quad, Tint: tint}.Drawing(host, transform, texture, material, rendering.DrawOrder{Layer: layer, Order: order, Entity: id})
}

func (part Part) Drawing(host *engine.Host, transform *matrix.Transform, texture *rendering.Texture, material string, order rendering.DrawOrder) (rendering.Drawing, error) {
	verts, indices := Geometry([]Part{part})
	return geometryDrawing(host, transform, texture, material, order, part.Quad.UVs, verts, indices, part.mesh != nil)
}

// GeometryDrawing also accepts batched quads with per-patch atlas clamps.
func GeometryDrawing(host *engine.Host, transform *matrix.Transform, texture *rendering.Texture, material string, order rendering.DrawOrder, uv matrix.Vec4, verts []rendering.Vertex, indices []uint32) (rendering.Drawing, error) {
	return geometryDrawing(host, transform, texture, material, order, uv, verts, indices, false)
}

func geometryDrawing(host *engine.Host, transform *matrix.Transform, texture *rendering.Texture, material string, order rendering.DrawOrder, uv matrix.Vec4, verts []rendering.Vertex, indices []uint32, dynamic bool) (rendering.Drawing, error) {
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
	data := shader_data_registry.CreateForShader(mat.Shader)
	switch d := data.(type) {
	case *shader_data_registry.ShaderDataUnlit:
		d.Color = matrix.ColorWhite()
		d.UVs = matrix.Vec4{0, 0, 1, 1}
	case *shader_data_registry.ShaderDataOrderedSprite:
		d.UVs = uv
	case *rendering.PropertyDrawInstance:
		if source := textures[0]; source != nil && source.Filter != texture.Filter && texture.Key != "" {
			texture, err = host.TextureCache().Texture(texture.Key, source.Filter)
			if err != nil {
				data.Destroy()
				return rendering.Drawing{}, err
			}
		}
		if _, ok := d.Property("spriteLayer"); ok {
			if err := d.SetFloat("spriteLayer", matrix.Float(order.Layer)); err != nil {
				data.Destroy()
				return rendering.Drawing{}, err
			}
		}
	default:
		return rendering.Drawing{}, fmt.Errorf("sprite material %q requires an unlit or Material Studio surface", material)
	}
	textures[0] = texture
	build := host.MeshCache().Mesh
	if dynamic {
		build = host.MeshCache().DynamicMesh
	}
	mesh := build(fmt.Sprintf("sprite:quad:%d", meshID.Add(1)), verts, indices)
	return rendering.Drawing{Material: mat.CreateInstance(textures), Mesh: mesh, ShaderData: data,
		Transform: transform, ViewCuller: &host.Cameras.Primary, SkipShadows: true,
		Order: &order}, nil
}

func Mesh(host *engine.Host, parts []Part) *rendering.Mesh {
	verts, indices := Geometry(parts)
	return host.MeshCache().Mesh(fmt.Sprintf("sprite:quad:%d", meshID.Add(1)), verts, indices)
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
