package sprite_workspace

import (
	"fmt"
	"image"
	"image/color"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func (w *Workspace) paintRig(dst *image.RGBA) {
	s, c, d := &w.rig, &w.view, &w.doc
	if s.stroke != nil {
		d = s.stroke
	}
	src, f, err := w.rigImage()
	if err != nil {
		w.report(err)
		return
	}
	size := w.canvasSize()
	checkerboard(dst, c.box(matrix.Vec4i{0, 0, size[0], size[1]}))
	m := w.rigMesh(d)
	sample := w.rigSample(d.Rig)
	l := v.SpriteLayer{Tint: matrix.ColorWhite(), Opacity: 1}
	if s.layer > 0 {
		l = d.Layers[s.layer-1]
	} else {
		f.Trim = matrix.Vec2i{}
	}
	if m == nil {
		drawLayer(dst, c, src, l, f)
	} else {
		points := rigPositions(m, sample)
		drawRigMesh(dst, c, src, l, f, m, points)
		if w.mode == "geometry" || !s.preview() || !s.hide {
			bone := ""
			if w.mode == "rig" && s.page == "rigWeights" && len(d.Rig.Bones) > 0 {
				bone = d.Rig.Bones[s.bone].ID
			}
			s.meshGuides(dst, c, m, points, bone)
		}
	}
	if w.mode == "rig" && d.Rig != nil && (!s.preview() || !s.hide) {
		s.boneGuides(dst, c, d.Rig, sample)
	}
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))
	w.report(w.present("canvas", dst))
}

func (s *rigEditor) meshGuides(dst *image.RGBA, c *canvas, m *v.RigMesh, points []matrix.Vec2, bone string) {
	pos := func(idx uint32) matrix.Vec2 { return c.screen(m.Origin.Add(points[idx])) }
	for i := 0; i < len(m.Triangles); i += 3 {
		ids := m.Triangles[i : i+3]
		tint := color.RGBA{106, 208, 216, 255}
		if i/3 == s.triangle {
			tint = color.RGBA{255, 205, 118, 255}
		}
		for k, idx := range ids {
			canvasLine(dst, pos(idx), pos(ids[(k+1)%3]), tint, 0)
		}
	}
	for i := range points {
		p := pos(uint32(i))
		x, y := pixel(p[0]), pixel(p[1])
		if !image.Pt(x, y).In(dst.Bounds().Inset(-6)) {
			continue
		}
		tint := color.RGBA{223, 239, 255, 255}
		if bone != "" {
			a := rigEditor{vertex: i}
			mix := a.weight(m, bone)
			tint = color.RGBA{byte(44 + 211*mix), byte(119 + 40*mix), byte(251 - 207*mix), 255}
		}
		r := image.Rect(x-4, y-4, x+5, y+5)
		fill(dst, r, tint)
		outline(dst, r, color.RGBA{26, 36, 52, 255})
		if i == s.vertex {
			outline(dst, r.Inset(-2), color.RGBA{255, 208, 108, 255})
		}
	}
}

func (s *rigEditor) boneGuides(dst *image.RGBA, c *canvas, r *v.Rig, sample v.RigSample) {
	for i, b := range r.Bones {
		a, z := b.Pivot, b.End
		if animated, ok := sample.Bones[b.ID]; ok {
			a, z = animated.Pivot, animated.End
		}
		a, z = c.screen(a), c.screen(z)
		tint := color.RGBA{236, 247, 255, 255}
		if i == s.bone {
			tint = color.RGBA{255, 190, 91, 255}
		}
		dark := color.RGBA{36, 36, 48, 255}
		canvasLine(dst, a, z, dark, 2)
		canvasLine(dst, a, z, tint, 1)
		for j, p := range []matrix.Vec2{a, z} {
			x, y := pixel(p[0]), pixel(p[1])
			h := 6 - 2*j
			box := image.Rect(x-h, y-h, x+h+1, y+h+1)
			fill(dst, box, tint)
			outline(dst, box, dark)
		}
	}
	for i, a := range r.Attachments {
		q := a.Position
		if p, ok := sample.Attachments[a.ID]; ok {
			q = p
		}
		q = c.screen(q)
		x, y := pixel(q[0]), pixel(q[1])
		tint := color.RGBA{185, 144, 239, 255}
		if s.mount == i {
			tint = color.RGBA{255, 119, 184, 255}
		}
		outline(dst, image.Rect(x-8, y-8, x+9, y+9), tint)
		fill(dst, image.Rect(x-1, y-6, x+2, y+7), tint)
		fill(dst, image.Rect(x-6, y-1, x+7, y+2), tint)
	}
}

func cross2(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }

// Inverse-map the deformed triangles to bind pixels. The half-open edge
// convention shades shared seams once, including translucent art and folds.
func drawRigMesh(dst *image.RGBA, c *canvas, src image.Image, l v.SpriteLayer, f v.Frame, m *v.RigMesh, points []matrix.Vec2) {
	pos := func(idx uint32) matrix.Vec2 { return c.screen(m.Origin.Add(points[idx])) }
	for k := 0; k < len(m.Triangles); k += 3 {
		i, j, h := m.Triangles[k], m.Triangles[k+1], m.Triangles[k+2]
		a, b, z := pos(i), pos(j), pos(h)
		area := cross2(b.Subtract(a), z.Subtract(a))
		if area == 0 {
			continue
		}
		if area < 0 {
			j, h = h, j
			b, z = z, b
			area = -area
		}
		bounds := image.Rect(int(matrix.Floor(min(a[0], b[0], z[0]))), int(matrix.Floor(min(a[1], b[1], z[1]))), int(matrix.Ceil(max(a[0], b[0], z[0]))), int(matrix.Ceil(max(a[1], b[1], z[1])))).Intersect(dst.Bounds())
		if bounds.Empty() {
			continue
		}
		ab, bz, za := b.Subtract(a), z.Subtract(b), a.Subtract(z)
		in := func(v matrix.Float, d matrix.Vec2) bool {
			return v > 0 || v == 0 && (d[1] < 0 || d[1] == 0 && d[0] > 0)
		}
		uv := m.Vertices[i]
		du, dv := m.Vertices[j].Subtract(uv).Scale(1/area), m.Vertices[h].Subtract(uv).Scale(1/area)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				p := matrix.Vec2{matrix.Float(x) + 0.5, matrix.Float(y) + 0.5}
				v, u := cross2(ab, p.Subtract(a)), cross2(za, p.Subtract(z))
				if !in(v, ab) || !in(u, za) || !in(cross2(bz, p.Subtract(b)), bz) {
					continue
				}
				q := uv.Add(du.Scale(u)).Add(dv.Scale(v))
				sx := int(f.Source[0]) + max(0, min(int(q[0]), int(f.Source[2])-1))
				sy := int(f.Source[1]) + max(0, min(int(q[1]), int(f.Source[3])-1))
				drawLayerPixel(dst, x, y, src.At(sx, sy), l)
			}
		}
	}
}
