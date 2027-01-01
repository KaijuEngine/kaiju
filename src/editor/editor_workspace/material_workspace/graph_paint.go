package material_workspace

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"kaijuengine.com/editor/editor_theme"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Use one painted panel, not a UI entity per pin or per wire segment. The
// cache retains a bounded set of power-of-two textures across window resizes.
// Upload only the visible subrectangle and only after the view changes.
func (v *graphView) present() {
	w, h := v.img.Rect.Dx(), v.img.Rect.Dy()
	tw, th := 512, 512
	for tw < w {
		tw *= 2
	}
	for th < h {
		th *= 2
	}
	key := fmt.Sprintf("__editor/materials/canvas/%dx%d", tw, th)
	cache := v.w.Host.TextureCache()
	tex, ok := cache.Find(key, textures.TextureFilterNearest)
	if !ok {
		padded := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(padded, v.img.Rect, v.img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, padded.Pix, tw, th, textures.TextureFilterNearest)
		if err != nil {
			v.w.report(err)
			return
		}
	} else {
		tex.WritePixels(v.w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{
			Region: matrix.Vec4i{0, 0, int32(w), int32(h)}, Pixels: v.img.Pix,
		}})
	}
	e := v.w.el("canvas")
	if e.UIPanel.Background() != tex {
		e.UIPanel.SetBackground(tex)
		e.UIPanel.SetColor(matrix.ColorWhite())
	}
	uv := matrix.Vec4{0, 1 - v.size[1]/matrix.Float(th), v.size[0] / matrix.Float(tw), v.size[1] / matrix.Float(th)}
	e.UI.ShaderData().UVs = uv
}

type graphFonts struct {
	regular, bold *opentype.Font
	sizes         map[int]font.Face
}

func (f *graphFonts) close() {
	for _, face := range f.sizes {
		face.Close()
	}
}
func (f *graphFonts) face(size int, bold bool) font.Face {
	if f.sizes == nil {
		f.regular, _ = opentype.Parse(goregular.TTF)
		f.bold, _ = opentype.Parse(gobold.TTF)
		f.sizes = map[int]font.Face{}
	}
	key, source := size, f.regular
	if bold {
		key, source = -size, f.bold
	}
	if face := f.sizes[key]; face != nil {
		return face
	}
	face, err := opentype.NewFace(source, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	} // embedded, immutable fonts and bounded integer sizes
	f.sizes[key] = face
	return face
}
func graphRGB(c matrix.Color) uint32 {
	r, g, b, _ := c.AsColor8().RGBA()
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}
func graphColor(rgb uint32) color.RGBA {
	return color.RGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
}
func graphTone(t m.Type) uint32 {
	switch t {
	case m.Float, m.Int:
		return 0x7cdeb0
	case m.Color:
		return 0xffc571
	case m.Texture2D, m.ColorTexture, m.Sampler:
		return 0xd79cff
	case m.Surface, m.Light:
		return 0xff8a8c
	case "":
		return 0x9199ab
	default:
		return 0x7fc6ff
	}
}

