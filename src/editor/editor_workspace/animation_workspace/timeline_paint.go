package animation_workspace

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type timelineGroup struct {
	target, component, property string
}

type timelineLane struct {
	name   string
	tracks []int
	group  timelineGroup
	child  bool
}

func (l timelineLane) header() bool { return l.group.property != "" }

type timelineHit struct {
	point  image.Point
	sel    timelineSelection
	handle string
}
type timelineCanvas struct {
	img                                  *image.RGBA
	face                                 font.Face
	dirty                                bool
	width, height, row, left, right, top int
	lo, hi                               float64
	hits                                 []timelineHit
	lanes                                []timelineLane
	moving                               []image.Point
}

func (w *Workspace) timelineTrackLabel(t animation.Track) string {
	label := t.Property
	if t.Component == "" {
		switch t.Property {
		case "position":
			label = w.messages().Label("editor.anim.position", "Position")
		case "rotation":
			label = w.messages().Label("editor.anim.rotation", "Rotation")
		case "scale":
			label = w.messages().Label("editor.anim.scale", "Scale")
		}
	}
	if t.Axis != "" {
		label += "." + strings.ToUpper(t.Axis)
	}
	if t.Component != "" {
		label = t.Component + " / " + label
	}
	if t.Target != "" {
		label = t.Target + " / " + label
	}
	return label
}

func (w *Workspace) timelineLanes(c animation.Clip, poses bool) []timelineLane {
	lanes := []timelineLane{}
	if poses {
		lanes = append(lanes, timelineLane{name: w.messages().Label("editor.animUI.poses", "All poses")})
		groups := map[string]int{}
		for i, tr := range c.Tracks {
			name := tr.Target
			if name == "" {
				name = w.messages().Label("editor.animUI.self", "Self")
			}
			j, ok := groups[tr.Target]
			if !ok {
				j = len(lanes)
				groups[tr.Target] = j
				lanes = append(lanes, timelineLane{name: name})
			}
			lanes[j].tracks = append(lanes[j].tracks, i)
			lanes[0].tracks = append(lanes[0].tracks, i)
		}
	} else {
		for i, tr := range c.Tracks {
			lanes = append(lanes, timelineLane{name: w.timelineTrackLabel(tr), tracks: []int{i}})
		}
	}
	return lanes
}

// Group by the full binding, not just the displayed property. Channels can
// be keyed in any order. Their track indices must remain stable for edits.
func (w *Workspace) timelineTrackLanes(c animation.Clip, collapsed map[timelineGroup]bool) []timelineLane {
	groups := make(map[timelineGroup][]int)
	for i, tr := range c.Tracks {
		g := timelineGroup{tr.Target, tr.Component, tr.Property}
		groups[g] = append(groups[g], i)
	}
	var lanes []timelineLane
	for i, tr := range c.Tracks {
		g := timelineGroup{tr.Target, tr.Component, tr.Property}
		tracks := groups[g]
		if tracks[0] != i {
			continue
		}
		if len(tracks) == 1 {
			lanes = append(lanes, timelineLane{name: w.timelineTrackLabel(tr), tracks: tracks})
			continue
		}
		tr.Axis = ""
		lanes = append(lanes, timelineLane{name: w.timelineTrackLabel(tr), tracks: tracks, group: g})
		if !collapsed[g] {
			for _, j := range tracks {
				lanes = append(lanes, timelineLane{name: strings.ToUpper(c.Tracks[j].Axis), tracks: []int{j}, child: true})
			}
		}
	}
	return lanes
}

