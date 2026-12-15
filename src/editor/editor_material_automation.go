package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"reflect"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/matrix"
)

// invokeMaterial runs on the editor thread at script commit. A background
// snapshot never brings the Materials workspace to the foreground.
func (l *liveAdapter) invokeMaterial(name string, a session.Args) (any, error) {
	ed := l.ed
	w, ok := workspaceAs[*studio.Workspace](ed, studio.ID)
	if !ok {
		return nil, errors.New("enable the Materials workspace first")
	}
	if name == "material.current" {
		return w.AutomationState()
	}
	if name == "material.snapshot" {
		return w.DiagnosticSnapshot()
	}
	if ed.history.IsInTransaction() {
		return nil, errors.New("finish the current editor operation first")
	}
	if ed.currentWorkspace != w {
		// Other workspaces may persist settings on close.
		switch ed.workspaceState {
		case "stage", "scripting":
		default:
			if !l.permissions.Save || !ed.settings.MCP.AllowSave {
				return nil, errors.New("switch to Stage, Scripting or Materials before previewing")
			}
		}
	}
	src, ok := a["state"].(ms.State)
	if !ok {
		return nil, errors.New("material preview requires a Studio source")
	}
	options := session.Args{}
	for _, key := range []string{"mesh", "rig", "exposure", "node", "scope", "compare", "shadows", "ground", "pose", "playing", "speed"} {
		options[key] = a[key]
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	var o studio.PreviewOptions
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	o.Origin, _ = a["origin"].(ms.State)
	o.DisplayRevision, _ = a["displayRevision"].(string)
	o.Audition, _ = a["audition"].(*ms.State)
	o.Input, _ = a["input"].(string)
	o.Fraction, _ = a["fraction"].(matrix.Float)
	id, _ := a["id"].(string)
	revision, _ := a["revision"].(string)
	base, _ := a["baseRevision"].(string)
	if err := w.Publish(src, id, revision, base, o); err != nil {
		return nil, err
	}
	info, err := w.AutomationState()
	if err != nil {
		return nil, err
	}
	delete(info, "state")
	delete(info, "sample")
	info["target"] = "studio"
	return info, nil
}

// SaveMaterial rechecks the live revision and disk revision in the same
// main-thread callback as the write. Compilation already ran off this thread.
func (l *liveAdapter) SaveMaterial(ctx context.Context, before *authoring.Document, state ms.State, id, revision string, write automation.ContentWrite) (session.Args, error) {
	return l.WriteContent(ctx, before, func(ctx context.Context, d *authoring.Document) (session.Args, error) {
		w, enabled := workspaceAs[*studio.Workspace](l.ed, studio.ID)
		if enabled {
			if err := w.CheckSave(id, revision); err != nil {
				return nil, err
			}
		} else if revision != "" {
			return nil, errors.New("Materials workspace closed during script")
		}
		result, err := write(ctx, d)
		if err != nil {
			return nil, err
		}
		saved := result["id"].(string)
		if enabled {
			err = w.Saved(state, saved, revision)
		} else if cache := l.ed.host.MaterialCache(); cache != nil {
			if _, loaded := cache.FindMaterial(saved); loaded {
				err = cache.ReplaceMaterial(saved)
				if err == nil {
					l.ed.StageView().Manager().SyncMaterialBindings(saved)
				}
			}
		}
		if err != nil {
			result["warning"] = err.Error()
		}
		return result, nil
	})
}

func (l *liveAdapter) captureMaterial(ctx context.Context, a session.Args) (mcp.Result, error) {
	var zero mcp.Result
	for key := range a {
		switch key {
		case "target", "settle", "revision", "overdraw":
		default:
			return zero, errors.New("studio captures the active preview, choose mesh and lighting with material.preview first")
		}
	}
	settle := 3
	if v, ok := a["settle"]; ok {
		raw, err := json.Marshal(v)
		if err != nil || json.Unmarshal(raw, &settle) != nil || settle < 0 || settle > 300 {
			return zero, errors.New("settle must be an integer from 0 to 300")
		}
	}
	check := func() (any, error) {
		w, ok := l.ed.currentWorkspace.(*studio.Workspace)
		if !ok {
			return nil, errors.New("use material.preview before capturing Materials")
		}
		return w.CaptureState()
	}
	// Never return the last successful image for a pending or failed shader.
	var meta session.Args
	for meta == nil {
		raw, err := l.main(ctx, check)
		if err != nil {
			return zero, err
		}
		meta = raw.(session.Args)
	}
	if revision := a["revision"]; revision != nil && revision != meta["revision"] {
		return zero, errors.New("Material Studio changed, inspect material.current and retry")
	}
	coverage, ok := a["overdraw"].(bool)
	if a["overdraw"] != nil && !ok {
		return zero, errors.New("overdraw must be true or false")
	}
	if coverage {
		var frame automation.StudioFrame
		var state ms.State
		var root string
		_, err := l.main(ctx, func() (any, error) {
			w, ok := l.ed.currentWorkspace.(*studio.Workspace)
			if !ok {
				return nil, errors.New("open Material Studio for coverage")
			}
			var err error
			frame, err = w.DiagnosticSnapshot()
			if err != nil {
				return nil, err
			}
			src, err := w.AutomationState()
			if err != nil {
				return nil, err
			}
			state = src["state"].(ms.State)
			if sample, ok := src["sample"].(ms.State); ok {
				state = sample
			}
			root = l.ed.ProjectFileSystem().Root.Name()
			return nil, nil
		})
		if err != nil {
			return zero, err
		}
		if frame.Revision != meta["displayRevision"] {
			return zero, errors.New("material preview changed before coverage capture")
		}
		r, err := automation.RunStudioJob(ctx, root, state, automation.StudioJob{Frame: frame, Coverage: true})
		if err != nil {
			return zero, err
		}
		raw, err := l.Invoke(ctx, "material.snapshot", nil)
		if err != nil {
			return zero, err
		}
		current := raw.(automation.StudioFrame)
		if !frame.Frozen {
			current.Time = frame.Time
		}
		if current != frame {
			return zero, errors.New("material preview changed during coverage capture")
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, r.Image); err != nil {
			return zero, err
		}
		for k, v := range r.Statistics {
			meta[k] = v
		}
		meta["target"], meta["width"], meta["height"], meta["time"] = "studio", frame.Width, frame.Height, frame.Time
		return mcp.Result{Data: meta, PNG: buf.Bytes()}, ctx.Err()
	}
	img, err := l.capturePreviewViewport(ctx, settle)
	if err != nil {
		return zero, err
	}
	current, err := l.main(ctx, check)
	if err != nil {
		return zero, err
	}
	if !reflect.DeepEqual(current, meta) {
		return zero, errors.New("material preview changed during capture")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return zero, err
	}
	meta["target"], meta["renderer"] = "studio", "Vulkan editor viewport"
	meta["width"], meta["height"] = img.Bounds().Dx(), img.Bounds().Dy()
	return mcp.Result{Data: meta, PNG: buf.Bytes()}, ctx.Err()
}
