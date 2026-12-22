package automation

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/matrix"
)

var liveMotionMethods = []method{
	table("motion.current", session.Read, "kaiju.motion.current() reads the unsaved Motion FX workspace including drawing, editorRevision and draftRevision. In execute this seeds a private draft. Patch that draft, then compare capture target motion with against='current' before publishing.", currentMotion),
	table("motion.preview", session.Command, "kaiju.motion.preview{time=.8,playing=false,select='title'} publishes the versioned private draft to Motion FX in one undo step. Use propose=true for artist review. Call motion.current before editing an open draft. Queue last, inspect action.editorRevision. No save.", motionCall),
	table("motion.workspace", session.Command, `kaiju.motion.workspace{editorRevision=rev,select='title',time=1,autoKey=true} controls the open workspace. Queue last. Refresh motion.current before further edits.
Select track + key (1-based), moment or event to seek. timelineStart and timelineSpan use seconds, timelineScroll counts lanes. collapse/expand by shape ID in allTracks. lock/hide/solo toggle by ID.
Issue each editing command separately with editorRevision. Use keyAt={id='title',property='position',value={100,80}} or keyAt={track='rise'} at the paused playhead. unlinkKey={track='rise',key=1} resolves bindings. animate='move'|'fade'|'scale'|'rotate'|'slideIn'|'slideOut'|'pop' or ungroup=true act on the selection. reparent={id='title',parent=''} moves to root.
Open detail='commands' with optional detailIndex=2, or use detail='' to return. inputPage is 1-based. tutorial='start'|'next'|'back'|'close' with optional start lesson 'move'|'type'|'sync'|'reuse'|'review'. review='changes'|'canvas'|'before'|'after'|'accept'|'discard' controls a proposal. output='open'|'close'|'cancel' controls the artist panel. Use motion.profile for frame costs and motion.export to render.`, controlMotion),
}

// MotionWorkspace is accessed only during WriteContent, on the editor thread
// after the grant, lock and project checks.
type MotionWorkspace interface {
	Publish(authoring.MotionSource, []byte, string, Args, func() (authoring.MotionSource, error)) error
	AutomationState() (Args, error)
}

func (p *motionPreview) writeContent(ctx context.Context, adapter Adapter, doc *Document, src authoring.MotionSource, data []byte) (Args, error) {
	if err := p.links.Check(doc.Files, doc.Cache); err != nil {
		return nil, err
	}
	var w MotionWorkspace
	if live, ok := adapter.(interface{ MotionWorkspace() MotionWorkspace }); ok {
		w = live.MotionWorkspace()
	}
	if w == nil {
		if p.editorRevision != "" {
			return nil, errors.New("Motion FX closed while editing")
		}
		return doc.SaveMotionAsset(ctx, src, data)
	}
	var result Args
	err := w.Publish(src, data, p.editorRevision, Args{"_links": p.links}, func() (authoring.MotionSource, error) {
		var err error
		result, err = doc.SaveMotionAsset(ctx, src, data)
		if err != nil {
			return authoring.MotionSource{}, err
		}
		return authoring.MotionSource{ID: result["id"].(string), Path: src.Path, Revision: result["revision"].(string)}, nil
	})
	if err != nil {
		return nil, err
	}
	if state, err := w.AutomationState(); err == nil && state["id"] == result["id"] {
		result["editorRevision"] = state["editorRevision"]
	}
	return result, nil
}

func motionViewFields(extra ...luaField) []luaField {
	return append(extra, opt("time", "number"), opt("playing", "boolean"), opt("loop", "boolean"), opt("select", "string"), opt("selection", "string[]"),
		opt("track", "string"), opt("scope", "string"), opt("mode", "'design'|'motion'|'enter'|'exit'"),
		opt("frame", "string"), opt("zoom", "number"), opt("pan", "number[]"), opt("fit", "boolean"), opt("snap", "boolean"),
		opt("panel", "'details'|'objects'|'inputs'"), opt("allTracks", "boolean"),
		opt("autoKey", "boolean"), opt("key", "integer"), opt("moment", "string"), opt("event", "string"),
		opt("timelineStart", "number"), opt("timelineSpan", "number"), opt("timelineScroll", "integer"),
		opt("collapse", "string"), opt("expand", "string"),
		opt("lock", "string"), opt("hide", "string"), opt("solo", "string"))
}