func (t *timelineState) x(seconds float64) int {
	c := &t.canvas
	return c.left + int(math.Round((seconds-t.start)/t.span*float64(c.right-c.left)))
}
func (t *timelineState) seconds(x int) float64 {
	c := &t.canvas
	return t.start + float64(x-c.left)/float64(c.right-c.left)*t.span
}
func (c *timelineCanvas) y(value float64) int {
	frac := (value - c.lo) / (c.hi - c.lo)
	if math.IsNaN(frac) {
		frac = 0
	}
	return c.height - c.row/2 - int(math.Round(max(0, min(1, frac))*float64(c.height-c.top-c.row)))
}
func (c *timelineCanvas) value(y int) float64 {
	return c.lo + float64(c.height-c.row/2-y)/float64(c.height-c.top-c.row)*(c.hi-c.lo)
}
func tlColor(rgb uint32) color.RGBA {
	return color.RGBA{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255}
}
func (c *timelineCanvas) box(x, y, w, h int, col uint32) {
	draw.Draw(c.img, image.Rect(x, y, x+w, y+h), image.NewUniform(tlColor(col)), image.Point{}, draw.Src)
}
func (c *timelineCanvas) text(x, y, width int, str string, col uint32) {
	if width <= 0 {
		return
	}
	rect := image.Rect(x, 0, x+width, c.height)
	d := font.Drawer{Dst: c.img.SubImage(rect).(*image.RGBA), Src: image.NewUniform(tlColor(col)), Face: c.face, Dot: fixed.P(x, y+c.row/5)}
	d.DrawString(str)
}
func (c *timelineCanvas) line(a, b image.Point, col uint32) {
	// The visible samples are already clipped. Bound the rasterizer as well
	// so extreme slopes or values cannot turn a redraw into an unbounded loop.
	for _, p := range []*image.Point{&a, &b} {
		p.X = max(0, min(c.width-1, p.X))
		p.Y = max(0, min(c.height-1, p.Y))
	}
	n := max(1, int(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))))
	for i := 0; i <= n; i++ {
		x, y := a.X+(b.X-a.X)*i/n, a.Y+(b.Y-a.Y)*i/n
		c.img.SetRGBA(x, y, tlColor(col))
		c.img.SetRGBA(x, y+1, tlColor(col))
	}
}
func (c *timelineCanvas) diamond(x, y, r int, col uint32, outline, ghost bool) {
	for j := -r; j <= r; j++ {
		h := r - int(math.Abs(float64(j)))
		for i := -h; i <= h; i++ {
			if outline && i > -h+1 && i < h-1 {
				if ghost {
					bg, fg := c.img.RGBAAt(x+i, y+j), tlColor(col)
					c.img.SetRGBA(x+i, y+j, color.RGBA{bg.R/2 + fg.R/2, bg.G/2 + fg.G/2, bg.B/2 + fg.B/2, 255})
				}
				continue
			}
			c.img.SetRGBA(x+i, y+j, tlColor(col))
		}
	}
}

func (t *timelineState) selectedPoint(s timelineSelection) bool {
	if s.kind == "marker" || s.kind == "cue" {
		if t.sel.kind == "range" && t.sel.tracks == nil {
			return t.sel.includesKey(0, s.from)
		}
		return s.kind == t.sel.kind && s.index == t.sel.index
	}
	return t.sel.includesKey(s.index, s.from)
}

// Compute destinations before clipping so auto-scrolling can move the source
// off screen. Draw the moving diamonds last, above occupied destinations.
func (t *timelineState) point(x, y int, s timelineSelection, col uint32, value float64) {
	c, d := &t.canvas, &t.drag
	r := max(4, c.row/5)
	if t.selectedPoint(s) {
		if d.moving() {
			dest := image.Pt(t.x(s.from+d.offset), y)
			if t.view == "tlCurves" && s.kind == "key" {
				dest.Y = c.y(value + d.valueDelta)
			}
			if dest.X >= c.left && dest.X <= c.right {
				c.moving = append(c.moving, dest)
			}
			if d.invalid != nil {
				col = 0x747982
			} else if !d.duplicate {
				return
			}
		} else {
			col = 0xffdf91
			r++
		}
	}
	if x < c.left || x > c.right {
		return
	}
	c.diamond(x, y, r, col, false, false)
	c.hits = append(c.hits, timelineHit{point: image.Pt(x, y), sel: s})
}

func (w *Workspace) drawDrag() {
	t := &w.timeline
	c, d := &t.canvas, &t.drag
	col, action := uint32(0xffdf91), w.messages().Label("editor.anim.move", "Move")
	if d.duplicate {
		col, action = 0x5de6f5, w.messages().Label("editor.motion.copy", "Copy")
	}
	if d.invalid != nil {
		col, action = 0xff6372, w.messages().Label("editor.timeline.invalid", "Invalid")
	} else if n, _ := t.sel.counts(w.model.Clip()); n > 1 {
		action += fmt.Sprintf(" %d %s", n, w.messages().Label("editor.timeline.keys", "Keys"))
	}
	for _, pt := range c.moving {
		c.diamond(pt.X, pt.Y, max(4, c.row/5)+1, col, d.duplicate || d.invalid != nil, d.duplicate && d.invalid == nil)
	}
	fps := w.model.Clip().FPS
	at := d.start + d.offset
	label := fmt.Sprintf("%s   %s %.6g   %+.4gf   %.3fs", action, w.messages().Label("editor.anim.frame", "Frame"), at*fps, d.offset*fps, at)
	if key, ok := w.timelineKey(); ok && t.view == "tlCurves" {
		label += fmt.Sprintf("   %s %.5g", w.messages().Label("editor.anim.value", "Value"), key.Value+d.valueDelta)
	}
	if !t.free {
		if w.Host.Window.Keyboard.HasAlt() {
			label += "   " + w.messages().Label("editor.timeline.free", "Free")
		} else {
			label += "   Alt: " + w.messages().Label("editor.timeline.free", "Free")
		}
	}
	width := min(c.width, font.MeasureString(c.face, label).Ceil()+16)
	x := max(0, min(c.width-width, d.pointer.X+c.row/2))
	y := min(c.height-c.row, d.pointer.Y-2*c.row)
	if y < 0 {
		y = max(0, min(c.height-c.row, d.pointer.Y+c.row))
	}
	c.box(x, y, width, c.row, 0x101319)
	c.text(x+8, y+c.row/2, width-16, label, col)
}

