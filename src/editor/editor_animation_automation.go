package editor

import (
	"context"
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	aw "kaijuengine.com/editor/editor_workspace/animation_workspace"
)

func (l *liveAdapter) invokeAnimation(name string, a session.Args) (any, error) {
	ed := l.ed
	w, ok := workspaceAs[*aw.Workspace](ed, aw.ID)
	if !ok {
		return nil, errors.New("enable the Animation workspace first")
	}
	if name == "animation.current" {
		return w.Snapshot()
	}
	if ed.history.IsInTransaction() {
		return nil, errors.New("finish the current Stage edit first")
	}
	rev, _ := a["revision"].(string)
	if err := w.CheckRevision(rev); err != nil {
		return nil, err
	}
	asset, ok := a["asset"].(authoring.AnimationAsset)
	if !ok || asset.Model == nil {
		return nil, errors.New("missing animation draft")
	}
	if ed.currentWorkspace != w {
		if ed.workspaceState != "stage" && ed.workspaceState != "scripting" && (!l.permissions.Save || !ed.settings.MCP.AllowSave) {
			return nil, errors.New("switch to Stage or Animation before previewing")
		}
		if err := ed.SelectWorkspace(aw.ID); err != nil {
			return nil, err
		}
	}
	asset.Model = asset.Model.Clone()
	w.Publish(asset, a)
	return session.Args{"revision": asset.Model.Revision()}, nil
}

func (l *liveAdapter) SaveAnimation(ctx context.Context, before *authoring.Document, asset *authoring.AnimationAsset, revision string) (session.Args, error) {
	return l.WriteContent(ctx, before, func(ctx context.Context, d *authoring.Document) (session.Args, error) {
		w, ok := workspaceAs[*aw.Workspace](l.ed, aw.ID)
		if !ok && revision != "" {
			return nil, errors.New("animation workspace closed during edit")
		}
		var current session.Args
		if ok {
			current, _ = w.Snapshot()
			open, _ := current["asset"].(authoring.AnimationAsset)
			if revision != "" || open.Path == asset.Path {
				if err := w.CheckRevision(revision); err != nil {
					return nil, err
				}
			} else {
				current = nil
			}
		}
		result, err := asset.Save(ctx, d)
		if err == nil && current != nil {
			copy := *asset
			copy.Model = asset.Model.Clone()
			w.Publish(copy, current)
		}
		return result, err
	})
}
