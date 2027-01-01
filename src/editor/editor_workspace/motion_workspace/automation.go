package motion_workspace

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

func (w *Workspace) revision() string {
	proposal := ""
	if w.proposal != nil {
		proposal = w.proposal.Revision()
	}
	// Presets act on the selection and keys use the paused playhead. A
	// running transport must not churn revisions on every rendered frame.
	at := w.time
	if w.playing {
		at = -1
	}
	snapshot := fmt.Sprintf("%q %q %q %s %s %q %q %q %g", w.asset.ID, w.asset.Path, w.asset.Revision, w.draft.Revision(), proposal, w.links, w.proposalLinks, w.selection, at)
	snapshot += fmt.Sprintf(" %t %d", w.production.open, w.outputSerial)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(snapshot)))
}

// AutomationState is a snapshot. Native controls, renderer and history are
// owned by the editor thread and must never escape to the script worker.
func (w *Workspace) AutomationState() (map[string]any, error) {
	if w.draft == nil {
		return nil, errors.New("open Motion FX first")
	}
	dpi := w.canvas.dpi
	if dpi <= 0 {
		dpi = 1
	}
	out := fields{
		"editorRevision": w.revision(), "data": w.draft.Data(), "id": w.asset.ID, "path": w.asset.Path, "revision": w.asset.Revision,
		"time": w.time, "playing": w.playing, "loop": w.loop, "dirty": w.Dirty(), "selection": slices.Clone(w.selection), "track": w.track,
		"mode": w.mode, "snap": w.canvas.snap, "locked": slices.Sorted(maps.Keys(w.locked)), "hidden": slices.Sorted(maps.Keys(w.hidden)),
		"solo": w.solo, "scope": w.scope, "proposal": w.proposal != nil, "after": w.after, "viewingChanges": w.viewingChanges,
		"panel":     map[string]string{"properties": "details", "objects": "objects", "parameters": "inputs"}[w.inspector.page],
		"allTracks": w.timing.showAll, "pan": w.canvas.pan.Scale(1 / dpi), "scale": w.canvas.scale / dpi,
		"autoKey": w.canvas.autoKey, "tutorial": w.tutorialState(),
		"detail": w.inspector.detail, "detailIndex": w.inspector.index + 1, "inputPage": w.inspector.inputOffset + 1,
		"output":          fields{"open": w.production.open, "busy": w.production.cancel != nil, "completed": w.production.shown, "frames": w.production.total, "status": w.production.status},
		"linkedRevisions": map[string]string(maps.Clone(w.links)),
		"timelineStart":   w.timing.start, "timelineSpan": w.timing.span, "timelineScroll": w.timing.scroll,
		"collapsed": slices.Sorted(maps.Keys(w.timing.collapsed)),
	}
	if w.timing.span <= 0 {
		out["timelineSpan"] = max(.001, w.duration())
	}
	if kind, item := w.timingItem(); item != nil {
		if kind == "track" {
			out["key"] = min(max(w.timing.key, 0)+1, len(mtKeys(item)))
		} else {
			out[kind] = item["id"]
		}
	}
	if w.proposal != nil {
		candidate, err := w.proposal.Source()
		if err != nil {
			return nil, err
		}
		out["proposedDrawing"] = fields(candidate)
		accepted, err := w.draft.Source()
		if err != nil {
			return nil, err
		}
		out["proposalChanges"] = proposalChanges(accepted, candidate)
		out["proposalLinkedRevisions"] = map[string]string(maps.Clone(w.proposalLinks))
	}
	return out, nil
}

