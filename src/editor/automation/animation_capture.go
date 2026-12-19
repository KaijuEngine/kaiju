package automation

import (
	"context"
	"encoding/json"
	"errors"
	"maps"

	"kaijuengine.com/automation/mcp"
)

// Sample on a detached Stage snapshot. Rendering uses the production worker
// in both sessions, so it cannot move the artist's playhead or run Go cues.
func (w *workspace) captureAnimation(ctx context.Context, args Args) (mcp.Result, error) {
	var empty mcp.Result
	var req animationRequest
	data, err := json.Marshal(args)
	if err != nil {
		return empty, err
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return empty, err
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	var a animationDraft
	if req.ID != "" || req.Path != "" {
		a.asset, err = d.OpenAnimation(req.Path, req.ID)
	} else {
		a, err = w.currentAnimation(ctx)
	}
	if err != nil {
		return empty, err
	}
	if req.Revision != "" && req.Revision != a.asset.Model.Revision() {
		return empty, errors.New("animation preview changed, inspect it again")
	}
	if err := req.checkLinks(); err != nil {
		return empty, err
	}
	if err := a.setPreview(d, req); err != nil {
		return empty, err
	}
	if a.owner == "" {
		return empty, errors.New("animation capture requires a Stage owner")
	}
	stage, err := d.AnimationAt(ctx, a.owner, a.asset.Model, a.time, a.isolated, a.links)
	if err != nil {
		return empty, err
	}
	opts := maps.Clone(args)
	delete(opts, "time") // avoid applying the legacy Stage timelines as well
	opts["target"] = "production"
	result, err := w.renderStage(ctx, stage, opts)
	if err == nil {
		if meta, ok := result.Data.(Args); ok {
			meta["target"], meta["time"], meta["revision"] = "animation", a.time, a.asset.Model.Revision()
		}
	}
	return result, err
}
