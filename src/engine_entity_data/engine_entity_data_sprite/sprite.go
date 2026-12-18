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
	Sprite             content_id.Sprite   `tip:"Choose a sprite definition and a stable region ID, or clear this field to use Texture."`
	Texture            content_id.Texture  `tip:"Display a whole image at 100 pixels per unit when Sprite is empty."`
	Region             string              `tip:"Use a region, or leave empty for the layered composition."`
	Clip               string              `tip:"Play a Sprite Studio clip by stable ID. Select a region or composition to return to a still image."`
	ClipSpeed          float32             `default:"1" tip:"Playback speed multiplier. One follows the clip timing. Zero pauses on the current frame."`
	Variation          string              `tip:"Choose the visible layer set by stable ID. Empty uses default visibility."`
	Layer              string              `tip:"Solo one layer by stable ID. Empty displays the whole variation."`
	RigPose            string              `tip:"Reusable pose by stable ID. Empty starts from the bind pose."`
	RigClip            string              `tip:"Rig animation by stable ID. Leave empty for a still pose."`
	RigTime            float32             `tip:"Preview and starting time in seconds."`
	RigSpeed           float32             `default:"1" tip:"Playback speed multiplier. Set to zero to drive time from a sequence."`
	RigBlendClip       string              `tip:"Second clip sampled at the same time."`
	RigBlend           float32             `clamp:"0,0,1" tip:"Mix between the base and second clip."`
	RigAdditiveClip    string              `tip:"Clip whose offsets are added to the mixed animation."`
	RigAdditive        float32             `clamp:"0,0,1" tip:"Amount of additive animation."`
	RigParameters      string              `tip:"JSON map of deformation parameter IDs to values, for example {\"smile\":0.5}."`
	Size               matrix.Vec2         `tip:"Logical width and height in world units. Zero keeps that axis at the source size."`
	OverridePivot      bool                `tip:"Use the pivot below instead of the source pivot."`
	Pivot              matrix.Vec2         `tip:"Pivot in pixels from the original untrimmed top left."`
	Tint               matrix.Color        `default:"1,1,1,1" tip:"RGBA multiplier. White preserves the source colors."`
	Opacity            float32             `default:"1" clamp:"1,0,1" tip:"Additional opacity from 0 to 1."`
	FlipX              bool                `tip:"Mirror horizontally about the pivot."`
	FlipY              bool                `tip:"Mirror vertically about the pivot."`
	DrawMode           DrawMode            `tip:"Simple stretches each axis. Fit preserves aspect ratio. Nine Slice keeps the source border widths."`
	OverrideBorders    bool                `tip:"Override the region's insets on this entity. The region still controls tiling and center fill."`
	Borders            matrix.Vec4         `tip:"Nine-slice insets in source pixels, in top, right, bottom, left order."`
	SortingLayer       int32               `tip:"Higher layers draw later within the same pass."`
	LayerName          string              `tip:"Name for this sorting layer. Names sort alphabetically at equal layer numbers."`
	Order              int32               `tip:"Order within this layer, from back to front."`
	SortingGroup       string              `tip:"Keep the sprites in this named group together within a layer."`
	GroupOrder         int32               `tip:"Draw the group here among other sprites. Use the same value for all group members."`
	SortY              bool                `tip:"For equal order, lower world Y draws in front."`
	SortOrigin         matrix.Vec2         `tip:"Local offset from the pivot to the Y sorting point, in world units."`
	Parallax           matrix.Vec2         `default:"1,1" tip:"Camera motion per axis. One keeps the sprite in the world, zero follows the camera."`
	CameraRelative     bool                `tip:"Use the world position as an offset from the camera center in X and Y."`
	RepeatX            bool                `tip:"Repeat across the width of the camera view with the default material."`
	RepeatY            bool                `tip:"Repeat across the height of the camera view with the default material."`
	PixelSnap          bool                `tip:"Round the displayed pivot to source pixels even when camera sprite snapping is off."`
	Material           content_id.Material `tip:"Optional textured surface material. Empty uses ordered alpha blending."`
	MaterialParameters string              `tip:"Optional Material Studio controls as JSON, e.g. {\"tint\":[1,0.5,0.25]}."`
	MaterialResponses  string              `tip:"Optional Material Studio response values as JSON, e.g. {\"fade\":0.25}."`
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
		if d.Region != "" || d.Layer != "" || d.Variation != "" || d.Clip != "" {
			return visual2d.SpriteDocument{}, errors.New("region, clip, layer and variation choices require a Sprite definition")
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

func (d SpriteRendererEntityData) validateColor() error {
	if !(d.Opacity >= 0 && d.Opacity <= 1) {
		return errors.New("invalid sprite opacity")
	}
	for _, v := range d.Tint {
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return errors.New("invalid sprite tint")
		}
	}
	return nil
}