func currentMotion(b *batch, _ string, a Args) (any, error) {
	if len(a) != 0 {
		return nil, errors.New("motion.current takes no options")
	}
	doc, err := b.projectSnapshot()
	if err != nil {
		return nil, err
	}
	raw, err := b.a.Invoke(b.ctx, "motion.current", Args{"project": doc})
	if err != nil {
		return nil, err
	}
	state, _ := raw.(Args)
	p := &motionPreview{doc: doc, anchor: time.Now()}
	p.source.ID, _ = state["id"].(string)
	p.source.Path, _ = state["path"].(string)
	p.source.Revision, _ = state["revision"].(string)
	p.editorRevision, _ = state["editorRevision"].(string)
	data, _ := state["data"].([]byte)
	if p.editorRevision == "" || len(data) == 0 {
		return nil, errors.New("no live Motion FX document")
	}
	// The draft hash must match the editor's bytes, even for pretty-printed files.
	p.draft, err = motiondoc.New(data)
	if err != nil {
		return nil, err
	}
	p.before = p.draft
	source, err := p.draft.Source()
	if err != nil {
		return nil, err
	}
	out := maps.Clone(state)
	delete(out, "data")
	out["drawing"] = Args(source)
	p.describeDraft(out)
	if err = p.rebuild(b.ctx, source); err != nil {
		if state["proposal"] == true && b.ctx.Err() == nil {
			// A missing link must not strand an artist in review. The
			// caller can still inspect the diff and discard this proposal.
			out["previewError"] = err.Error()
			return out, nil
		}
		return nil, err
	}
	if reviewed, ok := state["linkedRevisions"].(map[string]string); ok && !maps.Equal(p.links, reviewed) {
		p.canvas.Close()
		const stale = "linked Motion changed, reopen the workspace document before editing"
		if state["proposal"] == true {
			out["previewError"] = stale
			return out, nil
		}
		return nil, errors.New(stale)
	}
	p.beforeLinks = p.links
	at, _ := state["time"].(float64)
	p.player.Seek(at)
	b.motionDraft = p
	return out, nil
}