func (w *Workspace) drawTimeline() {
	t := &w.timeline
	c := &t.canvas
	clip := w.model.Clip()
	c.hits = c.hits[:0]
	c.moving = c.moving[:0]
	if t.view == "tlTracks" {
		c.lanes = w.timelineTrackLanes(clip, t.collapsed)
	} else {
		c.lanes = w.timelineLanes(clip, t.view == "tlPoses")
	}
	c.left, c.right = min(c.width/3, c.row*10), c.width-c.row/2
	c.top = c.row
	if len(clip.Markers) > 0 {
		c.top += c.row
	}
	if len(clip.Cues) > 0 {
		c.top += c.row
	}
	c.box(0, 0, c.width, c.height, 0x1b1d23)
	c.box(0, 0, c.width, c.row, 0x292c34)
	c.text(10, c.row/2, c.left-20, fmt.Sprintf("%s    %g %s", strings.ToUpper(w.messages().Label("editor.motion.frames", "Frames")), clip.FPS, strings.ToLower(w.messages().Label("editor.timeline.fps", "FPS"))), 0xb5becc)
	if t.sel.kind == "range" {
		offset := 0.0
		if t.drag.moving() {
			offset = t.drag.offset
		}
		a, b := max(c.left, t.x(t.sel.from+offset)), min(c.right, t.x(t.sel.to+offset))
		if b > a {
			c.box(a, c.row, b-a, c.height-c.row, 0x343442)
		}
	}
	// Frame labels use a readable 1/2/5 sequence at any zoom.
	step := max(1.0, t.span*clip.FPS*float64(3*c.row)/float64(c.right-c.left))
	unit := math.Pow(10, math.Floor(math.Log10(step)))
	for _, v := range []float64{1, 2, 5, 10} {
		if v*unit >= step {
			step = v * unit
			break
		}
	}
	start := math.Ceil(t.start*clip.FPS/step) * step
	for i := 0; i < c.width; i++ {
		frame := start + float64(i)*step
		x := t.x(frame / clip.FPS)
		if x > c.right {
			break
		}
		c.box(x, c.row*3/4, 1, c.height, 0x353943)
		c.text(x-4, c.row/2, c.row*3, fmt.Sprintf("%.0f", frame), 0xb5becc)
	}
	if t.drag.moving() {
		x := t.x(w.time)
		if x >= c.left && x <= c.right {
			c.box(x, 0, 2, c.height, 0xf08080)
		}
	}
	y := c.row + c.row/2
	// Compiling a dragged pose also resolves marker- and threshold-anchored
	// cues. Use their actual times even when an event itself isn't selected.
	events := w.timelineView().Clip()
	for _, kind := range []string{"marker", "cue"} {
		n, original, label, col := len(events.Markers), len(clip.Markers), w.messages().Label("editor.stage.markers", "Markers"), uint32(0xf4b96d)
		if kind == "cue" {
			n, original, label, col = len(events.Cues), len(clip.Cues), w.messages().Label("editor.motion.events", "Events"), 0xbea2ff
		}
		if n == 0 {
			continue
		}
		c.text(10, y, c.left-20, label, col)
		c.box(0, y+c.row/2-1, c.width, 1, 0x34363d)
		last := -1
		for i := 0; i < n; i++ {
			var name string
			var at float64
			if kind == "cue" {
				name, at = events.Cues[i].Event, events.Cues[i].Time
				if events.Cues[i].Marker != "" || events.Cues[i].Crossing != nil {
					name = "~ " + name
				}
			} else {
				name, at = events.Markers[i].Name, events.Markers[i].Time
				if events.Markers[i].Protected {
					name = "[P] " + name
				}
			}
			s := timelineSelection{kind: kind, index: i, from: at, to: at}
			x := t.x(at)
			if t.drag.moving() && t.drag.preview != nil {
				if x < c.left || x > c.right {
					continue
				}
				if i >= original {
					c.moving = append(c.moving, image.Pt(x, y))
				} else {
					// Cue and marker indices are stable through a move.
					if kind == "cue" {
						s.from = clip.Cues[i].Time
					} else {
						s.from = clip.Markers[i].Time
					}
					if !t.drag.duplicate && t.selectedPoint(s) {
						c.moving = append(c.moving, image.Pt(x, y))
					} else {
						c.diamond(x, y, max(4, c.row/5), col, false, false)
					}
				}
			} else {
				t.point(x, y, s, col, 0)
			}
			if x < c.left || x > c.right {
				continue
			}
			if kind == "marker" {
				c.box(x, c.row, 1, c.height-c.row, 0x6d523c)
			}
			if x > last {
				offset := x + c.row/3
				width := min(c.row*5, font.MeasureString(c.face, name).Ceil()+2)
				if offset+width > c.width {
					offset = x - width - c.row/3
				}
				c.text(offset, y, width, name, col)
				last = offset + width
			}
		}
		y += c.row
	}
	page := max(1, (c.height-c.top)/c.row)
	t.scroll = max(0, min(t.scroll, len(c.lanes)-page))
	for i, l := range c.lanes[t.scroll:] {
		if i >= page {
			break
		}
		cy := c.top + i*c.row + c.row/2
		selected := slices.Contains(l.tracks, w.selected)
		bg := uint32(0x23252c)
		if selected {
			bg = 0x483337
		}
		c.box(0, cy-c.row/2, c.left-c.row/2, c.row-1, bg)
		limit := c.left - c.row
		if t.view != "tlPoses" && !l.header() {
			track := l.tracks[0]
			s := w.model.State(track)
			limit -= 3 * c.row
			for j, on := range []bool{s.Locked, s.Muted, s.Solo} {
				x := limit + j*c.row
				color := uint32(0x87909f)
				if on {
					color = 0xffd886
					c.box(x, cy-c.row/2, c.row-1, c.row-1, 0x554532)
				}
				c.text(x+c.row/3, cy, c.row, string("LMS"[j]), color)
			}
		}
		left := 8
		if l.header() {
			c.box(left, cy, c.row/2, 2, 0xb5becc)
			if t.collapsed[l.group] {
				c.box(left+c.row/4, cy-c.row/4, 2, c.row/2, 0xb5becc)
			}
			left += c.row
		} else if l.child {
			left += c.row * 3 / 2
		}
		label := l.name
		if !l.header() && t.view != "tlPoses" {
			i := l.tracks[0]
			label = fmt.Sprintf("%d  %s", i, label)
			if clip.Tracks[i].Protected {
				label = "[P] " + label
			}
		}
		c.text(left, cy, limit-left-2, label, 0xd9dfe7)
		if t.view == "tlCurves" {
			continue
		}
		c.box(c.left, cy+c.row/2-1, c.right-c.left, 1, 0x31343b)
		painted := map[int]bool{}
		for _, track := range l.tracks {
			col := uint32(0x85bcf5)
			if !w.model.Enabled(track) {
				col = 0x666e7a
			}
			for _, k := range clip.Tracks[track].Keys {
				x := t.x(k.Time)
				if painted[x] && !t.sel.includesKey(track, k.Time) {
					continue
				}
				painted[x] = true
				s := timelineSelection{kind: "key", index: track, from: k.Time, to: k.Time, tracks: l.tracks}
				if t.view == "tlPoses" || l.header() {
					s.kind = "pose"
				}
				t.point(x, cy, s, col, k.Value)
				if k.Protected && x >= c.left && x <= c.right {
					c.box(x-2, cy-2, 4, 4, 0x201c27)
				}
			}
		}
	}
	if len(c.lanes) > page {
		h := max(4, (c.height-c.top)*page/len(c.lanes))
		c.box(c.left-c.row/2-4, c.top+t.scroll*(c.height-c.top-h)/(len(c.lanes)-page), 3, h, 0x808797)
	}
	if len(clip.Tracks) == 0 {
		c.text(c.left+10, c.top+c.row, c.right-c.left-10, w.messages().Label("editor.anim.keyATransformOrAComponentField", "Key a transform or a component field to begin"), 0xafbac7)
	} else if t.view == "tlCurves" && c.height > c.top+c.row {
		w.drawCurve()
	}
	if t.drag.moving() {
		w.drawDrag()
	}
	w.presentTimeline()
}

