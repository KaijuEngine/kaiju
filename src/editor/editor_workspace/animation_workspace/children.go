package animation_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/engine/systems/sequence"
)

func clipIndex(d *sequence.Document, id string) int {
	return slices.IndexFunc(d.Clips, func(c sequence.Clip) bool { return c.ID == id })
}

func (w *Workspace) showChildren() {
	items := w.current().Children
	w.el("instances").UI.SetVisibility(len(items) > 0)
	var labels, ids []string
	for i, ch := range items {
		target := "Self"
		if ch.Target != "" {
			target = ch.Target
			if e, ok := w.manager().EntityById(ch.Target); ok {
				target = e.Name()
			}
		}
		idx := clipIndex(&w.doc, ch.Clip)
		labels = append(labels, fmt.Sprintf("%gs / %s / %s", ch.Start, w.doc.Clips[idx].Name, target))
		ids = append(ids, strconv.Itoa(i))
	}
	w.options("child", labels, ids, "0")
}
func (w *Workspace) selectChild() {
	i, err := strconv.Atoi(w.pick("child"))
	if err != nil || i < 0 || i >= len(w.current().Children) {
		return
	}
	ch := w.current().Children[i]
	w.el("target").UI.ToSelect().PickOptionByLabelWithoutEvent(ch.Target)
	w.pause()
	w.seek(ch.Start)
}

func extract(d *sequence.Document, index, track int) error {
	c := &d.Clips[index]
	if track < 0 || track >= len(c.Tracks) {
		return errors.New("choose a track to extract")
	}
	id := "clip"
	for i := 2; clipIndex(d, id) >= 0; i++ {
		id = "clip" + strconv.Itoa(i)
	}
	t := c.Tracks[track]
	child := sequence.Child{Clip: id, Speed: 1, Target: t.Target}
	t.Target = ""
	c.Tracks = slices.Delete(c.Tracks, track, track+1)
	c.Children = append(c.Children, child)
	d.Clips = append(d.Clips, sequence.Clip{ID: id, Name: t.Property + " " + id, Duration: c.Duration, Mode: "once", Speed: 1, Tracks: []sequence.Track{t}})
	return nil
}
func (w *Workspace) compose(d *sequence.Document, op string) error {
	c := &d.Clips[w.clip]
	if op == "extract" {
		return extract(d, w.clip, w.track)
	}
	var i int
	if op == "nest" {
		if c.ID == d.Root {
			return errors.New("select a reusable clip first")
		}
		root := &d.Clips[clipIndex(d, d.Root)]
		i = len(root.Children)
		root.Children = append(root.Children, sequence.Child{Clip: c.ID, Speed: 1})
		c = root
	} else {
		var err error
		i, err = strconv.Atoi(w.pick("child"))
		if err != nil || i < 0 || i >= len(c.Children) {
			return errors.New("choose a nested clip")
		}
		if op == "dropChild" {
			c.Children = slices.Delete(c.Children, i, i+1)
			return nil
		}
	}
	start, err := strconv.ParseFloat(w.input("time"), 64)
	if err != nil || start < 0 {
		return errors.New("enter a nonnegative start time")
	}
	child := &c.Children[i]
	child.Start, child.Target = start, w.pick("target")
	source := d.Clips[clipIndex(d, child.Clip)]
	c.Duration = max(c.Duration, start+source.Duration/(source.Speed*child.Speed))
	return nil
}
