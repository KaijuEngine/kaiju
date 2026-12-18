package sprite_workspace

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	xdraw "golang.org/x/image/draw"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type canvas struct {
	area, origin, start, last matrix.Vec2
	scale                     matrix.Float
	grid, draw, dirty         bool
	drag                      string
	sheet, thumbnail          *image.RGBA
}

func (c *canvas) fit(size matrix.Vec2i) {
	extent := matrix.Vec2FromArray(size)
	c.scale = matrix.Clamp(min((c.area[0]-40)/extent[0], (c.area[1]-40)/extent[1]), .001, 32)
	if c.scale >= 1 {
		c.scale = matrix.Floor(c.scale)
	}
	c.origin = c.area.Subtract(extent.Scale(c.scale)).Scale(.5)
	c.dirty = true
}
func (c *canvas) zoomAt(p matrix.Vec2, scale matrix.Float) {
	if c.scale <= 0 {
		return
	}
	pt := c.point(p)
	c.scale = matrix.Clamp(scale, .001, 128)
	c.origin = p.Subtract(pt.Scale(c.scale))
	c.dirty = true
}
func (c *canvas) point(p matrix.Vec2) matrix.Vec2  { return p.Subtract(c.origin).Scale(1 / c.scale) }
func (c *canvas) screen(p matrix.Vec2) matrix.Vec2 { return c.origin.Add(p.Scale(c.scale)) }
func topLeft(r visual2d.Region) matrix.Vec2 {
	return matrix.Vec2{matrix.Float(r.Source[0] - r.Trim[0]), matrix.Float(r.Source[1] - r.Trim[1])}
}
func hit(regions []visual2d.Region, p matrix.Vec2) int {
	for i := len(regions) - 1; i >= 0; i-- {
		r := regions[i].Source
		if p[0] >= matrix.Float(r[0]) && p[1] >= matrix.Float(r[1]) && p[0] < matrix.Float(r[0]+r[2]) && p[1] < matrix.Float(r[1]+r[3]) {
			return i
		}
	}
	return -1
}
func (c *canvas) rectangle(size matrix.Vec2i) matrix.Vec4i {
	var r matrix.Vec4i
	from, to := c.point(c.start), c.point(c.last)
	for i := range 2 {
		r[i] = int32(matrix.Floor(matrix.Clamp(min(from[i], to[i]), 0, matrix.Float(size[i]))))
		r[i+2] = int32(matrix.Ceil(matrix.Clamp(max(from[i], to[i]), 0, matrix.Float(size[i])))) - r[i]
	}
	return r
}
func (w *Workspace) Update(dt float64) {
	if !w.IsBlurred && w.artJob != nil {
		w.pollArtwork()
	}
	if w.model == nil || w.IsBlurred {
		return
	}
	if w.regions != nil && len(w.doc.Regions) > pageSize {
		w.regions.Resize()
	}
	area := w.el("canvas").UI
	size := area.Layout().PixelSize()
	if !area.IsActive() || size[0] < 2 || size[1] < 2 {
		return
	}
	c := &w.view
	if c.area != size {
		c.area = size
		c.fit(w.canvasSize())
	}
	p, inside := area.CursorPositionInBox()
	p = p.Multiply(size)
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	inside = inside && area.PaintContainsPoint(m.CenteredPosition())
	if w.rigMode() {
		w.updateRig(dt, p, inside)
		return
	}
	if w.updateBorders(p, inside) {
		return
	}
	if w.mode == "animate" {
		w.updateClip(dt)
	} else if w.mode == "tileset" {
		w.updateTileClip(dt)
	}
	r := w.doc.Regions[w.index]
	if k.KeyDown(hid.KeyboardKeyEscape) && !w.IsFocusedOnInput() {
		w.cancelPreview()
	}
	if c.drag != "" {
		if c.drag == "pan" {
			c.origin = c.origin.Add(p.Subtract(c.last))
		}
		if c.last != p {
			c.dirty = true
		}
		c.last = p
		if !m.Held(hid.MouseButtonLeft) && !m.Held(hid.MouseButtonMiddle) {
			switch c.drag {
			case "rect":
				rect := c.rectangle(w.model.Size())
				if rect[2] > 0 && rect[3] > 0 {
					w.report(w.beginSlice(authoring.SliceOptions{Mode: "rect", Rect: rect}))
				}
			case "pivot":
				d := w.model.Document()
				d.Regions[w.index].Pivot = c.point(p).Subtract(topLeft(r))
				w.report(w.model.Edit(d))
				w.refresh()
			}
			c.drag = ""
			c.dirty = true
		}
	} else if inside {
		switch {
		case m.Scrolled():
			c.zoomAt(p, c.scale*matrix.Pow(1.25, matrix.Clamp(m.ScrollY, -4, 4)))
		case m.Pressed(hid.MouseButtonMiddle):
			c.drag = "pan"
		case m.Pressed(hid.MouseButtonLeft) && w.preview == nil && w.mode == "":
			if c.draw {
				c.drag = "rect"
			} else if p.Distance(c.screen(topLeft(r).Add(r.Pivot))) < 9*w.Host.Window.UIScale() {
				c.drag = "pivot"
			} else {
				w.selectIndex(hit(w.doc.Regions, c.point(p)))
			}
		}
		if c.drag != "" {
			c.start = p
			c.last = p
			c.dirty = true
		}
	}
	if c.dirty {
		c.dirty = false
		w.paint()
	}
}