// Normalize Lua integers and arrays without admitting any internal bridge fields.
func motionOptions(a Args, preview bool) (Args, error) {
	opts := Args{}
	for k, v := range a {
		if k == "mode" && v != "design" && v != "motion" && v != "enter" && v != "exit" ||
			k == "history" && v != "undo" && v != "redo" ||
			k == "review" && v != "before" && v != "after" && v != "accept" && v != "discard" && v != "changes" && v != "canvas" {
			return nil, fmt.Errorf("invalid Motion FX %s", k)
		}
		switch k {
		case "detail":
			if value, ok := v.(string); ok && !preview {
				opts[k] = value
				continue
			}
		case "output":
			if !preview && (v == "open" || v == "close" || v == "cancel") {
				opts[k] = v
				continue
			}
		case "detailIndex", "inputPage":
			var n int
			if !preview && readNumber(v, &n) == nil && n >= 1 && n <= 1e6 {
				opts[k] = n
				continue
			}
		case "panel":
			if v == "details" || v == "objects" || v == "inputs" {
				opts[k] = v
				continue
			}
		case "pan":
			var xy []matrix.Float
			if materialDecode(v, &xy) == nil && len(xy) == 2 && matrix.Abs(xy[0]) <= 1e6 && matrix.Abs(xy[1]) <= 1e6 {
				opts[k] = matrix.Vec2(xy)
				continue
			}
		case "playing", "loop", "fit", "snap", "propose", "allTracks", "autoKey":
			if value, ok := v.(bool); ok && (preview || k != "propose") {
				opts[k] = value
				continue
			}
		case "select", "track", "scope", "frame", "lock", "hide", "solo", "mode", "moment", "event", "collapse", "expand":
			if value, ok := v.(string); ok {
				opts[k] = value
				continue
			}
		case "editorRevision", "review", "history", "animate", "tutorial", "lesson":
			if value, ok := v.(string); ok && !preview && value != "" {
				opts[k] = value
				continue
			}
		case "selection":
			var ids []string
			if materialDecode(v, &ids) == nil && ids != nil {
				opts[k] = ids
				continue
			}
		case "ungroup":
			if !preview && v == true {
				opts[k] = true
				continue
			}
		case "keyAt":
			var arg struct {
				ID, Property, Track string
				Value               any
			}
			if !preview && materialDecode(v, &arg) == nil && (arg.Track != "" && arg.ID == "" && arg.Property == "" || arg.Track == "" && arg.ID != "" && arg.Property != "") {
				opts[k] = Args{"id": arg.ID, "property": arg.Property, "track": arg.Track, "value": arg.Value}
				continue
			}
		case "unlinkKey":
			var arg struct {
				Track string
				Key   int
			}
			if !preview && materialDecode(v, &arg) == nil && arg.Track != "" && arg.Key > 0 {
				opts[k] = Args{"track": arg.Track, "key": arg.Key}
				continue
			}
		case "reparent":
			var arg struct {
				ID     string
				Parent *string
			}
			if !preview && materialDecode(v, &arg) == nil && arg.ID != "" && arg.Parent != nil {
				opts[k] = Args{"id": arg.ID, "parent": *arg.Parent}
				continue
			}
		case "key", "timelineScroll":
			var n int
			if readNumber(v, &n) == nil && n >= 0 && n <= 1e6 && (k != "key" || n > 0) {
				opts[k] = n
				continue
			}
		case "time", "zoom", "timelineStart", "timelineSpan":
			var n float64
			if readNumber(v, &n) == nil && n >= 0 && (k != "zoom" || n > 0 && n <= 1e6) && (k != "timelineSpan" || n > 0) {
				opts[k] = n
				continue
			}
		}
		return nil, fmt.Errorf("invalid Motion FX option %q", k)
	}
	if opts["select"] != nil && opts["selection"] != nil {
		return nil, errors.New("use select or selection")
	}
	if opts["key"] != nil && (opts["track"] == nil || opts["track"] == "") {
		return nil, errors.New("key requires a track ID")
	}
	if opts["moment"] != nil && (opts["track"] != nil || opts["event"] != nil) || opts["event"] != nil && opts["track"] != nil {
		return nil, errors.New("select one track, moment or event")
	}
	if opts["lesson"] != nil && opts["tutorial"] != "start" {
		return nil, errors.New("lesson requires tutorial='start'")
	}
	if opts["collapse"] != nil && opts["expand"] != nil {
		return nil, errors.New("use collapse or expand")
	}
	if opts["detailIndex"] != nil && (opts["detail"] == nil || opts["detail"] == "") {
		return nil, errors.New("detailIndex requires a detail field")
	}
	for _, k := range []string{"history", "review", "keyAt", "unlinkKey", "animate", "reparent", "ungroup", "tutorial", "detail", "inputPage", "output"} {
		want := 2
		if k == "detail" && opts["detailIndex"] != nil {
			want++
		}
		if k == "tutorial" && opts["lesson"] != nil {
			want++
		}
		if opts[k] != nil && (len(opts) != want || opts["editorRevision"] == nil) {
			return nil, fmt.Errorf("issue %s separately with editorRevision", k)
		}
	}
	return opts, nil
}

