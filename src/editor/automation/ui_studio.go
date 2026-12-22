package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	displayproject "kaijuengine.com/editor/project"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css"
)

var uiStudioMethods = []method{
	table("ui.bindings", session.Read, "kaiju.ui.bindings{path='Content/UI/Hud.kui'} lists typed Go control fields for bind attributes. Omit path for the working draft. Expose to Go in Content and build to generate gamecontent.<Name>Controls.", studioUI),
	table("ui.play", session.Draft, "kaiju.ui.play{revision=d.revision,width=1280,height=720,steps={{op='click',x=100,y=40}},measure={'root/button'}} plays a private .kui preview. Steps: move, click, scroll, Tab, Shift+Tab, Enter, Space, Escape or wait. Returns simulated actions, focus and measured controls. Requires Vulkan.", studioUI),
	table("ui.capabilities", session.Read, "kaiju.ui.capabilities{query='shadow'} lists registered native styles, processor-tested examples and limits. Registration does not guarantee rendering.", studioUI),
	table("ui.library", session.Read, "kaiju.ui.library{query='inventory'} lists project .kui, CSS, font and texture IDs.", studioUI),
	table("ui.context", session.Read, "kaiju.ui.context() inspects the private preview snapshot. Use ui.resume() to edit it in a later script.", studioUI),
	table("ui.resume", session.Draft, "kaiju.ui.resume() clones the last .kui private preview, preserving its undo history and sample data.", studioUI),
	table("ui.patch", session.Draft, "kaiju.ui.patch{revision=d.revision,edits={{op='rule',key='title',state='hover',maxWidth=720,name='color',value='white'}}} edits .kui atomically. rule/erase accept key or selector, optional state and maxWidth, or timeline with offset selector. Also text, attr/unset/style (name), css (selector,name), insert/move (parent,before?), duplicate (keys), group (keys,value='Row'|'Column'|'Grid'), remove, replace.", studioUI),
	table("ui.undo", session.Draft, "kaiju.ui.undo{revision=d.revision} reverses one .kui transaction. Publish with ui.preview().", studioUI),
	table("ui.redo", session.Draft, "kaiju.ui.redo{revision=d.revision} replays one undone .kui transaction.", studioUI),
}
var liveUIMethods = []method{
	table("ui.share", session.Command, "kaiju.ui.share{name='Amber',version=v.version} sends one reviewed ui.current variation to the artist in UI Studio. Does not apply or save.", studioVariation),
	table("ui.current", session.Read, "kaiju.ui.current() takes a private copy of the open UI Studio document with unsaved source and example data.", studioUI),
	table("ui.apply", session.Command, "kaiju.ui.apply{revision=d.revision} applies the checked ui.current draft to the unchanged editor as one undoable edit. Does not save.", studioUI),
}

// Commands publish only on successful script completion. The session never
// exposes its stored document to mutation, including during failed captures.
type uiDraft struct {
	doc        *authoring.StudioDocument
	data       Args
	editorBase string
	review     studioReviewBase
}

func (u uiDraft) info() Args {
	s := u.doc
	return Args{
		"path": s.Path(), "asset": s.ID(), "revision": s.Revision(), "dirty": s.Dirty(),
		"dependencies": s.Dependencies(), "bytes": len(s.Source()),
		"protections": u.review.protections, "suiteRevision": u.review.suiteRevision, "base": u.review.revision,
	}
}

func uiLibrary(d *Document, query string) []Args {
	var out []Args
	for _, cc := range d.Cache.List() {
		if cc.Virtual || cc.Missing || !strings.Contains(strings.ToLower(cc.Path), strings.ToLower(query)) {
			continue
		}
		switch cc.Config.Type {
		case "Kui", "Css", "Texture", "SVG", "Font":
			out = append(out, Args{"path": cc.Path, "id": cc.Id(), "type": cc.Config.Type})
		}
		if len(out) == 500 {
			break
		}
	}
	return out
}

