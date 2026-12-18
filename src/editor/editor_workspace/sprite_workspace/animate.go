package sprite_workspace

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"uuid"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

type clipEditor struct {
	clip, frame, point int
	playing, onion     bool
	elapsed            float64
	seq                *v.FrameSequence
}

func (s *clipEditor) selected(doc *v.SpriteDocument) *v.FrameClip {
	s.clip = max(0, min(s.clip, len(doc.Clips)-1))
	if len(doc.Clips) == 0 {
		return nil
	}
	c := &doc.Clips[s.clip]
	s.frame = max(0, min(s.frame, len(c.Frames)-1))
	s.point = max(0, min(s.point, len(c.Frames[s.frame].Attachments)-1))
	return c
}

func (w *Workspace) clipBase() v.Region {
	if clip := w.animation.selected(&w.doc); clip != nil {
		if r, ok := w.doc.Region(clip.Frames[0].Region); ok {
			return r
		}
	}
	return w.doc.Regions[w.index]
}
func (w *Workspace) clipSize() matrix.Vec2i { return w.clipBase().Size }

func (w *Workspace) refreshClip() {
	s := &w.animation
	current := s.selected(&w.doc)
	s.seq = nil
	if current != nil {
		seq, err := w.doc.Sequence(current.ID)
		if err != nil {
			w.report(err)
			return
		}
		s.seq = seq
	} else {
		s.playing = false
	}
	for _, id := range []string{"clipName", "clipFPS", "clipLoop", "clipPing", "clipRepeat", "clipRemove", "clipPlay", "frameHold", "frameMS", "frameEvent", "pointAdd"} {
		w.el(id).UI.SetDisabled(current == nil)
	}
	for _, id := range []string{"clipPrev", "clipNext"} {
		w.el(id).UI.SetDisabled(len(w.doc.Clips) < 2)
	}
	w.text("clipHeading", fmt.Sprintf("Clip %d of %d", min(s.clip+1, len(w.doc.Clips)), len(w.doc.Clips)))
	clip := v.FrameClip{}
	if current != nil {
		clip = *current
	}
	w.field("clipName", clip.Name)
	w.field("clipFPS", clip.FPS)
	w.field("clipRepeat", clip.Repeat)
	w.active("clipLoop", clip.Loop)
	w.active("clipPing", clip.PingPong)
	w.active("clipOnion", s.onion)
	w.refreshFrame()
}

func (w *Workspace) refreshFrame() {
	s := &w.animation
	w.view.dirty = true
	current := s.selected(&w.doc)
	clip := v.FrameClip{}
	frame := v.ClipFrame{}
	if current != nil {
		clip = *current
		frame = clip.Frames[s.frame]
	}
	count := len(clip.Frames)
	if s.playing {
		w.text("clipPlay", "Pause")
	} else {
		w.text("clipPlay", "Play")
	}
	if s.seq == nil {
		w.text("clipTime", "Drop a region to start")
	} else {
		w.text("clipTime", fmt.Sprintf("%d / %d   ·   %.3f s", s.frame+1, count, s.seq.Duration()))
	}
	for _, id := range []string{"framePrev", "frameNext", "frameDelete"} {
		w.el(id).UI.SetDisabled(count < 2)
	}
	w.el("frameLeft").UI.SetDisabled(s.frame == 0)
	w.el("frameRight").UI.SetDisabled(s.frame >= count-1)
	row := w.el("clipFrames")
	slots := row.Children[:len(row.Children)-1]
	first := s.frame / len(slots) * len(slots)
	for i, b := range slots {
		index := first + i
		b.UI.SetVisibility(index < count)
		if index >= count {
			continue
		}
		b.SetAttribute("data-frame", strconv.Itoa(index))
		r, _ := w.doc.Region(clip.Frames[index].Region)
		b.InnerLabel().SetText(fmt.Sprintf("%d · %s", index+1, r.Name))
		if index == s.frame {
			w.Doc.SetElementClassesWithoutApply(b, "active")
		} else {
			w.Doc.SetElementClassesWithoutApply(b)
		}
	}
	w.Doc.ApplySubtreeStyles(row)
	region, _ := w.doc.Region(frame.Region)
	w.text("frameLabel", fmt.Sprintf("Frame %d   %s", min(count, s.frame+1), region.Name))
	w.field("frameHold", frame.Hold)
	w.field("frameMS", frame.Duration)
	w.field("frameEvent", frame.Event)
	n := len(frame.Attachments)
	var point v.Attachment
	if n > 0 {
		point = frame.Attachments[s.point]
	}
	for _, id := range []string{"pointName", "pointX", "pointY", "pointRemove"} {
		w.el(id).UI.SetDisabled(n == 0)
	}
	for _, id := range []string{"pointPrev", "pointNext"} {
		w.el(id).UI.SetDisabled(n < 2)
	}
	w.text("pointHeading", fmt.Sprintf("Attachment %d of %d", min(n, s.point+1), n))
	w.field("pointName", point.Name)
	w.field("pointX", point.Position[0])
	w.field("pointY", point.Position[1])
}

