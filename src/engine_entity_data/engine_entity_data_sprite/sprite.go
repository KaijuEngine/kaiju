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
)

type SpriteRendererEntityData struct {
	Sprite        content_id.Sprite   `tip:"Choose a sprite definition and a stable region ID, or clear this field to use Texture."`
	Texture       content_id.Texture  `tip:"Display a whole image at 100 pixels per unit when Sprite is empty."`
	Region        string              `tip:"Stable region ID in Sprite. A single-region definition may omit it."`
	Size          matrix.Vec2         `tip:"Logical width and height in world units. Zero keeps that axis at the source size."`
	OverridePivot bool                `tip:"Use the pivot below instead of the source pivot."`
	Pivot         matrix.Vec2         `tip:"Pivot in pixels from the original untrimmed top left."`
	Tint          matrix.Color        `default:"1,1,1,1" tip:"RGBA multiplier. White preserves the source colors."`
	Opacity       float32             `default:"1" clamp:"1,0,1" tip:"Additional opacity from 0 to 1."`
	FlipX         bool                `tip:"Mirror horizontally about the pivot."`
	FlipY         bool                `tip:"Mirror vertically about the pivot."`
	DrawMode      DrawMode            `tip:"Simple stretches each axis independently. Fit preserves the original aspect ratio inside Size."`
	SortingLayer  int32               `tip:"Higher layers draw later within the same pass."`
	Order         int32               `tip:"Order within this layer, from back to front."`
	Material      content_id.Material `tip:"Optional textured surface material. Empty uses ordered alpha blending."`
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
		if d.Region != "" {
			return visual2d.SpriteDocument{}, errors.New("Region requires a Sprite definition")
		}
		return visual2d.SpriteDocument{Texture: string(d.Texture), PixelsPerUnit: 100}, nil
	}
	data, err := read(string(d.Sprite))
	if err != nil {
		return visual2d.SpriteDocument{}, err
	}
	return visual2d.DecodeSprite(data, string(d.Sprite))
}

func (d SpriteRendererEntityData) Quad(doc visual2d.SpriteDocument, size matrix.Vec2i) (visual2d.Quad, error) {
	var frame visual2d.Frame
	if d.Sprite == "" {
		frame = visual2d.Frame{Source: matrix.Vec4i{0, 0, size[0], size[1]}, Size: size, Pivot: matrix.Vec2{matrix.Float(size[0]) / 2, matrix.Float(size[1]) / 2}}
	} else {
		if err := doc.Validate(size); err != nil {
			return visual2d.Quad{}, err
		}
		region, ok := doc.Region(d.Region)
		if d.Region == "" && len(doc.Regions) == 1 {
			region, ok = doc.Regions[0], true
		}
		if !ok {
			return visual2d.Quad{}, fmt.Errorf("unknown region %q in sprite %q", d.Region, d.Sprite)
		}
		frame = region.Frame
	}
	if d.OverridePivot {
		frame.Pivot = d.Pivot
	}
	if !(d.Opacity >= 0 && d.Opacity <= 1) || (d.DrawMode != DrawModeSimple && d.DrawMode != DrawModeFit) {
		return visual2d.Quad{}, errors.New("invalid sprite opacity or draw mode")
	}
	for _, v := range d.Tint {
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return visual2d.Quad{}, errors.New("invalid sprite tint")
		}
	}
	q, err := frame.Quad(size, doc.PixelsPerUnit, d.FlipX, d.FlipY)
	if err != nil {
		return q, err
	}
	scale := matrix.Vec2{1, 1}
	for i, n := range d.Size {
		if n < 0 || matrix.IsNaN(n) || matrix.IsInf(n, 0) {
			return q, errors.New("invalid sprite size")
		}
		if n > 0 {
			scale[i] = n * doc.PixelsPerUnit / matrix.Float(frame.Size[i])
		}
	}
	if d.DrawMode == DrawModeFit {
		f := min(scale[0], scale[1])
		if d.Size[0] == 0 {
			f = scale[1]
		} else if d.Size[1] == 0 {
			f = scale[0]
		}
		scale = matrix.Vec2{f, f}
	}
	for i := range 2 {
		q.Center[i] *= scale[i]
		q.Size[i] *= scale[i]
		if !(q.Size[i] > 0) || matrix.IsInf(q.Size[i], 0) || matrix.IsInf(q.Center[i], 0) || matrix.IsNaN(q.Center[i]) {
			return q, errors.New("sprite size outside world range")
		}
	}
	return q, nil
}

// Drawing builds an unregistered draw. Ownership and lifetime stay with the
// caller so inspector previews can replace their draw without replacing e.
func (d SpriteRendererEntityData) Drawing(e *engine.Entity, host *engine.Host, id string) (rendering.Drawing, error) {
	doc, err := d.Source(host.AssetDatabase().Read)
	if err != nil {
		return rendering.Drawing{}, err
	}
	tex, err := host.TextureCache().Texture(doc.Texture, textures.TextureFilterLinear)
	if err != nil {
		return rendering.Drawing{}, err
	}
	q, err := d.Quad(doc, matrix.Vec2i{int32(tex.Width), int32(tex.Height)})
	if err != nil {
		return rendering.Drawing{}, err
	}
	color := d.Tint
	color[3] *= d.Opacity
	return sprite.NewDrawing(host, &e.Transform, tex, q, color, string(d.Material), d.SortingLayer, d.Order, id)
}

func (d SpriteRendererEntityData) Init(e *engine.Entity, host *engine.Host) {
	draw, err := d.Drawing(e, host, string(e.Id()))
	if err != nil {
		slog.Error("loading sprite", "entity", e.Name(), "error", err)
		return
	}
	e.StoreShaderData(draw.ShaderData)
	e.OnDestroy.Add(func() { sprite.ReleaseDrawing(host, draw) })
	host.Drawings.AddDrawing(draw)
}
