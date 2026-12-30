package automation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"runtime"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Resolve camera names against the private stage snapshot. Do not touch the
// editor camera or start a new worker at each cut (that would lose history).
type renderPose struct {
	Camera      string
	Eye, LookAt []matrix.Float
	Hold        *int
}

type renderShot struct {
	Camera      string
	Eye, At, Up matrix.Vec3
	FOV         matrix.Float
	Hold        int
}

type diagnosticsOptions struct {
	Width, Height, Frames, Settle int
	Time                          *float64
	Camera                        string
	Eye, LookAt                   []matrix.Float
	Poses                         []renderPose
	Budgets                       Args
	Before, After                 Args
	MaxRMSE                       *float64
}

func diagnosticsArgs(name string, a Args) (diagnosticsOptions, error) {
	o := diagnosticsOptions{Width: 960, Height: 540, Frames: 1, Settle: 12}
	if err := renderdiag.Decode(a, &o); err != nil {
		return o, err
	}
	if name == "render.compare" {
		if len(o.After) == 0 {
			return o, errors.New("compare requires an after lighting patch")
		}
		if o.MaxRMSE != nil && (*o.MaxRMSE < 0 || *o.MaxRMSE > 255) {
			return o, errors.New("maxRMSE must be in 0..255")
		}
	} else if o.Before != nil || o.After != nil || o.MaxRMSE != nil {
		return o, errors.New("before, after and maxRMSE require render.compare")
	}
	if o.Width < 64 || o.Height < 64 || o.Width > 4096 || o.Height > 4096 || o.Frames < 1 || o.Frames > 240 || o.Settle < 0 || o.Settle > 240 {
		return o, errors.New("expected 64..4096 pixels, 1..240 frames and 0..240 settle frames")
	}
	if name == "render.traverse" && len(o.Poses) == 0 {
		return o, errors.New("traverse requires poses")
	}
	if o.Poses != nil && (len(o.Poses) == 0 || o.Camera != "" || o.Eye != nil || o.LookAt != nil) {
		return o, errors.New("use either a camera or a nonempty list of poses")
	}
	return o, renderdiag.CheckBudgets(o.Budgets)
}

func (o diagnosticsOptions) shots(ctx context.Context, d *Document) ([]renderShot, int, error) {
	poses := o.Poses
	if len(poses) == 0 {
		poses = []renderPose{{Camera: o.Camera, Eye: o.Eye, LookAt: o.LookAt}}
	}
	if len(poses) > 240 {
		return nil, 0, errors.New("too many poses")
	}
	var shots []renderShot
	total := 0
	for i, p := range poses {
		hold := o.Frames
		if p.Hold != nil {
			hold = *p.Hold
		}
		if hold < 1 || hold > 240-total {
			return nil, 0, errors.New("pose holds must be positive and total at most 240 frames")
		}
		total += hold
		if (p.Eye != nil && len(p.Eye) != 3) || (p.LookAt != nil && len(p.LookAt) != 3) ||
			(o.Poses != nil && ((p.Camera == "" && (p.Eye == nil || p.LookAt == nil)) || (p.Camera != "" && (p.Eye != nil || p.LookAt != nil)))) {
			return nil, 0, fmt.Errorf("pose %d needs a camera or three coordinates each for eye and lookAt", i+1)
		}
		opt := previewOptions{Camera: p.Camera, Width: o.Width, Height: o.Height}
		if p.Eye != nil {
			opt.Eye = (*matrix.Vec3)(p.Eye)
		}
		if p.LookAt != nil {
			opt.LookAt = (*matrix.Vec3)(p.LookAt)
		}
		scene, err := productionCamera(ctx, d, opt)
		if err != nil {
			return nil, 0, fmt.Errorf("pose %d: %w", i+1, err)
		}
		shots = append(shots, renderShot{p.Camera, scene.eye, scene.at, scene.up, scene.fov, hold})
	}
	return shots, total, nil
}