func raster(dst **image.RGBA, size matrix.Vec2) *image.RGBA {
	bounds := image.Rect(0, 0, int(size[0]), int(size[1]))
	if *dst == nil || (*dst).Bounds() != bounds {
		*dst = image.NewRGBA(bounds)
	}
	draw.Draw(*dst, bounds, image.NewUniform(color.RGBA{26, 30, 37, 255}), image.Point{}, draw.Src)
	return *dst
}
func pixel(v matrix.Float) int { return int(matrix.Round(v)) }
func (c *canvas) box(s matrix.Vec4i) image.Rectangle {
	a := c.screen(matrix.Vec2{matrix.Float(s[0]), matrix.Float(s[1])})
	b := c.screen(matrix.Vec2{matrix.Float(s[0] + s[2]), matrix.Float(s[1] + s[3])})
	return image.Rect(pixel(a[0]), pixel(a[1]), pixel(b[0]), pixel(b[1]))
}
func fill(dst *image.RGBA, r image.Rectangle, tint color.RGBA) {
	draw.Draw(dst, r, image.NewUniform(tint), image.Point{}, draw.Src)
}
func outline(dst *image.RGBA, r image.Rectangle, tint color.RGBA) {
	if r.Empty() || !dst.Bounds().Overlaps(r) {
		return
	}
	x, y, b, h := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	fill(dst, image.Rect(x, y, b, y+1), tint)
	fill(dst, image.Rect(x, h-1, b, h), tint)
	fill(dst, image.Rect(x, y, x+1, h), tint)
	fill(dst, image.Rect(b-1, y, b, h), tint)
}
func composite(dst *image.RGBA, area image.Rectangle, src *image.NRGBA, part image.Rectangle) {
	checkerboard(dst, area)
	xdraw.NearestNeighbor.Scale(dst, area, src, part, draw.Over, nil)
}
func checkerboard(dst *image.RGBA, area image.Rectangle) {
	clip := area.Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		row := dst.Pix[y*dst.Stride:]
		for x := clip.Min.X; x < clip.Max.X; x++ {
			value := byte(56 + ((x/9+y/9)%2)*18)
			i := 4 * x
			row[i], row[i+1], row[i+2] = value, value+4, value+10
		}
	}
}

