// Package motiondoc loads serializable drawings and animated compositions.
// Building a document does not load files, evaluate scripts or draw a frame.
package motiondoc

import (
	"fmt"
	"strings"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

const (
	maxShapes = 4096
	maxDepth  = 16
	maxText   = 16384
	maxPoints = 16384
)

type builder struct {
	canvas                           *motion.Canvas
	shapes, text, vertices, commands int
	accept                           func(string) bool
	ids                              map[string]*motion.Shape
}

// Path validates a command array for standalone path inspection.
func Path(commands any) (*motion.Path, error) {
	o := read(map[string]any{"commands": commands})
	p := new(builder).path(o, nil)
	if err := o.finish(); err != nil {
		return nil, err
	}
	return p, nil
}

// Text adds a text block to a scratch canvas for measurement. Only layout
// and glyph properties are accepted. Placement does not affect measurement.
func Text(c *motion.Canvas, a map[string]any) (*motion.Shape, error) {
	if c == nil {
		return nil, fmt.Errorf("text measurement needs a canvas")
	}
	o := read(a)
	b := builder{canvas: c}
	s := b.label(o)
	if err := o.finish(); err != nil {
		return nil, err
	}
	return s, nil
}

// Build accepts only bundled images.
func Build(a map[string]any) (*motion.Canvas, error) {
	return BuildWithImages(a, nil)
}

// BuildWithImages also accepts project image IDs validated by accept.
func BuildWithImages(a map[string]any, accept func(string) bool) (*motion.Canvas, error) {
	if _, versioned := a["version"]; versioned {
		c, err := Document(a).Compile(nil, accept)
		if err != nil {
			return nil, err
		}
		return c.Canvas, nil
	}
	return buildResolved(a, nil, accept)
}

func buildResolved(d Document, params map[string]any, accept func(string) bool) (*motion.Canvas, error) {
	o := read(map[string]any(d))
	w, h := matrix.Float(o.integer("width", 1, 8192)), matrix.Float(o.integer("height", 1, 8192))
	b := builder{canvas: motion.New(w, h), accept: accept, ids: make(map[string]*motion.Shape)}
	if o.has("background") {
		b.canvas.Rect(0, 0, w, h).FillPaint(o.paint("background")).Order(-1000001)
	}
	var items []any
	if o.has("shapes") || !o.has("script") {
		items = o.list("shapes", maxShapes)
	}
	if o.err != nil {
		return nil, o.err
	}
	if err := b.add(items, 1, 1); err != nil {
		return nil, fmt.Errorf("shapes%w", err)
	}
	if err := b.animation(o, params); err != nil {
		return nil, err
	}
	return b.canvas, nil
}

func (b *builder) add(items []any, depth int, scale matrix.Float) error {
	b.shapes += len(items)
	if b.shapes > maxShapes || depth > maxDepth && len(items) > 0 {
		return fmt.Errorf(" exceeds %d shapes or %d nesting levels", maxShapes, maxDepth)
	}
	for i, raw := range items {
		o := read(raw)
		if err := b.shape(o, depth, scale); err != nil {
			return fmt.Errorf("[%d]: %w", i+1, err)
		}
	}
	return nil
}

func (b *builder) shape(o *object, depth int, scale matrix.Float) error {
	kind := o.str("type")
	x, y := o.optional("x"), o.optional("y")
	var s *motion.Shape
	switch kind {
	case "rect":
		s = b.canvas.Rect(x, y, o.size("width"), o.size("height"))
		if o.has("radius") {
			s.Radius(o.number("radius", o.take("radius"), 0, 1e6, false))
		}
	case "ellipse":
		s = b.canvas.Ellipse(x, y, o.size("rx"), o.size("ry"))
	case "circle":
		s = b.canvas.Circle(x, y, o.size("radius"))
	case "line":
		s = b.canvas.Line(x, y, o.coord("x2"), o.coord("y2"))
	case "arc":
		r, start, sweep := o.size("radius"), o.coord("start"), o.number("sweep", o.take("sweep"), -360, 360, false)
		s = b.canvas.Path(b.path(o, motion.ArcPath(0, 0, r, start, sweep))).At(x, y)
	case "path":
		s = b.canvas.Path(b.path(o, nil)).At(x, y)
	case "text":
		s = b.label(o).At(x, y)
	case "image":
		key := o.str("key")
		if !b.imageKey(key) {
			o.fail("unknown image key %q", key)
		}
		s = b.canvas.Image(key, x, y, o.size("width"), o.size("height"))
		if o.has("uv") {
			uv := o.tuple("uv", 4, 0, 1)
			s.UV(uv[0], uv[1], uv[2], uv[3])
		}
	case "group":
		s = b.canvas.Save().At(x, y)
		defer b.canvas.Restore()
	default:
		o.fail("unknown shape type %q", kind)
		return o.err
	}
	if o.has("id") {
		id := o.str("id")
		switch {
		case len(id) > 128:
			o.fail("id exceeds 128 bytes")
		case b.ids[id] != nil:
			o.fail("duplicate id %q", id)
		default:
			b.ids[id] = s.ID(id)
		}
	}
	factor := o.pair("scale", matrix.Vec2One())
	scale *= max(matrix.Abs(factor[0]), matrix.Abs(factor[1]))
	if scale > 1e6 {
		o.fail("cumulative scale exceeds 1e6")
	}
	s.Scale(factor.XY()).Rotate(o.optional("rotation")).Pivot(o.pair("pivot", matrix.Vec2{}).XY())
	if o.has("order") {
		s.Order(o.integer("order", -1000000, 1000000))
	}
	if o.has("opacity") {
		s.Opacity(o.number("opacity", o.take("opacity"), 0, 1, false))
	}
	if o.has("clip") {
		c := o.tuple("clip", 4, -1e6, 1e6)
		if c[2] <= 0 || c[3] <= 0 {
			o.fail("clip requires positive width and height")
		}
		s.Clip(c[0], c[1], c[2], c[3])
	}
	if kind == "group" {
		items := o.list("children", maxShapes)
		if err := o.finish(); err != nil {
			return err
		}
		if err := b.add(items, depth+1, scale); err != nil {
			return fmt.Errorf("children%w", err)
		}
		return nil
	}
	if o.has("fill") {
		s.FillPaint(o.paint("fill"))
	}
	if o.has("blend") {
		switch o.str("blend", "normal", "additive", "multiply") {
		case "additive":
			s.Blend(motion.Additive)
		case "multiply":
			s.Blend(motion.Multiply)
		}
	}
	if kind != "text" && kind != "image" {
		o.geometry(s, kind)
	}
	return o.finish()
}

func (o *object) geometry(s *motion.Shape, kind string) {
	if kind == "path" || kind == "arc" || kind == "line" {
		if o.flag("roundCaps") {
			s.RoundCaps()
		}
		if o.flag("roundJoins") {
			s.RoundJoins()
		}
	}
	if o.has("stroke") || o.has("strokeWidth") {
		paint, width := motion.Solid(matrix.ColorWhite()), matrix.Float(1)
		if o.has("stroke") {
			paint = o.paint("stroke")
		}
		if o.has("strokeWidth") {
			width = o.number("strokeWidth", o.take("strokeWidth"), 0, 1e6, false)
		}
		s.StrokePaint(paint, width)
	}
	if !o.has("glow") && !o.has("shadow") {
		return
	}
	k := "shadow"
	if o.has("glow") {
		k = "glow"
	}
	e := read(o.take(k))
	color := e.color("color", e.take("color"))
	blur := e.size("blur")
	if k == "glow" {
		s.Glow(color, blur)
	} else {
		s.Shadow(color, e.optional("x"), e.optional("y"), blur)
	}
	if err := e.finish(); err != nil {
		o.fail("%s: %w", k, err)
	}
}

func (b *builder) path(o *object, p *motion.Path) *motion.Path {
	if p == nil {
		commands := o.list("commands", maxPoints-b.commands)
		p = motion.NewPath(len(commands))
		b.commands += len(commands)
		arities := map[string]int{"M": 2, "L": 2, "Q": 4, "C": 6, "Z": 0}
		for i, v := range commands {
			a, ok := v.([]any)
			if !ok || len(a) < 1 || len(a) > 7 {
				o.fail("commands[%d] requires an opcode and coordinates", i+1)
				break
			}
			op, _ := a[0].(string)
			arity, ok := arities[op]
			if !ok || len(a) != arity+1 || (i == 0 && op != "M") {
				o.fail("invalid commands[%d], start with M and check the number of coordinates", i+1)
				break
			}
			var c [6]matrix.Float
			for j, n := range a[1:] {
				c[j] = o.number("coordinate", n, -1e6, 1e6, false)
			}
			if o.err != nil {
				break
			}
			switch op {
			case "M":
				p.MoveTo(c[0], c[1])
			case "L":
				p.LineTo(c[0], c[1])
			case "Q":
				p.QuadTo(c[0], c[1], c[2], c[3])
			case "C":
				p.CubicTo(c[0], c[1], c[2], c[3], c[4], c[5])
			case "Z":
				p.Close()
			}
			if p.Len()+b.vertices > maxPoints {
				break
			}
		}
	}
	b.vertices += p.Len()
	if b.vertices > maxPoints {
		o.fail("scene exceeds %d flattened path vertices", maxPoints)
	}
	if p.Length() == 0 {
		o.fail("path requires at least one segment")
	}
	if o.has("trim") {
		t := o.tuple("trim", 2, 0, 1)
		if t[0] > t[1] {
			o.fail("trim start exceeds end")
		}
		if t[0] != 0 || t[1] != 1 {
			p = p.Trim(t[0], t[1])
		}
	}
	return p
}

// StockImage reports which bundled texture names are safe for a drawing.
func StockImage(key string) bool {
	switch key {
	case assets.TextureSquare, assets.TextureBlankSquare, assets.TextureCube,
		assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough,
		"kaiju-icon.png", "smoke.png", "world_markers.png", "checkbox_atlas.png",
		"input_atlas.png", "minus.png", "plus.png":
		return true
	}
	return false
}

// StockFont reports which bundled font faces can supply metrics and atlases.
func StockFont(face string) bool {
	switch face {
	case "JetBrainsMono-Regular", "MaterialIcons-Regular", "NotoEmoji-Regular", "Press Start 2P",
		"OpenSans-Regular", "OpenSans-Regular.css", "OpenSans-Italic", "OpenSans-Bold", "OpenSans-BoldItalic", "OpenSans-ExtraBold",
		"OpenSans-ExtraBoldItalic", "OpenSans-Light", "OpenSans-LightItalic", "OpenSans-SemiBold", "OpenSans-SemiBoldItalic":
		return true
	}
	return false
}

func (b *builder) imageKey(key string) bool {
	if StockImage(key) {
		return true
	}
	return b.accept != nil && key != "" && len(key) <= 128 && !strings.ContainsAny(key, "/\\:\x00") && !strings.Contains(key, "..") && b.accept(key)
}

func (b *builder) label(o *object) *motion.Shape {
	text := o.str("text")
	b.text += len(text)
	if b.text > maxText {
		o.fail("scene exceeds %d text bytes", maxText)
	}
	s := b.canvas.Text(text, o.size("size")).Tracking(o.optional("tracking"))
	if o.has("align") {
		s.Align(o.str("align", "left", "center", "right"))
	}
	if o.has("font") {
		face := o.str("font")
		if !StockFont(face) {
			o.fail("unsupported font %q", face)
		}
		s.Font(face)
	}
	if o.flag("bold") {
		s.Bold()
	}
	if !o.has("glyphs") || o.err != nil {
		return s
	}
	count := 0
	for _, r := range text {
		if r != ' ' && r != '\t' && r != '\r' && r != '\n' {
			count++
		}
	}
	glyphs := map[int]motion.Glyph{}
	for i, v := range o.list("glyphs", count) {
		g := read(v)
		index := g.integer("index", 0, count-1)
		if _, found := glyphs[index]; found {
			g.fail("duplicate index %d", index)
		}
		override := motion.Glyph{Offset: g.pair("offset", matrix.Vec2{}), Scale: g.pair("scale", matrix.Vec2One()), Rotation: g.optional("rotation"), Opacity: 1}
		if g.has("opacity") {
			override.Opacity = g.number("opacity", g.take("opacity"), 0, 1, false)
		}
		if err := g.finish(); err != nil {
			o.fail("glyphs[%d]: %w", i+1, err)
			break
		}
		glyphs[index] = override
	}
	return s.EachGlyph(func(g *motion.Glyph) {
		if v, ok := glyphs[g.Index]; ok {
			g.Offset, g.Scale, g.Rotation, g.Opacity = v.Offset, v.Scale, v.Rotation, v.Opacity
		}
	})
}
