package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/motion"
	runtime "kaijuengine.com/engine/motion/motiondoc"
)

func (p *motionPreview) compile(drawing Args, accept func(string) bool) (*motion.Canvas, error) {
	if _, ok := drawing["version"]; !ok {
		return motiondoc.BuildWithImages(drawing, accept)
	}
	if p.draft == nil {
		data, err := json.Marshal(drawing)
		if err != nil {
			return nil, err
		}
		p.draft, err = motiondoc.New(data)
		if err != nil {
			return nil, err
		}
	}
	sources := project.MotionSources{Files: p.doc.Files, Index: p.doc.Cache}
	comp, err := sources.Compile(p.draft.Data(), nil)
	if err != nil {
		return nil, err
	}
	for id, rev := range p.links {
		if next, ok := sources.Linked[id]; ok && next != rev {
			comp.Canvas.Close()
			return nil, fmt.Errorf("linked Motion %q changed, reopen before editing", id)
		}
	}
	p.composition, p.links = comp, sources.Linked
	return comp.Canvas, nil
}

func (p *motionPreview) timing() (Args, error) {
	doc, err := p.draft.Source()
	if err != nil {
		return nil, err
	}
	resolved, err := doc.TrackTimings(p.composition.Parameters)
	if err != nil {
		return nil, err
	}
	tracks := Args{}
	for id, t := range resolved {
		tracks[id] = Args{"start": t.Start, "finish": t.End(), "duration": t.Duration, "spread": t.Spread, "keys": t.Keys}
	}
	events := Args{}
	for _, e := range p.composition.Events {
		events[e.ID] = e.Time
	}
	return Args{"fps": p.composition.FPS, "duration": p.player.Duration, "tracks": tracks, "moments": p.composition.Moments, "events": events}, nil
}

func (p *motionPreview) describeDraft(out Args) {
	if p.editorRevision != "" {
		out["editorRevision"] = p.editorRevision
	}
	if p.draft != nil {
		out["draftRevision"] = p.draft.Revision()
	}
	if p.source.ID != "" {
		out["id"], out["path"], out["revision"] = p.source.ID, p.source.Path, p.source.Revision
	}
}

func (p *motionPreview) edit(ctx context.Context, name string, a Args) error {
	if p.draft == nil {
		return errors.New("motion edits require a versioned draft")
	}
	var err error
	rev := p.draft.Revision()
	switch name {
	case "motion.freeze":
		opts := struct {
			Revision string
			Time     float64
		}{Time: p.player.Time()}
		if err := materialDecode(a, &opts); err != nil {
			return err
		}
		if opts.Revision != rev {
			return errors.New("motion: draft changed, inspect and retry")
		}
		edits, err := p.draft.FreezeFrame(ctx, opts.Time)
		if err != nil {
			return err
		}
		next, err := p.draft.Apply(rev, edits)
		if err != nil {
			return err
		}
		p.draft = next
	case "motion.undo", "motion.redo":
		if len(a) != 1 || a["revision"] != rev {
			return errors.New("expected current draft revision")
		}
		if name == "motion.undo" {
			p.draft, err = p.draft.Undo()
		} else {
			p.draft, err = p.draft.Redo()
		}
	case "motion.patch":
		var opts struct {
			Revision string
			Edits    []motiondoc.Edit
		}
		if err := materialDecode(a, &opts); err != nil {
			return err
		}
		p.draft, err = p.draft.Apply(opts.Revision, opts.Edits)
	case "motion.animate":
		values := maps.Clone(a)
		id, _ := values["id"].(string)
		delete(values, "id")
		p.draft, err = p.draft.Apply(rev, []motiondoc.Edit{{Op: "track.add", ID: id, Values: values}})
	case "motion.set":
		patch, _ := a["parameters"].(Args)
		if len(a) != 1 || len(patch) == 0 {
			return errors.New("motion.set requires a nonempty parameters table")
		}
		declared, _ := p.drawing["parameters"].(Args)
		params := maps.Clone(declared)
		for key, val := range patch {
			raw, ok := params[key]
			if !ok {
				return fmt.Errorf("unknown motion parameter %q", key)
			}
			if spec, ok := raw.(Args); ok {
				next := maps.Clone(spec)
				next["default"] = val
				params[key] = next
			} else {
				params[key] = val
			}
		}
		p.draft, err = p.draft.Apply(rev, []motiondoc.Edit{{Op: "document.update", Values: Args{"parameters": params}}})
	}
	if err != nil {
		return err
	}
	drawing, err := p.draft.Source()
	if err != nil {
		return err
	}
	return p.rebuild(ctx, drawing)
}

func (p *motionPreview) queueContent(b *batch, file, revision string) (Args, error) {
	src := authoring.MotionSource{Path: file}
	if revision != "" {
		if p.source.Path != file || p.source.Revision != revision {
			return nil, errors.New("open the Motion asset and use its saved revision before updating")
		}
		src = p.source
	}
	var data []byte
	if p.editorRevision != "" && p.draft != nil {
		// Saving the current revision must not create a formatting-only undo step.
		data = p.draft.Data()
	} else {
		raw, err := json.Marshal(p.drawing)
		if err != nil {
			return nil, err
		}
		data, err = runtime.Upgrade(raw)
		if err != nil {
			return nil, err
		}
	}
	b.base = p.doc
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		result, err := p.writeContent(ctx, b.a, d, src, data)
		if err == nil && p.draft != nil {
			p.editorRevision, _ = result["editorRevision"].(string)
			p.source = authoring.MotionSource{ID: result["id"].(string), Path: file, Revision: result["revision"].(string)}
			b.motionDraft = p
		}
		return result, err
	}
	return Args{"path": file}, nil
}
