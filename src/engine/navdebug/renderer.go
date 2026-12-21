package navdebug

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Renderer retains dynamic GPU batches across frames. Call Clear when the
// overlay closes or the host is replaced.
type Renderer struct {
	host           *engine.Host
	root, material *rendering.Material
	xray           bool
	batches        []*batch
	diagnostics    diagnosticCache
	count          int
	truncated      bool
	err            error
}

func (r *Renderer) PrimitiveCount() int { return r.count }
func (r *Renderer) Truncated() bool     { return r.truncated }
func (r *Renderer) Error() error        { return r.err }

const batchSize = 512

type batch struct {
	key      string
	shader   *shader_data_registry.ShaderDataUnlit
	vertices [4 * batchSize]rendering.Vertex
	used     int
	dirty    bool
}

func (r *Renderer) Clear() {
	// A queued frame may still need these mesh handles when it processes
	// resource removals. Retire them only after that frame has been submitted.
	if len(r.batches) > 0 {
		if err := r.host.WaitForRenderThread(); err != nil {
			slog.Warn("Retaining navigation meshes until renderer teardown", "error", err)
			for _, b := range r.batches {
				b.shader.Destroy()
			}
			*r = Renderer{}
			return
		}
	}
	for _, b := range r.batches {
		b.shader.Destroy()
		r.host.MeshCache().RemoveMesh(b.key)
	}
	*r = Renderer{}
}

func (r *Renderer) init(h *engine.Host, xray bool) error {
	base, err := h.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return err
	}
	h.Drawings.RequireWorldPass(base)
	mat, err := h.MaterialCache().Material(assets.MaterialDefinitionUnlitTransparent)
	if err != nil {
		return err
	}
	white, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		return err
	}
	root, err := mat.DebugOverlay(h.ShaderCache(), xray)
	if err != nil {
		return err
	}
	r.host, r.root, r.material, r.xray = h, root, root.CreateInstance([]*rendering.Texture{white}), xray
	return nil
}

func frustumFilter(frustum geometry.Frustum) func(Primitive) bool {
	return func(p Primitive) bool {
		for _, plane := range frustum.Planes {
			n := nav.PositionFromVec3(plane.Normal)
			if max(n.Dot(p.A), n.Dot(p.B), n.Dot(p.C))+float32(plane.Dot) < 0 {
				return false
			}
		}
		return true
	}
}

func (r *Renderer) Update(h *engine.Host, f Frame) {
	if !f.Options.Visible || h == nil || !h.HasRenderer() || h.PrimaryCamera() == nil {
		r.Clear()
		return
	}
	if r.host != h || r.xray != f.Options.XRay {
		r.Clear()
		if err := r.init(h, f.Options.XRay); err != nil {
			r.err = err
			slog.Error("Loading navigation overlay", "error", err)
			return
		}
	}
	cam := h.PrimaryCamera()
	eye := nav.PositionFromVec3(cam.Position())
	forward := nav.PositionFromVec3(cam.Forward())
	right := nav.PositionFromVec3(cam.Right())
	projection := cam.Projection()
	pixels := max(1, float32(cam.Viewport()[3]))
	scale := 1 / (max(.00001, matrix.Abs(float32(projection[5]))) * pixels)
	ortho := cam.IsOrthographic()
	n := 0
	// Bound the debug pass independently of the streaming window.
	focus := nav.PositionFromVec3(cam.LookAt())
	radius := max(float32(96), focus.Subtract(eye).Length()*2)
	if ortho {
		radius = max(radius, cam.Height(), cam.Width())
	}
	lo, hi := focus, focus
	for i := range lo {
		lo[i] = max(-1e6, lo[i]-radius)
		hi[i] = min(1e6, hi[i]+radius)
	}
	draw := painter{limit: 65536}
	if !build.Editor {
		// A game overlay belongs to one camera, while Stage panes share
		// geometry between perspective and orthographic views.
		draw.visible = frustumFilter(cam.Frustum())
	}
	draw.emit = func(p Primitive) {
		a, b, c := p.A, p.B, p.C
		d := c
		if p.Width > 0 {
			// Expand lines in world space along their screen normal. Scale each
			// endpoint independently so long perspective lines retain pixel width.
			axis := b.Subtract(a).Cross(forward)
			if axis.Length() < 1e-6 {
				axis = right
			}
			axis = axis.Normal().Scale(scale * p.Width)
			x, y := axis, axis
			if !ortho {
				x = axis.Scale(max(.05, matrix.Abs(a.Subtract(eye).Dot(forward))))
				y = axis.Scale(max(.05, matrix.Abs(b.Subtract(eye).Dot(forward))))
			}
			a, b, c, d = a.Add(x), b.Add(y), b.Subtract(y), a.Subtract(x)
		}
		index := n / batchSize
		if index == len(r.batches) {
			r.batches = append(r.batches, new(batch))
		}
		batch := r.batches[index]
		for i, v := range [4]nav.Position{a, b, c, d} {
			dst := &batch.vertices[n%batchSize*4+i]
			pos := nav.ToVec3(v)
			if dst.Position != pos || dst.Color != p.Color {
				dst.Position, dst.Color = pos, p.Color
				batch.dirty = true
			}
		}
		n++
	}
	draw.visitFrame(f, lo, hi, &r.diagnostics)
	r.truncated = draw.truncated
	r.count = n
	for i, b := range r.batches {
		used := min(batchSize, n-i*batchSize)
		if used <= 0 {
			b.shader.Deactivate()
			continue
		}
		if used < b.used {
			clear(b.vertices[4*used : 4*b.used])
			b.dirty = true
		}
		b.used = used
		if b.shader == nil {
			b.key = fmt.Sprintf("navigation-%p", b)
			b.shader = &shader_data_registry.ShaderDataUnlit{ShaderDataBase: rendering.NewShaderDataBase(), Color: matrix.ColorWhite(), UVs: matrix.Vec4{0, 0, 1, 1}}
			indices := make([]uint32, 0, 6*batchSize)
			for j := uint32(0); j < batchSize*4; j += 4 {
				indices = append(indices, j, j+1, j+2, j, j+2, j+3)
			}
			mesh := h.MeshCache().DynamicMesh(b.key, b.vertices[:], indices)
			layer := rendering.RenderLayerWorld
			if build.Editor {
				layer = rendering.RenderLayerEditorNavigation
			}
			h.Drawings.AddDrawing(rendering.Drawing{Material: r.material, Mesh: mesh, ShaderData: b.shader, Layer: layer})
		} else if b.dirty {
			h.MeshCache().UpdateMeshVertices(b.key, b.vertices[:])
		}
		b.dirty = false
		b.shader.Activate()
	}
}