// List authored fields, never sampled differences. The same before/after
// pose can hide a meaningful change to a key, timing anchor or binding.
func proposalChanges(a, b fields) []fields {
	type path struct{ kind, id, field string }
	flatten := func(doc fields) map[path]any {
		out := map[path]any{}
		for key, v := range doc {
			out[path{"document", "", key}] = v
		}
		for _, kind := range []string{"shape", "track", "moment", "event"} {
			delete(out, path{"document", "", kind + "s"})
			var visit func(any, string)
			visit = func(raw any, parent string) {
				for i, item := range list(raw) {
					f := item.(fields)
					id := str(f["id"])
					out[path{kind, id, "placement"}] = fields{"parent": parent, "index": i + 1}
					for name, v := range f {
						if name == "children" {
							visit(v, id)
						} else if name != "id" {
							out[path{kind, id, name}] = v
						}
					}
				}
			}
			visit(doc[kind+"s"], "")
		}
		return out
	}
	left, right := flatten(a), flatten(b)
	var keys []path
	for k, v := range left {
		if !reflect.DeepEqual(v, right[k]) {
			keys = append(keys, k)
		}
	}
	for k := range right {
		if _, ok := left[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b path) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id), cmp.Compare(a.field, b.field))
	})
	changes := make([]fields, 0, len(keys))
	for _, k := range keys {
		changes = append(changes, fields{"kind": k.kind, "id": k.id, "field": k.field, "before": left[k], "after": right[k]})
	}
	return changes
}

func (w *Workspace) changedFields(a, b fields) string {
	var changes []string
	for _, v := range proposalChanges(a, b) {
		changes = append(changes, strings.TrimPrefix(str(v["id"])+"."+w.motionLabel(str(v["field"])), "."))
	}
	if len(changes) > 4 {
		changes = append(changes[:4], w.messages().FormatLabel("editor.animUI.more", "+{count} more", localization.Args{"count": len(changes) - 4}))
	}
	return strings.Join(changes, "   ·   ")
}

// Review can change the composition duration and ping-pong setting. Keep
// the transport on the displayed composition, including when discarding.
func (w *Workspace) reviewPlayer() {
	if w.after {
		w.indexSource(w.proposal)
	} else {
		w.indexSource(w.draft)
	}
	w.player = w.comp.Canvas.Player()
	w.player.Loop = w.loop
	w.seek(w.time)
}

// Compare the complete reviewed graph again, including links removed or
// introduced by the proposal. Discard remains possible even after a conflict.
func (w *Workspace) compileReview() (*compiledDraft, error) {
	if w.asset.ID != "" {
		src, _, err := w.document().OpenMotionAsset("", w.asset.ID)
		if err != nil || src != w.asset {
			return nil, errors.New("Motion source changed or moved, discard and reopen before reviewing")
		}
	}
	if err := w.checkLinks(); err != nil {
		return nil, err
	}
	c, err := w.compile(w.proposal)
	if err != nil {
		return nil, err
	}
	if !maps.Equal(c.links, w.proposalLinks) {
		c.Canvas.Close()
		return nil, errors.New("linked Motion changed, discard and review a new proposal")
	}
	return c, nil
}

func (w *Workspace) review(action string) error {
	if w.proposal == nil {
		return errors.New("no Motion proposal is pending")
	}
	candidate := w.proposal
	switch action {
	case "changes":
		return w.showChanges()
	case "canvas":
		w.closeChanges()
		return nil
	case "accept":
		// Publish checked the locks against the accepted source. Both source
		// edits and changes to the locks are blocked until review ends.
		c, err := w.compileReview()
		if err != nil {
			return err
		}
		w.proposal, w.proposalLinks = nil, nil
		w.after = false
		w.install(candidate, c)
		w.message(w.messages().Label("editor.motion.proposalAppliedAsOneUndoStep", "Proposal applied as one undo step"))
	case "discard", "before":
		w.endPreview()
		w.after = false
		w.reviewPlayer()
		if action == "discard" {
			w.proposal, w.proposalLinks = nil, nil
			w.message(w.messages().Label("editor.motion.proposalDiscarded", "Proposal discarded"))
		}
	case "after":
		c, err := w.compileReview()
		if err != nil {
			return err
		}
		w.endPreview()
		w.original, w.comp = w.comp, c.Composition
		w.after = true
		w.reviewPlayer()
		w.visibility()
	default:
		return errors.New("expected changes, canvas, before, after, accept or discard")
	}
	w.closeChanges()
	w.redraw = true
	w.refresh()
	return nil
}