func controlMotion(b *batch, name string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	opts, err := motionOptions(a, false)
	if err != nil {
		return nil, err
	}
	rev, _ := opts["editorRevision"].(string)
	if rev == "" || len(opts) < 2 {
		return nil, errors.New("provide editorRevision from motion.current and a workspace control")
	}
	delete(opts, "editorRevision")
	doc, err := b.projectSnapshot()
	if err != nil {
		return nil, err
	}
	b.action, b.params = name, Args{"editorRevision": rev, "opts": opts, "project": doc}
	return true, nil
}

func (p *motionPreview) publishMotion(b *batch, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	if p.draft == nil {
		return nil, errors.New("preview requires a version 1 Motion draft")
	}
	opts, err := motionOptions(a, true)
	if err != nil {
		return nil, err
	}
	b.publish = func() (any, error) {
		opts["_links"] = p.links
		raw, err := b.a.Invoke(b.ctx, "motion.preview", Args{"project": p.doc, "data": p.draft.Data(), "source": p.source, "editorRevision": p.editorRevision, "opts": opts})
		if err != nil {
			return nil, err
		}
		state, _ := raw.(Args)
		if opts["propose"] != true {
			p.editorRevision, _ = state["editorRevision"].(string)
			b.motionDraft = p
		}
		return state, nil
	}
	return true, nil
}

func (p *motionPreview) bounds(ctx context.Context, a Args) (Args, error) {
	opts := struct {
		ID    string
		Point []matrix.Float
		Time  float64
	}{Time: p.player.Time()}
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	if (opts.ID == "") == (opts.Point == nil) || opts.Point != nil && len(opts.Point) != 2 {
		return nil, errors.New("provide id or point={x,y}")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.refreshMedia()
	g, err := p.canvas.GeometryAt(nil, opts.Time)
	if err != nil {
		return nil, err
	}
	if opts.Point != nil {
		opts.ID = g.Hit(matrix.Vec2(opts.Point))
	}
	lo, hi, ok := g.Bounds(opts.ID)
	return Args{"time": opts.Time, "id": opts.ID, "visible": ok, "min": lo, "max": hi}, nil
}

// Compare the exact snapshot the artist supplied, even if the workspace has
// since changed. Publication independently checks the live revision.
func (p motionPreview) compare(ctx context.Context, a Args) (mcp.Result, error) {
	var opts struct {
		Target, Against        string
		Width, Height, Columns int
		Time                   *float64
		Times                  []float64
	}
	if err := materialDecode(a, &opts); err != nil {
		return mcp.Result{}, err
	}
	if p.before == nil || opts.Against != "current" {
		return mcp.Result{}, errors.New("use motion.current before editing, then against='current'")
	}
	if opts.Times == nil {
		at := p.player.Time()
		if opts.Time != nil {
			at = *opts.Time
		}
		opts.Times = []float64{at}
	} else if opts.Time != nil || len(opts.Times) == 0 || len(opts.Times) > 8 {
		return mcp.Result{}, errors.New("use time or 1..8 times for Motion comparison")
	}
	baseline := motionPreview{draft: p.before, doc: p.doc}
	draw, err := p.before.Source()
	if err != nil {
		return mcp.Result{}, err
	}
	if err = baseline.rebuild(ctx, draw); err != nil {
		return mcp.Result{}, err
	}
	defer baseline.canvas.Close()
	if !maps.Equal(baseline.links, p.beforeLinks) {
		return mcp.Result{}, errors.New("linked Motion changed since motion.current, reopen before comparing")
	}
	n := len(opts.Times)
	if a["columns"] == nil {
		a = maps.Clone(a)
		a["columns"] = n
	}
	return assembleSheet(ctx, "motion", a, n*2, n, func(i int, cell *image.RGBA) (Args, error) {
		which, sample := "current", &baseline
		if i >= n {
			which, sample = "draft", &p
		}
		at := opts.Times[i%n]
		if err := sample.canvas.PreviewInto(ctx, cell, at); err != nil {
			return nil, err
		}
		return Args{"renderer": "CPU", "time": at, "source": which, "draftRevision": sample.draft.Revision()}, nil
	})
}
