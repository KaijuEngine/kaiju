package engine

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui/paneldata"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type primitiveRenderer struct {
	world, screen, savedWorld, savedScreen primitiveList
	worldMat, screenMat, textMat           *rendering.Material
	glyphs                                 []*canvasGlyph
	letters                                int
}

// The CSS paint pass preserves submission order for transparent screen shapes.
type canvasPanel struct {
	paneldata.ShaderData
	order uint64
}

func (p *canvasPanel) UIPaintPlacement() rendering.UIPaintPlacement {
	return rendering.UIPaintPlacement{RootZ: 1, Order: p.order}
}

type canvasGlyph struct {
	rendering.TextShaderData
	order   uint64
	texture *rendering.Texture
	mesh    *rendering.Mesh
}

func (g *canvasGlyph) UIPaintPlacement() rendering.UIPaintPlacement {
	return rendering.UIPaintPlacement{RootZ: 1, Order: 1<<48 + g.order}
}

func (r *primitiveRenderer) resetTransient() {
	r.world.reset()
	r.screen.reset()
}

func (r *primitiveRenderer) initMaterial(h *Host, screen bool) error {
	target, key := &r.worldMat, assets.MaterialDefinitionUnlitTransparent
	if screen {
		target, key = &r.screenMat, assets.MaterialDefinitionCSSPanel
	}
	if *target != nil {
		return nil
	}
	if !screen {
		// Transparent draws require the opaque depth pass even in an empty world.
		base, err := h.MaterialCache().Material(assets.MaterialDefinitionBasic)
		if err != nil {
			return err
		}
		h.Drawings.RequireWorldPass(base)
	}
	mat, err := h.MaterialCache().Material(key)
	if err != nil {
		return err
	}
	tex, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		return err
	}
	*target = mat.CreateInstance([]*rendering.Texture{tex})
	return nil
}

func primitiveIndices() []uint32 {
	ids := make([]uint32, 0, 6*quadsPerBatch)
	for i := uint32(0); i < 4*quadsPerBatch; i += 4 {
		ids = append(ids, i, i+1, i+2, i, i+2, i+3)
	}
	return ids
}

func (b *primitiveBatch) update(h *Host, screen bool, n int, order uint64) {
	if n <= 0 {
		if b.shader != nil {
			b.shader.Deactivate()
		}
		return
	}
	if n < b.used {
		clear(b.vertices[4*n : 4*b.used])
		b.dirty = true
	}
	b.used = n
	if b.shader == nil {
		b.key = fmt.Sprintf("canvas-%p", b)
		mesh := h.MeshCache().DynamicMesh(b.key, b.vertices[:], primitiveIndices())
		draw := rendering.Drawing{Mesh: mesh}
		if screen {
			data := &canvasPanel{order: order}
			data.Setup()
			data.UVs = matrix.Vec4{0, 0, 1, 1}
			data.FgColor = matrix.ColorWhite()
			data.Size2D = matrix.Vec4{1, 1, 1, 1}
			b.shader = data
			draw.Layer = rendering.RenderLayerUI
			draw.Material = h.primitives.screenMat
		} else {
			b.shader = &shader_data_registry.ShaderDataUnlit{ShaderDataBase: rendering.NewShaderDataBase(), Color: matrix.ColorWhite(), UVs: matrix.Vec4{0, 0, 1, 1}}
			draw.Material = h.primitives.worldMat
		}
		draw.ShaderData = b.shader
		h.Drawings.AddDrawing(draw)
	} else if b.dirty {
		h.MeshCache().UpdateMeshVertices(b.key, b.vertices[:])
	}
	b.dirty = false
	if screen {
		x, y := matrix.Float(h.Window.Width())*.5, matrix.Float(h.Window.Height())*.5
		clip := matrix.Vec4{-x, -y, x, y}
		p := b.shader.(*canvasPanel)
		if p.Scissor != clip {
			p.Scissor = clip
			model := matrix.Mat4Identity()
			model.Translate(matrix.Vec3{-x, y, 0})
			p.SetModel(model)
			p.MarkDataChanged()
		}
	}
	b.shader.Activate()
}