func (w *Workspace) drawCurve() {
	t := &w.timeline
	c := &t.canvas
	i := w.selected
	if i < 0 || i >= len(w.model.Clip().Tracks) {
		c.text(c.left+8, c.top+c.row, c.right-c.left, w.messages().Label("editor.anim.chooseATrackToViewItsCurve", "Choose a track to view its curve"), 0xb5becc)
		return
	}
	p := w.model.Plan()
	c.lo, c.hi = p.Range(i)
	// Keep the original value scale while dragging to avoid a feedback loop
	// between pointer position and the candidate curve's new extrema.
	if t.drag.preview != nil {
		p = t.drag.preview
	}
	if c.lo == c.hi {
		c.lo--
		c.hi++
	}
	if !(c.hi > c.lo) || math.IsInf(c.hi-c.lo, 0) {
		return
	}
	for _, v := range []float64{c.lo, (c.lo + c.hi) / 2, c.hi} {
		y := c.y(v)
		c.box(c.left, y, c.right-c.left, 1, 0x343a44)
		c.text(c.left+8, y-2, c.row*4, fmt.Sprintf("%.4g", v), 0x87909f)
	}
	var prev image.Point
	for x := c.left; x <= c.right; x++ {
		pt := image.Pt(x, c.y(p.Sample(i, t.seconds(x))))
		if x > c.left {
			c.line(prev, pt, 0x80d5cc)
		}
		prev = pt
	}
	keys := w.model.Clip().Tracks[i].Keys
	for j, k := range keys {
		x, y := t.x(k.Time), c.y(k.Value)
		s := timelineSelection{kind: "key", index: i, from: k.Time, to: k.Time, tracks: []int{i}}
		if !t.drag.moving() && x >= c.left && x <= c.right && t.sel.kind == "key" && t.sel.index == i && t.sel.from == k.Time {
			for _, dir := range []int{-1, 1} {
				if j+dir < 0 || j+dir >= len(keys) {
					continue
				}
				style, slope := "in", k.In
				if dir > 0 {
					style, slope = "out", k.Out
				}
				if t.drag.mode == style && t.drag.moved {
					slope = t.drag.slope
				}
				dx := dir * min(2*c.row, max(c.row/2, int(math.Abs(float64(t.x(keys[j+dir].Time)-x)))/3))
				hx := max(c.left, min(c.right, x+dx))
				hy := max(c.top+4, min(c.height-4, c.y(k.Value+slope*(t.seconds(hx)-k.Time))))
				if hx == x {
					continue
				}
				c.line(image.Pt(x, y), image.Pt(hx, hy), 0xefd39a)
				c.box(hx-3, hy-3, 7, 7, 0xffdf91)
				c.hits = append(c.hits, timelineHit{image.Pt(hx, hy), s, style})
			}
		}
		t.point(x, y, s, 0x83e0cc, k.Value)
		if k.Protected && x >= c.left && x <= c.right {
			c.box(x-2, y-2, 4, 4, 0x201c27)
		}
	}
}