func studioUI(b *batch, name string, a Args) (any, error) {
	u := &b.ui
	rev, _ := a["revision"].(string)
	query, _ := a["query"].(string)
	var err error
	switch name {
	case "ui.capabilities":
		return Args{"version": kui.Version, "styleVersion": css.CatalogVersion, "styles": css.Catalog(query), "blank": kui.Blank, "edits": []string{"text", "attr", "unset", "style", "css", "rule", "erase", "insert", "move", "duplicate", "group", "remove", "replace"}}, nil
	case "ui.library":
		return uiLibrary(b.doc, query), nil
	case "ui.current":
		v, e := b.a.Invoke(b.ctx, name, nil)
		if e != nil {
			return nil, e
		}
		snap, ok := v.(UIState)
		if !ok || snap.Document == nil {
			return nil, errors.New("UI Studio has no active document")
		}
		if err := u.startReview(b.doc, snap.Document, snap.Data, snap.Document.Revision()); err != nil {
			return nil, err
		}
		info := u.info()
		info["source"] = u.doc.Source()
		info["data"] = u.data
		return info, nil
	case "ui.context", "ui.resume":
		last := b.uiPreview
		if last.doc == nil {
			return nil, errors.New("publish a .kui draft with ui.preview first")
		}
		last.doc = last.doc.Clone()
		if err := last.doc.Check(b.doc); err != nil {
			return nil, err
		}
		if err := last.checkProtections(b.doc); err != nil {
			return nil, err
		}
		if name == "ui.resume" {
			*u = last
		}
		return last.info(), nil
	case "ui.open", "ui.create", "ui.source", "ui.inspect", "ui.bindings":
		path, _ := a["path"].(string)
		if name == "ui.open" && path == "" {
			path, _ = a["id"].(string)
		}
		if name == "ui.create" {
			source := kui.Blank
			if raw, ok := a["source"]; ok {
				var valid bool
				if source, valid = raw.(string); !valid {
					return nil, errors.New("expected .kui source string")
				}
			}
			if err := materialOptions(name, a, "source", "path"); err != nil {
				return nil, err
			}
			doc, e := authoring.NewStudio(b.doc, path, source)
			if e != nil {
				return nil, e
			}
			if err := u.startReview(b.doc, doc, nil, ""); err != nil {
				return nil, err
			}
		} else if name == "ui.open" || path != "" {
			doc, e := authoring.OpenStudio(b.doc, path)
			if e != nil {
				return nil, e
			}
			if name != "ui.open" {
				u = &uiDraft{}
			}
			if err := u.startReview(b.doc, doc, nil, ""); err != nil {
				return nil, err
			}
		}
	}
	s := u.doc
	if s == nil {
		return nil, errors.New("open, create or resume a .kui draft first")
	}
	if name == "ui.patch" || name == "ui.undo" || name == "ui.redo" {
		// Stage edits first. A failed protection check must leave history
		// intact even if the script catches the error and continues.
		s = s.Clone()
	}
	switch name {
	case "ui.open", "ui.create":
		return u.info(), nil
	case "ui.inspect", "ui.bindings":
		parsed, e := kui.Parse(s.Source())
		if e != nil {
			return nil, e
		}
		info := u.info()
		if name == "ui.bindings" {
			info["controls"] = parsed.Controls
			return info, nil
		}
		key, _ := a["key"].(string)
		nodes := []Args{}
		for _, n := range parsed.Nodes {
			if key != "" && n.Key != key {
				continue
			}
			nodes = append(nodes, Args{"key": n.Key, "tag": n.Tag, "attrs": n.Attrs, "parent": n.Parent, "start": n.Start, "end": n.End})
		}
		if key != "" && len(nodes) == 0 {
			return nil, fmt.Errorf("unknown UI key %q", key)
		}
		info["nodes"], info["props"], info["actions"] = nodes, parsed.Props, parsed.Actions
		return info, nil
	case "ui.source":
		return s.Source(), nil
	case "ui.play":
		return b.playUI(a)
	case "ui.patch":
		var patch struct {
			Revision string
			Edits    []authoring.StudioEdit
		}
		if err = materialDecode(a, &patch); err == nil {
			err = s.Patch(rev, patch.Edits)
		}
	case "ui.undo":
		err = s.Undo(rev)
	case "ui.redo":
		err = s.Redo(rev)
	case "ui.preview", "ui.validate", "ui.save", "ui.apply":
		if err := materialOptions(name, a, "data"); err != nil {
			return nil, err
		}
		if _, provided := a["revision"]; provided && (rev == "" || rev != s.Revision()) {
			return nil, errors.New("stale UI revision")
		}
		if err := u.checkProtections(b.doc); err != nil {
			return nil, err
		}
		if raw, ok := a["data"]; ok {
			data, ok := raw.(Args)
			if !ok {
				return nil, errors.New("UI data must be an object")
			}
			u.data = data
		} else if name == "ui.preview" && u.data == nil {
			u.data, err = StudioSampleData(b.doc, s)
			if err != nil {
				return nil, err
			}
		}
		compiled, e := s.Compile(b.doc, u.data)
		if e != nil {
			return nil, e
		}
		info := u.info()
		info["valid"], info["count"] = true, len(compiled.Nodes)
		if name == "ui.validate" {
			info["instances"], info["assets"] = compiled.Nodes, compiled.Assets
			return info, nil
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
		switch name {
		case "ui.preview":
			b.publish = func() (any, error) {
				b.uiPreview = *u
				return info, nil
			}
		case "ui.apply":
			if u.editorBase == "" || rev == "" {
				return nil, errors.New("use ui.current and supply the edited revision")
			}
			b.action = name
			b.params = Args{"base": u.editorBase, "document": s, "data": u.data, "suiteRevision": u.review.suiteRevision}
		case "ui.save":
			if u.editorBase != "" {
				return nil, errors.New("use ui.apply to update unsaved editor work")
			}
			b.write = func(_ context.Context, d *Document) (Args, error) {
				if live, ok := b.a.(interface{ CheckUIWrite(string) error }); ok {
					if e := live.CheckUIWrite(s.Path()); e != nil {
						return nil, e
					}
				}
				fresh := s.ID() == ""
				if !fresh {
					key := suitePath(s.ID())
					d.Files.Lock(key)
					defer d.Files.Unlock(key)
					if err := u.checkProtections(d); err != nil {
						return nil, err
					}
				}
				id, e := s.Save(d, s.Revision())
				if e != nil {
					return nil, e
				}
				out := u.info()
				out["id"] = id
				if fresh {
					out["ids"] = []string{id}
				} else {
					out["updated"] = true
				}
				b.uiPreview = *u
				b.uiPreview.review.source, b.uiPreview.review.revision = s.Source(), s.Revision()
				return out, nil
			}
		}
		return info, nil
	default:
		return nil, errors.New("use ui.patch for .kui edits")
	}
	if err != nil {
		return nil, err
	}
	next := *u
	next.doc = s
	if err := next.checkProtections(b.doc); err != nil {
		return nil, err
	}
	*u = next
	return u.info(), nil
}

// UIState crosses the editor main-thread boundary by value with a cloned draft.
type UIState struct {
	Document *authoring.StudioDocument
	Data     Args
}

func (w *workspace) captureUI(ctx context.Context, a Args) (mcp.Result, error) {
	if _, ok := a["scenario"]; ok {
		return w.captureScenario(ctx, a)
	}
	var empty mcp.Result
	opts := struct {
		Path, Revision, Backdrop, Preset string
		Variation                        string
		Width, Height                    int
		Time, DPR                        float64
		Data                             Args
		Target                           string
		Settle                           int
	}{Width: 1280, Height: 720, DPR: 1}
	if err := materialDecode(a, &opts); err != nil {
		return empty, err
	}
	project, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	if a["width"] == nil && a["height"] == nil && project.Files != nil {
		opts.Width, opts.Height, err = displayproject.SavedPreview(project.Files.Root, opts.Preset, opts.Width, opts.Height)
		if err != nil {
			return empty, err
		}
	}
	u := w.uiPreview
	if opts.Variation != "" {
		if opts.Path != "" {
			return empty, errors.New("choose a variation or saved UI path")
		}
		u, err = w.uiVariationDraft(opts.Variation)
		if err != nil {
			return empty, err
		}
		if err := u.checkProtections(project); err != nil {
			return empty, err
		}
	} else if opts.Path != "" {
		s, e := authoring.OpenStudio(project, opts.Path)
		if e != nil {
			return empty, e
		}
		u = uiDraft{doc: s}
	} else if u.doc == nil {
		return empty, errors.New("use ui.preview or supply a saved .kui path")
	}
	u.doc = u.doc.Clone()
	if opts.Revision != "" && opts.Revision != u.doc.Revision() {
		return empty, errors.New("stale UI capture revision")
	}
	if opts.Data != nil {
		u.data = opts.Data
	} else if opts.Path != "" {
		u.data, err = StudioSampleData(project, u.doc)
		if err != nil {
			return empty, err
		}
	}
	result, e := u.doc.Compile(project, u.data)
	if e != nil {
		return empty, e
	}
	view := StudioView{Width: opts.Width, Height: opts.Height, Seconds: opts.Time, DPR: opts.DPR, Backdrop: opts.Backdrop}
	capture, err := view.Render(ctx, project.Files.Root.Name(), result.HTML)
	if err != nil {
		return empty, err
	}
	if err := u.doc.Check(project); err != nil {
		return empty, err
	}
	if data, ok := capture.Data.(Args); ok {
		data["revision"] = u.doc.Revision()
	}
	return capture, nil
}
