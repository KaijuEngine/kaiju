// Package engine_entity_data_sprite renders a sprite on its Stage entity.
package engine_entity_data_sprite

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type DrawMode int

const (
	DrawModeSimple DrawMode = iota
	DrawModeFit
	DrawModeNineSlice
)

type SpriteRendererEntityData struct {
	Sprite          content_id.Sprite   `tip:"Choose a sprite definition and a stable region ID, or clear this field to use Texture."`
	Texture         content_id.Texture  `tip:"Display a whole image at 100 pixels per unit when Sprite is empty."`
	Region          string              `tip:"Use a region, or leave empty for the layered composition."`
	Variation       string              `tip:"Choose the visible layer set by stable ID. Empty uses default visibility."`
	Layer           string              `tip:"Solo one layer by stable ID. Empty displays the whole variation."`
	Size            matrix.Vec2         `tip:"Logical width and height in world units. Zero keeps that axis at the source size."`
	OverridePivot   bool                `tip:"Use the pivot below instead of the source pivot."`
	Pivot           matrix.Vec2         `tip:"Pivot in pixels from the original untrimmed top left."`
	Tint            matrix.Color        `default:"1,1,1,1" tip:"RGBA multiplier. White preserves the source colors."`
	Opacity         float32             `default:"1" clamp:"1,0,1" tip:"Additional opacity from 0 to 1."`
	FlipX           bool                `tip:"Mirror horizontally about the pivot."`
	FlipY           bool                `tip:"Mirror vertically about the pivot."`
	DrawMode        DrawMode            `tip:"Simple stretches each axis. Fit preserves aspect ratio. Nine Slice keeps the source border widths."`
	OverrideBorders bool                `tip:"Override the region's insets on this entity. The region still controls tiling and center fill."`
	Borders         matrix.Vec4         `tip:"Nine-slice insets in source pixels, in top, right, bottom, left order."`
	SortingLayer    int32               `tip:"Higher layers draw later within the same pass."`
	LayerName       string              `tip:"Name for this sorting layer. Names sort alphabetically at equal layer numbers."`
	Order           int32               `tip:"Order within this layer, from back to front."`
	SortingGroup    string              `tip:"Keep the sprites in this named group together within a layer."`
	GroupOrder      int32               `tip:"Draw the group here among other sprites. Use the same value for all group members."`
	SortY           bool                `tip:"For equal order, lower world Y draws in front."`
	SortOrigin      matrix.Vec2         `tip:"Local offset from the pivot to the Y sorting point, in world units."`
	Parallax        matrix.Vec2         `default:"1,1" tip:"Camera motion per axis. One keeps the sprite in the world, zero follows the camera."`
	CameraRelative  bool                `tip:"Use the world position as an offset from the camera center in X and Y."`
	RepeatX         bool                `tip:"Repeat across the width of the camera view with the default material."`
	RepeatY         bool                `tip:"Repeat across the height of the camera view with the default material."`
	PixelSnap       bool                `tip:"Round the displayed pivot to source pixels even when camera sprite snapping is off."`
	Material        content_id.Material `tip:"Optional textured surface material. Empty uses ordered alpha blending."`
}

func init() {
	pod.Register(DrawMode(0))
	engine.RegisterEntityData(SpriteRendererEntityData{})
}
func BindingKey() string { return pod.QualifiedNameForLayout(SpriteRendererEntityData{}) }

// Source resolves the same document and region for the editor and runtime.
func (d SpriteRendererEntityData) Source(read func(string) ([]byte, error)) (visual2d.SpriteDocument, error) {
	if (d.Texture == "") == (d.Sprite == "") {
		return visual2d.SpriteDocument{}, errors.New("choose exactly one of Sprite and Texture")
	}
	if d.Sprite == "" {
		if d.Region != "" || d.Layer != "" || d.Variation != "" {
			return visual2d.SpriteDocument{}, errors.New("region, layer and variation choices require a Sprite definition")
		}
		return visual2d.SpriteDocument{Texture: string(d.Texture), PixelsPerUnit: 100}, nil
	}
	data, err := read(string(d.Sprite))
	if err != nil {
		return visual2d.SpriteDocument{}, err
	}
	return visual2d.DecodeSprite(data, string(d.Sprite))
}

// Quad returns the logical frame of one sprite, before optional slicing.
func (d SpriteRendererEntityData) Quad(doc visual2d.SpriteDocument, size matrix.Vec2i) (visual2d.Quad, error) {
	layout, err := d.layout(doc, size)
	return layout.quad, err
}

type spriteLayout struct {
	region  visual2d.Region
	quad    visual2d.Quad
	scale   matrix.Vec2
	layered bool
}

