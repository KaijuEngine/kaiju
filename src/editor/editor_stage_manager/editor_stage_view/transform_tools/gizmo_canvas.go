/******************************************************************************/
/* gizmo_canvas.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// The stage image is at Z 2, captions at 3, with menus and popups above.
// The ordered UI pass lets translucent shapes overlap in submission order,
// independently of scene depth. All its drawings share the active pane clip.
const gizmoPaintZ = 2.5

type canvasPanel struct {
	ui.ShaderData
	order uint64
}

func (p *canvasPanel) UIPaintPlacement() rendering.UIPaintPlacement {
	return rendering.UIPaintPlacement{RootZ: gizmoPaintZ, Order: p.order}
}

type canvasGlyph struct {
	rendering.TextShaderData
	order   uint64
	texture *rendering.Texture
}

func (g *canvasGlyph) UIPaintPlacement() rendering.UIPaintPlacement {
	return rendering.UIPaintPlacement{RootZ: gizmoPaintZ, Order: g.order}
}

// A strip is three adjacent quads (four pairs of vertices). A stroke has
// two one-pixel feathered edges and a solid core. A disc sector or triangle
// repeats vertices to collapse the quads it doesn't need. That keeps the
// index buffer immutable while any drag can change the shape and count.
const canvasBatchSize = 128

type canvasBatch struct {
	canvasPanel
	key      string
	vertices [canvasBatchSize * 8]rendering.Vertex
	dirty    bool
	used     int
}

type gizmoCanvas struct {
	host                    *engine.Host
	stage                   StageInterface
	size, offset            matrix.Vec2
	clip                    matrix.Vec4
	paint, text             *rendering.Material
	batches                 []*canvasBatch
	backgrounds             []*canvasPanel
	glyphs                  []*canvasGlyph
	strips, labels, letters int
}

func (c *gizmoCanvas) init(host *engine.Host, stage StageInterface) {
	c.host, c.stage = host, stage
	if host == nil || !host.HasRenderer() {
		return
	}
	panel, err := host.MaterialCache().Material(assets.MaterialDefinitionCSSPanel)
	if err != nil {
		slog.Error("Loading gizmo graphics", "error", err)
		return
	}
	white, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		slog.Error("Loading gizmo texture", "error", err)
		return
	}
	c.paint = panel.CreateInstance([]*rendering.Texture{white})
	c.text, err = host.MaterialCache().Material(assets.MaterialDefinitionCSSText)
	if err != nil {
		slog.Error("Loading gizmo text", "error", err)
	}
}

func (c *gizmoCanvas) begin(size matrix.Vec2) {
	c.size = size
	c.strips, c.labels, c.letters = 0, 0, 0
	// Convert local bottom-left pixels to the centered UI camera.
	if c.host != nil && c.host.Window != nil {
		var left, top float32
		if viewport, ok := c.stage.(interface {
			ViewportRect() (float32, float32, float32, float32)
		}); ok {
			left, top, _, _ = viewport.ViewportRect()
		}
		c.offset = matrix.Vec2{matrix.Float(left - float32(c.host.Window.Width())*.5), matrix.Float(c.host.Window.Height())*.5 - matrix.Float(top) - size.Y()}
	}
	c.clip = matrix.Vec4{c.offset.X(), c.offset.Y(), c.offset.X() + size.X(), c.offset.Y() + size.Y()}
}

func (c *gizmoCanvas) hide() {
	c.strips, c.labels, c.letters = 0, 0, 0
	c.end()
}

func (c *gizmoCanvas) end() {
	for i, batch := range c.batches {
		count := min(canvasBatchSize, c.strips-i*canvasBatchSize)
		if count <= 0 || c.paint == nil {
			batch.Deactivate()
			continue
		}
		if count < batch.used {
			clear(batch.vertices[count*8 : batch.used*8])
			batch.dirty = true
		}
		batch.used = count
		if batch.key == "" {
			batch.key = fmt.Sprintf("stage-gizmo-%p-%d", c, i)
			batch.order = uint64(i)
			mesh := c.host.MeshCache().DynamicMesh(batch.key, slices.Clone(batch.vertices[:]), canvasIndices())
			c.addPanel(&batch.canvasPanel, mesh)
			batch.Size2D = matrix.Vec4{1, 1, 1, 1}
			batch.MarkDataChanged()
		} else if batch.dirty {
			c.host.MeshCache().UpdateMeshVertices(batch.key, batch.vertices[:])
		}
		batch.dirty = false
		if batch.Scissor != c.clip {
			model := matrix.Mat4Identity()
			model.Translate(c.offset.AsVec3())
			batch.SetModel(model)
			batch.Scissor = c.clip
			batch.MarkDataChanged()
		}
		batch.Activate()
	}
	for _, panel := range c.backgrounds[c.labels:] {
		panel.Deactivate()
	}
	for _, glyph := range c.glyphs[c.letters:] {
		glyph.Deactivate()
	}
}

func (c *gizmoCanvas) addPanel(p *canvasPanel, mesh *rendering.Mesh) {
	p.Setup()
	p.UVs = matrix.Vec4{0, 0, 1, 1}
	p.FgColor = matrix.ColorWhite()
	c.host.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, ShaderData: p, Material: c.paint, Layer: rendering.RenderLayerUI})
}

func canvasIndices() []uint32 {
	indices := make([]uint32, 0, canvasBatchSize*18)
	for i := uint32(0); i < canvasBatchSize*8; i += 8 {
		for j := i; j < i+6; j += 2 {
			indices = append(indices, j, j+1, j+2, j+2, j+1, j+3)
		}
	}
	return indices
}

func (c *gizmoCanvas) strip(points [8]matrix.Vec2, colors [4]matrix.Color) {
	i, at := c.strips/canvasBatchSize, c.strips%canvasBatchSize*8
	c.strips++
	if i == len(c.batches) {
		c.batches = append(c.batches, new(canvasBatch))
	}
	batch := c.batches[i]
	// Retain the last vertices so idle tools don't keep uploading buffers.
	for j, point := range points {
		v := &batch.vertices[at+j]
		if v.Position != point.AsVec3() || v.Color != colors[j/2] {
			v.Position = point.AsVec3()
			v.Color = colors[j/2]
			v.UV0 = matrix.Vec2{.5, .5}
			batch.dirty = true
		}
	}
}

func (c *gizmoCanvas) line(a, b matrix.Vec2, width matrix.Float, color matrix.Color) {
	d := b.Subtract(a)
	length := d.Length()
	if !(length > 0 && width > 0 && color.A() > 0) {
		return
	}
	n := matrix.Vec2{-d.Y() / length, d.X() / length}
	c.stroke(a, b, n, n, width, color)
}

// Adjacent ring segments must share their end vertices, including the
// feather, to avoid a one-pixel gap at each change of direction. Only a
// closed curve repeats its first point. Arc endpoints retain a square cap.
func (c *gizmoCanvas) curveSegment(points []matrix.Vec2, index int, width matrix.Float, color matrix.Color) {
	a, b := points[index], points[index+1]
	if a == b || width <= 0 || color.A() <= 0 {
		return
	}
	last := len(points) - 1
	normal := func(i int) matrix.Vec2 {
		prev, next := max(0, i-1), min(last, i+1)
		if points[0] == points[last] && (i == 0 || i == last) {
			prev, next = last-1, 1
		}
		d := points[next].Subtract(points[prev])
		// A ring seen on edge doubles back on itself.
		if d.Length() < .001 {
			d = b.Subtract(a)
		}
		return matrix.Vec2{-d.Y(), d.X()}.Normal()
	}
	c.stroke(a, b, normal(index), normal(index+1), width, color)
}

func (c *gizmoCanvas) stroke(a, b, na, nb matrix.Vec2, width matrix.Float, color matrix.Color) {
	outer, inner := (width+1)*.5, max(0, (width-1)*.5)
	ao, ai, bo, bi := na.Scale(outer), na.Scale(inner), nb.Scale(outer), nb.Scale(inner)
	color[3] *= float32(min(1, width))
	fade := color
	fade[3] = 0
	c.strip([8]matrix.Vec2{
		a.Subtract(ao), b.Subtract(bo), a.Subtract(ai), b.Subtract(bi),
		a.Add(ai), b.Add(bi), a.Add(ao), b.Add(bo),
	}, [4]matrix.Color{fade, color, color, fade})
}

func (c *gizmoCanvas) triangle(a, b, d matrix.Vec2, color matrix.Color) {
	c.strip([8]matrix.Vec2{a, b, d, d, d, d, d, d}, [4]matrix.Color{color, color, color, color})
}

func (c *gizmoCanvas) disc(center matrix.Vec2, radius matrix.Float, color matrix.Color) {
	if !(radius > 0 && color.A() > 0) {
		return
	}
	segments := min(96, max(12, int(radius*2)))
	fade := color
	fade[3] = 0
	last := matrix.Vec2{1, 0}
	for i := 1; i <= segments; i++ {
		angle := matrix.Deg2Rad(360 * matrix.Float(i) / matrix.Float(segments))
		next := matrix.Vec2{matrix.Cos(angle), matrix.Sin(angle)}
		a, b := center.Add(last.Scale(max(0, radius-.5))), center.Add(next.Scale(max(0, radius-.5)))
		d, e := center.Add(last.Scale(radius+.5)), center.Add(next.Scale(radius+.5))
		c.strip([8]matrix.Vec2{center, center, a, b, d, e, d, e}, [4]matrix.Color{color, color, fade, fade})
		last = next
	}
}

// The HUD uses the same font atlas and CSS paint shaders as the editor.
// Reuse one panel per visible callout and one instance per character slot.
func (c *gizmoCanvas) label(at matrix.Vec2, text string, color matrix.Color) {
	if c.paint == nil || c.text == nil || text == "" {
		return
	}
	font := c.host.FontCache()
	face := font.CSSFace(rendering.FontRegular)
	text = strings.ReplaceAll(text, "→", "->")
	scale := c.host.UIScale()
	fontSize := 14 * scale
	lineHeight := 18 * scale
	maxWidth := max(2*fontSize, float32(c.size.X()-matrix.Float(18*scale)-8))
	metrics := font.MeasureWrappedString(face, text, fontSize, maxWidth, lineHeight, 0, true)
	size := matrix.Vec2{matrix.Ceil(metrics.X()) + matrix.Float(18*scale), metrics.Y() + matrix.Float(8*scale)}
	at = c.placeLabel(at, size).Add(c.offset)
	if c.labels == len(c.backgrounds) {
		panel := &canvasPanel{order: 1<<32 + uint64(c.labels)}
		c.addPanel(panel, rendering.NewMeshQuad(c.host.MeshCache()))
		c.backgrounds = append(c.backgrounds, panel)
	}
	panel := c.backgrounds[c.labels]
	c.labels++
	model := matrix.Mat4Identity()
	model.Scale(matrix.Vec3{size.X(), size.Y(), 1})
	model.Translate(at.AsVec3())
	panel.SetModel(model)
	panel.FgColor = matrix.Color{.028, .035, .05, .96}
	panel.Size2D = matrix.Vec4{size.X(), size.Y(), 1, 1}
	panel.BorderRadius = matrix.Vec4{5, 5, 5, 5}.Scale(matrix.Float(scale))
	panel.Scissor = c.clip
	panel.MarkDataChanged()
	panel.Activate()
	// The font's hinting origin is measured from the top left of the window.
	origin := matrix.Vec2{at.X() + matrix.Float(c.host.Window.Width())*.5, matrix.Float(c.host.Window.Height())*.5 - at.Y()}
	font.EachWrappedGlyph(c.host, text, 0, float32((metrics.Y()-1)*.5), 0, fontSize, maxWidth, color, matrix.ColorTransparent(), rendering.FontJustifyCenter, rendering.FontBaselineLineBox,
		matrix.Vec3One(), true, false, face, lineHeight, 0, &origin, true, func(g rendering.TextGlyph) {
			tex := g.Material.Textures[0]
			if c.letters == len(c.glyphs) {
				c.glyphs = append(c.glyphs, nil)
			}
			glyph := c.glyphs[c.letters]
			if glyph == nil || glyph.texture != tex {
				if glyph != nil {
					glyph.Destroy()
				}
				glyph = &canvasGlyph{texture: tex, order: 1<<48 + uint64(c.letters)}
				glyph.Setup()
				c.glyphs[c.letters] = glyph
				c.host.Drawings.AddDrawing(rendering.Drawing{Mesh: g.Mesh, ShaderData: glyph, Material: c.text.CreateInstance([]*rendering.Texture{tex}), Layer: rendering.RenderLayerUI})
			}
			c.letters++
			g.Model.Translate(at.AsVec3())
			g.WriteShaderData(&glyph.TextShaderData)
			glyph.Scissor = c.clip
			glyph.MarkDataChanged()
			glyph.Activate()
		})
}

// A second readout (angle or snap target) can land on the first when
// dragging past a pane edge. Stack them toward the inside of the pane.
func (c *gizmoCanvas) placeLabel(at, size matrix.Vec2) matrix.Vec2 {
	at = canvasLabelCenter(at, size, c.size)
	if c.labels > 0 {
		previous := c.backgrounds[c.labels-1]
		x := previous.Model().ExtractPosition().X() - c.offset.X()
		if matrix.Abs(at.X()-x) >= (previous.Size2D.X()+size.X())*.5+2 {
			return at
		}
		y := previous.Model().ExtractPosition().Y() - c.offset.Y()
		gap := (previous.Size2D.Y()+size.Y())*.5 + 4
		if matrix.Abs(at.Y()-y) < gap {
			if y < c.size.Y()*.5 {
				at[1] = y + gap
			} else {
				at[1] = y - gap
			}
		}
	}
	return canvasLabelCenter(at, size, c.size)
}

func canvasLabelCenter(at, size, viewport matrix.Vec2) matrix.Vec2 {
	for i := range at {
		inset := min(size[i]*.5+4, viewport[i]*.5)
		at[i] = matrix.Clamp(at[i], inset, viewport[i]-inset)
	}
	return at
}
