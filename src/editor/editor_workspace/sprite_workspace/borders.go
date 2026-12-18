package sprite_workspace

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strconv"

	xdraw "golang.org/x/image/draw"
	"kaijuengine.com/editor/editor_workspace/slice_guides"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type borderEditor struct {
	region string
	size   matrix.Vec2
	handle int
}

var borderFields = [4]string{"borderTop", "borderRight", "borderBottom", "borderLeft"}

func borderDefaults(r visual2d.Region) visual2d.Borders {
	if r.Borders != nil {
		return *r.Borders
	}
	x, y := matrix.Floor(matrix.Float(r.Size[0])/4), matrix.Floor(matrix.Float(r.Size[1])/4)
	return visual2d.Borders{Insets: [4]matrix.Float{y, x, y, x}, Fill: true}
}

func borderMode(mode string) (label, next string) {
	switch mode {
	case "repeat":
		return "Repeat", "mirror"
	case "mirror":
		return "Mirror", "stretch"
	default:
		return "Stretch", "repeat"
	}
}

func (w *Workspace) storeBorders(b *visual2d.Borders) {
	doc := w.model.Document()
	doc.Regions[w.index].Borders = b
	err := w.model.Edit(doc)
	w.refresh()
	w.report(err)
}

func (w *Workspace) borderAction(e *document.Element) {
	if w.model == nil || w.preview != nil {
		return
	}
	id := e.Attribute("id")
	if id == "borders" && w.mode == "" {
		w.changeMode("borders")
		return
	}
	if w.mode != "borders" {
		return
	}
	r := w.doc.Regions[w.index]
	b := borderDefaults(r)
	switch id {
	case "borders", "borderDone":
		w.changeMode("")
		w.status("Select a region or drag the pivot.")
		return
	case "borderRemove":
		if r.Borders != nil {
			w.storeBorders(nil)
		} else {
			w.storeBorders(&b)
		}
		return
	case "borderFill":
		b.Fill = !b.Fill
	case "borderX":
		_, b.X = borderMode(b.X)
	case "borderY":
		_, b.Y = borderMode(b.Y)
	case "borderWidth", "borderHeight", "borderReset":
		size := matrix.Vec2FromArray(r.Size)
		if id != "borderReset" {
			for i, field := range []string{"borderWidth", "borderHeight"} {
				n, err := strconv.ParseInt(w.input(field), 10, 32)
				if err != nil || n <= 0 {
					w.refreshBorders()
					w.status("Preview dimensions must be positive whole pixels.")
					return
				}
				size[i] = matrix.Float(n)
			}
		}
		w.borders.size = size
		w.refreshBorders()
		return
	default:
		if !slices.Contains(borderFields[:], id) {
			return
		}
		for i, field := range borderFields {
			n, err := strconv.ParseFloat(w.input(field), 32)
			if err != nil {
				w.refreshBorders()
				w.status("Enter border sizes in source pixels.")
				return
			}
			b.Insets[i] = matrix.Float(n)
		}
		if err := b.Validate(r.Size); err != nil {
			w.refreshBorders()
			w.report(err)
			return
		}
	}
	w.storeBorders(&b)
}

