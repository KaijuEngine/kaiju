package motion

import (
	"errors"
	"fmt"
	"sync/atomic"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Each canvas occupies one contiguous range of the ordered UI pass. A batch
// changes only when its sampler or blend pipeline changes, or the mesh fills.
var canvasSequence atomic.Uint64

const batchTriangles = 2048

type gpuRenderer struct {
	host      *engine.Host
	view      *rendering.RenderView
	id        uint64
	batches   []gpuBatch
	materials [Multiply + 1]*rendering.Material
	white     *rendering.Texture
}

type gpuBatch struct {
	vertices []rendering.Vertex
	used     int
	mesh     *rendering.Mesh
	material *rendering.Material
	instance *gpuInstance
}

type gpuInstance struct {
	rendering.ShaderDataBase
	placement rendering.UIPaintPlacement
}

func (i *gpuInstance) Size() int                                    { return int(rendering.ShaderBaseDataSize) }
func (i *gpuInstance) UIPaintPlacement() rendering.UIPaintPlacement { return i.placement }

// Keep this packing in sync with motion.vert. The standard mesh attributes
// carry per-primitive data so unlike shapes and gradients can share a batch.
func packVertex(dst *rendering.Vertex, v vertex, p *ink) {
	dst.Position = matrix.Vec3{v.pos[0], v.pos[1], v.coverage}
	dst.Normal = matrix.Vec3{matrix.Float(p.kind), matrix.Float(p.gradient), matrix.Float(p.blend)}
	dst.Tangent = matrix.Vec4{matrix.Float(p.b[0]), matrix.Float(p.b[1]), matrix.Float(p.b[2]), matrix.Float(p.b[3])}
	dst.UV0 = v.uv
	dst.Color = p.a
	dst.JointWeights = matrix.Vec4{p.half[0], p.half[1], p.radius, p.stroke}
	dst.MorphTarget = matrix.Vec3{v.grad[0], v.grad[1], p.blur}
}

func batchLength(tris []triangle) int {
	first := &tris[0].ink
	n := 1
	for n < min(len(tris), batchTriangles) && tris[n].ink.tex == first.tex && tris[n].ink.blend == first.blend {
		n++
	}
	return n
}

// The index pattern is immutable. Zero unused vertices when a shorter run
// replaces a longer one so that its tail consists of degenerate triangles.
func (b *gpuBatch) write(tris []triangle) bool {
	n := 3 * len(tris)
	dirty := n != b.used
	for j := range tris {
		t := &tris[j]
		for k := range t.v {
			dst := &b.vertices[j*3+k]
			if dirty {
				packVertex(dst, t.v[k], &t.ink)
			} else {
				var next rendering.Vertex
				packVertex(&next, t.v[k], &t.ink)
				if *dst != next {
					*dst, dirty = next, true
				}
			}
		}
	}
	if n < b.used {
		clear(b.vertices[n:b.used])
	}
	b.used = n
	return dirty
}

func (b *gpuBatch) release(cache *rendering.MeshCache) {
	if b.instance != nil {
		b.instance.Destroy()
		cache.RemoveMesh(b.mesh.Key())
		*b = gpuBatch{}
	}
}

func (g *gpuRenderer) close() {
	for i := range g.batches {
		g.batches[i].release(g.host.MeshCache())
	}
	*g = gpuRenderer{}
}

func (g *gpuRenderer) prepare(tris []triangle) error {
	names := [...]string{Normal: assets.MaterialDefinitionMotion, Additive: assets.MaterialDefinitionMotionAdditive, Multiply: assets.MaterialDefinitionMotionMultiply}
	// Resolve all resources before changing visible batches.
	for i := range tris {
		p := &tris[i].ink
		if p.blend < Normal || p.blend > Multiply {
			return fmt.Errorf("motion: unknown blend mode %d", p.blend)
		}
		if g.materials[p.blend] == nil {
			mat, err := g.host.MaterialCache().Material(names[p.blend])
			if err != nil {
				return err
			}
			g.materials[p.blend] = mat
		}
		if p.tex == nil && g.white == nil {
			white, err := g.host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
			if err != nil {
				return err
			}
			g.white = white
		}
	}
	return nil
}

func (g *gpuRenderer) draw(h *engine.Host, tris []triangle) error {
	return g.drawTo(h, nil, h.Window.Width(), h.Window.Height(), tris)
}

func (g *gpuRenderer) drawTo(h *engine.Host, view *rendering.RenderView, width, height int, tris []triangle) error {
	if !h.HasRenderer() {
		return errors.New("motion: drawing requires a rendering host")
	}
	if g.host != h || g.view != view {
		g.close()
		g.host, g.view, g.id = h, view, canvasSequence.Add(1)
	}
	if err := g.prepare(tris); err != nil {
		return err
	}
	model := matrix.Mat4Identity()
	model.Translate(matrix.Vec3{-matrix.Float(width) * .5, matrix.Float(height) * .5, 0})
	used := 0
	for len(tris) > 0 {
		if used == len(g.batches) {
			g.batches = append(g.batches, gpuBatch{})
		}
		n := batchLength(tris)
		g.submit(used, tris[:n], model)
		tris = tris[n:]
		used++
	}
	for i := used; i < len(g.batches); i++ {
		g.batches[i].instance.Deactivate()
	}
	return nil
}

func (g *gpuRenderer) submit(slot int, tris []triangle, model matrix.Mat4) {
	cache := g.host.MeshCache()
	b := &g.batches[slot]
	if len(b.vertices) < 3*len(tris) {
		b.release(cache)
		// Round up geometrically. A two-triangle image between vector runs
		// should not require the storage or GPU work of a full-size batch.
		size := 2
		for size < len(tris) {
			size *= 2
		}
		b.vertices = make([]rendering.Vertex, 3*size)
		b.write(tris)
		indices := make([]uint32, len(b.vertices))
		for i := range indices {
			indices[i] = uint32(i)
		}
		key := fmt.Sprintf("motion-%d-%d-%d", g.id, slot, size)
		b.mesh = cache.DynamicMesh(key, b.vertices, indices)
	} else if b.write(tris) {
		cache.UpdateMeshVertices(b.mesh.Key(), b.vertices)
	}
	p := &tris[0].ink
	tex := p.tex
	if tex == nil {
		tex = g.white
	}
	root := g.materials[p.blend]
	if b.material == nil || b.material.SelectRoot() != root || b.material.Textures[0] != tex {
		if b.instance != nil {
			b.instance.Destroy()
		}
		// UI managers also count up from one. Reserve the high bit so
		// their draws cannot interleave a canvas at the same root depth.
		b.instance = &gpuInstance{placement: rendering.UIPaintPlacement{
			View:  g.view,
			RootZ: 1, Manager: 1<<63 | g.id, Order: uint64(slot),
		}}
		b.instance.SetModel(model)
		b.material = root.CreateInstance([]*rendering.Texture{tex})
		g.host.Drawings.AddDrawing(rendering.Drawing{Mesh: b.mesh, Material: b.material, ShaderData: b.instance, Layer: rendering.RenderLayerUI})
	} else {
		if model != b.instance.InitModel {
			b.instance.SetModel(model)
			b.instance.MarkDataChanged()
		}
		b.instance.Activate()
	}
}