func (w *Workspace) updateClip(dt float64) {
	s := &w.animation
	if !s.playing || s.seq == nil {
		return
	}
	s.elapsed += dt
	i, done := s.seq.Sample(s.elapsed)
	if done {
		s.playing = false
	}
	if i != s.frame || done {
		s.frame = i
		s.point = 0
		w.refreshFrame()
	}
}

type regionDrag struct {
	owner     *Workspace
	asset, id string
}

func (regionDrag) DragUpdate() {}
func (w *Workspace) clipDrag(e *document.Element) {
	i, err := strconv.Atoi(e.Attribute("data-index"))
	if err == nil {
		w.dragRegion(i)
	}
}
func (w *Workspace) dragRegion(i int) {
	if w.mode == "animate" && i >= 0 && i < len(w.doc.Regions) {
		windowing.SetDragData(regionDrag{w, w.doc.ContentID, w.doc.Regions[i].ID})
		w.status("Drop onto a frame to insert before it, or onto the canvas to append.")
	}
}
func (w *Workspace) clipDrop(e *document.Element) {
	drag, ok := windowing.DragData().(regionDrag)
	if !ok || drag.owner != w || w.mode != "animate" || drag.asset != w.doc.ContentID {
		return
	}
	windowing.SetDragData(nil)
	if _, ok := w.doc.Region(drag.id); !ok {
		w.status("The dragged region was removed.")
		return
	}
	index := -1
	if n, err := strconv.Atoi(e.Attribute("data-frame")); err == nil {
		index = n
	}
	w.insertFrame(drag.id, index, false)
}

func (w *Workspace) insertFrame(region string, index int, newClip bool) {
	d := w.model.Document()
	s := &w.animation
	s.playing = false
	c := s.selected(&d)
	item := v.ClipFrame{Region: region, Hold: 1}
	if newClip || c == nil {
		name := ""
		for i := len(d.Clips) + 1; ; i++ {
			name = fmt.Sprintf("Clip %d", i)
			if !slices.ContainsFunc(d.Clips, func(c v.FrameClip) bool { return strings.EqualFold(c.Name, name) }) {
				break
			}
		}
		d.Clips = append(d.Clips, v.FrameClip{ID: uuid.NewV7().String(), Name: name, FPS: 12, Loop: true, Frames: []v.ClipFrame{item}})
		s.clip, s.frame = len(d.Clips)-1, 0
	} else {
		if index < 0 || index > len(c.Frames) {
			index = len(c.Frames)
		}
		c.Frames = slices.Insert(c.Frames, index, item)
		s.frame = index
	}
	s.point = 0
	err := w.model.Edit(d)
	w.refresh()
	w.report(err)
}

func (w *Workspace) clipAction(e *document.Element) {
	if w.mode != "animate" || w.model == nil {
		return
	}
	s := &w.animation
	id := e.Attribute("id")
	if id == "clipNew" || id == "frameAppend" {
		w.insertFrame(w.doc.Regions[w.index].ID, -1, id == "clipNew")
		return
	}
	if id == "clipOnion" {
		s.onion = !s.onion
		w.active(id, s.onion)
		w.view.dirty = true
		return
	}
	if s.seq == nil {
		return
	}
	if id == "clipPlay" {
		if !s.playing {
			if _, done := s.seq.Sample(s.elapsed); done {
				s.frame = 0
			}
			s.elapsed = s.seq.FrameStart(s.frame)
		}
		s.playing = !s.playing
		w.refreshFrame()
		return
	}
	s.playing = false
	if n, err := strconv.Atoi(e.Attribute("data-frame")); err == nil {
		s.frame = n
		s.point = 0
		s.elapsed = 0
		w.refreshFrame()
		return
	}
	value := ""
	if e.IsInput() {
		value = w.input(id)
	}
	d := w.model.Document()
	err := s.edit(&d, id, value)
	if err == nil {
		err = w.model.Edit(d)
	}
	s.elapsed = 0
	w.refresh()
	if id == "clipPrev" || id == "clipNext" {
		w.view.fit(w.clipSize())
	}
	w.report(err)
}

