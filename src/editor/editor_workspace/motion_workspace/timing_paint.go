package motion_workspace

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type timingHit struct {
	image.Rectangle
	mode, kind, id string
	key            int
}

type timingChart struct {
	img                             *image.RGBA
	face                            font.Face
	row, left, right, width, height int
	dirty                           bool
	hits                            []timingHit
	lanes                           []fields
	thumbs                          map[string]*image.RGBA
}

func (t *timingState) x(time float64) int {
	return t.left + int(math.Round(max(-2, min(3, (time-t.start)/t.span))*float64(t.right-t.left)))
}
func (t *timingState) seconds(x int) float64 {
	return t.start + t.span*float64(x-t.left)/float64(t.right-t.left)
}

func (c *timingChart) resize(width, height, row int) {
	if width == c.width && height == c.height && row == c.row {
		return
	}
	if c.face == nil || c.row != row {
		if c.face != nil {
			c.face.Close()
		}
		src, _ := opentype.Parse(goregular.TTF)
		c.face, _ = opentype.NewFace(src, &opentype.FaceOptions{Size: float64(row) * .52, DPI: 72, Hinting: font.HintingFull})
		c.thumbs = nil
	}
	c.width, c.height, c.row, c.left, c.right = width, height, row, min(width/4, 8*row), width-row/2
	c.img = image.NewRGBA(image.Rect(0, 0, width, height))
	c.dirty = true
}

func mtInk(v uint32) *image.Uniform {
	return image.NewUniform(color.RGBA{byte(v >> 16), byte(v >> 8), byte(v), 255})
}
func (c *timingChart) box(x, y, width, height int, col uint32) {
	if width <= 0 || height <= 0 {
		return
	}
	draw.Draw(c.img, image.Rect(x, y, x+width, y+height), mtInk(col), image.Point{}, draw.Src)
}
func (c *timingChart) text(x, y, width int, s string, col uint32) {
	if width <= 0 || s == "" {
		return
	}
	rect := image.Rect(x, 0, x+width, c.height)
	d := font.Drawer{Dst: c.img.SubImage(rect).(*image.RGBA), Src: mtInk(col), Face: c.face, Dot: fixed.P(x, y+c.row/5)}
	d.DrawString(s)
}
func (c *timingChart) diamond(x, y, r int, col uint32) {
	for j := -r; j <= r; j++ {
		h := r - int(math.Abs(float64(j)))
		c.box(x-h, y+j, h*2+1, 1, col)
	}
}
func (c *timingChart) hit(x, y, w, h int, mode, kind, id string, key int) {
	if w > 0 {
		c.hits = append(c.hits, timingHit{image.Rect(x, y, x+w, y+h), mode, kind, id, key})
	}
}

func (w *Workspace) drawTiming() {
	t := &w.timing
	r := t.row
	t.hits = t.hits[:0]
	t.lanes = t.lanes[:0]
	t.box(0, 0, t.width, t.height, 0x191b21)
	t.box(0, 0, t.width, 3*r, 0x232630)
	t.text(10, r/2, t.left-12, fmt.Sprintf("FRAMES    %g fps", w.comp.FPS), 0xaeb6c1)
	t.text(10, r+r/2, t.left-12, "Moments", 0xffbf85)
	t.text(10, 2*r+r/2, t.left-12, "Events", 0xcaa7ff)
	step := max(1.0, t.span*w.comp.FPS*float64(3*r)/float64(t.right-t.left))
	unit := math.Pow(10, math.Floor(math.Log10(step)))
	for _, v := range []float64{1, 2, 5, 10} {
		if v*unit >= step {
			step = v * unit
			break
		}
	}
	first := math.Ceil(t.start*w.comp.FPS/step) * step
	for i := 0; i < t.width; i++ {
		frame := first + float64(i)*step
		x := t.x(frame / w.comp.FPS)
		if x > t.right {
			break
		}
		t.box(x, 3*r/4, 1, t.height, 0x333844)
		label := fmt.Sprintf("%.0f", frame)
		textX := min(x+2, t.width-4-font.MeasureString(t.face, label).Ceil())
		t.text(textX, r/2, 3*r, label, 0x909aa9)
	}
	if t.thumbs == nil {
		t.thumbs = map[string]*image.RGBA{}
	}
	for _, kind := range []string{"moment", "event"} {
		y, col := r+r/2, uint32(0xffbf85)
		if kind == "event" {
			y += r
			col = 0xcaa7ff
		}
		items := slices.Clone(list(w.source[kind+"s"]))
		slices.SortStableFunc(items, func(a, b any) int { return t.x(w.timingAt(kind, a.(fields))) - t.x(w.timingAt(kind, b.(fields))) })
		for i, raw := range items {
			f := raw.(fields)
			id := str(f["id"])
			x := t.x(w.timingAt(kind, f))
			if x < t.left || x > t.right {
				continue
			}
			end := min(t.width, x+8*r)
			if i+1 < len(items) {
				end = min(end, t.x(w.timingAt(kind, items[i+1].(fields)))-r/2)
			}
			textX := x + r/2
			if kind == "moment" {
				t.box(x, r, 1, t.height-r, 0x4f433e)
				// Cache small contact-sheet frames. Render at most one new
				// frame per update and none during live drag transactions.
				if end-textX >= 2*r && t.drag == nil {
					img, seen := t.thumbs[id]
					if !seen && !t.dirty && len(t.thumbs) < 128 {
						img, _ = w.comp.Canvas.PreviewAt(context.Background(), 2*r, r, w.timingAt(kind, f))
						t.thumbs[id] = img
						t.dirty = true
					}
					if img != nil {
						dst := image.Rect(textX, y-r/2, textX+2*r, y-r/2+r)
						draw.Draw(t.img, dst, img, image.Point{}, draw.Over)
						textX += 2*r + 4
					}
				}
			}
			tone := col
			if id == t.mark && t.kind == kind {
				tone = 0xffffff
				t.box(x-r/3, y+r/2-2, max(r, end-x), 2, col)
			}
			label := str(f["name"])
			if label == "" {
				label = id
			}
			t.diamond(x, y, r/4, tone)
			t.text(textX, y, end-textX, label, tone)
			t.hit(x-r/3, y-r/2, max(2*r/3, end-x+r/3), r, "move", kind, id, 0)
		}
	}
	for _, raw := range list(w.source["tracks"]) {
		f := raw.(fields)
		if t.showAll || slices.Contains(w.selection, str(f["target"])) {
			t.lanes = append(t.lanes, f)
		}
	}
	page := max(1, (t.height-3*r)/r)
	t.scroll = max(0, min(t.scroll, len(t.lanes)-page))
	if len(t.lanes) == 0 {
		t.text(t.left+8, 3*r+r/2, t.right-t.left-8, "Select an object and pull an entrance or add a track", 0xa3adbc)
	}
	for i := t.scroll; i < min(len(t.lanes), t.scroll+page); i++ {
		w.paintLane(t.lanes[i], 3*r+(i-t.scroll)*r)
	}
	if len(t.lanes) > page {
		h := max(3, (t.height-3*r)*page/len(t.lanes))
		t.box(t.left-r/2, 3*r+t.scroll*(t.height-3*r-h)/(len(t.lanes)-page), 3, h, 0x97a2b5)
	}
	w.presentTiming()
}