func (v *graphView) box(x, y, w, h int, c uint32) {
	// Most fills are just a few pixels (ports, strokes and minimap).
	// Avoid allocating an image.Uniform and boxed color for each span.
	x1, y1 := min(x+w, v.img.Rect.Max.X), min(y+h, v.img.Rect.Max.Y)
	x, y = max(x, 0), max(y, 0)
	if x >= x1 || y >= y1 {
		return
	}
	start := v.img.PixOffset(x, y)
	row := v.img.Pix[start : start+4*(x1-x)]
	col := graphColor(c)
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = col.R, col.G, col.B, 255
	}
	for j := y + 1; j < y1; j++ {
		start += v.img.Stride
		copy(v.img.Pix[start:], row)
	}
}
func (v *graphView) outline(x, y, w, h int, c uint32) {
	v.box(x, y, w, 1, c)
	v.box(x, y+h-1, w, 1, c)
	v.box(x, y, 1, h, c)
	v.box(x+w-1, y, 1, h, c)
}
func (v *graphView) label(x, y, size, width int, s string, c uint32, bold bool) {
	if size < 7 || width <= 0 || s == "" {
		return
	}
	face := v.fonts.face(min(size, 24), bold)
	if font.MeasureString(face, s).Ceil() > width {
		runes := []rune(s)
		ellipsis := "…"
		count := 0
		for w := font.MeasureString(face, ellipsis); count < len(runes); count++ {
			advance, _ := face.GlyphAdvance(runes[count])
			w += advance
			if w.Ceil() > width {
				break
			}
		}
		s = string(runes[:count]) + ellipsis
	}
	d := font.Drawer{Dst: v.img, Src: image.NewUniform(graphColor(c)), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

func (v *graphView) dot(p matrix.Vec2, r matrix.Float, c uint32) {
	x, y := int(matrix.Round(p[0])), int(matrix.Round(p[1]))
	rad := int(r)
	for j := -rad; j <= rad; j++ {
		dx := int(matrix.Sqrt(r*r - matrix.Float(j*j)))
		v.box(x-dx, y+j, dx*2+1, 1, c)
	}
}

func (v *graphView) draw() {
	width, height := int(v.size[0]), int(v.size[1])
	if v.img == nil || v.img.Rect.Dx() != width || v.img.Rect.Dy() != height {
		v.img = image.NewRGBA(image.Rect(0, 0, width, height))
	}
	v.box(0, 0, width, height, graphRGB(editor_theme.Base))
	spacing := 24 * v.zoom
	for spacing < 14 {
		spacing *= 2
	}
	grid := graphColor(graphRGB(editor_theme.Edge))
	for y := matrix.Mod(v.pan[1], spacing); y < v.size[1]; y += spacing {
		for x := matrix.Mod(v.pan[0], spacing); x < v.size[0]; x += spacing {
			v.img.SetRGBA(int(x), int(y), grid)
		}
	}
	for _, f := range v.w.state.Frames {
		if f.Scope != v.Scope() {
			continue
		}
		lo, hi := v.bounds(f.Nodes)
		if hi[0] < lo[0] {
			continue
		}
		a, b := v.screen(lo.Subtract(matrix.Vec2{12, 35})), v.screen(hi.Add(matrix.Vec2{12, 12}))
		x, y, w, h := int(a[0]), int(a[1]), int(b[0]-a[0]), int(b[1]-a[1])
		v.box(x, y, w, h, 0x222c36)
		v.outline(x, y, w, h, 0x5a768d)
		v.label(x+6, y+int(17*v.zoom), int(12*v.zoom), w-12, f.Label, 0xaccde9, true)
	}
	v.wires()
	for _, id := range v.model.Order {
		v.card(id)
	}
	switch v.drag {
	case "wire":
		src, dst := v.screen(v.point(v.grab)), v.last
		if v.grab.pin >= 0 {
			src, dst = dst, src
		}
		v.curve(src, dst, graphRGB(editor_theme.Hot), nil)
	case "box":
		a, b := matrix.Vec2Min(v.start, v.last), matrix.Vec2Max(v.start, v.last)
		v.outline(int(a[0]), int(a[1]), int(b[0]-a[0]), int(b[1]-a[1]), graphRGB(editor_theme.Hot))
	}
	v.drawMap()
	title := v.w.state.Doc.Name
	if len(v.path) > 0 {
		title += "   /   " + strings.Join(v.path, "   /   ")
	}
	v.box(0, 0, width, 22, graphRGB(editor_theme.Header))
	v.label(10, 15, 11, width-80, title, graphRGB(editor_theme.Text), true)
	v.label(width-55, 15, 11, 50, fmt.Sprintf("%.0f%%", 100*v.zoom), graphRGB(editor_theme.Subtle), false)
	messages := v.w.messages()
	tip := messages.Label("editor.material.help.graph_paint.move", "Wheel zoom    Drag pan    Shift select    Alt + pin disconnect    Alt + wire bend    Home output")
	if v.drag == "wire" {
		tip = messages.Label("editor.material.help.graph_paint.drop", "Drop on a highlighted pin to connect    Esc cancel")
	}
	if n := v.model.Nodes[v.hover.id]; n != nil {
		h := v.hover
		switch {
		case h.pin >= 0 && h.pin < len(v.model.Pins[h.id]):
			tip = fmt.Sprintf("%s  /  %s    %v    %s", h.id, v.model.Pins[h.id][h.pin], v.model.InputTypes(h.id, h.pin), messages.Label("editor.material.help.graph_paint.disconnect", "Alt + click to disconnect"))
		case h.pin == -1:
			tip = fmt.Sprintf("%s    %s %s", h.id, v.model.Types[h.id], messages.Label("editor.material.help.graph_paint.connect", "output    Drag to connect"))
		case n.Op == "call":
			tip = n.Ref + "    " + messages.Label("editor.material.help.graph_paint.shared", "Double-click to edit the shared function")
		case n.Op == "const" && (n.Type == m.Float || n.Type == m.Int):
			tip = h.id + "    " + messages.Label("editor.material.help.graph_paint.adjust", "Drag the value horizontally to adjust")
		case v.zoom < .7:
			tip = h.id + "    " + n.Op + "    " + string(v.model.Types[h.id])
		}
		if owner, ok := v.nodeProtection(h.id); ok {
			tip = messages.Label("editor.material.help.graph_paint.owner", "Protected by") + " " + v.w.fixedCaption(owner.Kind) + " " + owner.ID + "    " + messages.Label("editor.material.help.graph_paint.release", "Release in Settings")
		}
	}
	if v.issue == outputID {
		tip = messages.Label("editor.material.help.graph_paint.output", "Check output connections    Home to center output") + "    " + tip
	} else if v.issue != "" {
		tip = messages.Label("editor.material.help.graph_paint.check", "Check") + " " + v.issue + "    " + tip
	}
	v.box(0, height-20, width, 20, graphRGB(editor_theme.Header))
	v.label(10, height-6, 11, width-20, tip, graphRGB(editor_theme.Subtle), false)
}

func (v *graphView) card(id string) {
	p := v.screen(v.position(id))
	unit := func(n matrix.Float) int { return int(matrix.Round(n * v.zoom)) }
	x, y, w, h := int(p[0]), int(p[1]), unit(cardWidth), unit(v.height(id))
	if x+w < 0 || x >= int(v.size[0]) || y+h < 0 || y >= int(v.size[1]) {
		return
	}
	n := v.model.Nodes[id]
	kind := v.model.Types[id]
	tone := graphTone(kind)
	edge, bar := uint32(0x536071), uint32(0x38475b)
	switch n.Op {
	case "call":
		bar = 0x554071
	case "const":
		bar = 0x345447
	case "param", "input":
		bar = 0x285463
	case "output":
		bar = 0x773a45
	}
	if v.selected[id] {
		edge = graphRGB(editor_theme.Hot)
	}
	if v.issue == id {
		edge = 0xffce70
	}
	v.box(x+2, y+3, w, h, graphRGB(editor_theme.Input))
	v.box(x, y, w, h, graphRGB(editor_theme.Header))
	v.box(x, y, w, unit(25), bar)
	v.outline(x, y, w, h, edge)
	if v.selected[id] || v.issue == id {
		v.outline(x-1, y-1, w+2, h+2, edge)
	}
	if v.zoom < .18 {
		return
	}
	title := v.w.libraryName(n.ID, n.Label)
	if title == "" {
		title = n.Ref
	}
	if title == "" {
		title = strings.ReplaceAll(n.Op, "_", " ")
	}
	text := func(ax, ay, size, limit matrix.Float, s string, c uint32, b bool) {
		v.label(x+unit(ax), y+unit(ay), unit(size), unit(limit), s, c, b)
	}
	if v.zoom < .55 {
		v.label(x+4, y+min(h-2, 12), 10, w-8, title, 0xf2f6fa, true)
		return
	}
	start := matrix.Float(10)
	if _, locked := v.nodeProtection(id); locked {
		// Draw the padlock directly so the graph needs no icon font.
		const gold = 0xffd495
		v.outline(x+unit(9), y+unit(5), unit(8), unit(10), gold)
		v.box(x+unit(7), y+unit(11), unit(12), unit(8), gold)
		start = 24
	}
	if q := &v.w.quality; q.overlay && id != outputID {
		ops := q.nodes[id]
		shade := uint32(0xb0c0d0)
		if ops > 0 {
			shade = 0x8fe3bf
		}
		if ops >= 8 {
			shade = 0xffd279
		}
		if ops >= 24 {
			shade = 0xff9578
		}
		text(start, 17, 13, 120-start, title, 0xf2f6fa, true)
		text(122, 17, 12, 49, fmt.Sprintf("%d IR", ops), shade, true)
	} else {
		text(start, 17, 13, 163-start, title, 0xf2f6fa, true)
	}
	if id != outputID {
		text(10, v.height(id)-8, 11, 154, n.Op+"   "+string(kind), tone, false)
		if v.drag == "wire" && v.grab.pin >= 0 {
			if id != v.grab.id && v.model.Accepts(v.grab.id, v.grab.pin, kind) {
				tone = 0xffefac
			} else {
				tone = 0x485367
			}
		}
		v.dot(v.screen(v.point(graphHit{id, -1})), max(2, 5*v.zoom), tone)
	}
	for pin, name := range v.model.Pins[id] {
		ph := graphHit{id, pin}
		src := ""
		if pin < len(n.Args) {
			src = n.Args[pin]
		}
		c := graphTone(v.model.Types[src])
		if v.drag == "wire" && v.grab.pin < 0 {
			if id != v.grab.id && v.model.Accepts(id, pin, v.model.Types[v.grab.id]) {
				c = 0xffefac
			} else {
				c = 0x485367
			}
		}
		v.dot(v.screen(v.point(ph)), max(2, 5*v.zoom), c)
		if src == "" {
			v.dot(v.screen(v.point(ph)), max(1, 2*v.zoom), graphRGB(editor_theme.Base))
		}
		text(12, pinStart+4+matrix.Float(pin*rowHeight), 12, 146, name, 0xd6e0eb, false)
	}
	value := n.Value
	if v.zoom >= .55 && n.Op != "param" && n.Op != "const" {
		v.swatch(v.thumbnail(id), x+unit(129), y+unit(29), unit(27))
	}
	if n.Op == "param" {
		for _, param := range v.w.state.Doc.Parameters {
			if param.ID == n.Ref {
				value = param.Default
				break
			}
		}
	}
	if len(value) > 0 {
		if kind == m.Color && len(value) == 3 {
			ch := func(linear matrix.Float) uint32 {
				return uint32(255 * matrix.Pow(min(1, max(0, linear)), matrix.Float(1/float32(2.2))))
			}
			v.box(x+unit(10), y+unit(32), unit(144), unit(19), ch(value[0])<<16|ch(value[1])<<8|ch(value[2]))
		} else if len(value) == 1 {
			f := value[0]
			if v.drag == "scrub" && v.grab.id == id {
				f = v.scrub(n)
			}
			v.box(x+unit(10), y+unit(31), unit(144), unit(20), graphRGB(editor_theme.Input))
			text(16, 45, 12, 132, fmt.Sprintf("%.5g", f), graphRGB(editor_theme.Text), false)
		} else {
			text(10, 44, 12, 144, fmt.Sprint(value), graphRGB(editor_theme.Text), false)
		}
	}
}
