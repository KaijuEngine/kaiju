package motion_workspace

import (
	"errors"
	"kaijuengine.com/engine/motion/motiondoc"
)

func isAuthorCommand(opts fields) bool {
	for _, key := range []string{"keyAt", "unlinkKey", "animate", "ungroup", "reparent", "tutorial", "detail", "inputPage"} {
		if opts[key] != nil {
			return true
		}
	}
	return false
}

// Route attached editing through the artist's commands. The deferred UI
// refresh may not have run yet between consecutive MCP calls.
func (w *Workspace) authorCommand(opts fields) error {
	if key, ok := opts["detail"].(string); ok {
		index, _ := opts["detailIndex"].(int)
		return w.showDetail(key, max(1, index))
	}
	if page, ok := opts["inputPage"].(int); ok {
		controls, err := motiondoc.Document(w.source).Controls()
		if err != nil {
			return err
		}
		if page < 1 || page > max(1, (len(controls)+31)/32) {
			return errors.New("missing Motion input page")
		}
		w.inspector.page, w.inspector.inputOffset = "parameters", page-1
		w.refresh()
		return nil
	}
	if action := str(opts["tutorial"]); action != "" {
		return w.tutorialControl(action, str(opts["lesson"]))
	}
	if w.playing {
		return errors.New("pause Motion FX before editing at the playhead")
	}
	if err := w.syncTiming(); err != nil {
		return err
	}
	if k, ok := opts["keyAt"].(fields); ok {
		if tr := str(k["track"]); tr != "" {
			return w.keyTrackAt(tr, k["value"])
		}
		return w.keyAt(str(k["id"]), str(k["property"]), k["value"])
	}
	if k, ok := opts["unlinkKey"].(fields); ok {
		index, _ := k["key"].(int)
		return w.unlinkKey(str(k["track"]), index-1)
	}
	if preset := str(opts["animate"]); preset != "" {
		return w.animationPreset(preset)
	}
	if opts["ungroup"] == true {
		return w.ungroup()
	}
	if r, ok := opts["reparent"].(fields); ok {
		return w.reparent(str(r["id"]), str(r["parent"]))
	}
	return errors.New("invalid Motion workspace command")
}

func (w *Workspace) applyTimelineOptions(opts fields) {
	t := &w.timing
	if v, ok := opts["autoKey"].(bool); ok {
		w.setAutoKey(v)
	}
	if v, ok := opts["track"].(string); ok {
		w.track, t.previous, t.kind, t.mark, t.key = v, v, "", "", 0
		if key, ok := opts["key"].(int); ok {
			t.key = key - 1
			if w.syncTiming() == nil {
				span := t.times[v]
				if t.key >= 0 && t.key < len(span.Keys) {
					w.seek(span.Start + span.Keys[t.key])
					w.revealTrack()
				}
			}
		}
	}
	for _, kind := range []string{"moment", "event"} {
		if id, ok := opts[kind].(string); ok {
			w.track, t.previous, t.kind, t.mark, t.key = "", "", kind, id, 0
			if item := mtFind(w.source, kind, id); item != nil {
				w.seek(w.timingAt(kind, item))
			}
		}
	}
	for _, k := range []string{"collapse", "expand"} {
		if id := str(opts[k]); id != "" {
			w.collapseTracks(id, k == "collapse")
		}
	}
	if v, ok := opts["timelineScroll"].(int); ok {
		t.reveal = ""
		t.scroll = v
	}
	if (opts["timelineStart"] != nil || opts["timelineSpan"] != nil) && w.syncTiming() == nil {
		total := t.total
		if v, ok := opts["timelineStart"].(float64); ok {
			t.start = min(v, total-.001)
		}
		if v, ok := opts["timelineSpan"].(float64); ok {
			t.span = v
		}
		t.start = min(t.start, total-.001)
		if t.span <= 0 {
			t.span = total
		}
		t.span = min(max(.001, t.span), total-t.start)
		t.thumbs = nil
	}
}