// Match the material graph's host-owned power-of-two backing textures.
// Only repaint on edits and drags. The playhead moves as a separate panel.
func (w *Workspace) presentTimeline() {
	c := &w.timeline.canvas
	tw, th := 512, 256
	for tw < c.width {
		tw *= 2
	}
	for th < c.height {
		th *= 2
	}
	cache := w.Host.TextureCache()
	key := fmt.Sprintf("__editor/animation/timeline/%dx%d", tw, th)
	tex, ok := cache.Find(key, textures.TextureFilterNearest)
	if !ok {
		img := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(img, c.img.Bounds(), c.img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, img.Pix, tw, th, textures.TextureFilterNearest)
		if err != nil {
			w.message(w.errorText(err))
			return
		}
	} else {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(c.width), int32(c.height)}, Pixels: c.img.Pix}})
	}
	e := w.el("tlCanvas")
	if e.UIPanel.Background() != tex {
		e.UIPanel.SetBackground(tex)
		e.UIPanel.SetColor(matrix.ColorWhite())
	}
	h := matrix.Float(c.height) / matrix.Float(th)
	e.UI.ShaderData().UVs = matrix.Vec4{0, 1 - h, matrix.Float(c.width) / matrix.Float(tw), h}
}

func (c *timelineCanvas) resize(width, height, row int) {
	if width == c.width && height == c.height && c.row == row {
		return
	}
	if c.face == nil || c.row != row {
		if c.face != nil {
			c.face.Close()
		}
		src, _ := opentype.Parse(goregular.TTF)
		c.face, _ = opentype.NewFace(src, &opentype.FaceOptions{Size: float64(row) * .52, DPI: 72, Hinting: font.HintingFull})
	}
	c.width, c.height, c.row, c.dirty = width, height, row, true
	c.img = image.NewRGBA(image.Rect(0, 0, width, height))
}
