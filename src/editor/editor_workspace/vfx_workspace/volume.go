package vfx_workspace

import (
	"fmt"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

type volumeWire struct {
	data  *shader_data_registry.ShaderDataEdTransformWire
	plan  *vfx.Plan
	index int
	frame matrix.Mat4
	drag  *volumeDrag
}

type volumeDrag struct {
	center, normal, start, delta matrix.Vec3
	inverse                      matrix.Mat4
	resize                       bool
	radius                       matrix.Float
}

func radial(shape string) bool { return shape != "path" && shape != "surface" }

// Line pairs in emitter-local space. Radial shapes use a unit mesh so that
// dragging only updates the model matrix until the edit is committed.
func volumeLines(e vfx.Emission) []matrix.Vec3 {
	var pts []matrix.Vec3
	line := func(a, b matrix.Vec3) { pts = append(pts, a, b) }
	for i := range 3 {
		var a matrix.Vec3
		a[i] = .1
		line(a.Negative(), a)
	}
	switch e.Shape {
	case "path":
		for i := 1; i < len(e.Path); i++ {
			line(e.Path[i-1], e.Path[i])
		}
	case "surface":
		for i := 0; i+2 < len(e.Triangles); i += 3 {
			a, b, c := e.Triangles[i], e.Triangles[i+1], e.Triangles[i+2]
			line(a, b)
			line(b, c)
			line(c, a)
		}
	case "box":
		for axis := range 3 {
			for j := range 4 {
				var a matrix.Vec3
				a[axis] = -1
				a[(axis+1)%3] = matrix.Float(2*(j&1) - 1)
				a[(axis+2)%3] = matrix.Float(2*(j>>1) - 1)
				b := a
				b[axis] = 1
				line(a, b)
			}
		}
	default:
		for axis := range 3 {
			if axis != 1 && e.Shape != "ball" && e.Shape != "sphere" {
				continue
			}
			var last matrix.Vec3
			for i := 0; i <= 64; i++ {
				angle := matrix.Deg2Rad(matrix.Float(i) * 360 / 64)
				var a matrix.Vec3
				a[(axis+1)%3], a[(axis+2)%3] = matrix.Cos(angle), matrix.Sin(angle)
				if i != 0 {
					line(last, a)
				}
				last = a
			}
		}
	}
	return pts
}

func volumeMeshKey(data *shader_data_registry.ShaderDataEdTransformWire) string {
	return fmt.Sprintf("vfx-volume-%p", data)
}

func (w *Workspace) clearVolume() {
	g := &w.scene.wire
	if g.data != nil {
		cache, data := w.Host.MeshCache(), g.data
		data.Destroy()
		// The render thread may still have a snapshot of this wire. Its
		// pending mesh frees run before it records that snapshot's draws.
		// Keep the wire (and its unique cache key) alive through the swap.
		w.Host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
			cache.RemoveMesh(volumeMeshKey(data))
		})
	}
	*g = volumeWire{}
}

func (w *Workspace) updateVolume() {
	g := &w.scene.wire
	l := w.inspectedLayer()
	if !w.scene.volume || l == nil || w.original.preview != nil || w.player.frame < 0 {
		if g.data != nil {
			w.clearVolume()
		}
		return
	}
	p, ok := w.player.preview.(interface {
		EmitterFrame(int, matrix.Vec3) (matrix.Mat4, bool)
	})
	if !ok {
		return
	}
	frame, valid := p.EmitterFrame(w.selected, vfxdoc.PreviewOrigin(w.origin, w.player.frame, w.player.moving))
	if !valid {
		w.clearVolume()
		return
	}
	if g.plan != w.player.plan || g.index != w.selected {
		w.clearVolume()
		mat, err := w.Host.MaterialCache().Material(assets.MaterialDefinitionEdTransformWire)
		if err != nil {
			w.setVolume(false)
			w.fail(err)
			return
		}
		g.plan, g.index = w.player.plan, w.selected
		g.data = shader_data_registry.Create("ed_transform_wire").(*shader_data_registry.ShaderDataEdTransformWire)
		g.data.Color = matrix.Color{.18, .94, 1, 1}
		if l.Locked {
			g.data.Color = matrix.Color{1, .64, .16, 1}
		}
		mesh := rendering.NewMeshGrid(w.Host.MeshCache(), volumeMeshKey(g.data), volumeLines(l.Emission), matrix.ColorWhite())
		w.Host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: g.data, Layer: rendering.RenderLayerVFXPreview, SkipShadows: true})
	}
	g.frame = frame
	radius := l.Radius
	if d := g.drag; d != nil {
		if !w.Host.Window.Mouse.Held(hid.MouseButtonLeft) && !w.Host.Window.Mouse.Pressed(hid.MouseButtonLeft) {
			g.drag = nil
		} else {
			frame.SetTranslation(frame.TransformPoint(d.delta))
			radius = d.radius
		}
	}
	if radial(l.Emission.Shape) {
		for i := range matrix.Mat4x0y3 {
			frame[i] *= max(.035, radius)
		}
	}
	g.data.SetModel(frame)
	g.data.MarkDataChanged()
}

// Consume stage selection even when the gizmo is hidden. Alt stays available
// for camera navigation. Use a fixed view plane for the entire drag.
func (w *Workspace) UpdateViewportTool(v *editor_stage_view.StageView) bool {
	g := &w.scene.wire
	l := w.inspectedLayer()
	if g.data == nil || g.index != w.selected || g.plan != w.player.plan || l == nil || l.Locked || w.original.preview != nil {
		return true
	}
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	if k.HasAlt() || k.KeyDown(hid.KeyboardKeyEscape) {
		g.drag = nil
		return true
	}
	if !m.Pressed(hid.MouseButtonLeft) && g.drag == nil {
		return true
	}
	ray := v.Camera().RayCast(m)
	if m.Pressed(hid.MouseButtonLeft) {
		resize := k.HasShift()
		if resize && !radial(l.Emission.Shape) {
			w.message("Resize paths and surfaces in Spawn")
			return true
		}
		for _, b := range l.Bindings {
			if !resize && b.Target == "offset" {
				w.message("Offset is driven by " + b.Parameter)
				return true
			}
		}
		d := &volumeDrag{center: g.frame.ExtractPosition(), normal: w.Host.PrimaryCamera().Forward(), inverse: g.frame, resize: resize, radius: l.Radius}
		p, ok := ray.PlaneHit(d.center, d.normal)
		if !ok {
			return true
		}
		s := g.frame.ExtractScale()
		if min(s[0], s[1], s[2]) < 1e-6 {
			return true
		}
		d.inverse.Inverse()
		d.start = d.inverse.TransformPoint(p)
		g.drag = d
	}
	d := g.drag
	if p, ok := ray.PlaneHit(d.center, d.normal); ok {
		local := d.inverse.TransformPoint(p)
		if d.resize {
			d.radius = max(.001, l.Radius+local.Length()-d.start.Length())
		} else {
			d.delta = local.Subtract(d.start)
		}
	}
	if m.Released(hid.MouseButtonLeft) {
		g.drag = nil
		if d.delta.Length() > 1e-5 || matrix.Abs(d.radius-l.Radius) > 1e-5 {
			w.editLayer(func(l *vfx.Layer) { l.Offset = l.Offset.Add(d.delta); l.Radius = d.radius })
		}
	}
	return true
}