func (w *Workspace) paintLane(tr fields, y int) {
	t := &w.timing
	id := str(tr["id"])
	a := t.times[id]
	r := t.row
	y += r / 2
	label := str(tr["name"])
	if label == "" {
		label = str(tr["property"])
	}
	if t.showAll || len(w.selection) > 1 {
		label = str(tr["target"]) + " / " + label
	}
	col, bar := uint32(0xc5cfdd), uint32(0x375563)
	if id == w.track {
		col, bar = 0xffffff, 0x286e76
		t.box(0, y-r/2, t.left-r/2, r, 0x394452)
	}
	t.text(10, y, t.left-r, label, col)
	t.hit(0, y-r/2, t.left-r/2, r, "pick", "track", id, 0)
	left, right := max(t.left, t.x(a.Start)), min(t.right, t.x(a.End()))
	if left > right {
		return
	}
	t.box(left, y-r/3, max(2, right-left), 2*r/3, bar)
	t.hit(left, y-r/2, right-left, r, "move", "track", id, 0)
	if a.Spread > 0 {
		for i := range 4 {
			x := a.Start + a.Spread*float64(i)/3
			l := max(t.left, t.x(x))
			t.box(l, y-r/3+i*r/6, min(t.right, t.x(x+a.Duration))-l, 2, 0x61b0a4)
		}
	}
	for j, k := range a.Keys {
		x := t.x(a.Start + k)
		if x < t.left || x > t.right {
			continue
		}
		mode, c := "key", uint32(0xa1e8de)
		if id == w.track && j == t.key {
			c = 0xffd096
		}
		if j == 0 {
			mode = "startAt"
		} else if j == len(a.Keys)-1 && a.Spread == 0 {
			mode = "endAt"
		}
		t.diamond(x, y, r/5, c)
		t.hit(x-r/3, y-r/2, 2*r/3, r, mode, "track", id, j)
	}
	if a.Spread > 0 && t.x(a.End()) <= t.right {
		t.box(right-2, y-r/3, 4, 2*r/3, 0xadeadb)
		t.hit(right-r/3, y-r/2, 2*r/3, r, "endAt", "track", id, len(a.Keys)-1)
	}
	for _, anchor := range []string{"startAt", "endAt"} {
		if tr[anchor] == nil {
			continue
		}
		x := t.x(a.Start)
		if anchor == "endAt" {
			x = t.x(a.End())
		}
		if x >= t.left && x <= t.right {
			t.box(x-1, y-r/2, 3, r, 0xffbf85)
		}
	}
}

// Like the native Animation timeline, reuse host-owned texture buckets.
// The playhead is a separate translated panel and does not upload this chart.
func (w *Workspace) presentTiming() {
	c := &w.timing
	tw, th := 512, 128
	for tw < c.width {
		tw *= 2
	}
	for th < c.height {
		th *= 2
	}
	cache := w.Host.TextureCache()
	key := fmt.Sprintf("__editor/motion/timing/%dx%d", tw, th)
	tex, ok := cache.Find(key, textures.TextureFilterNearest)
	if !ok {
		img := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(img, c.img.Bounds(), c.img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, img.Pix, tw, th, textures.TextureFilterNearest)
		if err != nil {
			w.message(err.Error())
			return
		}
	} else {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(c.width), int32(c.height)}, Pixels: c.img.Pix}})
	}
	e := w.el("mtChart")
	if e.UIPanel.Background() != tex {
		e.UIPanel.SetBackground(tex)
		e.UIPanel.SetColor(matrix.ColorWhite())
	}
	h := matrix.Float(c.height) / matrix.Float(th)
	e.UI.ShaderData().UVs = matrix.Vec4{0, 1 - h, matrix.Float(c.width) / matrix.Float(tw), h}
}