func (d SpriteRendererEntityData) layout(doc visual2d.SpriteDocument, size matrix.Vec2i) (spriteLayout, error) {
	var l spriteLayout
	for _, v := range []matrix.Vec2{d.Parallax, d.SortOrigin} {
		for _, n := range v {
			if matrix.IsInf(n, 0) || matrix.IsNaN(n) {
				return l, errors.New("non-finite parallax or sort origin")
			}
		}
	}
	l.layered = d.Region == "" && len(doc.Layers) > 0
	if !l.layered && (d.Variation != "" || d.Layer != "") {
		return l, errors.New("variation and layer choices require a layered sprite with no explicit region")
	}
	if l.layered && d.DrawMode == DrawModeNineSlice {
		return l, errors.New("choose one region for nine-slicing")
	}
	if (d.RepeatX || d.RepeatY) && (d.Material != "" || l.layered || d.DrawMode == DrawModeNineSlice) {
		return l, errors.New("repeating backgrounds require a single unsliced image with the default material")
	}
	if d.Sprite == "" {
		l.region.Frame = visual2d.Frame{Source: matrix.Vec4i{0, 0, size[0], size[1]}, Size: size, Pivot: matrix.Vec2{matrix.Float(size[0]) / 2, matrix.Float(size[1]) / 2}}
	} else {
		if err := doc.Validate(size); err != nil {
			return l, err
		}
		if d.Region == "" && (l.layered || len(doc.Regions) == 1) {
			l.region = doc.Regions[0]
		} else {
			var ok bool
			l.region, ok = doc.Region(d.Region)
			if !ok {
				return l, fmt.Errorf("unknown region %q in sprite %q", d.Region, d.Sprite)
			}
		}
	}
	frame := &l.region.Frame
	if d.OverridePivot {
		frame.Pivot = d.Pivot
	}
	if !(d.Opacity >= 0 && d.Opacity <= 1) || d.DrawMode < DrawModeSimple || d.DrawMode > DrawModeNineSlice {
		return l, errors.New("invalid sprite opacity or draw mode")
	}
	for _, v := range d.Tint {
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return l, errors.New("invalid sprite tint")
		}
	}
	q, err := frame.Quad(size, doc.PixelsPerUnit, d.FlipX, d.FlipY)
	if err != nil {
		return l, err
	}
	l.scale = matrix.Vec2{1, 1}
	for i, n := range d.Size {
		if n < 0 || matrix.IsNaN(n) || matrix.IsInf(n, 0) {
			return l, errors.New("invalid sprite size")
		}
		if n > 0 {
			l.scale[i] = n * doc.PixelsPerUnit / matrix.Float(frame.Size[i])
		}
	}
	if d.DrawMode == DrawModeFit {
		f := min(l.scale[0], l.scale[1])
		if d.Size[0] == 0 {
			f = l.scale[1]
		} else if d.Size[1] == 0 {
			f = l.scale[0]
		}
		l.scale = matrix.Vec2{f, f}
	}
	l.quad = q
	err = l.resize(&l.quad)
	return l, err
}

func (l spriteLayout) resize(q *visual2d.Quad) error {
	for i := range 2 {
		q.Center[i] *= l.scale[i]
		q.Size[i] *= l.scale[i]
		if !(q.Size[i] > 0) || matrix.IsInf(q.Size[i], 0) || matrix.IsInf(q.Center[i], 0) || matrix.IsNaN(q.Center[i]) {
			return errors.New("sprite size outside world range")
		}
	}
	return nil
}

// Drawings resolves each visible layer once. The caller owns all draws and
// can reuse the exact local geometry for a single selection proxy.
func (d SpriteRendererEntityData) Drawings(e *engine.Entity, host *engine.Host, id string) ([]rendering.Drawing, []sprite.Part, error) {
	doc, err := d.Source(host.AssetDatabase().Read)
	if err != nil {
		return nil, nil, err
	}
	images := map[string]*rendering.Texture{}
	parts, err := d.Parts(doc, func(key string) (matrix.Vec2i, error) {
		tex, err := host.TextureCache().Texture(key, textures.TextureFilterLinear)
		if err != nil {
			return matrix.Vec2i{}, err
		}
		images[key] = tex
		return matrix.Vec2i{int32(tex.Width), int32(tex.Height)}, nil
	})
	if err != nil {
		return nil, nil, err
	}
	draws := make([]rendering.Drawing, 0, len(parts))
	order := d.DrawOrder(e.Transform.WorldMatrix(), id)
	for i, p := range parts {
		order.Part = i
		draw, err := p.Drawing(host, &e.Transform, images[p.Texture], string(d.Material), order)
		if err != nil {
			for _, prev := range draws {
				sprite.ReleaseDrawing(host, prev)
			}
			return nil, nil, err
		}
		draw.ViewModel = d.placement(p.Quad, doc.PixelsPerUnit)
		draws = append(draws, draw)
	}
	return draws, parts, nil
}

// Drawing is the single-surface helper. Use Drawings for compositions.
func (d SpriteRendererEntityData) Drawing(e *engine.Entity, host *engine.Host, id string) (rendering.Drawing, error) {
	draws, _, err := d.Drawings(e, host, id)
	if err != nil {
		return rendering.Drawing{}, err
	}
	if len(draws) != 1 {
		for _, draw := range draws {
			sprite.ReleaseDrawing(host, draw)
		}
		return rendering.Drawing{}, fmt.Errorf("expected one sprite draw, got %d", len(draws))
	}
	return draws[0], nil
}

func (d SpriteRendererEntityData) Init(e *engine.Entity, host *engine.Host) {
	draws, _, err := d.Drawings(e, host, string(e.Id()))
	if err != nil {
		slog.Error("loading sprite", "entity", e.Name(), "error", err)
		return
	}
	for _, draw := range draws {
		e.StoreShaderData(draw.ShaderData)
		e.OnDestroy.Add(func() { sprite.ReleaseDrawing(host, draw) })
	}
	host.Drawings.AddDrawings(draws)
}