func (b *batch) renderDiagnostics(name string, a Args, cfg lighting.Config) (any, error) {
	// Discover negotiated features without loading a stage or requesting GPU
	// timestamps. Enabling additional device features always requires opt-in.
	if name == "render.capabilities" {
		var opts struct{ Probe bool }
		if err := renderdiag.Decode(a, &opts); err != nil {
			return nil, err
		}
		p := lighting.Default().Default
		p.RayTracing = cfg.Resolve(b.doc.Stage.Id, runtime.GOOS).RayTracing
		if opts.Probe {
			p.RayTracing, _ = lighting.RayTracingPreset("advanced")
		}
		req := productionRequest{Root: b.doc.Files.Root.Name(), Profile: p, Width: 128, Height: 128, CapabilitiesOnly: true}
		result, err := runProduction(b.ctx, req)
		if err != nil {
			return nil, err
		}
		caps := result.Data.(Args)
		caps["probe"] = opts.Probe
		return caps, nil
	}
	o, err := diagnosticsArgs(name, a)
	if err != nil {
		return nil, err
	}
	d := b.doc
	if o.Time != nil {
		d, err = d.AtTime(b.ctx, *o.Time)
		if err != nil {
			return nil, err
		}
	}
	shots, n, err := o.shots(b.ctx, d)
	if err != nil {
		return nil, err
	}
	first := shots[0]
	req := productionRequest{Root: d.Files.Root.Name(), Stage: d.Stage, Profile: cfg.Resolve(d.Stage.Id, runtime.GOOS), Bake: cfg.BakeFor(d.Stage.Id, runtime.GOOS),
		GI:     cfg.GIFor(d.Stage.Id, runtime.GOOS),
		Camera: first.Camera, OverridePose: o.Eye != nil || o.LookAt != nil,
		Eye: first.Eye, At: first.At, Up: first.Up, FOV: first.FOV, Width: o.Width, Height: o.Height, Settle: o.Settle, Frames: n, Shots: shots, Budgets: o.Budgets}
	if name == "render.compare" {
		// Validate both inputs before launching either worker. Both use the
		// same base so the baseline's edits cannot leak into the candidate.
		base := req
		if base.Profile, err = renderdiag.Patch(req.Profile, o.Before); err != nil {
			return nil, fmt.Errorf("before: %w", err)
		}
		if req.Profile, err = renderdiag.Patch(req.Profile, o.After); err != nil {
			return nil, fmt.Errorf("after: %w", err)
		}
		before, err := runProduction(b.ctx, base)
		if err != nil {
			return nil, fmt.Errorf("before: %w", err)
		}
		after, err := runProduction(b.ctx, req)
		if err != nil {
			return nil, fmt.Errorf("after: %w", err)
		}
		return compareReports(before.Data.(Args), after.Data.(Args), before.PNG, after.PNG, o.MaxRMSE)
	}
	result, err := runProduction(b.ctx, req)
	if err != nil {
		return nil, err
	}
	return result.Data, nil
}

func compareReports(before, after Args, left, right []byte, tolerance *float64) (Args, error) {
	a, err := png.Decode(bytes.NewReader(left))
	if err != nil {
		return nil, err
	}
	b, err := png.Decode(bytes.NewReader(right))
	if err != nil {
		return nil, err
	}
	if a.Bounds() != b.Bounds() {
		return nil, errors.New("comparison image sizes differ")
	}
	bounds := a.Bounds()
	var sum float64
	var changed, peak int
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			dr, dg, db := int(ar>>8)-int(br>>8), int(ag>>8)-int(bg>>8), int(ab>>8)-int(bb>>8)
			if dr != 0 || dg != 0 || db != 0 {
				changed++
			}
			peak = max(peak, dr, -dr, dg, -dg, db, -db)
			sum += float64(dr*dr + dg*dg + db*db)
		}
	}
	rmse := matrix.Sqrt(sum / float64(3*bounds.Dx()*bounds.Dy()))
	delta := Args{}
	for k, v := range after["metrics"].(Args) {
		delta[k] = v.(float64) - before["metrics"].(Args)[k].(float64)
	}
	passed := tolerance == nil || rmse <= *tolerance
	return Args{"before": before, "after": after, "delta": delta, "image": Args{"rmse": rmse, "changedPixels": changed, "maxError": peak, "passed": passed}, "passed": passed && after["budgetPassed"] == true}, nil
}