// Publish validates the entire incoming transaction before touching the live
// source. A disk write happens last among fallible steps, under the save grant.
func (w *Workspace) Publish(src authoring.MotionSource, data []byte, revision string, opts map[string]any, save func() (authoring.MotionSource, error)) error {
	if w.production.open && opts["output"] == nil {
		return errors.New("close Motion Output before editing")
	}
	if save != nil && revision == "" && (w.draft == nil || src.ID == "" || src.ID != w.asset.ID) {
		_, err := save()
		return err
	}
	if w.draft == nil && len(data) > 0 && revision == "" {
		w.newAsset()
	}
	if w.draft == nil {
		return errors.New("open Motion FX first")
	}
	if w.Doc != nil && (w.opened && (w.IsBlurred || w.IsFocusedOnInput() && !w.viewingChanges || w.canvasBusy() || w.timingBusy()) || w.inspector.editSource) {
		return errors.New("finish the active Motion edit first")
	}
	if revision != "" && revision != w.revision() {
		return errors.New("Motion document changed, inspect and retry")
	}
	if revision == "" && (w.Dirty() || len(data) == 0) {
		return errors.New("use motion.current before changing the workspace")
	}
	if action := str(opts["review"]); action != "" {
		return w.review(action)
	}
	if w.proposal != nil {
		if len(data) != 0 || save != nil || w.viewingChanges {
			return errors.New("review the pending proposal first")
		}
		for k := range opts {
			switch k {
			case "playing", "time", "loop", "fit", "zoom", "pan":
			default:
				return errors.New("review the pending proposal first")
			}
		}
	}
	if h := str(opts["history"]); h != "" {
		return w.history(h == "redo")
	}
	if action := str(opts["output"]); action != "" {
		return w.controlOutput(action)
	}
	if revision != "" && (len(data) > 0 || save != nil || isAuthorCommand(opts)) {
		if err := w.checkLinks(); err != nil {
			return err
		}
	}
	if isAuthorCommand(opts) {
		return w.authorCommand(opts)
	}
	same := revision != "" || src.ID != "" && src == w.asset
	proposing := opts["propose"] == true
	if proposing && (opts["lock"] != nil || opts["hide"] != nil || opts["solo"] != nil) {
		return errors.New("set filters and locks before proposing")
	}
	if proposing && (!same || save != nil || len(data) == 0) {
		return errors.New("proposals require a live draft and a separate save")
	}
	d := w.draft
	var err error
	if len(data) > 0 {
		if same {
			d, err = w.draft.Replace(w.draft.Revision(), data)
			if err == nil {
				err = w.checkLocks(d)
			}
		} else {
			d, err = motiondoc.New(data)
		}
		if err != nil {
			return err
		}
	}
	base := ""
	if src.ID != "" && save == nil {
		current, opened, err := w.document().OpenMotionAsset("", src.ID)
		candidate, _ := d.Source()
		if reflect.DeepEqual(opened, candidate) {
			base = d.Revision()
		}
		if err != nil || current != src {
			return errors.New("Motion source changed or moved, reopen before publishing")
		}
	}
	doc, err := d.Source()
	if err != nil {
		return err
	}
	shapes := map[string]fields{}
	walkShapes(doc["shapes"], "", func(s fields, _ string) { shapes[str(s["id"])] = s })
	selection, selected := opts["selection"].([]string)
	if id, ok := opts["select"].(string); ok {
		selection = nil
		if id != "" {
			selection = []string{id}
		}
		selected = true
	}
	for _, id := range selection {
		if shapes[id] == nil || proposing && w.shape(id) == nil {
			return &displayError{fmt.Errorf("missing shape %q", id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.MissingShapeObject", "missing shape {object}", localization.Args{"object": fmt.Sprintf("%q", id)})
			}}
		}
	}
	for _, key := range []string{"scope", "frame", "lock", "hide", "solo", "collapse", "expand"} {
		if id := str(opts[key]); id != "" && (shapes[id] == nil || key == "scope" && shapes[id]["type"] != "group") {
			return &displayError{fmt.Errorf("invalid %s target %q", key, id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.InvalidFieldTargetObject", "invalid {field} target {object}", localization.Args{"field": w.motionLabel(key), "object": fmt.Sprintf("%q", id)})
			}}
		}
	}
	for _, kind := range []string{"track", "moment", "event"} {
		if id := str(opts[kind]); id != "" {
			item := mtFind(doc, kind, id)
			if item == nil {
				return &displayError{fmt.Errorf("missing %s %q", kind, id), func(w *Workspace) string {
					return w.messages().FormatLabel("editor.animUI.motionError.MissingKindId", "missing {kind} {id}", localization.Args{"kind": kind, "id": fmt.Sprintf("%q", id)})
				}}
			}
			if key, ok := opts["key"].(int); ok && (key < 1 || key > len(mtKeys(item))) {
				return &displayError{fmt.Errorf("missing key %d of %s", key, id), func(w *Workspace) string {
					return w.messages().FormatLabel("editor.animUI.motionError.MissingKeyKeyOfTrack", "missing key {key} of {track}", localization.Args{"key": key, "track": id})
				}}
			}
		}
	}
	if len(data) > 0 || save != nil {
		c, err := w.compile(d)
		if err != nil {
			return err
		}
		if expected, ok := opts["_links"].(project.MotionRevisions); ok && !maps.Equal(c.links, expected) {
			c.Canvas.Close()
			return errors.New("linked Motion changed, inspect and retry")
		}
		if proposing {
			w.proposal, w.proposalLinks = d, c.links
			if w.Doc != nil {
				w.label("moDiff", w.messages().Label("editor.animUI.reviewProposal", "Review proposal")+"    /    "+w.changedFields(w.source, doc))
			}
			w.original, w.comp = w.comp, c.Composition
			w.after = true
			w.reviewPlayer()
			w.visibility()
			w.message(w.messages().Label("editor.motion.aiProposalCompareTheSameFrameThen", "AI proposal   •   Compare the same frame, then accept or discard"))
		} else {
			if save != nil {
				src, err = save()
				if err != nil {
					c.Canvas.Close()
					return err
				}
			}
			if !same {
				w.reset(src, base)
			}
			if save != nil {
				w.asset, w.baseline = src, d.Revision()
				if w.Doc != nil {
					w.setInput("motionPath", src.Path)
				}
			}
			w.install(d, c)
		}
	}
	if selected {
		w.selectShapes(selection...)
	}
	if panel, ok := opts["panel"].(string); ok {
		w.inspector.page = map[string]string{"details": "properties", "objects": "objects", "inputs": "parameters"}[panel]
	}
	if v, ok := opts["allTracks"].(bool); ok {
		w.timing.showAll = v
		w.timing.scroll = 0
	}
	if v, ok := opts["scope"].(string); ok {
		w.scope = v
	}
	w.applyTimelineOptions(opts)
	if v, ok := opts["mode"].(string); ok {
		w.setMode(v)
	}
	if v, ok := opts["snap"].(bool); ok {
		w.canvas.snap = v
	}
	if v, ok := opts["time"].(float64); ok {
		w.seek(v)
	}
	if v, ok := opts["loop"].(bool); ok {
		w.loop = v
		w.player.Loop = v
	}
	if v, ok := opts["playing"].(bool); ok {
		if v {
			w.play()
		} else {
			w.pause()
		}
	}
	for _, key := range []string{"hide", "lock", "solo"} {
		if v, ok := opts[key].(string); ok {
			w.filter(key, v)
		}
	}
	if opts["fit"] == true {
		w.fitCanvas()
	}
	if z, ok := opts["zoom"].(float64); ok {
		w.zoomCanvas(float32(z))
	}
	if v, ok := opts["pan"].(matrix.Vec2); ok {
		dpi := w.canvas.dpi
		if dpi <= 0 {
			dpi = 1
		}
		w.canvas.pan = v.Scale(dpi)
		w.canvas.manual = true
	}
	if id := str(opts["frame"]); id != "" {
		w.frameCanvas(id)
	}
	w.refresh()
	return nil
}
