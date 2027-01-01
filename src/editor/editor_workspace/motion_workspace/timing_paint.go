package motion_workspace

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kaijuengine.com/engine/motion"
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
		c.face, _ = opentype.NewFace(src, &opentype.FaceOptions{Size: math.Round(float64(row) * .56), DPI: 72, Hinting: font.HintingFull})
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

func (w *Workspace) collapseTracks(id string, on bool) {
	t := &w.timing
	if t.collapsed == nil {
		t.collapsed = map[string]bool{}
	}
	if on {
		t.collapsed[id] = true
	} else {
		delete(t.collapsed, id)
	}
	t.dirty = true
}

func (w *Workspace) revealTrack() {
	t := &w.timing
	t.reveal = w.track
	tr := mtFind(w.source, "track", w.track)
	delete(t.collapsed, str(tr["target"]))
	if t.span > 0 && (w.time < t.start || w.time > t.start+t.span) {
		t.start = max(0, min(w.time-.5*t.span, w.duration()-t.span))
	}
	t.dirty = true
}

// Folded rows are a view only. Preserve source order within each object
// and keep the selection view compact, with no extra heading rows.
func (w *Workspace) gatherLanes(page int) {
	t := &w.timing
	t.lanes = t.lanes[:0]
	var order []string
	groups := map[string][]fields{}
	for _, raw := range list(w.source["tracks"]) {
		tr := raw.(fields)
		id := str(tr["target"])
		if t.showAll {
			if groups[id] == nil {
				order = append(order, id)
			}
			groups[id] = append(groups[id], tr)
		} else if slices.Contains(w.selection, id) {
			t.lanes = append(t.lanes, tr)
		}
	}
	for _, id := range order {
		t.lanes = append(t.lanes, fields{"object": id, "count": len(groups[id])})
		if !t.collapsed[id] {
			t.lanes = append(t.lanes, groups[id]...)
		}
	}
	if t.reveal != "" {
		for i, tr := range t.lanes {
			if tr["id"] == t.reveal {
				t.scroll = max(i-page+1, min(i, t.scroll))
				break
			}
		}
		t.reveal = ""
	}
	t.scroll = max(0, min(t.scroll, len(t.lanes)-page))
}

func (w *Workspace) drawTiming() {
	t := &w.timing
	r := t.row
	t.hits = t.hits[:0]
	t.box(0, 0, t.width, t.height, 0x191b21)
	t.box(0, 0, t.width, 3*r, 0x232630)
	t.text(10, r/2, t.left-12, fmt.Sprintf("%s    %g %s", strings.ToUpper(w.messages().Label("editor.motion.frames", "Frames")), w.comp.FPS, strings.ToLower(w.messages().Label("editor.timeline.fps", "FPS"))), 0xaeb6c1)
	t.text(10, r+r/2, t.left-12, w.messages().Label("editor.motion.moments", "Moments"), 0xffbf85)
	t.text(10, 2*r+r/2, t.left-12, w.messages().Label("editor.motion.events", "Events"), 0xcaa7ff)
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
				if end-textX >= 4*r && t.drag == nil {
					img, seen := t.thumbs[id]
					if !seen && !t.dirty && len(t.thumbs) < 128 {
						// Downsample once per marker. At native thumbnail size a
						// text stroke may otherwise fall entirely between pixels.
						if frame, err := w.comp.Canvas.PreviewAt(context.Background(), 6*r, 3*r, w.timingAt(kind, f)); err == nil {
							img = image.NewRGBA(image.Rect(0, 0, 2*r-4, r-4))
							xdraw.CatmullRom.Scale(img, img.Bounds(), frame, frame.Bounds(), draw.Src, nil)
						}
						t.thumbs[id] = img
						t.dirty = true
					}
					if img != nil {
						dst := img.Bounds().Add(image.Pt(textX+1, y-r/2+2))
						t.box(textX, y-r/2+1, dst.Dx()+2, dst.Dy()+2, 0x56606c)
						t.box(dst.Min.X, dst.Min.Y, dst.Dx(), dst.Dy(), 0x0e1117)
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
	page := max(1, (t.height-3*r)/r)
	w.gatherLanes(page)
	if len(t.lanes) == 0 {
		t.text(t.left+8, 3*r+r/2, t.right-t.left-8, w.messages().Label("editor.motion.moveAShapeWithAutoKeyOn", "Move a shape with Auto Key on, or choose a property and click + Track"), 0xa3adbc)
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
	if obj := str(tr["object"]); obj != "" {
		label := str(w.shape(obj)["name"])
		if label == "" {
			label = obj
		}
		icon := "-"
		if t.collapsed[obj] {
			icon = "+"
		}
		t.box(0, y-r/2, t.width, r, 0x272d39)
		t.text(10, y, t.width-20, fmt.Sprintf("%s   %s    (%d)", icon, label, tr["count"]), 0xb4dedc)
		t.hit(0, y-r/2, t.width, r, "fold", "shape", obj, 0)
		return
	}
	label := str(tr["name"])
	if label == "" {
		label = w.motionLabel(str(tr["property"]))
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
	t.hit(t.left, y-r/2, t.right-t.left+1, r, "scrub", "track", id, 0)
	left, right := max(t.left, t.x(a.Start)), min(t.right, t.x(a.End()))
	if left > right {
		return
	}
	t.box(left, y-r/3, max(2, right-left), 2*r/3, bar)
	t.hit(left, y-r/2, right-left, r, "move", "track", id, 0)
	if id == w.track {
		keys := mtKeys(tr)
		for j := 1; j < len(a.Keys); j++ {
			ease := str(keys[j-1].(fields)["ease"])
			if ease == "" {
				ease = str(tr["ease"])
			}
			t.easeCurve(y, a.Start+a.Keys[j-1], a.Start+a.Keys[j], ease)
		}
	}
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

// The in-lane curve is normalized progress for the outgoing easing, so
// colors and multi-axis values can use exactly the same visualization.
func (t *timingState) easeCurve(y int, start, end float64, ease string) {
	left, right := max(t.left, t.x(start)), min(t.right, t.x(end))
	if right-left < t.row {
		return
	}
	var prev int
	ink := color.RGBA{155, 224, 221, 255}
	for x := left; x <= right; x++ {
		u := float32(max(0, min(1, (t.seconds(x)-start)/(end-start))))
		v := float64(motion.EaseAt(ease, u))
		cy := y + int(math.Round((.5-v)*float64(t.row)*.43))
		if x == left {
			prev = cy
		}
		for j := min(cy, prev); j <= max(cy, prev); j++ {
			t.img.SetRGBA(x, j, ink)
		}
		prev = cy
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
	// Fractional UI sizing can drop entire rows of text with point filtering.
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if !ok {
		img := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(img, c.img.Bounds(), c.img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, img.Pix, tw, th, textures.TextureFilterLinear)
		if err != nil {
			w.message(w.errorText(err))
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