func (l *primitiveList) faceCamera(right, up matrix.Vec3) {
	for _, b := range l.billboards {
		x, y := right.Scale(b.size[0]*.5), up.Scale(b.size[1]*.5)
		p := b.position
		l.quad([4]matrix.Vec3{p.Subtract(x).Subtract(y), p.Add(x).Subtract(y), p.Add(x).Add(y), p.Subtract(x).Add(y)}, [4]matrix.Color{b.color, b.color, b.color, b.color})
	}
}

// Flush on the host thread after all updater jobs join, before either render
// path processes pending resources. Persistent and transient geometry use
// independent batches so a moving cursor cannot dirty a static level overlay.
func (r *primitiveRenderer) flush(h *Host) {
	defer r.resetTransient()
	if !h.HasRenderer() {
		return
	}
	r.letters = 0
	for i, l := range []*primitiveList{&r.savedWorld, &r.world, &r.savedScreen, &r.screen} {
		if len(l.batches) == 0 && len(l.billboards) == 0 && len(l.labels) == 0 {
			continue
		}
		screen := i >= 2
		count := l.used
		if len(l.billboards) > 0 {
			if screen {
				l.faceCamera(matrix.Vec3Right(), matrix.Vec3Up())
			} else {
				cam := h.PrimaryCamera()
				l.faceCamera(cam.Right(), cam.Up())
			}
		}
		if len(l.batches) > 0 {
			if err := r.initMaterial(h, screen); err != nil {
				slog.Error("Drawing primitives", "error", err)
			} else {
				for j, b := range l.batches {
					b.update(h, screen, min(quadsPerBatch, l.used-j*quadsPerBatch), uint64(i)<<32+uint64(j))
				}
			}
		}
		l.used = count
		for _, label := range l.labels {
			r.text(h, label, screen)
		}
	}
	for _, g := range r.glyphs[r.letters:] {
		g.Deactivate()
	}
}

func (r *primitiveRenderer) text(h *Host, label canvasLabel, screen bool) {
	w, height := matrix.Float(h.Window.Width()), matrix.Float(h.Window.Height())
	p := label.position
	if screen {
		p[0] -= w * .5
		p[1] += height * .5
	} else {
		cam := h.PrimaryCamera()
		clip := matrix.Mat4MultiplyVec4(cam.Projection(), matrix.Mat4MultiplyVec4(cam.View(), p.AsVec4()))
		if clip[3] <= 0 || clip[2] < 0 || clip[2] > clip[3] {
			return
		}
		p = matrix.Vec3{clip[0] * w / (2 * clip[3]), -clip[1] * height / (2 * clip[3]), 0}
	}
	if r.textMat == nil {
		mat, err := h.MaterialCache().Material(assets.MaterialDefinitionCSSText)
		if err != nil {
			slog.Error("Drawing text", "error", err)
			return
		}
		r.textMat = mat
	}
	font := h.FontCache()
	face := font.CSSFace(rendering.FontRegular)
	origin := matrix.Vec2{p[0] + w*.5, height*.5 - p[1]}
	font.EachWrappedGlyph(h, label.text, 0, 0, 0, float32(label.size), 0, label.color, matrix.ColorTransparent(), rendering.FontJustifyCenter, rendering.FontBaselineCenter, matrix.Vec3One(), true, false, face, 0, 0, &origin, false, func(g rendering.TextGlyph) {
		tex := g.Material.Textures[0]
		if r.letters == len(r.glyphs) {
			r.glyphs = append(r.glyphs, nil)
		}
		slot := r.glyphs[r.letters]
		if slot == nil || slot.texture != tex || slot.mesh != g.Mesh {
			if slot != nil {
				slot.Destroy()
			}
			slot = &canvasGlyph{order: uint64(r.letters), texture: tex, mesh: g.Mesh}
			slot.Setup()
			r.glyphs[r.letters] = slot
			h.Drawings.AddDrawing(rendering.Drawing{Mesh: g.Mesh, Material: r.textMat.CreateInstance([]*rendering.Texture{tex}), ShaderData: slot, Layer: rendering.RenderLayerUI})
		}
		r.letters++
		g.Model.Translate(p)
		g.WriteShaderData(&slot.TextShaderData)
		slot.MarkDataChanged()
		slot.Activate()
	})
}
