package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/matrix"
)

// Keep the original gallery even if the first item on a paired sheet is
// itself a variation. Snapshots contain no nested gallery.
func (w *workspace) captureVariation(ctx context.Context, name string, scope *bool, source *animationdoc.Document) (*animationdoc.Document, bool, error) {
	useShared := !slices.Contains(w.animationVariants.Names(), name)
	if scope != nil {
		useShared = *scope
	}
	gallery, label := w.animationVariants, "private"
	if useShared {
		// A saved baseline has no gallery. Resolve its comparison on
		// the open workspace only when a shared variation is needed.
		if source == nil {
			current, err := w.currentAnimation(ctx)
			if err != nil {
				return nil, false, err
			}
			source = current.asset.Model
		}
		gallery, label = source.Variants, "shared"
	}
	v, err := gallery.Open(name)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", label, err)
	}
	return v, useShared, nil
}

// Sample on a detached Stage snapshot. Rendering uses the production worker
// in both sessions, so it cannot move the artist's playhead or run Go cues.
func (w *workspace) captureAnimation(ctx context.Context, args Args) (mcp.Result, error) {
	var empty mcp.Result
	var req struct {
		animationRequest
		Shared, AgainstShared *bool
		Against               string
		Times                 []float64
	}
	data, err := json.Marshal(args)
	if err != nil {
		return empty, err
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return empty, err
	}
	if req.Shared != nil && req.Variation == "" && req.Against == "" {
		return empty, errors.New("shared requires variation or against")
	}
	if req.AgainstShared != nil && req.Against == "" {
		return empty, errors.New("againstShared requires against")
	}
	if args["against"] != nil && (req.Against == "" || args["times"] == nil) {
		return empty, errors.New("comparison requires times and a named variation")
	}
	if req.AgainstShared == nil {
		req.AgainstShared = req.Shared
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	var a animationDraft
	var gallery *animationdoc.Document
	if req.ID != "" || req.Path != "" {
		a.asset, err = d.OpenAnimation(req.Path, req.ID)
	} else {
		a, err = w.currentAnimation(ctx)
		gallery = a.asset.Model
	}
	if err != nil {
		return empty, err
	}
	var shared, againstShared bool
	if req.Variation != "" {
		if req.Path != "" || req.ID != "" {
			return empty, errors.New("choose variation or asset")
		}
		a.asset.Model, shared, err = w.captureVariation(ctx, req.Variation, req.Shared, gallery)
		if err != nil {
			return empty, err
		}
	}
	if req.Revision != "" && req.Revision != a.asset.Model.Revision() {
		return empty, errors.New("animation preview changed, inspect it again")
	}
	if err := req.checkLinks(); err != nil {
		return empty, err
	}
	if err := a.setPreview(d, req.animationRequest); err != nil {
		return empty, err
	}
	if a.owner == "" {
		return empty, errors.New("animation capture requires a Stage owner")
	}
	if args["times"] != nil {
		if req.Time != nil {
			return empty, errors.New("choose time or times")
		}
		var candidate *animationdoc.Document
		if req.Against != "" {
			candidate, againstShared, err = w.captureVariation(ctx, req.Against, req.AgainstShared, gallery)
			if err != nil {
				return empty, err
			}
		}
		result, err := AnimationSheet(ctx, d, a.owner, a.links, a.isolated, a.asset.Model, candidate, req.Times, args)
		if err == nil {
			meta := result.Data.(Args)
			if req.Variation != "" {
				meta["shared"] = shared
			}
			if candidate != nil {
				meta["againstShared"] = againstShared
			}
		}
		return result, err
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
			if req.Variation != "" {
				meta["shared"] = shared
			}
		}
	}
	return result, err
}

// AnimationSheet samples detached poses and uses the same camera for every
// cell. A comparison pairs each time with the same phase in the candidate.
func AnimationSheet(ctx context.Context, d *Document, owner string, links map[string]string, isolated bool, m, candidate *animationdoc.Document, times []float64, opts Args) (mcp.Result, error) {
	count := len(times)
	pairs := 0
	if candidate != nil {
		pairs = count
		count *= 2
	}
	if count < 1 || count > 16 {
		return mcp.Result{}, errors.New("use 1..16 animation sheet cells")
	}
	args := maps.Clone(opts)
	if candidate != nil && args["columns"] == nil {
		args["columns"] = pairs
	}
	delete(args, "times")
	delete(args, "time")
	args["target"] = "production"
	sample := func(i int) (*Document, float64, error) {
		t := times[i%len(times)]
		model := m
		if i >= len(times) {
			model = candidate
			t = t / m.Clip().Duration * model.Clip().Duration
		}
		stage, err := d.AnimationAt(ctx, owner, model, t, isolated, links)
		return stage, t, err
	}
	var bounds previewScene
	bounds.fov = 55
	bounds.up = matrix.Vec3Up()
	for i := range count {
		if i < len(times) && !(times[i] >= 0 && times[i] <= m.Clip().Duration) {
			return mcp.Result{}, errors.New("sheet times must be inside the clip")
		}
		if args["camera"] != nil || args["eye"] != nil && args["lookAt"] != nil {
			continue
		}
		stage, _, err := sample(i)
		if err != nil {
			return mcp.Result{}, err
		}
		s := previewScene{meshes: map[string]meshData{}}
		if err = s.collect(ctx, stage, stage.Stage.Entities, matrix.Mat4Identity(), ""); err != nil {
			return mcp.Result{}, err
		}
		if i == 0 {
			bounds.lo, bounds.hi = s.lo, s.hi
		}
		bounds.lo = matrix.Vec3Min(s.lo, bounds.lo)
		bounds.hi = matrix.Vec3Max(s.hi, bounds.hi)
	}
	w := workspace{}
	result, err := renderContactSheet(ctx, "animation", args, count, pairs, func(i int, cell Args) (mcp.Result, error) {
		if i >= len(times) {
			cell["variation"] = args["against"]
		}
		stage, t, err := sample(i)
		if err != nil {
			return mcp.Result{}, err
		}
		if cell["camera"] == nil && (cell["eye"] == nil || cell["lookAt"] == nil) {
			if err := bounds.frameCamera(previewOptions{Width: cell["width"].(int), Height: cell["height"].(int)}); err != nil {
				return mcp.Result{}, err
			}
			if cell["eye"] == nil {
				cell["eye"] = bounds.eye
			}
			if cell["lookAt"] == nil {
				cell["lookAt"] = bounds.at
			}
		}
		frame, err := w.renderStage(ctx, stage, cell)
		if err == nil {
			frame.Data.(Args)["time"] = t
		}
		return frame, err
	})
	if err == nil {
		meta := result.Data.(Args)
		meta["revision"] = m.Revision()
		if candidate != nil {
			meta["candidateRevision"] = candidate.Revision()
		}
	}
	return result, err
}