func (s *clipEditor) edit(d *v.SpriteDocument, id, value string) error {
	c := s.selected(d)
	if c == nil {
		return errors.New("choose a clip")
	}
	f := &c.Frames[s.frame]
	n := len(c.Frames)
	switch id {
	case "clipPrev":
		s.clip = (s.clip + len(d.Clips) - 1) % len(d.Clips)
		s.frame, s.point = 0, 0
	case "clipNext":
		s.clip = (s.clip + 1) % len(d.Clips)
		s.frame, s.point = 0, 0
	case "clipRemove":
		d.Clips = slices.Delete(d.Clips, s.clip, s.clip+1)
		s.frame, s.point = 0, 0
	case "clipName":
		c.Name = value
	case "clipLoop":
		c.Loop = !c.Loop
	case "clipPing":
		c.PingPong = !c.PingPong
	case "framePrev":
		s.frame = (s.frame + n - 1) % n
		s.point = 0
	case "frameNext":
		s.frame = (s.frame + 1) % n
		s.point = 0
	case "frameEvent":
		f.Event = value
	case "frameLeft", "frameRight":
		dest := s.frame + 1
		if id == "frameLeft" {
			dest = s.frame - 1
		}
		if dest >= 0 && dest < n {
			c.Frames[dest], c.Frames[s.frame] = c.Frames[s.frame], c.Frames[dest]
			s.frame = dest
		}
	case "frameDelete":
		if n > 1 {
			c.Frames = slices.Delete(c.Frames, s.frame, s.frame+1)
		}
	case "frameHold", "frameMS", "clipRepeat":
		val, err := strconv.Atoi(value)
		if err != nil {
			return err
		}
		switch id {
		case "clipRepeat":
			c.Repeat = val
		case "frameHold":
			f.Hold = val
			f.Duration = 0
		case "frameMS":
			f.Duration = val
			if val == 0 && f.Hold == 0 {
				f.Hold = 1
			}
		}
	case "pointAdd":
		r, _ := d.Region(f.Region)
		name := ""
		for i := len(f.Attachments) + 1; ; i++ {
			name = fmt.Sprintf("Point %d", i)
			if !slices.ContainsFunc(f.Attachments, func(a v.Attachment) bool { return a.Name == name }) {
				break
			}
		}
		f.Attachments = append(f.Attachments, v.Attachment{Name: name, Position: r.Pivot})
		s.point = len(f.Attachments) - 1
	case "clipFPS":
		num, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return err
		}
		c.FPS = matrix.Float(num)
	default:
		m := len(f.Attachments)
		if m == 0 {
			return errors.New("add an attachment point")
		}
		switch id {
		case "pointPrev":
			s.point = (s.point + m - 1) % m
		case "pointNext":
			s.point = (s.point + 1) % m
		case "pointRemove":
			f.Attachments = slices.Delete(f.Attachments, s.point, s.point+1)
		case "pointName":
			f.Attachments[s.point].Name = value
		case "pointX", "pointY":
			num, err := strconv.ParseFloat(value, 32)
			if err != nil {
				return err
			}
			axis := 0
			if id == "pointY" {
				axis = 1
			}
			f.Attachments[s.point].Position[axis] = matrix.Float(num)
		default:
			return fmt.Errorf("unknown clip field %s", id)
		}
	}
	return nil
}

func (w *Workspace) paintClip(dst *image.RGBA) {
	s, c := &w.animation, &w.view
	clip := s.selected(&w.doc)
	base := w.clipBase()
	checkerboard(dst, c.box(matrix.Vec4i{0, 0, base.Size[0], base.Size[1]}))
	drawFrame := func(r v.Region, tint matrix.Color, opacity matrix.Float) {
		drawLayer(dst, c, w.source, v.SpriteLayer{Offset: base.Pivot, Pivot: r.Pivot, Tint: tint, Opacity: opacity}, r.Frame)
	}
	if clip == nil {
		drawFrame(base, matrix.ColorWhite(), 1)
	} else {
		if s.onion && len(clip.Frames) > 1 {
			for _, i := range []int{s.frame - 1, s.frame + 1} {
				if i < 0 || i >= len(clip.Frames) {
					continue
				}
				tint := matrix.Color{1, .5, .45, 1}
				if i > s.frame {
					tint = matrix.Color{.4, .8, 1, 1}
				}
				r, _ := w.doc.Region(clip.Frames[i].Region)
				drawFrame(r, tint, .35)
			}
		}
		f := clip.Frames[s.frame]
		r, _ := w.doc.Region(f.Region)
		drawFrame(r, matrix.ColorWhite(), 1)
		for i, a := range f.Attachments {
			pos := c.screen(base.Pivot.Subtract(r.Pivot).Add(a.Position))
			x, y := pixel(pos[0]), pixel(pos[1])
			tint := color.RGBA{121, 193, 198, 255}
			if i == s.point {
				tint = color.RGBA{255, 193, 87, 255}
			}
			fill(dst, image.Rect(x-6, y-1, x+7, y+1), tint)
			fill(dst, image.Rect(x-1, y-6, x+1, y+7), tint)
		}
	}
	w.report(w.present("canvas", dst))
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))
	area := w.el("preview").UI.Layout().PixelSize()
	if area[0] >= 2 && area[1] >= 2 {
		thumb := raster(&c.thumbnail, area)
		src := w.doc.Regions[w.index].Source
		preview := canvas{area: area}
		preview.fit(matrix.Vec2i{src[2], src[3]})
		composite(thumb, preview.box(matrix.Vec4i{0, 0, src[2], src[3]}), w.source, image.Rect(int(src[0]), int(src[1]), int(src[0]+src[2]), int(src[1]+src[3])))
		w.report(w.present("preview", thumb))
	}
}