func (w *Workspace) paint() {
	c := &w.view
	dst := raster(&c.sheet, c.area)
	if w.rigMode() {
		w.paintRig(dst)
		return
	}
	if w.mode == "tileset" {
		w.paintTile(dst)
		return
	}
	if w.mode == "animate" {
		w.paintClip(dst)
		return
	}
	if w.mode == "layers" {
		w.paintLayers(dst)
		return
	}
	size := w.model.Size()
	rect := c.box(matrix.Vec4i{0, 0, size[0], size[1]})
	composite(dst, rect, w.source, w.source.Bounds())
	if c.grid && c.scale >= 8 {
		clip := rect.Intersect(dst.Bounds())
		grid := color.RGBA{74, 80, 90, 255}
		for x := max(0, int(-c.origin[0]/c.scale)); x < int(size[0]); x++ {
			at := pixel(c.origin[0] + matrix.Float(x)*c.scale)
			if at >= clip.Max.X {
				break
			}
			fill(dst, image.Rect(at, clip.Min.Y, at+1, clip.Max.Y), grid)
		}
		for y := max(0, int(-c.origin[1]/c.scale)); y < int(size[1]); y++ {
			at := pixel(c.origin[1] + matrix.Float(y)*c.scale)
			if at >= clip.Max.Y {
				break
			}
			fill(dst, image.Rect(clip.Min.X, at, clip.Max.X, at+1), grid)
		}
	}
	cyan, amber := color.RGBA{83, 210, 238, 255}, color.RGBA{255, 193, 87, 255}
	regions := w.doc.Regions
	if w.preview != nil {
		regions = w.preview.Regions
	}
	for _, r := range regions {
		outline(dst, c.box(r.Source), cyan)
	}
	r := w.doc.Regions[w.index]
	if w.preview == nil {
		outline(dst, c.box(r.Source), amber)
		v := c.screen(topLeft(r).Add(r.Pivot))
		if c.drag == "pivot" {
			v = c.last
		}
		x, y := pixel(v[0]), pixel(v[1])
		fill(dst, image.Rect(x-8, y-1, x+9, y+2), amber)
		fill(dst, image.Rect(x-1, y-8, x+2, y+9), amber)
		if c.drag == "rect" {
			outline(dst, c.box(c.rectangle(size)), amber)
		}
	}
	w.report(w.present("canvas", dst))
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))
	area := w.el("preview").UI.Layout().PixelSize()
	if area[0] < 2 || area[1] < 2 {
		return
	}
	thumb := raster(&c.thumbnail, area)
	s := r.Source
	src := image.Rect(int(s[0]), int(s[1]), int(s[0]+s[2]), int(s[1]+s[3]))
	preview := canvas{area: area}
	preview.fit(matrix.Vec2i{s[2], s[3]})
	composite(thumb, preview.box(matrix.Vec4i{0, 0, s[2], s[3]}), w.source, src)
	w.report(w.present("preview", thumb))
}

// Reuse a bounded set of padded textures across resizes, as Material Studio
// does for graph previews. Only the current panel's pixels are uploaded.
func (w *Workspace) present(id string, img *image.RGBA) error {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	tw, th := 256, 256
	for tw < width {
		tw *= 2
	}
	for th < height {
		th *= 2
	}
	key := fmt.Sprintf("__editor/sprite/%s/%dx%d", id, tw, th)
	cache := w.Host.TextureCache()
	tex, ok := cache.Find(key, textures.TextureFilterNearest)
	if !ok {
		padded := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(padded, img.Bounds(), img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, padded.Pix, tw, th, textures.TextureFilterNearest)
		if err != nil {
			return err
		}
	} else {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(width), int32(height)}, Pixels: img.Pix}})
	}
	e := w.el(id)
	if e.UIPanel.Background() != tex {
		e.UIPanel.SetBackground(tex)
		e.UIPanel.SetColor(matrix.ColorWhite())
	}
	e.UI.ShaderData().UVs = matrix.Vec4{0, 1 - matrix.Float(height)/matrix.Float(th), matrix.Float(width) / matrix.Float(tw), matrix.Float(height) / matrix.Float(th)}
	return nil
}