func (w *Workspace) refreshBorders() {
	r := w.doc.Regions[w.index]
	if w.borders.region != r.ID {
		w.borders = borderEditor{region: r.ID, size: matrix.Vec2FromArray(r.Size)}
		w.view.fit(r.Size)
		w.view.drag = ""
	}
	b := borderDefaults(r)
	w.field("borderWidth", w.borders.size[0])
	w.field("borderHeight", w.borders.size[1])
	x, _ := borderMode(b.X)
	y, _ := borderMode(b.Y)
	w.text("borderX", "X · "+x)
	w.text("borderY", "Y · "+y)
	w.active("borderFill", b.Fill)
	w.text("borderFill", "Fill center")
	if r.Borders == nil {
		w.text("borderRemove", "Add borders")
		w.status("Preview only. Add borders, drag a guide or edit an inset to keep these cuts.")
	} else {
		w.text("borderRemove", "Remove borders")
		w.status("Drag a guide. Resize the preview below the region list using Width / H.")
	}
	w.syncInsets(b)
	w.view.dirty = true
}
func (w *Workspace) syncInsets(b visual2d.Borders) {
	for i, field := range borderFields {
		w.field(field, b.Insets[i])
	}
	m := b.Minimum()
	label := fmt.Sprintf("Minimum %g × %g px", m[0], m[1])
	if w.borders.size[0] < m[0] || w.borders.size[1] < m[1] {
		label += " · Compressed"
	}
	w.text("borderMin", label)
}
func (w *Workspace) updateBorders(p matrix.Vec2, inside bool) bool {
	if w.mode != "borders" {
		return false
	}
	c := &w.view
	r := w.doc.Regions[w.index]
	b := borderDefaults(r)
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	if k.KeyDown(hid.KeyboardKeyEscape) && !w.IsFocusedOnInput() {
		if c.drag == "" {
			w.changeMode("")
			return true
		}
		c.drag = ""
		w.refreshBorders()
	}
	g := slice_guides.Guides{Size: matrix.Vec2FromArray(r.Size), Insets: b.Insets, At: c.origin, Extent: matrix.Vec2FromArray(r.Size).Scale(c.scale)}
	if c.drag == "" && inside {
		switch {
		case m.Scrolled():
			c.zoomAt(p, c.scale*matrix.Pow(1.25, matrix.Clamp(m.ScrollY, -4, 4)))
		case m.Pressed(hid.MouseButtonMiddle):
			c.drag = "pan"
			c.last = p
		case m.Pressed(hid.MouseButtonLeft):
			if i := g.Hit(p, w.Host.UIScale()); i >= 0 {
				c.drag = "border"
				w.borders.handle = i
				c.start = p
				c.dirty = true
			}
		}
	}
	switch c.drag {
	case "pan":
		c.origin = c.origin.Add(p.Subtract(c.last))
		c.last = p
		c.dirty = true
		if !m.Held(hid.MouseButtonMiddle) && !m.Pressed(hid.MouseButtonMiddle) {
			c.drag = ""
		}
	case "border":
		if !inside || (!m.Pressed(hid.MouseButtonLeft) && !m.Held(hid.MouseButtonLeft) && !m.Released(hid.MouseButtonLeft)) {
			c.drag = ""
			w.refreshBorders()
		} else {
			b.Insets = g.Move(w.borders.handle, p)
			if c.last != p || c.dirty {
				c.dirty = true
				w.syncInsets(b)
			}
			c.last = p
			if m.Released(hid.MouseButtonLeft) {
				c.drag = ""
				if p != c.start {
					w.storeBorders(&b)
				} else {
					b = borderDefaults(r)
					w.refreshBorders()
				}
			}
		}
	}
	if c.dirty {
		c.dirty = false
		g.At, g.Extent, g.Insets = c.origin, g.Size.Scale(c.scale), b.Insets
		w.paintBorders(r, b, g)
	}
	return true
}

func (w *Workspace) paintBorders(r visual2d.Region, b visual2d.Borders, g slice_guides.Guides) {
	c := &w.view
	dst := raster(&c.sheet, c.area)
	source := c.box(matrix.Vec4i{0, 0, r.Size[0], r.Size[1]})
	// Show only this packed region, restoring the trimmed padding as transparency.
	blank := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	composite(dst, source, blank, blank.Bounds())
	s := r.Source
	part := image.Rect(int(s[0]), int(s[1]), int(s[0]+s[2]), int(s[1]+s[3]))
	visible := c.box(matrix.Vec4i{r.Trim[0], r.Trim[1], s[2], s[3]})
	xdraw.NearestNeighbor.Scale(dst, visible, w.source, part, draw.Over, nil)
	outline(dst, source, color.RGBA{160, 170, 180, 255})
	for i := range 4 {
		at, span := g.Line(i, 2*w.Host.UIScale())
		tint := color.RGBA{75, 221, 238, 255}
		if i%2 == 1 {
			tint = color.RGBA{255, 192, 89, 255}
		}
		if c.drag == "border" && i == w.borders.handle {
			tint = color.RGBA{255, 255, 255, 255}
		}
		fill(dst, image.Rect(pixel(at[0]), pixel(at[1]), pixel(at[0]+span[0]), pixel(at[1]+span[1])), tint)
	}
	w.report(w.present("canvas", dst))
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))
	area := w.el("preview").UI.Layout().PixelSize()
	if area[0] < 4 || area[1] < 4 {
		return
	}
	size := w.borders.size
	factor := min((area[0]-4)/size[0], (area[1]-4)/size[1])
	width, height := max(1, pixel(size[0]*factor)), max(1, pixel(size[1]*factor))
	layout, err := b.Layout(r.Frame, size)
	if err != nil {
		w.report(err)
		return
	}
	scaled := paint.RasterSprite(w.source, layout, image.Rect(0, 0, width, height), matrix.Vec2{}, size.Divide(matrix.Vec2{matrix.Float(width), matrix.Float(height)}))
	thumb := raster(&c.thumbnail, area)
	at := image.Pt((thumb.Bounds().Dx()-width)/2, (thumb.Bounds().Dy()-height)/2)
	composite(thumb, scaled.Bounds().Add(at), scaled, scaled.Bounds())
	w.report(w.present("preview", thumb))
}