func (d SpriteRendererEntityData) validateClip() error {
	if d.Region != "" || d.Layer != "" || d.Variation != "" || d.Sprite == "" || d.Texture != "" {
		return errors.New("select a sprite clip without a static texture, region, layer or variation")
	}
	if d.DrawMode == DrawModeNineSlice {
		return errors.New("frame clips require Simple or Fit drawing")
	}
	if d.ClipSpeed < 0 || matrix.IsInf(d.ClipSpeed, 0) || matrix.IsNaN(d.ClipSpeed) {
		return errors.New("expected non-negative finite clip speed")
	}
	return nil
}

func (d SpriteRendererEntityData) layout(doc visual2d.SpriteDocument, size matrix.Vec2i) (spriteLayout, error) {
	var l spriteLayout
	if d.Clip != "" {
		if err := d.validateClip(); err != nil {
			return l, err
		}
		clip, ok := doc.Clip(d.Clip)
		if !ok || len(clip.Frames) == 0 {
			return l, fmt.Errorf("unknown sprite clip %q", d.Clip)
		}
		d.Region = clip.Frames[0].Region
	}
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
	if d.DrawMode < DrawModeSimple || d.DrawMode > DrawModeNineSlice {
		return l, errors.New("invalid sprite draw mode")
	}
	if err := d.validateColor(); err != nil {
		return l, err
	}
	q, err := frame.Quad(size, doc.PixelsPerUnit, d.FlipX, d.FlipY)
	if err != nil {
		return l, err
	}
	if err := l.setScale(d, doc.PixelsPerUnit); err != nil {
		return l, err
	}
	l.quad = q
	err = l.resize(&l.quad)
	return l, err
}

func (l *spriteLayout) setScale(d SpriteRendererEntityData, ppu matrix.Float) error {
	l.scale = matrix.Vec2{1, 1}
	for i, n := range d.Size {
		if n < 0 || matrix.IsNaN(n) || matrix.IsInf(n, 0) {
			return errors.New("invalid sprite size")
		}
		if n > 0 {
			l.scale[i] = n * ppu / matrix.Float(l.region.Size[i])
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
	return nil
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
	return d.drawDocument(e, host, id, doc)
}

func (d SpriteRendererEntityData) Overrides(doc visual2d.SpriteDocument) (sprite.Overrides, error) {
	return sprite.ParseOverrides(string(d.Material), d.MaterialParameters, d.MaterialResponses, func(id string) bool {
		for _, layer := range doc.Layers {
			if layer.ID == id {
				return true
			}
		}
		return false
	})
}

func (d SpriteRendererEntityData) drawDocument(e *engine.Entity, host *engine.Host, id string, doc visual2d.SpriteDocument) ([]rendering.Drawing, []sprite.Part, error) {
	sample, err := d.RigSample(doc)
	if err != nil {
		return nil, nil, err
	}
	return d.drawSample(e, host, id, doc, sample)
}

func (d SpriteRendererEntityData) drawSample(e *engine.Entity, host *engine.Host, id string, doc visual2d.SpriteDocument, sample visual2d.RigSample) ([]rendering.Drawing, []sprite.Part, error) {
	inputs, err := d.Overrides(doc)
	if err != nil {
		return nil, nil, err
	}
	images := map[string]*rendering.Texture{}
	parts, err := d.sampleParts(doc, sample, func(key string) (matrix.Vec2i, error) {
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
		if err == nil {
			if err = inputs.Apply(draw.ShaderData, p.Layer); err != nil {
				sprite.ReleaseDrawing(host, draw)
			}
		}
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
	if err := d.Refresh(e, host); err != nil {
		slog.Error("loading sprite", "entity", e.Name(), "error", err)
	}
}
